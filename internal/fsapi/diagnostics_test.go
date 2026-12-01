package fsapi

import (
	"archive/zip"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDiagnosticsExport(t *testing.T) {
	f := bxNew(t)
	logs := f.api.Dirs().Logs
	if err := os.MkdirAll(logs, 0o700); err != nil {
		t.Fatal(err)
	}
	token := strings.Repeat("ab12", 16)
	os.WriteFile(filepath.Join(logs, "strom.log"), []byte("thumb failed for "+f.root+"/Docs/plan.pdf t="+token+"\n"), 0o600)
	os.WriteFile(filepath.Join(logs, "strom.log.1"), []byte("older line\n"), 0o600)
	var r struct {
		Path           string
		Logs, Messages int
	}
	body := map[string]any{
		"messages": []string{"12:00:01 error Couldn’t move 3 items\nsecond line", "12:00:02 info token " + token + " in " + f.root + "/x"},
		"client":   map[string]string{"window": "1280x800", "pilot": "off"},
	}
	if code := f.do("POST", "/api/diagnostics/export", body, &r); code != 200 {
		t.Fatal(code)
	}
	if r.Logs != 2 || r.Messages != 2 || !strings.HasPrefix(filepath.Base(r.Path), "Strom-diagnostics-") {
		t.Fatalf("%+v", r)
	}
	if fi, err := os.Stat(r.Path); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("export file: %v %v", fi, err)
	}
	zr, err := zip.OpenReader(r.Path)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	got := map[string]string{}
	for _, zf := range zr.File {
		rc, _ := zf.Open()
		b, _ := io.ReadAll(rc)
		rc.Close()
		got[zf.Name] = string(b)
	}
	for _, name := range []string{"summary.txt", "strom.log", "strom.log.1", "messages.txt"} {
		if got[name] == "" {
			t.Fatalf("%s missing: %v", name, len(got))
		}
	}
	all := got["summary.txt"] + got["strom.log"] + got["messages.txt"]
	if strings.Contains(all, token) || strings.Contains(all, f.root) {
		t.Fatalf("a token or the home folder leaked:\n%s", all)
	}
	if !strings.Contains(got["strom.log"], "~/Docs/plan.pdf") || !strings.Contains(got["messages.txt"], "Couldn’t move 3 items second line") {
		t.Fatalf("log: %q\nmessages: %q", got["strom.log"], got["messages.txt"])
	}
	if !strings.Contains(got["summary.txt"], "window:") || !strings.Contains(got["summary.txt"], "Strom:") {
		t.Fatal(got["summary.txt"])
	}
}
