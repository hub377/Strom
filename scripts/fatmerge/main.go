// Command fatmerge combines thin Mach-O executables into one universal
// ("fat") binary, like `lipo -create`, so the app bundle's main executable
// is a real Mach-O file (required for hardened-runtime signing and
// notarization) even when building on Linux, where lipo is unavailable.
//
// Usage: go run ./scripts/fatmerge -o out thin-arm64 thin-amd64
package main

import (
	"debug/macho"
	"encoding/binary"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
)

const (
	fatMagic  = 0xcafebabe
	alignLog2 = 14 // 16 KiB, as lipo uses for arm64 and x86_64
)

type slice struct {
	path    string
	cpu     macho.Cpu
	subCPU  uint32
	data    []byte
	offset  uint32
}

func main() {
	out := flag.String("o", "", "output path")
	flag.Parse()
	if *out == "" || flag.NArg() < 2 {
		fmt.Fprintln(os.Stderr, "usage: fatmerge -o out thin1 thin2 [...]")
		os.Exit(2)
	}
	if err := run(*out, flag.Args()); err != nil {
		fmt.Fprintln(os.Stderr, "fatmerge:", err)
		os.Exit(1)
	}
}

func run(out string, inputs []string) error {
	var slices []*slice
	seen := map[macho.Cpu]bool{}
	for _, p := range inputs {
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		f, err := macho.NewFile(bytesReaderAt(data))
		if err != nil {
			return fmt.Errorf("%s: not a thin Mach-O file: %w", p, err)
		}
		if f.Type != macho.TypeExec {
			return fmt.Errorf("%s: not an executable", p)
		}
		if seen[f.Cpu] {
			return fmt.Errorf("%s: duplicate architecture %v", p, f.Cpu)
		}
		seen[f.Cpu] = true
		slices = append(slices, &slice{path: p, cpu: f.Cpu, subCPU: f.SubCpu, data: data})
		f.Close()
	}
	// lipo orders slices by alignment then CPU type; keep it deterministic.
	sort.Slice(slices, func(i, j int) bool { return slices[i].cpu < slices[j].cpu })

	align := uint32(1) << alignLog2
	headerSize := uint32(8 + 20*len(slices))
	offset := roundUp(headerSize, align)
	for _, s := range slices {
		s.offset = offset
		offset = roundUp(offset+uint32(len(s.data)), align)
	}

	tmp := out + ".tmp"
	w, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	defer os.Remove(tmp)
	be := binary.BigEndian
	hdr := make([]byte, headerSize)
	be.PutUint32(hdr[0:], fatMagic)
	be.PutUint32(hdr[4:], uint32(len(slices)))
	for i, s := range slices {
		o := 8 + 20*i
		be.PutUint32(hdr[o:], uint32(s.cpu))
		be.PutUint32(hdr[o+4:], s.subCPU)
		be.PutUint32(hdr[o+8:], s.offset)
		be.PutUint32(hdr[o+12:], uint32(len(s.data)))
		be.PutUint32(hdr[o+16:], alignLog2)
	}
	if _, err := w.Write(hdr); err != nil {
		w.Close()
		return err
	}
	pos := headerSize
	for _, s := range slices {
		if _, err := w.Write(make([]byte, s.offset-pos)); err != nil {
			w.Close()
			return err
		}
		if _, err := w.Write(s.data); err != nil {
			w.Close()
			return err
		}
		pos = s.offset + uint32(len(s.data))
	}
	if err := w.Close(); err != nil {
		return err
	}
	// Verify with the standard library's fat-file reader before publishing.
	ff, err := macho.OpenFat(tmp)
	if err != nil {
		return fmt.Errorf("verification failed: %w", err)
	}
	n := len(ff.Arches)
	ff.Close()
	if n != len(slices) {
		return fmt.Errorf("verification failed: %d arches, want %d", n, len(slices))
	}
	return os.Rename(tmp, out)
}

func roundUp(v, a uint32) uint32 { return (v + a - 1) &^ (a - 1) }

type bytesReaderAt []byte

func (b bytesReaderAt) ReadAt(p []byte, off int64) (int, error) {
	if off >= int64(len(b)) {
		return 0, io.EOF
	}
	n := copy(p, b[off:])
	if n < len(p) {
		return n, io.EOF
	}
	return n, nil
}
