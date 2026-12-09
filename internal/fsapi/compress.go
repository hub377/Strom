package fsapi

// POST /api/compress and POST /api/extract (DESIGN 9.3).

import (
	"archive/zip"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"

	"strom/internal/platform"
)

func init() {
	RegisterExtension(func(a *API, get, post func(string, http.HandlerFunc)) {
		post("/api/compress", a.compress)
		post("/api/extract", a.extract)
	})
}

// commonParent returns the deepest directory containing all paths.
func commonParent(paths []string) string {
	parent := filepath.Dir(paths[0])
	for _, p := range paths[1:] {
		d := filepath.Dir(p)
		for !isWithin(d, parent) {
			parent = filepath.Dir(parent)
		}
	}
	return parent
}

func (a *API) compress(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Sources []string `json:"sources"`
		Dest    string   `json:"dest"`
		Name    string   `json:"name"`
	}
	if err := decodeBulk(w, r, &req); err != nil {
		fail(w, err)
		return
	}
	srcs, dest, name, err := a.validateCompress(req.Sources, req.Dest, req.Name)
	if err != nil {
		fail(w, err)
		return
	}
	if err := a.leaveGuard(r, srcs, dest, leaveFiles); err != nil {
		fail(w, err)
		return
	}
	created, err := stageNew(dest, name, false, func(tmp string) error {
		return writeZipNew(tmp, srcs, commonParent(srcs), nil)
	}, false)
	if err != nil {
		fail(w, err)
		return
	}
	a.NotifyChanged(dest)
	a.recordTrashCreated("Compress “"+filepath.Base(created)+"”", []string{created})
	writeJSON(w, http.StatusOK, map[string]string{"path": created})
}

// writeZip writes sources (relative to base) into the zip file out. Modes
// and mtimes are preserved, empty directories included, symlinks stored as
// links, .DS_Store and special files skipped.
func writeZip(out string, sources []string, base string) error {
	return writeZipCtl(out, sources, base, nil)
}

// writeZipNew creates the file out (which must not exist) and writes the
// archive into it.
func writeZipNew(out string, sources []string, base string, ctl *platform.CopyControl) error {
	f, err := os.OpenFile(out, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	f.Close()
	return writeZipCtl(out, sources, base, ctl)
}

// writeZipCtl is writeZip with progress, pause and cancel (the caller
// removes out on error).
func writeZipCtl(out string, sources []string, base string, ctl *platform.CopyControl) error {
	f, err := os.OpenFile(out, os.O_WRONLY|os.O_TRUNC, 0)
	if err != nil {
		return err
	}
	outInfo, _ := f.Stat()
	zw := zip.NewWriter(f)
	add := func(p string, d fs.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		if ctl != nil && ctl.Wait != nil {
			if err := ctl.Wait(); err != nil {
				return err
			}
		}
		if d.Name() == ".DS_Store" {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if outInfo != nil && os.SameFile(info, outInfo) {
			return nil // never zip the archive into itself
		}
		rel, err := filepath.Rel(base, p)
		if err != nil {
			return err
		}
		hdr, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		hdr.Name = filepath.ToSlash(rel)
		hdr.Modified = info.ModTime()
		switch {
		case info.IsDir():
			hdr.Name += "/"
			hdr.Method = zip.Store
			_, err = zw.CreateHeader(hdr)
			ctlItem(ctl, p)
			return err
		case info.Mode()&fs.ModeSymlink != 0:
			target, err := os.Readlink(p)
			if err != nil {
				return err
			}
			hdr.Method = zip.Store
			zf, err := zw.CreateHeader(hdr)
			if err != nil {
				return err
			}
			_, err = io.WriteString(zf, target)
			ctlItem(ctl, p)
			return err
		case info.Mode().IsRegular():
			hdr.Method = zip.Deflate
			zf, err := zw.CreateHeader(hdr)
			if err != nil {
				return err
			}
			in, err := os.Open(p)
			if err != nil {
				return err
			}
			defer in.Close()
			var r io.Reader = in
			if ctl != nil {
				if ctl.Current != nil {
					ctl.Current(p)
				}
				r = &ctlReader{r: in, ctl: ctl}
			}
			if _, err = io.Copy(zf, r); err != nil {
				return err
			}
			ctlItem(ctl, p)
			return nil
		}
		return nil // FIFOs, sockets, devices
	}
	for _, s := range sources {
		if err := filepath.WalkDir(s, add); err != nil {
			zw.Close()
			f.Close()
			return err
		}
	}
	if err := zw.Close(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func (a *API) extract(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Archive string `json:"archive"`
		Dest    string `json:"dest"`
		Mode    string `json:"mode"`
	}
	if err := decode(w, r, &req); err != nil {
		fail(w, err)
		return
	}
	arch, err := a.cleanPath(req.Archive)
	if err != nil {
		fail(w, err)
		return
	}
	if req.Dest == "" {
		req.Dest = filepath.Dir(arch)
	}
	dest, err := a.cleanPath(req.Dest)
	if err != nil {
		fail(w, err)
		return
	}
	switch req.Mode {
	case "":
		req.Mode = "folder"
	case "here", "folder":
	default:
		fail(w, badRequest("Invalid mode: %s", req.Mode))
		return
	}
	if isVirtualPath(arch) {
		fail(w, badRequest("An archive inside an archive can't be extracted; copy it out first"))
		return
	}
	if err := guardWritable(dest); err != nil {
		fail(w, err)
		return
	}
	if err := requireDir(dest); err != nil {
		fail(w, err)
		return
	}
	if err := a.leaveGuard(r, []string{arch}, dest, leaveFiles); err != nil {
		fail(w, err)
		return
	}
	fi, err := os.Stat(arch)
	if err != nil {
		fail(w, err)
		return
	}
	if !fi.Mode().IsRegular() {
		fail(w, badRequest("Not a file: %s", arch))
		return
	}
	format := supportedArchive(arch)
	if format == "" {
		fail(w, errUnsupportedArchive(filepath.Base(arch)))
		return
	}
	ix, err := a.archives().acquire(archRef{Archive: arch, Format: format})
	if err != nil {
		fail(w, err)
		return
	}
	defer ix.release()

	var target string
	var created, warns []string
	count := 0
	if req.Mode == "folder" {
		// under a hidden temp name until complete (adverse-storage#1)
		target, err = stageNew(dest, archiveBaseName(arch), true, func(tmp string) error {
			if err := os.Mkdir(tmp, 0o755); err != nil {
				return err
			}
			var err error
			count, warns, err = ix.extractNodeCtl(ix.root, tmp, nil)
			return err
		}, false)
		created = []string{target}
	} else {
		target = dest
		var tmp string
		tmp, err = platform.MkdirStaging(dest)
		if err == nil {
			defer platform.RemoveStaging(tmp)
			count, warns, err = ix.extractNodeCtl(ix.root, tmp, nil)
		}
		if err == nil {
			var des []os.DirEntry
			des, err = os.ReadDir(tmp)
			for _, de := range des {
				if err != nil {
					break
				}
				// the free name may be taken before the rename (a download
				// finishing): never replace it, take the next free name
				for try := 0; ; try++ {
					t := platform.UniquePath(dest, de.Name(), de.IsDir())
					if err = renameExcl(filepath.Join(tmp, de.Name()), t); err == nil {
						created = append(created, t)
					}
					if !errors.Is(err, fs.ErrExist) || try >= 100 {
						break
					}
				}
			}
			if err != nil { // roll back what was already moved
				for _, c := range created {
					os.RemoveAll(c)
				}
			}
		}
	}
	if err != nil {
		fail(w, errArchive(err))
		return
	}
	a.NotifyChanged(dest)
	a.recordTrashCreated("Extract “"+filepath.Base(arch)+"”", created)
	resp := map[string]any{"path": target, "count": count}
	if len(warns) > 0 {
		resp["warnings"] = warns // members that were skipped (QA2-22)
	}
	writeJSON(w, http.StatusOK, resp)
}
