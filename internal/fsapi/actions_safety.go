package fsapi

// Actions safety (DESIGN §12.2 item 4, QA2-04): a script runs only when
//   - it is a regular file in the actions folder (no symbolic links),
//   - it is owned by the current user and not writable by group or others,
//   - the actions folder and every folder above it up to the app-data
//     folder are owned by the current user and not writable by others.
// Otherwise another account (or a process running as another user) could
// plant or modify code that Strom would execute.

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// actUID is the user that must own action scripts (tests may override).
var actUID = os.Getuid()

// actPermProblem describes why fi is unsafe ("" when it is fine).
func actPermProblem(fi os.FileInfo, what string) string {
	if st, ok := fi.Sys().(*syscall.Stat_t); ok && int(st.Uid) != actUID {
		return "the " + what + " is not owned by you"
	}
	if fi.Mode().Perm()&0o022 != 0 {
		return "the " + what + " is writable by other users (fix: chmod go-w)"
	}
	return ""
}

// actScriptBlocked checks script p inside actionsDir, which lives under
// configDir. It returns the reason the script is refused, or "".
func actScriptBlocked(configDir, actionsDir, p string) string {
	fi, err := os.Lstat(p)
	if err != nil {
		return "the script cannot be checked: " + err.Error()
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		return "symbolic links are not run; copy the script into the actions folder instead"
	}
	if !fi.Mode().IsRegular() {
		return "the script is not a regular file"
	}
	if r := actPermProblem(fi, "script"); r != "" {
		return r
	}
	// actions folder and its parents up to (and including) the config dir
	dirs := []string{actionsDir}
	if configDir != "" {
		cfg := filepath.Clean(configDir)
		for d := filepath.Dir(filepath.Clean(actionsDir)); strings.HasPrefix(d+"/", cfg+"/"); d = filepath.Dir(d) {
			dirs = append(dirs, d)
			if d == cfg || d == "/" {
				break
			}
		}
	}
	for i, d := range dirs {
		dfi, err := os.Stat(d)
		if err != nil {
			return "the actions folder cannot be checked: " + err.Error()
		}
		what := "actions folder"
		if i > 0 {
			what = "folder " + d
		}
		if r := actPermProblem(dfi, what); r != "" {
			return r
		}
	}
	return ""
}
