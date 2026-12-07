package fsapi

// WP F (A-01, binding decision 6): background content reads never touch a
// cloud-only (dataless) file, because reading one makes the File Provider
// download it. Every read site checks contentReadable (the existing
// platform.IsDataless plus a regular-file check). Only an explicit user action (open,
// Quick Look, Download, copy) may download.
//
// Read sites gated with this file (see also the hand-back):
//   thumbs.go        thumbHandler (204: type icon + cloud badge; files and
//                    dataless packages, which are folders)
//   tools_duplicates dupWalk (skipped, counted)
//   tools_compare    fileStatus content hashing (skipped, counted) and thus sync plan
//   tools_checksum   checksum (per-file "not downloaded")
//   meta.go          readLocalMeta fallback in metaFor
//   rules_*          metaOne through metaFor; rule actions compress/extract
//   rename_mask.go   metaFor tokens
//   preview.go       /api/text and /api/raw preview (cloudOnly + Download)

import (
	"context"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"

	"strom/internal/platform"
)

// contentReadable reports whether the content of the file described by fi
// may be read in the background: a regular file that is present locally.
func contentReadable(fi os.FileInfo) bool {
	return fi != nil && fi.Mode().IsRegular() && !platform.IsDataless(fi)
}

// pathContentReadable is contentReadable for a path (symlinks are followed,
// like open does). ok is false and fi nil when the path can't be stat'ed.
func pathContentReadable(p string) (os.FileInfo, bool) {
	fi, err := os.Stat(p)
	if err != nil {
		return nil, false
	}
	return fi, contentReadable(fi)
}

// cloudOnlyPath reports whether p is a cloud-only file.
func cloudOnlyPath(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && platform.IsDataless(fi)
}

const msgCloudOnly = "In the cloud — not downloaded"

// errCloudOnly is the error of an explicit read of a cloud-only file; the UI
// offers the Download action.
var errCloudOnly = &httpError{http.StatusConflict, msgCloudOnly}

// skippedCloudText is the text for "n cloud-only files were not read".
func skippedCloudText(n int) string {
	if n == 1 {
		return "skipped: 1 cloud-only file (not downloaded)"
	}
	return fmt.Sprintf("skipped: %d cloud-only files (not downloaded)", n)
}

// Rule actions compress and extract (AD-6): a rule runs in the background,
// so it never reads a cloud-only item. The item is skipped with a reason in
// the rule log instead; the user downloads it (Download Now) and the rule
// handles it the next time it runs.

// ruleCloudSkipText is the rule-log reason for an item that is (or, for a
// folder, contains) n cloud-only items.
func ruleCloudSkipText(isDir bool, n int) string {
	const tail = " — Strom does not download in the background; use Download Now, then run the rule again"
	if !isDir {
		return "Skipped: in the cloud, not downloaded" + tail
	}
	if n == 1 {
		return "Skipped: 1 item inside is in the cloud, not downloaded" + tail
	}
	return fmt.Sprintf("Skipped: %d items inside are in the cloud, not downloaded", n) + tail
}

// ruleCloudOnly counts the cloud-only items a compress or extract of p would
// have to read. fi is the Lstat info of p. A file counts when it (or the file
// a symlink points to) is dataless; a folder is walked without following
// symlinks, and a dataless folder counts as one item and is not entered
// (listing it would make the File Provider fetch it). It never opens a file.
func ruleCloudOnly(ctx context.Context, p string, fi os.FileInfo) (int, error) {
	if !fi.IsDir() {
		if fi.Mode()&os.ModeSymlink != 0 {
			if sfi, err := os.Stat(p); err == nil {
				fi = sfi
			}
		}
		if platform.IsDataless(fi) {
			return 1, nil
		}
		return 0, nil
	}
	n := 0
	err := filepath.WalkDir(p, func(q string, d fs.DirEntry, werr error) error {
		if werr != nil {
			return nil // unreadable parts are reported by the action itself
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		if platform.IsDataless(info) {
			n++
			if d.IsDir() {
				return filepath.SkipDir
			}
		}
		return nil
	})
	return n, err
}
