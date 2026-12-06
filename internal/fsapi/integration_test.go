package fsapi

import (
	"context"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"strom/internal/platform"
)

type fakeCall struct {
	timeout time.Duration
	name    string
	args    []string
	stdin   string
}

type fakeRunner struct {
	mu    sync.Mutex
	calls []fakeCall
	fail  func(name string, args []string) ([]byte, error)
}

func (r *fakeRunner) run(ctx context.Context, timeout time.Duration, stdin []byte, name string, args ...string) ([]byte, error) {
	r.mu.Lock()
	r.calls = append(r.calls, fakeCall{timeout, name, append([]string(nil), args...), string(stdin)})
	r.mu.Unlock()
	if r.fail != nil {
		return r.fail(name, args)
	}
	return nil, nil
}

func (r *fakeRunner) take() []fakeCall {
	r.mu.Lock()
	defer r.mu.Unlock()
	c := r.calls
	r.calls = nil
	return c
}

func withVolumes(t *testing.T, ejectable func(string) bool) string {
	t.Helper()
	oldRoot, oldEj := volumesRoot, volumeEjectable
	volumesRoot = t.TempDir()
	if ejectable != nil {
		volumeEjectable = ejectable
	}
	t.Cleanup(func() { volumesRoot, volumeEjectable = oldRoot, oldEj })
	return volumesRoot
}

// nonTestAPI is an API with a real (non --test) platform on a non-darwin OS.
func nonTestAPI(t *testing.T) *fixture {
	t.Helper()
	old := sysGOOS
	sysGOOS = "linux"
	t.Cleanup(func() { sysGOOS = old })
	f := newFixture(t)
	f.api = New(Options{Platform: &platform.Linux{}, Home: f.root, ConfigDir: t.TempDir()})
	return f
}

func TestPlacesEjectable(t *testing.T) {
	vols := withVolumes(t, func(p string) bool { return filepath.Base(p) == "USB" })
	os.Mkdir(filepath.Join(vols, "USB"), 0o755)
	os.Mkdir(filepath.Join(vols, "Data"), 0o755)
	os.Symlink("/", filepath.Join(vols, "Macintosh HD"))
	f := newFixture(t)
	var out struct {
		Sections []struct {
			ID    string           `json:"id"`
			Items []map[string]any `json:"items"`
		} `json:"sections"`
	}
	if code := f.get("/api/places", nil, &out); code != 200 {
		t.Fatal(code)
	}
	var items []map[string]any
	for _, s := range out.Sections {
		if s.ID == "volumes" {
			items = s.Items
		}
	}
	if len(items) != 2 {
		t.Fatalf("volumes = %v", items)
	}
	for _, it := range items {
		_, has := it["ejectable"]
		switch it["name"] {
		case "USB":
			if it["ejectable"] != true || it["path"] != filepath.Join(vols, "USB") {
				t.Errorf("USB = %v", it)
			}
		case "Data":
			if has {
				t.Errorf("Data has ejectable: %v", it)
			}
		default:
			t.Errorf("unexpected %v", it)
		}
	}
	if isEjectableMount(t.TempDir()) {
		t.Error("a plain folder is not an ejectable mount")
	}
}

func TestEject(t *testing.T) {
	vols := withVolumes(t, nil)
	usb := filepath.Join(vols, "USB")
	os.Mkdir(usb, 0o755)
	os.Symlink("/", filepath.Join(vols, "Macintosh HD"))
	f := newFixture(t)

	// --test without injected runner: logged no-op.
	var out map[string]any
	if code := f.post("/api/eject", map[string]string{"path": usb}, &out); code != 200 || out["ok"] != true || out["noop"] != true {
		t.Errorf("test-mode eject: %d %v", code, out)
	}

	r := &fakeRunner{}
	f.api.setSysRunner(r.run)
	hub := f.api.eventHub()
	ch := hub.subscribe()
	defer hub.unsubscribe(ch)
	out = nil
	if code := f.post("/api/eject", map[string]string{"path": usb}, &out); code != 200 || out["ok"] != true {
		t.Fatalf("eject: %d %v", code, out)
	}
	calls := r.take()
	if len(calls) != 1 || calls[0].name != "diskutil" || strings.Join(calls[0].args, " ") != "eject "+usb || calls[0].timeout != 30*time.Second {
		t.Errorf("calls = %+v", calls)
	}
	select {
	case ev := <-ch:
		if string(ev) != `{"type":"places"}` {
			t.Errorf("event %s", ev)
		}
	case <-time.After(time.Second):
		t.Error("no places event")
	}

	for _, tc := range []struct {
		path string
		code int
	}{
		{"", 400},
		{"relative", 400},
		{f.root, 400},                    // not in /Volumes
		{vols, 400},                      // /Volumes itself
		{filepath.Join(usb, "sub"), 400}, // inside a volume
		{filepath.Join(vols, "Macintosh HD"), 400}, // boot volume link
		{filepath.Join(vols, "Gone"), 404},
	} {
		out = nil
		if code := f.post("/api/eject", map[string]string{"path": tc.path}, &out); code != tc.code {
			t.Errorf("eject %q: %d %v, want %d", tc.path, code, out, tc.code)
		}
	}
	if c := r.take(); len(c) != 0 {
		t.Errorf("runner called for invalid paths: %+v", c)
	}

	r.fail = func(string, []string) ([]byte, error) {
		return []byte("Volume USB failed to eject: in use by mds"), errors.New("exit status 1")
	}
	out = nil
	if code := f.post("/api/eject", map[string]string{"path": usb}, &out); code != 500 || !strings.Contains(out["error"].(string), "in use by mds") {
		t.Errorf("failing eject: %d %v", code, out)
	}

	nt := nonTestAPI(t)
	out = nil
	if code := nt.post("/api/eject", map[string]string{"path": usb}, &out); code != 501 {
		t.Errorf("non-darwin eject: %d %v", code, out)
	}
}

func TestConnect(t *testing.T) {
	f := newFixture(t)
	var out map[string]any
	if code := f.post("/api/connect", map[string]string{"url": "smb://nas.local/share"}, &out); code != 200 || out["noop"] != true {
		t.Errorf("test-mode connect: %d %v", code, out)
	}
	r := &fakeRunner{}
	f.api.setSysRunner(r.run)
	for _, u := range []string{"smb://nas.local/share", "afp://mac.local", "nfs://10.0.0.2/export",
		"afp://mac.local/x", "smb://user@nas/share", "smb://[fe80::1]/x"} {
		out = nil
		if code := f.post("/api/connect", map[string]string{"url": u}, &out); code != 200 || out["ok"] != true {
			t.Errorf("connect %s: %d %v", u, code, out)
			continue
		}
		c := r.take()
		if len(c) != 1 || c[0].name != "open" || len(c[0].args) != 1 || c[0].args[0] != u {
			t.Errorf("connect %s: calls %+v", u, c)
		}
	}
	// A password never goes into argv: osascript reads it from stdin (AD-9).
	out = nil
	if code := f.post("/api/connect", map[string]string{"url": "smb://person-a:secret@nas/share"}, &out); code != 200 || out["ok"] != true {
		t.Errorf("connect with password: %d %v", code, out)
	}
	if c := r.take(); len(c) != 1 || c[0].name != "/usr/bin/osascript" || strings.Join(c[0].args, " ") != "-" ||
		c[0].stdin != "open location \"smb://person-a:secret@nas/share\"\n" || appleScriptString(`a"b\c`) != `"a\"b\\c"` {
		t.Errorf("connect with password: calls %+v", c)
	}
	out = nil
	f.post("/api/connect", map[string]string{"url": "  SMB://Nas/Share  "}, &out)
	if c := r.take(); len(c) != 1 || c[0].args[0] != "smb://Nas/Share" {
		t.Errorf("normalised: %+v", c)
	}
	for _, u := range []string{"", "nas.local", "file:///etc/passwd", "ssh://host", "javascript:alert(1)",
		"smb:/share", "smb://", "smb:share", "-a Terminal", "smb://host/a b", "smb://ho\nst/x",
		"x-apple.systempreferences:com.apple.preference.security", "smb://" + strings.Repeat("a", 2100),
		// U: only the shares the dialog offers; no browser, FTP or screen sharing through the API
		"ftp://ftp.example.com", "http://dav.example.com/x", "https://dav.example.com:8443/remote.php/webdav",
		"vnc://192.168.1.5", "HTTPS://example.com", "ssh://nas", "cifs://nas/x"} {
		out = nil
		if code := f.post("/api/connect", map[string]string{"url": u}, &out); code != 400 {
			t.Errorf("connect %q: %d %v, want 400", u, code, out)
		}
	}
	if c := r.take(); len(c) != 0 {
		t.Errorf("runner called for invalid URLs: %+v", c)
	}
	nt := nonTestAPI(t)
	out = nil
	if code := nt.post("/api/connect", map[string]string{"url": "smb://nas/x"}, &out); code != 501 {
		t.Errorf("non-darwin connect: %d", code)
	}
	if code := nt.post("/api/connect", map[string]string{"url": "ssh://nas"}, &out); code != 400 {
		t.Errorf("non-darwin connect validates first: %d", code)
	}
	if got := redactArgs([]string{"smb://bob:secret@nas/x"})[0]; strings.Contains(got, "secret") {
		t.Errorf("credentials logged: %s", got)
	}
}

func TestCloudEndpoint(t *testing.T) {
	f := newFixture(t)
	a := f.write("a.txt", "x")
	b := f.write("dir/b.txt", "x")
	r := &fakeRunner{}
	var out map[string]any
	// --test no-op
	if code := f.post("/api/cloud", map[string]any{"action": "download", "paths": []string{a}}, &out); code != 200 || out["ok"] != true || out["noop"] != true {
		t.Errorf("test-mode cloud: %d %v", code, out)
	}
	f.api.setSysRunner(r.run)
	hub := f.api.eventHub()
	ch := hub.subscribe()
	defer hub.unsubscribe(ch)
	for _, action := range []string{"download", "evict"} {
		out = nil
		if code := f.post("/api/cloud", map[string]any{"action": action, "paths": []string{a, b}}, &out); code != 200 || out["ok"] != true {
			t.Fatalf("%s: %d %v", action, code, out)
		}
		c := r.take()
		if len(c) != 2 || c[0].name != "brctl" || strings.Join(c[0].args, " ") != action+" "+a ||
			strings.Join(c[1].args, " ") != action+" "+b {
			t.Errorf("%s calls %+v", action, c)
		}
		if res := out["results"].([]any); len(res) != 2 {
			t.Errorf("results %v", res)
		}
	}
	got := map[string]bool{}
	for len(ch) > 0 {
		got[string(<-ch)] = true
	}
	if !got[`{"dir":"`+f.root+`","type":"changed"}`] || !got[`{"dir":"`+filepath.Dir(b)+`","type":"changed"}`] {
		t.Errorf("changed events %v", got)
	}

	// partial failure: missing item reported, others done
	out = nil
	missing := filepath.Join(f.root, "missing")
	if code := f.post("/api/cloud", map[string]any{"action": "download", "paths": []string{missing, a}}, &out); code != 200 {
		t.Errorf("partial: %d %v", code, out)
	} else if res := out["results"].([]any); res[0].(map[string]any)["error"] == nil || res[1].(map[string]any)["error"] != nil {
		t.Errorf("partial results %v", res)
	}
	r.take()
	// every item fails → error
	r.fail = func(string, []string) ([]byte, error) { return []byte("brctl: not ubiquitous"), errors.New("exit 1") }
	out = nil
	if code := f.post("/api/cloud", map[string]any{"action": "evict", "paths": []string{a}}, &out); code != 500 || !strings.Contains(out["error"].(string), "not ubiquitous") {
		t.Errorf("failing: %d %v", code, out)
	}
	r.take()

	zip := makeZip(t, filepath.Join(f.root, "z.zip"), []arcEnt{{name: "x.txt", body: "x"}})
	for _, body := range []map[string]any{
		{"action": "pin", "paths": []string{a}},
		{"paths": []string{a}},
		{"action": "download"},
		{"action": "download", "paths": []string{}},
		{"action": "download", "paths": []string{"relative"}},
		{"action": "download", "paths": []string{zip + "!/x.txt"}},
		{"action": "download", "paths": make([]string, 1001)},
	} {
		out = nil
		if code := f.post("/api/cloud", body, &out); code != 400 {
			t.Errorf("%v: %d %v, want 400", body, code, out)
		}
	}
	if c := r.take(); len(c) != 0 {
		t.Errorf("runner called for invalid requests: %+v", c)
	}
	nt := nonTestAPI(t)
	if code := nt.post("/api/cloud", map[string]any{"action": "download", "paths": []string{a}}, &out); code != 501 {
		t.Errorf("non-darwin cloud: %d", code)
	}
}

func TestCloudField(t *testing.T) {
	t.Cleanup(platform.SetTestDatalessInfo(func(fi os.FileInfo) bool {
		return strings.HasPrefix(fi.Name(), "dl-")
	}))
	f := newFixture(t)
	docs := f.mkdir("Library/Mobile Documents/com~apple~CloudDocs")
	f.write("Library/Mobile Documents/com~apple~CloudDocs/here.txt", "x")
	f.write("Library/Mobile Documents/com~apple~CloudDocs/dl-there.txt", "x")
	f.mkdir("Library/Mobile Documents/com~apple~CloudDocs/Folder")
	f.write("other/dl-provider.txt", "x")
	f.write("other/plain.txt", "x")

	byName := func(es []Entry) map[string]string {
		m := map[string]string{}
		for _, e := range es {
			m[e.Name] = e.Cloud
		}
		return m
	}
	var lr listResp
	f.get("/api/list", url.Values{"path": {docs}}, &lr)
	if m := byName(lr.Entries); m["here.txt"] != "local" || m["dl-there.txt"] != "cloud" || m["Folder"] != "local" {
		t.Errorf("iCloud list: %v", m)
	}
	var raw map[string]any
	f.get("/api/list", url.Values{"path": {filepath.Join(f.root, "other")}}, &raw)
	for _, e := range raw["entries"].([]any) {
		e := e.(map[string]any)
		c, has := e["cloud"]
		switch e["name"] {
		case "dl-provider.txt":
			if c != "cloud" {
				t.Errorf("dataless outside iCloud: %v", e)
			}
		case "plain.txt":
			if has {
				t.Errorf("plain file has cloud field: %v", e)
			}
		}
	}
	// the iCloud root itself is not "inside" iCloud Drive
	lr = listResp{}
	f.get("/api/list", url.Values{"path": {filepath.Join(f.root, "Library", "Mobile Documents")}}, &lr)
	if m := byName(lr.Entries); m["com~apple~CloudDocs"] != "local" {
		t.Errorf("container: %v", m)
	}
	lr = listResp{}
	f.get("/api/list", url.Values{"path": {filepath.Join(f.root, "Library")}}, &lr)
	if m := byName(lr.Entries); m["Mobile Documents"] != "" {
		t.Errorf("Mobile Documents itself: %v", m)
	}
	// search (walk), branch and info carry it too
	t.Setenv("STROM_MDFIND", "")
	_, sr := f.search(url.Values{"path": {f.root}, "q": {"there"}})
	if len(sr.Entries) != 1 || sr.Entries[0].Cloud != "cloud" {
		t.Errorf("search: %+v", sr.Entries)
	}
	_, sr = f.search(url.Values{"path": {f.root}, "q": {"here.txt"}})
	if m := byName(sr.Entries); len(m) != 2 || m["here.txt"] != "local" {
		t.Errorf("search local: %+v", sr.Entries)
	}
	lr = listResp{}
	f.get("/api/list", url.Values{"path": {docs}, "recursive": {"1"}}, &lr)
	if m := byName(lr.Entries); m["here.txt"] != "local" || m["dl-there.txt"] != "cloud" {
		t.Errorf("branch: %v", m)
	}
	var info map[string]any
	f.get("/api/info", url.Values{"path": {filepath.Join(docs, "dl-there.txt")}}, &info)
	if e, _ := info["entry"].(map[string]any); e["cloud"] != "cloud" {
		t.Errorf("info: %v", info)
	}
	// spotlight results too
	fakeMdfind(t, []string{filepath.Join(docs, "here.txt")}, "")
	_, sr = f.search(url.Values{"path": {f.root}, "q": {"here"}})
	if sr.Engine != "spotlight" || len(sr.Entries) != 1 || sr.Entries[0].Cloud != "local" {
		t.Errorf("spotlight: %+v", sr)
	}
}
