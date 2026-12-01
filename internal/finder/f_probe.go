package finder

// WP F (A-04, D-07, E-06): reading the Finder favorites never swallows an
// error. Every candidate file that was tried is reported with what happened,
// together with the names that are really present in the shared-file-list
// folder, so the UI and the check script can show the real reason (on
// macOS 27 the file may be renamed, or unreadable without Full Disk Access).

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
)

// favPrefix starts every favorites file name of the shared file list.
const favPrefix = "com.apple.LSSharedFileList.FavoriteItems."

// Candidate results.
const (
	ResultOK            = "ok"
	ResultNotFound      = "not found"
	ResultPermission    = "permission denied"
	ResultUnreadable    = "unreadable"
	ResultBadFormat     = "unreadable format"
	StatusOK            = "ok"
	StatusPermission    = "permission"
	StatusMissing       = "missing"
	StatusUnreadable    = "unreadable"
	StatusUndecodable   = "undecodable"
	StatusNotApplicable = "n/a"
)

// FavCandidate is one file that was tried.
type FavCandidate struct {
	File   string `json:"file"`
	Result string `json:"result"` // ok | not found | permission denied | unreadable | unreadable format
	Error  string `json:"error,omitempty"`
}

// FavDiag is the JSON shape of the favorites diagnostics in GET /api/finder
// ("favoritesDiag"): the folder, whether it can be listed, the files tried
// (newest known format first), the names in the folder that contain
// "avorite", and the file that was used.
type FavDiag struct {
	Dir       string         `json:"dir"`
	DirStatus string         `json:"dirStatus"` // ok | not found | permission denied | unreadable
	DirError  string         `json:"dirError,omitempty"`
	Present   []string       `json:"present"`
	Tried     []FavCandidate `json:"tried"`
	Used      string         `json:"used,omitempty"`
	// Status is the roll-up: ok | permission | missing | unreadable | undecodable.
	Status string `json:"status"`
}

// classifyErr maps a file error to a result and a short message.
func classifyErr(err error) (string, string) {
	switch {
	case err == nil:
		return ResultOK, ""
	case errors.Is(err, fs.ErrNotExist):
		return ResultNotFound, ""
	case errors.Is(err, fs.ErrPermission), errors.Is(err, syscall.EPERM), errors.Is(err, syscall.EACCES):
		return ResultPermission, errnoText(err)
	}
	return ResultUnreadable, errnoText(err)
}

func errnoText(err error) string {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Op + " " + pe.Err.Error()
	}
	return err.Error()
}

// candidateNames lists the file names to try: the newest numbered format
// first (.sfl5, .sfl4, .sfl3, .sfl2), then any other name that starts with
// the favorites prefix. The known names are always included so a missing
// file is reported as such.
func candidateNames(prefix string, listing []string) []string {
	type cand struct {
		name string
		ver  int
	}
	seen := map[string]bool{}
	var versioned []cand
	var others []string
	add := func(name string) {
		if seen[name] {
			return
		}
		seen[name] = true
		ext := strings.TrimPrefix(name, prefix)
		if strings.HasPrefix(ext, "sfl") {
			if n, err := strconv.Atoi(strings.TrimPrefix(ext, "sfl")); err == nil {
				versioned = append(versioned, cand{name, n})
				return
			}
		}
		others = append(others, name)
	}
	for _, n := range []string{"sfl3", "sfl4", "sfl2"} {
		add(prefix + n)
	}
	for _, n := range listing {
		if strings.HasPrefix(n, prefix) {
			add(n)
		}
	}
	sort.SliceStable(versioned, func(i, j int) bool { return versioned[i].ver > versioned[j].ver })
	sort.Strings(others)
	out := make([]string, 0, len(versioned)+len(others))
	for _, c := range versioned {
		out = append(out, c.name)
	}
	return append(out, others...)
}

// readFavoritesFiles lists dir, tries every candidate and returns the data
// of the first file that decodes (decode is the Go parser; a nil decode
// accepts any readable file). Files that were read but did not decode are
// returned in undecodable so a system decoder may still try them.
func readFavoritesFiles(dir, prefix string, decode func([]byte) error) (path string, data []byte, undecodable []string, diag FavDiag) {
	diag = FavDiag{Dir: dir, Present: []string{}, Tried: []FavCandidate{}}
	var listing []string
	des, derr := os.ReadDir(dir)
	if derr != nil {
		diag.DirStatus, diag.DirError = classifyErr(derr)
		if diag.DirError == "" {
			diag.DirError = derr.Error()
		}
	} else {
		diag.DirStatus = ResultOK
		for _, de := range des {
			listing = append(listing, de.Name())
			if strings.Contains(strings.ToLower(de.Name()), "avorite") {
				diag.Present = append(diag.Present, de.Name())
			}
		}
		sort.Strings(diag.Present)
	}
	for _, name := range candidateNames(prefix, listing) {
		p := filepath.Join(dir, name)
		b, err := os.ReadFile(p)
		res, msg := classifyErr(err)
		c := FavCandidate{File: name, Result: res, Error: msg}
		if err == nil {
			if decode != nil {
				if derr := decode(b); derr != nil {
					c.Result, c.Error = ResultBadFormat, derr.Error()
					undecodable = append(undecodable, p)
					diag.Tried = append(diag.Tried, c)
					continue
				}
			}
			if path == "" {
				path, data = p, b
				diag.Used = name
			}
		}
		diag.Tried = append(diag.Tried, c)
	}
	diag.Status = diagStatus(diag)
	return path, data, undecodable, diag
}

// diagStatus rolls the candidate results up into one word.
func diagStatus(d FavDiag) string {
	if d.Used != "" {
		return StatusOK
	}
	permission, unreadable, undecodable := d.DirStatus == ResultPermission, false, false
	for _, c := range d.Tried {
		switch c.Result {
		case ResultPermission:
			permission = true
		case ResultUnreadable:
			unreadable = true
		case ResultBadFormat:
			undecodable = true
		}
	}
	switch {
	case permission:
		return StatusPermission
	case undecodable:
		return StatusUndecodable
	case unreadable || d.DirStatus == ResultUnreadable:
		return StatusUnreadable
	}
	return StatusMissing
}

// Warning is the one-line, user-facing explanation of a diagnostics result
// ("" when everything is fine).
func (d FavDiag) Warning() string {
	found := ""
	if len(d.Present) > 0 {
		found = " Files with “favorite” in the name: " + strings.Join(d.Present, ", ") + "."
	}
	switch d.Status {
	case StatusOK:
		return ""
	case StatusPermission:
		where := d.Dir
		for _, c := range d.Tried {
			if c.Result == ResultPermission {
				where = filepath.Join(d.Dir, c.File)
				break
			}
		}
		return fmt.Sprintf("Strom can't read your Finder favorites (permission denied for %s). Allow Full Disk Access to Strom in System Settings › Privacy & Security.%s", where, found)
	case StatusUndecodable:
		var names []string
		for _, c := range d.Tried {
			if c.Result == ResultBadFormat {
				names = append(names, c.File+" ("+c.Error+")")
			}
		}
		return "Strom found your Finder favorites but can't read this file format: " + strings.Join(names, "; ") + "." + found
	case StatusUnreadable:
		return "Strom can't read your Finder favorites: " + d.firstError() + "." + found
	}
	if d.DirStatus == ResultNotFound {
		return "There is no Finder sidebar folder on this Mac (" + d.Dir + ")." + found
	}
	return "Finder favorites file not found in " + d.Dir + "." + found
}

func (d FavDiag) firstError() string {
	for _, c := range d.Tried {
		if c.Result == ResultUnreadable {
			return c.File + ": " + c.Error
		}
	}
	if d.DirError != "" {
		return d.DirError
	}
	return "unknown error"
}
