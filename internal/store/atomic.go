// Package store keeps Strom's data files safe (PLAN AD-3, DESIGN §12.1):
//
//   - WriteAtomic / WriteStreamAtomic: temp file in the same folder, fsync,
//     rename over the target, fsync of the folder. A crash leaves either the
//     old or the new file, never half of one; a temp file left behind by a
//     crash is ignored (and removed later).
//   - LoadJSON / SaveJSON: a JSON object with a "version" field and a
//     migrate(from) chain. A file that can't be parsed is moved aside as
//     <name>.corrupt-<timestamp> (the newest three are kept) and the previous
//     generation <name>.bak is used. A file written by a newer Strom is never
//     overwritten: that store runs read-only and Issues reports it for the
//     banner.
//   - Lock: flock on <config>/strom.lock, so one engine owns the data folder
//     (PLAN AD-2).
//
// Standard library only.
package store

import (
	"bufio"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// DefaultPerm is the mode of every data file Strom writes (§12.1).
const DefaultPerm os.FileMode = 0o600

// tempInfix marks the temp files of WriteAtomic: .<name>.tmp-<random>.
const tempInfix = ".tmp-"

// WriteAtomic replaces path with data (mode perm; 0 means 0600), creating the
// parent folder (0700) when needed.
func WriteAtomic(path string, data []byte, perm os.FileMode) error {
	return writeAtomic(path, perm, func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	}, nil)
}

// WriteStreamAtomic is WriteAtomic for content produced by fn (buffered).
func WriteStreamAtomic(path string, perm os.FileMode, fn func(w io.Writer) error) error {
	return writeAtomic(path, perm, fn, nil)
}

// writeAtomic writes through a temp file; beforeRename (optional) runs after
// the temp file is durable and before it replaces path (SaveJSON keeps the
// previous generation there).
func writeAtomic(path string, perm os.FileMode, fn func(w io.Writer) error, beforeRename func()) error {
	if perm == 0 {
		perm = DefaultPerm
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+tempInfix+"*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	bw := bufio.NewWriterSize(tmp, 1<<16)
	err = fn(bw)
	if err == nil {
		err = bw.Flush()
	}
	if err == nil {
		err = tmp.Chmod(perm)
	}
	if err == nil {
		err = tmp.Sync() // F_FULLFSYNC on macOS (os.File.Sync)
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil && beforeRename != nil {
		beforeRename()
	}
	if err == nil {
		err = os.Rename(name, path)
	}
	if err != nil {
		os.Remove(name)
		return err
	}
	syncDir(dir)
	return nil
}

// syncDir makes a rename in dir durable (best effort: some file systems
// refuse fsync on a directory).
func syncDir(dir string) {
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync()
		d.Close()
	}
}

// staleTemp is how old a temp file of WriteAtomic must be before it counts as
// left behind by a crash.
const staleTemp = 10 * time.Minute

// cleanTemps removes temp files of path that a crash left behind.
func cleanTemps(path string) {
	dir, base := filepath.Dir(path), filepath.Base(path)
	des, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	prefix := "." + base + tempInfix
	for _, de := range des {
		if !strings.HasPrefix(de.Name(), prefix) || !de.Type().IsRegular() {
			continue
		}
		if fi, err := de.Info(); err == nil && time.Since(fi.ModTime()) > staleTemp {
			os.Remove(filepath.Join(dir, de.Name()))
		}
	}
}
