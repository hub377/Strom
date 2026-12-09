package fsapi

import (
	"archive/zip"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"strom/internal/appdirs"
)

// Diagnostics export: POST /api/diagnostics/export writes one zip file with
// what is needed to find out why something failed, into the Downloads folder
// (or the folder of the logs when there is no Downloads), and returns its
// path. The file stays on this Mac; the owner decides whether to send it.
//
// In it: summary.txt (version, system, locations), status.json (the
// engine's state as GET /api/diagnostics?redact=1 reports it: stores, lock
// owner, jobs, last errors, degraded parts; paths and names replaced), the
// log files (tokens redacted, the home folder written as ~) and messages.txt (what the window
// showed: errors and notices, sent by the page). No file contents, no
// settings, no keys, nothing from Strom Mind's index.

const (
	diagBodyLimit   = 512 << 10
	diagMaxMessages = 500
	diagMaxLine     = 2000
)

type diagReq struct {
	Messages []string          `json:"messages"`
	Client   map[string]string `json:"client"`
}

func init() {
	RegisterExtension(func(a *API, get, post func(string, http.HandlerFunc)) {
		post("/api/diagnostics/export", a.diagnosticsExport)
	})
}

func (a *API) diagHome() string {
	if a.opts.Home != "" {
		return a.opts.Home
	}
	h, _ := os.UserHomeDir()
	return h
}

// diagClean makes a line safe to hand on: no tokens, the home folder as ~,
// one line, bounded length.
func diagClean(home, s string) string {
	s = appdirs.Redact(s)
	if home != "" && home != "/" {
		s = strings.ReplaceAll(s, home, "~")
	}
	return s
}

func (a *API) diagnosticsExport(w http.ResponseWriter, r *http.Request) {
	var req diagReq
	if err := decodeLimit(w, r, &req, diagBodyLimit); err != nil {
		fail(w, err)
		return
	}
	home := a.diagHome()
	d := a.Dirs()
	dir := filepath.Join(home, "Downloads")
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() || !exportToDownloads(a) {
		dir = d.Logs
		if err := appdirs.EnsurePrivateDir(dir); err != nil {
			writeErr(w, http.StatusInternalServerError, "Could not create the folder for the export: "+errMessage(err))
			return
		}
	}
	// leave guard: a synced Downloads folder (a provider's folder backup)
	// would upload the archive; Strom says so and offers its own logs folder
	var ok bool
	if dir, ok = a.exportLeaveGuard(w, r, dir, d.Logs); !ok {
		return
	}
	now := time.Now()
	out := filepath.Join(dir, "Strom-diagnostics-"+now.Format("2006-01-02-150405")+".zip")
	f, err := os.OpenFile(out, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Could not write the export: "+errMessage(err))
		return
	}
	zw := zip.NewWriter(f)
	add := func(name, body string) {
		if fw, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: now}); err == nil {
			fw.Write([]byte(body))
		}
	}

	var sum strings.Builder
	fmt.Fprintf(&sum, "Strom diagnostics, %s\n\n", now.Format(time.RFC3339))
	fmt.Fprintf(&sum, "Strom:    %s (build %s)\n", AppVersion, AppBuild)
	fmt.Fprintf(&sum, "System:   %s/%s, %d processors, %s\n", runtime.GOOS, runtime.GOARCH, runtime.NumCPU(), runtime.Version())
	if runtime.GOOS == "darwin" {
		if v, err := os.ReadFile("/System/Library/CoreServices/SystemVersion.plist"); err == nil {
			if i := strings.Index(string(v), "<key>ProductVersion</key>"); i >= 0 {
				rest := string(v)[i:]
				if s, e := strings.Index(rest, "<string>"), strings.Index(rest, "</string>"); s >= 0 && e > s {
					fmt.Fprintf(&sum, "macOS:    %s\n", rest[s+8:e])
				}
			}
		}
	}
	fmt.Fprintf(&sum, "Test mode: %v\n", a.actTestMode())
	fmt.Fprintf(&sum, "Data:     %s\nLogs:     %s\nCaches:   %s\n", diagClean(home, d.AppSupport), diagClean(home, d.Logs), diagClean(home, d.Caches))
	keys := make([]string, 0, len(req.Client))
	for k := range req.Client {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if len(k) <= 40 {
			fmt.Fprintf(&sum, "%-9s %s\n", k+":", diagClean(home, clip(oneLine(req.Client[k]), 300)))
		}
	}
	sum.WriteString("\nIn this file: the log files (tokens removed, your home folder written as ~) and the messages the\nwindow showed. File names and folder names can appear in them; file contents never do.\n")
	add("summary.txt", sum.String())
	add("status.json", a.diagStatusJSON()) // GET /api/diagnostics?redact=1

	logs := 0
	for i := 0; i < appdirs.LogKeep; i++ {
		name := "strom.log"
		if i > 0 {
			name = fmt.Sprintf("strom.log.%d", i)
		}
		data, err := os.ReadFile(filepath.Join(d.Logs, name))
		if err != nil {
			continue
		}
		add(name, diagClean(home, string(data)))
		logs++
	}

	var msgs strings.Builder
	n := len(req.Messages)
	if n > diagMaxMessages {
		req.Messages = req.Messages[n-diagMaxMessages:]
	}
	for _, m := range req.Messages {
		msgs.WriteString(diagClean(home, clip(oneLine(m), diagMaxLine)))
		msgs.WriteByte('\n')
	}
	if msgs.Len() == 0 {
		msgs.WriteString("(the window showed no messages since it was opened)\n")
	}
	add("messages.txt", msgs.String())

	err = zw.Close()
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(out)
		writeErr(w, http.StatusInternalServerError, "Could not write the export: "+errMessage(err))
		return
	}
	appLog("diagnostics: exported (%d log files, %d messages)", logs, len(req.Messages))
	a.NotifyChanged(dir)
	writeJSON(w, http.StatusOK, map[string]any{"path": out, "logs": logs, "messages": len(req.Messages)})
}

func oneLine(s string) string {
	return strings.Join(strings.Fields(strings.NewReplacer("\r", " ", "\n", " ").Replace(s)), " ")
}

func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return strings.ToValidUTF8(s[:n], "") + "…"
}
