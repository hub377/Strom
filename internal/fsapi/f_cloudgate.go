package fsapi

// WP F (A-01, binding decision 6): background content reads never touch a
// cloud-only (dataless) file, because reading one makes the File Provider
// download it. Every read site checks contentReadable (the existing
// isDataless plus a regular-file check). Only an explicit user action (open,
// Quick Look, Download, copy) may download.
//
// Read sites gated with this file (see also the hand-back):
//   thumbs.go        thumbHandler (204: type icon + cloud badge)
//   tools_duplicates dupWalk (skipped, counted)
//   tools_compare    fileStatus content hashing (skipped, counted) and thus sync plan
//   tools_checksum   checksum (per-file "not downloaded")
//   meta.go          readLocalMeta fallback in metaFor
//   rules_*          metaOne through metaFor; rule actions compress/extract
//   rename_mask.go   metaFor tokens
//   preview.go       /api/text and /api/raw preview (cloudOnly + Download)

import (
	"fmt"
	"net/http"
	"os"
)

// contentReadable reports whether the content of the file described by fi
// may be read in the background: a regular file that is present locally.
func contentReadable(fi os.FileInfo) bool {
	return fi != nil && fi.Mode().IsRegular() && !isDataless(fi)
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
	return err == nil && isDataless(fi)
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
