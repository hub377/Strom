package fsapi

// Native Go fuzz tests for the archive parsers (DESIGN 13: no crashes on
// malformed archives). `go test` runs the seed corpus; run the fuzzer with
//
//	go test ./internal/fsapi -run '^$' -fuzz FuzzZipIndex -fuzztime 30s
//	go test ./internal/fsapi -run '^$' -fuzz FuzzTarIndex -fuzztime 30s
//	go test ./internal/fsapi -run '^$' -fuzz FuzzMtree   -fuzztime 30s

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fuzzArchive parses data as an archive called name and, if that succeeds,
// lists, reads and extracts every member. Nothing may panic, and nothing
// may be written outside the extraction folder.
func fuzzArchive(t *testing.T, name string, data []byte) {
	dir := t.TempDir()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	ix, err := parseArchive(archRef{Archive: p, Format: supportedArchive(name)}, fi)
	if err != nil {
		return
	}
	ix.acquire()
	defer ix.release()
	defer ix.evict()
	for inner, n := range ix.nodes {
		if strings.HasPrefix(inner, "/") || strings.Contains("/"+inner+"/", "/../") {
			t.Fatalf("unsafe member name kept: %q", inner)
		}
		_ = ix.entry(n)
		if !n.isDir && !n.isLink {
			if rc, err := ix.open(n); err == nil {
				buf := make([]byte, 4096)
				for i := 0; i < 64; i++ { // bounded read
					if _, err := rc.Read(buf); err != nil {
						break
					}
				}
				rc.Close()
			}
		}
	}
	if _, bytes := ix.subtreeSize(ix.root); bytes > 1<<20 {
		return // a (declared) bomb: extraction is capped at 4 GiB per file by design, too slow here
	}
	out := filepath.Join(dir, "out")
	if err := os.Mkdir(out, 0o755); err != nil {
		t.Fatal(err)
	}
	ix.extractNode(ix.root, out)
	// only the archive and out/ may exist in dir
	des, _ := os.ReadDir(dir)
	for _, de := range des {
		if de.Name() != name && de.Name() != "out" && !strings.HasPrefix(de.Name(), ".strom-x-") {
			t.Fatalf("extraction escaped: %s", de.Name())
		}
	}
}

func zipSeed(t testing.TB, ents []arcEnt) []byte {
	p := makeZip(t, filepath.Join(t.TempDir(), "s.zip"), ents)
	b, _ := os.ReadFile(p)
	return b
}

func tarSeed(t testing.TB, gz bool, ents []arcEnt) []byte {
	p := makeTar(t, filepath.Join(t.TempDir(), "s.tar"), gz, ents)
	b, _ := os.ReadFile(p)
	return b
}

func FuzzZipIndex(f *testing.F) {
	f.Add(zipSeed(f, []arcEnt{{name: "a.txt", body: "hello"}, {name: "d/"}, {name: "d/b.bin", body: "bb", store: true}}))
	f.Add(zipSeed(f, []arcEnt{{name: "../evil", body: "x"}, {name: "/abs", body: "y"}, {name: "l", symlink: "../../etc"}}))
	f.Add(zipSeed(f, []arcEnt{{name: "Gr\x81\xe1e.txt", body: "x", rawName: true}, {name: "x/y/z/", body: ""}}))
	f.Add([]byte("PK\x05\x06" + strings.Repeat("\x00", 18)))
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, data []byte) {
		fuzzArchive(t, "f.zip", data)
	})
}

func FuzzTarIndex(f *testing.F) {
	f.Add(tarSeed(f, false, []arcEnt{{name: "a.txt", body: "hello"}, {name: "d/"}, {name: "d/l", symlink: "../a.txt"}}))
	f.Add(tarSeed(f, false, []arcEnt{{name: "x", body: "1"}, {name: "y", body: "hardlink:x"}, {name: "z", body: "hardlink:z"}}))
	f.Add(tarSeed(f, true, []arcEnt{{name: "../up", body: "u"}, {name: "ok/f", body: "f"}}))
	f.Add([]byte("not a tar"))
	f.Fuzz(func(t *testing.T, data []byte) {
		name := "f.tar"
		if len(data) > 2 && data[0] == 0x1f && data[1] == 0x8b {
			name = "f.tgz"
		}
		fuzzArchive(t, name, data)
	})
}

func FuzzMtree(f *testing.F) {
	f.Add([]byte("#mtree\n./a.txt type=file size=5 time=1714979290.0 mode=644\n./d type=dir\n./d/l type=link link=../a.txt\n"))
	f.Add([]byte("./a\\040b type=file size=-1 time=x\n./\\\\ type=dir mode=9999\n"))
	f.Add([]byte("/set type=file\n./x \\\n size=3\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		parseMtree(bytes.NewReader(data), func(e mtreeEntry) error { return nil })
		mtreeUnvis(string(data))
	})
}
