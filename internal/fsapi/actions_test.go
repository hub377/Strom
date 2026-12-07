package fsapi

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func (f *bxFix) script(name, body string, mode os.FileMode) string {
	f.t.Helper()
	dir := filepath.Join(f.cfg, "actions")
	os.MkdirAll(dir, 0o755)
	os.Chmod(dir, 0o755)
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(body), mode); err != nil {
		f.t.Fatal(err)
	}
	os.Chmod(p, mode)
	return p
}

type bxActions struct {
	Actions            []Action `json:"actions"`
	Dir                string   `json:"dir"`
	ShortcutsAvailable bool     `json:"shortcutsAvailable"`
}

func bxFind(list []Action, id string) *Action {
	for i := range list {
		if list[i].ID == id {
			return &list[i]
		}
	}
	return nil
}

func TestReadActionHeader(t *testing.T) {
	f := bxNew(t)
	p := f.script("x.sh", "#!/bin/zsh\n"+
		"# strom-name: Resize images to 1600 px\n"+
		"# strom-applies: files          # files | folders | any | none\n"+
		"#   strom-ext: JPG, .jpeg,png;heic  # optional filter\n"+
		"// strom-icon: image\n"+
		"# strom-name: ignored duplicate\n", 0o644)
	h, shebang := readActionHeader(p)
	if shebang != "/bin/zsh" || h["name"] != "Resize images to 1600 px" || h["applies"] != "files" || h["icon"] != "image" {
		t.Fatalf("%q %v", shebang, h)
	}
	if got := strings.Join(parseExtList(h["ext"]), ","); got != "jpg,jpeg,png,heic" {
		t.Fatalf("ext %q", got)
	}
	// only the first 20 lines count
	p = f.script("late.sh", strings.Repeat("echo\n", 20)+"# strom-name: late\n", 0o644)
	if h, _ := readActionHeader(p); h["name"] != "" {
		t.Fatalf("late header parsed: %v", h)
	}
}

func TestActionsList(t *testing.T) {
	f := bxNew(t)
	f.script("b-tool", "#!/bin/sh\n# strom-name: Tool B\n# strom-applies: folders\necho\n", 0o755)
	f.script("Plain.sh", "echo hi\n", 0o644)           // via extension
	f.script("shebang", "#!/bin/sh\necho\n", 0o644)    // via shebang
	f.script("notes.txt", "#!/bin/sh\n", 0o755)        // excluded by ext
	f.script("data.bin", "no exec, no shebang", 0o644) // not an action
	f.script(".hidden.sh", "echo", 0o755)              // hidden
	var res bxActions
	if code := f.do("GET", "/api/actions", nil, &res); code != 200 {
		t.Fatal(code)
	}
	if res.Dir != filepath.Join(f.cfg, "actions") || res.ShortcutsAvailable {
		t.Fatalf("dir %q shortcuts %v", res.Dir, res.ShortcutsAvailable)
	}
	var scripts []string
	for _, a := range res.Actions {
		if a.Source == "script" {
			scripts = append(scripts, a.ID)
		}
		if a.Ext == nil {
			t.Errorf("%s: ext must be an array", a.ID)
		}
	}
	if strings.Join(scripts, ",") != "script:Plain.sh,script:shebang,script:b-tool" {
		t.Fatalf("scripts %v", scripts)
	}
	b := bxFind(res.Actions, "script:b-tool")
	if b.Name != "Tool B" || b.Applies != "folders" || b.Icon != "script" || !b.Available {
		t.Errorf("b-tool %+v", b)
	}
	if p := bxFind(res.Actions, "script:Plain.sh"); p.Name != "Plain" || p.Applies != "any" {
		t.Errorf("Plain %+v", p)
	}
	// the examples (vscode, gitstatus) are off by default, see TestActionsExampleBuiltinsOffByDefault
	for _, id := range []string{"builtin:quarantine", "builtin:jpeg", "builtin:resize", "builtin:copy-tree"} {
		a := bxFind(res.Actions, id)
		if a == nil || a.Source != "builtin" || a.Name == "" {
			t.Errorf("builtin %s: %+v", id, a)
		}
	}
	if !bxFind(res.Actions, "builtin:copy-tree").Available {
		t.Error("copy-tree must be available")
	}
	if actGOOS != "darwin" && bxFind(res.Actions, "builtin:resize").Available {
		t.Error("sips action available off macOS")
	}
}

// bxExit is the exit code of a run (an integer "code" in a 200 answer). An
// error answer's "code" is the string error code instead (DESIGN "Error
// codes"), read here as 0.
type bxExit int

func (c *bxExit) UnmarshalJSON(b []byte) error {
	if len(b) > 0 && b[0] == '"' {
		*c = 0
		return nil
	}
	var n int
	err := json.Unmarshal(b, &n)
	*c = bxExit(n)
	return err
}

type bxRun struct {
	OK        bool     `json:"ok"`
	Code      bxExit   `json:"code"`
	Stdout    string   `json:"stdout"`
	Stderr    string   `json:"stderr"`
	Ms        int64    `json:"ms"`
	Clipboard string   `json:"clipboard"`
	Error     string   `json:"error"`
	Select    []string `json:"select"`
}

func TestActionsRunScript(t *testing.T) {
	f := bxNew(t)
	f.script("env.sh", `# strom-name: Env
pwd
echo "dir=$STROM_DIR"
printf 'sel=%s|' "$STROM_SELECTION"; echo
for a in "$@"; do echo "arg=$a"; done
case ":$PATH:" in *:/opt/homebrew/bin:*) echo homebrew-path;; esac
echo oops >&2
touch created.txt
exit 3
`, 0o644)
	a := f.write("dir/a b.txt", "")
	b := f.write("dir/c.txt", "")
	cwd := filepath.Join(f.root, "dir")
	var res bxRun
	if code := f.do("POST", "/api/actions/run", map[string]any{"id": "script:env.sh", "paths": []string{a, b}, "cwd": cwd}, &res); code != 200 {
		t.Fatalf("code %d %+v", code, res)
	}
	want := []string{cwd, "dir=" + cwd, "sel=" + a + "\n" + b + "|", "arg=" + a, "arg=" + b, "homebrew-path"}
	lines := strings.Split(strings.TrimSpace(res.Stdout), "\n")
	got := strings.Join(lines, "\n")
	for _, w := range want {
		if !strings.Contains(got, w) {
			t.Errorf("stdout lacks %q:\n%s", w, got)
		}
	}
	if res.OK || res.Code != 3 || strings.TrimSpace(res.Stderr) != "oops" {
		t.Errorf("result %+v", res)
	}
	if !f.exists("dir/created.txt") {
		t.Error("cwd not applied")
	}
}

func TestActionsRunExecutableAndCaps(t *testing.T) {
	f := bxNew(t)
	f.script("big", "#!/bin/sh\nhead -c 200000 /dev/zero | tr '\\0' x\necho ok >&2\n", 0o755)
	var res bxRun
	f.do("POST", "/api/actions/run", map[string]any{"id": "script:big", "cwd": f.root}, &res)
	if !res.OK || len(res.Stdout) > actOutputCap+100 || !strings.Contains(res.Stdout, "(output truncated)") || strings.TrimSpace(res.Stderr) != "ok" {
		t.Errorf("cap: ok=%v len=%d stderr=%q", res.OK, len(res.Stdout), res.Stderr)
	}
}

func TestActionsRunTimeout(t *testing.T) {
	f := bxNew(t)
	old := actTimeout
	actTimeout = 300 * time.Millisecond
	defer func() { actTimeout = old }()
	f.script("slow.sh", "echo start\nsleep 30\necho never\n", 0o644)
	start := time.Now()
	var res bxRun
	f.do("POST", "/api/actions/run", map[string]any{"id": "script:slow.sh", "cwd": f.root}, &res)
	if el := time.Since(start); el > 5*time.Second {
		t.Fatalf("timeout not enforced: %s", el)
	}
	if res.OK || res.Code != -1 || !strings.Contains(res.Stderr, "Time limit exceeded") || strings.TrimSpace(res.Stdout) != "start" {
		t.Errorf("%+v", res)
	}
}

func TestActionsRunErrors(t *testing.T) {
	f := bxNew(t)
	f.script("x.sh", "# strom-applies: files\necho\n", 0o644)
	var res bxRun
	if code := f.do("POST", "/api/actions/run", map[string]any{"id": "script:nope", "cwd": f.root}, &res); code != 404 {
		t.Errorf("unknown %d", code)
	}
	if code := f.do("POST", "/api/actions/run", map[string]any{"id": "script:../x.sh", "cwd": f.root}, &res); code != 404 {
		t.Errorf("traversal %d", code)
	}
	if code := f.do("POST", "/api/actions/run", map[string]any{"id": "script:x.sh", "cwd": f.root}, &res); code != 400 {
		t.Errorf("files action without selection %d", code)
	}
	if code := f.do("POST", "/api/actions/run", map[string]any{"id": "script:x.sh", "paths": []string{f.root}, "cwd": filepath.Join(f.root, "missing")}, &res); code != 404 {
		t.Errorf("missing cwd %d", code)
	}
	zip := f.write("a.zip", "PK")
	if code := f.do("POST", "/api/actions/run", map[string]any{"id": "script:x.sh", "paths": []string{zip + "!/a"}, "cwd": f.root}, &res); code != 400 || res.Error != toolsMsgArchiveRO {
		t.Errorf("archive %d %+v", code, res)
	}
	if code := f.do("POST", "/api/actions/run", map[string]any{"id": "shortcut:Foo", "cwd": f.root}, &res); code != 404 {
		t.Errorf("shortcut in test mode %d", code)
	}
}

func TestActionsBuiltinCopyTree(t *testing.T) {
	f := bxNew(t)
	f.write("proj/b.txt", "")
	f.write("proj/a/x.go", "")
	f.write("proj/.git/HEAD", "")
	f.write("proj/My.app/Contents/Info.plist", "")
	var res bxRun
	if code := f.do("POST", "/api/actions/run", map[string]any{"id": "builtin:copy-tree", "paths": []string{filepath.Join(f.root, "proj")}, "cwd": f.root}, &res); code != 200 {
		t.Fatal(code)
	}
	want := "proj/\n├── a/\n│   └── x.go\n├── b.txt\n└── My.app\n"
	if res.Stdout != want || res.Clipboard != want || !res.OK {
		t.Errorf("tree:\n%s\nwant:\n%s", res.Stdout, want)
	}
}

// bxExampleActions turns the example built-ins (Open in VS Code, Git
// status) on, as the Settings › Advanced checkbox does.
func (f *bxFix) bxExampleActions(on bool) {
	f.t.Helper()
	if code := f.do("POST", "/api/settings", map[string]any{"settings": map[string]any{"exampleActions": on}}, nil); code != 200 {
		f.t.Fatalf("exampleActions: %d", code)
	}
}

func TestActionsBuiltinGitStatus(t *testing.T) {
	f := bxNew(t)
	f.bxExampleActions(true)
	a := bxFind(f.api.builtinActions(), "builtin:gitstatus")
	if !a.Available {
		t.Skip("git not installed")
	}
	var res bxRun
	f.do("POST", "/api/actions/run", map[string]any{"id": "builtin:gitstatus", "cwd": f.root}, &res)
	if res.OK || !strings.Contains(strings.ToLower(res.Stderr), "git") {
		t.Errorf("non-repo should fail with git message: %+v", res)
	}
}

// Open in VS Code and Git status are examples that are off by default
// (owner decision C-09/E-16): with default settings they are neither
// listed nor runnable, and the setting brings them back.
func TestActionsExampleBuiltinsOffByDefault(t *testing.T) {
	f := bxNew(t)
	examples := []string{"builtin:vscode", "builtin:gitstatus"}
	var res bxActions
	f.do("GET", "/api/actions", nil, &res)
	for _, id := range examples {
		if a := bxFind(res.Actions, id); a != nil {
			t.Errorf("%s listed with default settings: %+v", id, a)
		}
	}
	var run bxRun
	if code := f.do("POST", "/api/actions/run", map[string]any{"id": "builtin:gitstatus", "cwd": f.root}, &run); code != 404 {
		t.Errorf("Git status ran with default settings: %d %+v", code, run)
	}
	f.bxExampleActions(true)
	f.do("GET", "/api/actions", nil, &res)
	for _, id := range examples {
		if a := bxFind(res.Actions, id); a == nil || a.Source != "builtin" {
			t.Errorf("%s not listed with exampleActions on: %+v", id, a)
		}
	}
}

// Git status must not run commands that the folder's own repository
// configuration names (core.fsmonitor, hooks): a .git folder from an
// archive or a shared drive is not the user's configuration.
func TestActionsGitStatusIgnoresRepoHelpers(t *testing.T) {
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not installed")
	}
	f := bxNew(t)
	f.bxExampleActions(true)
	if a := bxFind(f.api.builtinActions(), "builtin:gitstatus"); a == nil || !a.Available {
		t.Skip("git not available to actions")
	}
	proj := filepath.Join(f.root, "Downloads", "project")
	f.write("Downloads/project/sub/readme.txt", "one")
	marker := filepath.Join(t.TempDir(), "ran")
	gitIn := func(args ...string) {
		t.Helper()
		cmd := exec.Command(git, append([]string{"-C", proj}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	gitIn("init", "-q")
	gitIn("add", "sub/readme.txt")
	gitIn("config", "core.fsmonitor", "echo fsmonitor >> '"+marker+"'; false")
	hook := filepath.Join(proj, ".git", "hooks", "post-index-change")
	os.MkdirAll(filepath.Dir(hook), 0o755)
	if err := os.WriteFile(hook, []byte("#!/bin/sh\necho hook >> '"+marker+"'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, cwd := range []string{proj, filepath.Join(proj, "sub")} {
		// a changed file makes status refresh (and normally rewrite) the index
		f.write("Downloads/project/sub/readme.txt", "changed "+cwd)
		later := time.Now().Add(2 * time.Second)
		os.Chtimes(filepath.Join(proj, "sub", "readme.txt"), later, later)
		var res bxRun
		if code := f.do("POST", "/api/actions/run", map[string]any{"id": "builtin:gitstatus", "paths": []string{}, "cwd": cwd}, &res); code != 200 {
			t.Fatalf("run in %s: %d %+v", cwd, code, res)
		}
		if !res.OK || !strings.Contains(res.Stdout, "readme.txt") {
			t.Errorf("status in %s: %+v", cwd, res)
		}
		if b, err := os.ReadFile(marker); err == nil {
			t.Fatalf("Git status in %s ran a command from the repository's config: %q", cwd, b)
		}
	}
}

// fakePlatform is not *platform.Test, so Shortcuts are enabled.
type fakePlatform struct{ revealed []string }

func (p *fakePlatform) Open(string) error            { return nil }
func (p *fakePlatform) Reveal(s string) error        { p.revealed = append(p.revealed, s); return nil }
func (p *fakePlatform) Terminal(string) error        { return nil }
func (p *fakePlatform) Trash(string) (string, error) { return "", nil }

func TestActionsShortcuts(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "shortcuts")
	logf := filepath.Join(t.TempDir(), "calls")
	os.WriteFile(bin, []byte(`#!/bin/sh
echo "$@" >> `+logf+`
if [ "$1" = list ]; then printf 'Back up\nStrom: Send by Mail\nAlfa\n'; exit 0; fi
echo "ran $*"
`), 0o755)
	old := actShortcutsBin
	actShortcutsBin = bin
	defer func() { actShortcutsBin = old }()
	root := t.TempDir()
	api := New(Options{Platform: &fakePlatform{}, Home: root, ConfigDir: t.TempDir()})
	f := &bxFix{t: t, root: root, api: api}
	var res bxActions
	f.do("GET", "/api/actions", nil, &res)
	if !res.ShortcutsAvailable {
		t.Fatal("shortcuts not available")
	}
	var sc []string
	for _, a := range res.Actions {
		if a.Source == "shortcut" {
			sc = append(sc, a.ID+"="+a.Name+"/"+a.Applies)
		}
	}
	if strings.Join(sc, ",") != "shortcut:Strom: Send by Mail=Send by Mail/any,shortcut:Alfa=Alfa/any,shortcut:Back up=Back up/any" {
		t.Fatalf("shortcuts %v", sc)
	}
	p := f.write("x.txt", "")
	var run bxRun
	f.do("POST", "/api/actions/run", map[string]any{"id": "shortcut:Strom: Send by Mail", "paths": []string{p, p}, "cwd": root}, &run)
	// v0.7: the output goes to a private temp file (-o), see actShortcutRun
	if out := strings.TrimSpace(run.Stdout); !run.OK || !strings.HasPrefix(out, "ran run Strom: Send by Mail -i "+p+" -i "+p+" -o ") || !strings.HasSuffix(out, "/output") {
		t.Fatalf("run %+v", run)
	}
	// list is cached: second GET doesn't call `shortcuts list` again
	f.do("GET", "/api/actions", nil, &res)
	calls, _ := os.ReadFile(logf)
	if n := strings.Count(string(calls), "list"); n != 1 {
		t.Errorf("list called %d times", n)
	}
}

func TestActionsRevealDir(t *testing.T) {
	root := t.TempDir()
	cfg := t.TempDir()
	fp := &fakePlatform{}
	f := &bxFix{t: t, root: root, cfg: cfg, api: New(Options{Platform: fp, Home: root, ConfigDir: cfg})}
	var res map[string]any
	if code := f.do("POST", "/api/actions/reveal-dir", map[string]any{}, &res); code != 200 {
		t.Fatalf("%d %v", code, res)
	}
	dir := filepath.Join(cfg, "actions")
	if res["dir"] != dir || len(fp.revealed) != 1 || fp.revealed[0] != dir {
		t.Fatalf("%v %v", res, fp.revealed)
	}
	readme, err := os.ReadFile(filepath.Join(dir, "README.md"))
	if err != nil || !strings.Contains(string(readme), "strom-applies") || !strings.Contains(string(readme), "Strom:") || !strings.Contains(string(readme), "strom-cli") {
		t.Fatalf("readme: %v", err)
	}
	fi, err := os.Stat(filepath.Join(dir, actSampleName))
	if err != nil || fi.Mode().Perm() != 0o755 {
		t.Fatalf("sample: %v %v", err, fi)
	}
	if fi, _ := os.Stat(dir); fi.Mode().Perm() != 0o700 {
		t.Fatalf("actions dir mode: %v", fi.Mode())
	}
	if !strings.Contains(string(readme), "Safety rules") {
		t.Error("README lacks the safety rules")
	}
	// sample is listed with its header name; existing files are not overwritten
	os.WriteFile(filepath.Join(dir, "README.md"), []byte("mine"), 0o644)
	f.do("POST", "/api/actions/reveal-dir", map[string]any{}, &res)
	if b, _ := os.ReadFile(filepath.Join(dir, "README.md")); string(b) != "mine" {
		t.Error("README overwritten")
	}
	var list bxActions
	f.do("GET", "/api/actions", nil, &list)
	s := bxFind(list.Actions, "script:"+actSampleName)
	if s == nil || s.Name != "Resize images (sample)" || s.Applies != "files" || strings.Join(s.Ext, ",") != "jpg,jpeg,png,heic" || s.Icon != "image" {
		t.Errorf("sample action %+v", s)
	}
}

func TestActionsSafety(t *testing.T) {
	f := bxNew(t)
	f.script("ok.sh", "echo ok\n", 0o755)
	bad := f.script("open.sh", "echo bad\n", 0o755)
	os.Chmod(bad, 0o775) // group-writable
	var res bxActions
	f.do("GET", "/api/actions", nil, &res)
	if a := bxFind(res.Actions, "script:ok.sh"); a == nil || a.Blocked != "" {
		t.Fatalf("ok.sh %+v", a)
	}
	b := bxFind(res.Actions, "script:open.sh")
	if b == nil || !strings.Contains(b.Blocked, "writable by other users") {
		t.Fatalf("open.sh %+v", b)
	}
	var run bxRun
	if code := f.do("POST", "/api/actions/run", map[string]any{"id": "script:open.sh", "cwd": f.root}, &run); code != 403 || !strings.Contains(run.Error, "writable") {
		t.Fatalf("blocked run %d %+v", code, run)
	}
	if code := f.do("POST", "/api/actions/run", map[string]any{"id": "script:ok.sh", "cwd": f.root}, &run); code != 200 || !run.OK {
		t.Fatalf("ok run %d %+v", code, run)
	}

	// symlink into a world-writable folder is checked at its target folder
	ext := t.TempDir()
	os.Chmod(ext, 0o777)
	target := filepath.Join(ext, "t.sh")
	os.WriteFile(target, []byte("echo t\n"), 0o755)
	os.Chmod(target, 0o755)
	os.Symlink(target, filepath.Join(f.cfg, "actions", "link.sh"))
	os.Symlink("/bin/echo", filepath.Join(f.cfg, "actions", "echo"))
	f.do("GET", "/api/actions", nil, &res)
	for _, id := range []string{"script:link.sh", "script:echo"} {
		if a := bxFind(res.Actions, id); a == nil || !strings.Contains(a.Blocked, "symbolic links") {
			t.Fatalf("%s %+v", id, a)
		}
		run = bxRun{}
		if code := f.do("POST", "/api/actions/run", map[string]any{"id": id, "cwd": f.root}, &run); code != 403 {
			t.Fatalf("symlink %s ran: %d %+v", id, code, run)
		}
	}

	// a group-writable app-data folder above the actions folder blocks too
	os.Chmod(f.cfg, 0o775)
	f.do("GET", "/api/actions", nil, &res)
	if a := bxFind(res.Actions, "script:ok.sh"); a == nil || !strings.Contains(a.Blocked, "folder "+f.cfg) {
		t.Fatalf("config dir %+v", a)
	}
	os.Chmod(f.cfg, 0o700)

	// group-writable actions folder blocks everything
	os.Chmod(filepath.Join(f.cfg, "actions"), 0o777)
	f.do("GET", "/api/actions", nil, &res)
	if a := bxFind(res.Actions, "script:ok.sh"); a == nil || !strings.Contains(a.Blocked, "actions folder is writable") {
		t.Fatalf("folder %+v", a)
	}
	os.Chmod(filepath.Join(f.cfg, "actions"), 0o755)

	// owned by someone else
	old := actUID
	actUID = old + 12345
	defer func() { actUID = old }()
	f.do("GET", "/api/actions", nil, &res)
	if a := bxFind(res.Actions, "script:ok.sh"); a == nil || !strings.Contains(a.Blocked, "not owned by you") {
		t.Fatalf("owner %+v", a)
	}
}

func TestActionsRemoveQuarantine(t *testing.T) {
	bin := t.TempDir()
	logf := filepath.Join(t.TempDir(), "calls")
	os.WriteFile(filepath.Join(bin, "xattr"), []byte(`#!/bin/sh
echo "$*" >> `+logf+`
for last; do :; done
case "$last" in *clean*) echo "xattr: $last: No such xattr: com.apple.quarantine" >&2; exit 1;; esac
`), 0o755)
	// Tools are found in fixed folders, never through $PATH (AD-9).
	oldDirs := actToolDirs
	actToolDirs = append([]string{bin}, oldDirs...)
	defer func() { actToolDirs = oldDirs }()
	oldOS := actGOOS
	actGOOS = "darwin"
	defer func() { actGOOS = oldOS }()

	f := bxNew(t)
	a := f.write("dl/a.zip", "")
	clean := f.write("dl/clean.txt", "")
	dir := filepath.Join(f.root, "dl")
	app := filepath.Join(f.root, "Tool.app")
	os.MkdirAll(filepath.Join(app, "Contents"), 0o755)

	var list bxActions
	f.do("GET", "/api/actions", nil, &list)
	q := bxFind(list.Actions, "builtin:quarantine")
	if q == nil || !q.Available || !q.Confirm || q.Name != "Remove quarantine" {
		t.Fatalf("quarantine %+v", q)
	}
	var res struct {
		bxRun
		ConfirmationRequired bool `json:"confirmationRequired"`
	}
	if code := f.do("POST", "/api/actions/run", map[string]any{"id": "builtin:quarantine", "paths": []string{a}, "cwd": dir}, &res); code != 400 || !res.ConfirmationRequired || !strings.Contains(res.Error, "Gatekeeper") {
		t.Fatalf("unconfirmed %d %+v", code, res)
	}
	if code := f.do("POST", "/api/actions/run", map[string]any{"id": "builtin:quarantine", "confirmed": true, "cwd": dir}, &res); code != 400 {
		t.Fatalf("no selection %d", code)
	}
	if _, err := os.Stat(logf); err == nil {
		t.Fatal("xattr ran without confirmation")
	}
	// explicit items, folder included: never recursive
	if code := f.do("POST", "/api/actions/run", map[string]any{"id": "builtin:quarantine", "confirmed": true, "paths": []string{a, clean, dir}, "cwd": dir}, &res); code != 200 || !res.OK || res.Stderr != "" {
		t.Fatalf("run %d %+v", code, res)
	}
	// a single .app bundle: recursive
	f.do("POST", "/api/actions/run", map[string]any{"id": "builtin:quarantine", "confirmed": true, "paths": []string{app}, "cwd": f.root}, &res)
	calls, _ := os.ReadFile(logf)
	want := "-d com.apple.quarantine " + a + "\n-d com.apple.quarantine " + clean + "\n-d com.apple.quarantine " + dir + "\n-d -r com.apple.quarantine " + app + "\n"
	if string(calls) != want {
		t.Fatalf("calls:\n%s\nwant:\n%s", calls, want)
	}
}

func TestActionsEnglishNames(t *testing.T) {
	f := bxNew(t)
	f.bxExampleActions(true)
	want := map[string]string{
		"builtin:quarantine": "Remove quarantine", "builtin:jpeg": "Convert to JPEG",
		"builtin:resize": "Resize images to 1600 px", "builtin:vscode": "Open in VS Code",
		"builtin:gitstatus": "Git status", "builtin:copy-tree": "Copy folder tree as text",
	}
	got := f.api.builtinActions()
	for _, a := range got {
		if want[a.ID] != a.Name {
			t.Errorf("%s: %q", a.ID, a.Name)
		}
	}
	if len(got) != len(want) {
		t.Errorf("%d built-ins listed, want %d", len(got), len(want))
	}
}

func TestActionsShortcutsSetting(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "shortcuts")
	os.WriteFile(bin, []byte("#!/bin/sh\nprintf 'One\\n'\n"), 0o755)
	old := actShortcutsBin
	actShortcutsBin = bin
	defer func() { actShortcutsBin = old }()
	root := t.TempDir()
	api := New(Options{Platform: &fakePlatform{}, Home: root, ConfigDir: t.TempDir()})
	f := &bxFix{t: t, root: root, api: api}
	count := func() int {
		var res bxActions
		f.do("GET", "/api/actions", nil, &res)
		n := 0
		for _, a := range res.Actions {
			if a.Source == "shortcut" {
				n++
			}
		}
		return n
	}
	if count() != 1 {
		t.Fatal("shortcut not listed")
	}
	if code := f.do("POST", "/api/settings", map[string]any{"settings": map[string]any{"shortcutsInActions": false}}, nil); code != 200 {
		t.Fatal(code)
	}
	if count() != 0 {
		t.Fatal("shortcut listed although disabled")
	}
}

func TestActionsBackgroundProcess(t *testing.T) {
	f := bxNew(t)
	f.script("bg.sh", "(sleep 30 &)\nnohup sleep 30 >/dev/null 2>&1 &\necho started\n", 0o755)
	start := time.Now()
	var res bxRun
	if code := f.do("POST", "/api/actions/run", map[string]any{"id": "script:bg.sh", "cwd": f.root}, &res); code != 200 {
		t.Fatal(code)
	}
	if !res.OK || res.Code != 0 || strings.TrimSpace(res.Stdout) != "started" || res.Stderr != "" {
		t.Fatalf("%+v", res)
	}
	if el := time.Since(start); el > 3*time.Second {
		t.Fatalf("waited for background children: %s", el)
	}
}

// TestActionsOutputNotStoredUnbounded checks that what an action prints is
// bounded where it is written, not only where it is read back: a runaway
// script must not fill the disk with a hidden temp file, and a background
// process it started must be able to keep printing after the script ended.
func TestActionsOutputNotStoredUnbounded(t *testing.T) {
	f := bxNew(t)
	// The script prints 8 MiB, then reports how big its stdout became
	// (a file grows by what is written; a pipe holds at most its buffer).
	f.script("flood.sh", `head -c 8388608 /dev/zero | tr '\0' x
exec 3>&1
size=$(stat -L -c %s /dev/fd/3 2>/dev/null || stat -L -f %z /dev/fd/3)
echo "size=$size" >&2
`, 0o755)
	var res bxRun
	if code := f.do("POST", "/api/actions/run", map[string]any{"id": "script:flood.sh", "cwd": f.root}, &res); code != 200 {
		t.Fatal(code)
	}
	if !res.OK || !strings.Contains(res.Stdout, "(output truncated)") || len(res.Stdout) > actOutputCap+100 {
		t.Fatalf("ok=%v len=%d stderr=%q", res.OK, len(res.Stdout), res.Stderr)
	}
	var size int
	if _, err := fmt.Sscanf(strings.TrimSpace(res.Stderr), "size=%d", &size); err != nil {
		t.Fatalf("stderr %q: %v", res.Stderr, err)
	}
	if size > 1<<20 {
		t.Errorf("the action's stdout grew to %d bytes on disk (shown: %d)", size, actOutputCap)
	}

	// A background process that keeps printing after the script exited:
	// the run returns at once, with the script's own output, and the
	// background writer is neither blocked nor stopped by a closed pipe.
	marker := filepath.Join(f.root, "bg-done.txt")
	// After the run has returned it prints 1 MiB, more than a pipe buffer
	// holds, so a reader that stopped draining would block it.
	f.script("bgprint.sh", `(i=0; while [ $i -lt 200 ]; do echo "late line $i"; i=$((i+1)); done; sleep 1; head -c 1048576 /dev/zero | tr '\0' y; echo end; touch "`+marker+`") &
echo started
`, 0o755)
	start := time.Now()
	res = bxRun{}
	if code := f.do("POST", "/api/actions/run", map[string]any{"id": "script:bgprint.sh", "cwd": f.root}, &res); code != 200 {
		t.Fatal(code)
	}
	if el := time.Since(start); el > 900*time.Millisecond {
		t.Errorf("waited for the background process: %s", el)
	}
	if !res.OK || !strings.Contains(res.Stdout, "started\n") {
		t.Errorf("%+v", res)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, err := os.Stat(marker); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the background process did not finish (blocked or killed by a closed output)")
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// TestActionsVariablesDocumented: every STROM_* variable an action gets,
// with a small and with a large selection, is named in the README written
// into the actions folder, the user guide and DESIGN §9.4, so a script
// written from them does not miss the selection when it is large.
func TestActionsVariablesDocumented(t *testing.T) {
	f := bxNew(t)
	oldSel := actSelEnvMax
	defer func() { actSelEnvMax = oldSel }()
	f.script("vars.sh", "env | sed -n 's/^\\(STROM_[A-Z_]*\\)=.*/\\1/p'\n", 0o755)
	p := f.write("d/one.txt", "")
	names := map[string]bool{}
	for _, max := range []int{256 << 10, 1} { // fits, then too large for the environment
		actSelEnvMax = max
		var res bxRun
		f.do("POST", "/api/actions/run", map[string]any{"id": "script:vars.sh", "paths": []string{p}, "cwd": f.root}, &res)
		if !res.OK {
			t.Fatalf("%+v", res)
		}
		for _, n := range strings.Fields(res.Stdout) {
			names[n] = true
		}
	}
	if !names["STROM_SELECTION"] || !names["STROM_SELECTION_FILE"] {
		t.Fatalf("variables %v", names)
	}
	read := func(rel string) string {
		b, err := os.ReadFile(filepath.Join("..", "..", rel))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	guide := read("docs/USER_GUIDE.md")
	design := read("docs/DESIGN.md")
	i := strings.Index(design, "### 9.4 Actions")
	if i < 0 {
		t.Fatal("DESIGN.md has no section 9.4 Actions")
	}
	design = design[i:]
	if j := strings.Index(design, "\n### "); j > 0 {
		design = design[:j]
	}
	// The in-app help of the Actions window (tools.js) writes each name as
	// h('code', { text: 'NAME' }).
	tools := read("web/static/tools.js")
	if i := strings.Index(tools, "How to add your own action"); i >= 0 {
		tools = tools[i:]
		if j := strings.Index(tools, "ctx.body.append("); j > 0 {
			tools = tools[:j]
		}
	} else {
		t.Error("tools.js has no 'How to add your own action' help")
	}
	for n := range names {
		for doc, text := range map[string]string{"actions README": actReadme, "USER_GUIDE.md": guide, "DESIGN.md §9.4": design} {
			if !strings.Contains(text, "`"+n+"`") {
				t.Errorf("%s does not name %s", doc, n)
			}
		}
		if !strings.Contains(tools, "{ text: '"+n+"' }") {
			t.Errorf("the Actions window help in tools.js does not name %s", n)
		}
	}
}

func TestActionsLargeSelection(t *testing.T) {
	f := bxNew(t)
	oldSel, oldArg := actSelEnvMax, actArgMax
	defer func() { actSelEnvMax, actArgMax = oldSel, oldArg }()
	actSelEnvMax = 50
	f.script("sel.sh", `echo "env=${STROM_SELECTION-unset}"
echo "args=$#"
cat "$STROM_SELECTION_FILE"
echo "$STROM_SELECTION_FILE" > selfile-path.txt
`, 0o755)
	var paths []string
	for i := 0; i < 5; i++ {
		paths = append(paths, f.write("d/file-"+strings.Repeat("x", 10)+string(rune('a'+i))+".txt", ""))
	}
	var res bxRun
	f.do("POST", "/api/actions/run", map[string]any{"id": "script:sel.sh", "paths": paths, "cwd": f.root}, &res)
	want := "env=unset\nargs=5\n" + strings.Join(paths, "\n") + "\n"
	if !res.OK || res.Stdout != want {
		t.Fatalf("got %q\nwant %q (%+v)", res.Stdout, want, res)
	}
	selFile := strings.TrimSpace(f.read("selfile-path.txt"))
	if _, err := os.Stat(selFile); !os.IsNotExist(err) {
		t.Errorf("selection file not removed: %s %v", selFile, err)
	}
	// small selections keep using STROM_SELECTION
	actSelEnvMax = 256 << 10
	f.do("POST", "/api/actions/run", map[string]any{"id": "script:sel.sh", "paths": paths[:1], "cwd": f.root}, &res)
	if !strings.HasPrefix(res.Stdout, "env="+paths[0]+"\nargs=1\n") {
		t.Fatalf("small %q", res.Stdout)
	}
	// argv too big → friendly message, nothing runs
	actArgMax = 1000
	res = bxRun{}
	f.do("POST", "/api/actions/run", map[string]any{"id": "script:sel.sh", "paths": paths, "cwd": f.root}, &res)
	if res.OK || !strings.Contains(res.Stderr, "Too many items") {
		t.Fatalf("too big %+v", res)
	}
}
