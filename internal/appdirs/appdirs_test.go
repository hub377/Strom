package appdirs

import (
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolve(t *testing.T) {
	d := Resolve("darwin", "/Users/h", nil, "")
	if d.AppSupport != "/Users/h/Library/Application Support/Strom" || d.Caches != "/Users/h/Library/Caches/cz.strom.app" ||
		d.Logs != "/Users/h/Library/Logs/Strom" || d.PrefsDomain != "cz.strom.app" ||
		d.Thumbs() != "/Users/h/Library/Caches/cz.strom.app/thumbs" || d.LogFile() != "/Users/h/Library/Logs/Strom/strom.log" {
		t.Errorf("darwin %+v", d)
	}
	l := Resolve("linux", "/home/h", nil, "")
	if l.AppSupport != "/home/h/.config/Strom" || l.Caches != "/home/h/.cache/strom" || l.Logs != "/home/h/.local/state/strom" {
		t.Errorf("linux %+v", l)
	}
	env := map[string]string{"XDG_CONFIG_HOME": "/x/cfg", "XDG_CACHE_HOME": "relative/ignored", "XDG_STATE_HOME": "/x/state"}
	l = Resolve("linux", "/home/h", func(k string) string { return env[k] }, "")
	if l.AppSupport != "/x/cfg/Strom" || l.Caches != "/home/h/.cache/strom" || l.Logs != "/x/state/strom" {
		t.Errorf("xdg %+v", l)
	}
	tst := Resolve("darwin", "/Users/h", nil, "/tmp/c")
	if tst.AppSupport != "/tmp/c" || tst.Caches != "/tmp/c/Caches" || tst.Logs != "/tmp/c/Logs" {
		t.Errorf("test %+v", tst)
	}
}

func TestSecureAppSupport(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Strom")
	os.MkdirAll(filepath.Join(dir, "actions"), 0o777)
	os.Chmod(dir, 0o755)
	os.Chmod(filepath.Join(dir, "actions"), 0o777)
	os.WriteFile(filepath.Join(dir, "pins.json"), []byte("{}"), 0o644)
	if err := SecureAppSupport(dir); err != nil {
		t.Fatal(err)
	}
	mode := func(p string) os.FileMode { fi, _ := os.Stat(p); return fi.Mode().Perm() }
	if mode(dir) != 0o700 || mode(filepath.Join(dir, "pins.json")) != 0o600 || mode(filepath.Join(dir, "actions"))&0o022 != 0 {
		t.Errorf("modes %v %v %v", mode(dir), mode(filepath.Join(dir, "pins.json")), mode(filepath.Join(dir, "actions")))
	}
	p := filepath.Join(dir, "sub", "x.json")
	if err := WriteFileAtomic(p, []byte("x")); err != nil || mode(p) != 0o600 {
		t.Fatalf("atomic %v %v", err, mode(p))
	}
}

func TestRedact(t *testing.T) {
	tok := strings.Repeat("ab12", 16)
	in := "GET /api/raw?path=/x&t=" + tok + " token " + tok + " X-Strom-Token: secret123 /api/thumb?t=abc&size=1"
	out := Redact(in)
	if strings.Contains(out, tok) || strings.Contains(out, "secret123") || strings.Contains(out, "t=abc") {
		t.Fatalf("not redacted: %s", out)
	}
	if !strings.Contains(out, "path=/x&t=[redacted]") || !strings.Contains(out, "&size=1") {
		t.Fatalf("over-redacted: %s", out)
	}
	if out := Redact("open http://127.0.0.1:47321/?k=Base64urlKey_- now"); out != "open http://127.0.0.1:47321/?k=[redacted] now" {
		t.Fatalf("launch key not redacted: %s", out)
	}
}

func TestLogWriterRotation(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Logs")
	w, err := OpenLog(filepath.Join(dir, "strom.log"))
	if err != nil {
		t.Fatal(err)
	}
	w.MaxSize = 100
	rotations := 0
	w.OnRotate = func() {
		rotations++
		w.Write([]byte("rotated\n")) // called outside the lock: the hook may log
	}
	lg := log.New(w, "", 0)
	for i := 0; i < 40; i++ {
		lg.Printf("line %02d %s", i, strings.Repeat("x", 20))
	}
	lg.Printf("token %s", strings.Repeat("f", 64))
	w.Close()
	files, _ := filepath.Glob(filepath.Join(dir, "strom.log*"))
	if len(files) != LogKeep || rotations == 0 {
		t.Fatalf("files %v, OnRotate called %d times", files, rotations)
	}
	for _, f := range files {
		fi, _ := os.Stat(f)
		if fi.Size() > 100 {
			t.Errorf("%s too big: %d", f, fi.Size())
		}
	}
	cur, _ := os.ReadFile(filepath.Join(dir, "strom.log"))
	if !strings.Contains(string(cur), "token [redacted]") {
		t.Errorf("current log %q", cur)
	}
	if fi, _ := os.Stat(dir); fi.Mode().Perm() != 0o700 {
		t.Errorf("log dir mode %v", fi.Mode())
	}
	if fi, _ := os.Stat(filepath.Join(dir, "strom.log")); fi.Mode().Perm() != 0o600 {
		t.Errorf("log mode %v", fi.Mode())
	}
}
