package fsapi

// Built-in actions and Apple Shortcuts integration (DESIGN 9.4).

import (
	"bytes"
	"context"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"strom/internal/execx"
	"strom/internal/platform"
)

// actGOOS is the OS the built-ins target (tests may override).
var actGOOS = runtime.GOOS

var actImageExts = []string{"jpg", "jpeg", "png", "heic", "heif", "tif", "tiff", "gif", "bmp", "webp"}

func (a *API) builtinActions() []Action {
	darwin := actGOOS == "darwin"
	has := func(tool string) bool {
		_, err := actLookPath(tool)
		return err == nil
	}
	list := []Action{
		{
			ID: "builtin:quarantine", Name: "Remove quarantine", Icon: "shield", Applies: "any", Ext: []string{},
			Available: darwin && has("xattr"), Confirm: true,
			run: actRemoveQuarantine,
		},
		{
			ID: "builtin:jpeg", Name: "Convert to JPEG", Icon: "image", Applies: "files",
			Ext:       []string{"heic", "heif", "png", "tif", "tiff", "gif", "bmp", "webp", "psd"},
			Available: darwin && has("sips"),
			run: func(ctx context.Context, paths []string, cwd string) actRun {
				var outs []string
				r := actPerFile(ctx, paths, cwd, func(p string) []string {
					base, _ := platform.SplitName(filepath.Base(p))
					out := platform.UniquePath(filepath.Dir(p), base+".jpg", false)
					outs = append(outs, out)
					return []string{"sips", "-s", "format", "jpeg", p, "--out", out}
				})
				r.Select = actExisting(outs)
				return r
			},
		},
		{
			ID: "builtin:resize", Name: "Resize images to 1600 px", Icon: "image", Applies: "files",
			Ext: append([]string(nil), actImageExts...), Available: darwin && has("sips"),
			run: func(ctx context.Context, paths []string, cwd string) actRun {
				var outs []string
				r := actPerFile(ctx, paths, cwd, func(p string) []string {
					base, ext := platform.SplitName(filepath.Base(p))
					out := platform.UniquePath(filepath.Dir(p), base+"-1600"+ext, false)
					outs = append(outs, out)
					return []string{"sips", "-Z", "1600", p, "--out", out}
				})
				r.Select = actExisting(outs)
				return r
			},
		},
		{
			ID: "builtin:vscode", Name: "Open in VS Code", Icon: "code", Applies: "any", Ext: []string{},
			Available: darwin && has("open"), example: true,
			run: func(ctx context.Context, paths []string, cwd string) actRun {
				if len(paths) == 0 {
					paths = []string{cwd}
				}
				return actExec(ctx, append([]string{"open", "-a", "Visual Studio Code"}, paths...), cwd, paths)
			},
		},
		{
			ID: "builtin:gitstatus", Name: "Git status", Icon: "git", Applies: "none", Ext: []string{},
			Available: has("git"), example: true,
			run: func(ctx context.Context, paths []string, cwd string) actRun {
				dir := cwd
				if len(paths) == 1 {
					if fi, err := os.Stat(paths[0]); err == nil && fi.IsDir() {
						dir = paths[0]
					}
				}
				return actExec(ctx, actGitStatusArgv(dir), cwd, paths)
			},
		},
		{
			ID: "builtin:copy-tree", Name: "Copy folder tree as text", Icon: "tree", Applies: "folders", Ext: []string{},
			Available: true,
			run: func(ctx context.Context, paths []string, cwd string) actRun {
				start := time.Now()
				if len(paths) == 0 {
					paths = []string{cwd}
				}
				var b strings.Builder
				for i, p := range paths {
					if i > 0 {
						b.WriteString("\n")
					}
					actTreeText(ctx, &b, p)
				}
				text := b.String()
				return actRun{OK: true, Stdout: text, Clipboard: text, Ms: time.Since(start).Milliseconds()}
			},
		},
	}
	// Open in VS Code and Git status are examples, off unless the user
	// turns them on in Settings › Advanced (owner decision C-09/E-16).
	// Leaving them out here keeps them out of the menu, the palette and
	// the ⌃⌥ keys, and makes a run request for them fail as unknown.
	examples := a.settingBool("exampleActions")
	out := list[:0]
	for _, ac := range list {
		if ac.example && !examples {
			continue
		}
		ac.Source = "builtin"
		out = append(out, ac)
	}
	return out
}

// actGitStatusArgv is the Git status command for dir. The repository's
// own configuration travels with its .git folder (an archive, AirDrop, a
// shared drive), so the commands it can name for `status` are turned off:
// the file-system monitor (core.fsmonitor runs through the shell), hooks
// (post-index-change runs when status rewrites the index), and the index
// rewrite itself. Clean filters named in .gitattributes cannot be turned
// off from the command line; that is one reason this action is an
// example that is off by default.
func actGitStatusArgv(dir string) []string {
	return []string{"git",
		"-c", "core.fsmonitor=false",
		"-c", "core.hooksPath=/dev/null",
		"-c", "core.untrackedCache=false",
		"--no-optional-locks",
		"-C", dir, "status", "-sb"}
}

// actRemoveQuarantine deletes com.apple.quarantine from exactly the
// selected items. It only recurses (-r) when the selection is a single .app
// bundle, never into arbitrary folder trees (DESIGN §12.2 item 3). Items
// that have no quarantine attribute count as success.
func actRemoveQuarantine(ctx context.Context, paths []string, cwd string) actRun {
	recursive := false
	if len(paths) == 1 && strings.HasSuffix(strings.ToLower(strings.TrimSuffix(paths[0], "/")), ".app") {
		if fi, err := os.Stat(paths[0]); err == nil && fi.IsDir() {
			recursive = true
		}
	}
	r := actPerFile(ctx, paths, cwd, func(p string) []string {
		if recursive {
			return []string{"xattr", "-d", "-r", "com.apple.quarantine", p}
		}
		return []string{"xattr", "-d", "com.apple.quarantine", p}
	})
	var keep []string
	for _, l := range strings.Split(r.Stderr, "\n") {
		if l != "" && !strings.Contains(l, "No such xattr") {
			keep = append(keep, l)
		}
	}
	r.Stderr = strings.Join(keep, "\n")
	if !r.OK && len(keep) == 0 && ctx.Err() == nil {
		r.OK, r.Code = true, 0
	}
	return r
}

// actPerFile runs one command per path and merges the outputs.
func actPerFile(ctx context.Context, paths []string, cwd string, argv func(p string) []string) actRun {
	total := actRun{OK: true}
	var out, errs []string
	for _, p := range paths {
		r := actExec(ctx, argv(p), cwd, paths)
		total.Ms += r.Ms
		if r.Stdout != "" {
			out = append(out, r.Stdout)
		}
		if r.Stderr != "" {
			errs = append(errs, r.Stderr)
		}
		if !r.OK {
			total.OK = false
			total.Code = r.Code
		}
		if ctx.Err() != nil {
			break
		}
	}
	total.Stdout = strings.Join(out, "\n")
	total.Stderr = strings.Join(errs, "\n")
	return total
}

const actTreeMaxLines = 5000

// actTreeText renders root like `tree` (hidden items and package contents
// skipped).
func actTreeText(ctx context.Context, b *strings.Builder, root string) {
	b.WriteString(filepath.Base(root) + "/\n")
	lines := 1
	var walk func(dir, prefix string)
	walk = func(dir, prefix string) {
		des, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		var vis []fs.DirEntry
		for _, de := range des {
			if !strings.HasPrefix(de.Name(), ".") {
				vis = append(vis, de)
			}
		}
		sort.Slice(vis, func(i, j int) bool { return lessName(vis[i].Name(), vis[j].Name()) })
		for i, de := range vis {
			if lines >= actTreeMaxLines || ctx.Err() != nil {
				if lines == actTreeMaxLines {
					b.WriteString(prefix + "…\n")
					lines++
				}
				return
			}
			last := i == len(vis)-1
			branch, next := "├── ", "│   "
			if last {
				branch, next = "└── ", "    "
			}
			isDir := de.IsDir() && !isPackageName(de.Name())
			name := de.Name()
			if isDir {
				name += "/"
			}
			b.WriteString(prefix + branch + name + "\n")
			lines++
			if isDir {
				walk(filepath.Join(dir, de.Name()), prefix+next)
			}
		}
	}
	walk(root, "")
}

// ---------------------------------------------------------------- Shortcuts

// actShortcutsBin is the Shortcuts CLI (tests may point it at a fake).
var actShortcutsBin = "/usr/bin/shortcuts"

const actShortcutsTTL = 60 * time.Second

type actShortcutsCache struct {
	mu    sync.Mutex
	at    time.Time
	names []string
}

func (a *API) shortcutsAvailable() bool {
	if a.actTestMode() {
		return false
	}
	fi, err := os.Stat(actShortcutsBin)
	return err == nil && !fi.IsDir()
}

// shortcutNames returns `shortcuts list`, cached for 60 s.
func (a *API) shortcutNames() []string {
	if !a.shortcutsAvailable() {
		return nil
	}
	c := a.State("actions.shortcuts", func() any { return &actShortcutsCache{} }).(*actShortcutsCache)
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.at.IsZero() && time.Since(c.at) < actShortcutsTTL {
		return c.names
	}
	out, err := execx.Output(context.Background(), execx.Spec{Name: actShortcutsBin, Args: []string{"list"},
		Timeout: platform.ExecTimeout("shortcuts")})
	var names []string
	if err == nil {
		for _, l := range strings.Split(string(out), "\n") {
			if l = strings.TrimSpace(l); l != "" {
				names = append(names, l)
			}
		}
	}
	c.names, c.at = names, time.Now()
	return names
}

// shortcutActions lists Shortcuts; names starting with "Strom:" come first.
func (a *API) shortcutActions() []Action {
	if !a.settingBool("shortcutsInActions") {
		return nil
	}
	names := append([]string(nil), a.shortcutNames()...)
	isStrom := func(n string) bool { return strings.HasPrefix(strings.ToLower(n), "strom:") }
	sort.SliceStable(names, func(i, j int) bool {
		si, sj := isStrom(names[i]), isStrom(names[j])
		if si != sj {
			return si
		}
		return lessName(names[i], names[j])
	})
	out := make([]Action, 0, len(names))
	for _, n := range names {
		display := n
		if isStrom(n) {
			if d := strings.TrimSpace(n[len("strom:"):]); d != "" {
				display = d
			}
		}
		out = append(out, Action{
			ID: "shortcut:" + n, Name: display, Icon: "shortcut", Applies: "any",
			Ext: []string{}, Source: "shortcut", Available: true,
		})
	}
	return out
}

// runShortcut runs a shortcut with the selection as input (-i per item;
// STROM_DIR etc. come from actEnv) and its output written to a private
// temp folder (-o), see actShortcutRun.
func (a *API) runShortcut(ctx context.Context, name string, paths []string, cwd string) actRun {
	if !a.shortcutsAvailable() {
		return actRun{Code: -1, Stderr: "Apple Shortcuts is not available"}
	}
	return actShortcutRun(ctx, actShortcutsBin, name, paths, cwd, a.opts.Home)
}

// actShortcutOutputMax is the largest output file read as text.
const actShortcutOutputMax = 1 << 20

// actShortcutRun runs `bin run <name> -i p… -o <tmp>/output` and maps the
// output to existing files (DESIGN §16.6):
//   - text output whose lines are paths (or file:// URLs) of existing
//     items → those items are selected; other text output is appended to
//     stdout when the shortcut printed nothing itself;
//   - file output (a file, or a folder of files when the shortcut returns
//     several items): an output file whose name exists in cwd or next to an
//     input item selects that item (shortcuts that return the files they
//     moved/renamed). Output content with no such counterpart is not copied
//     into the user's folders (it is discarded with the temp folder).
func actShortcutRun(ctx context.Context, bin, name string, paths []string, cwd, home string) actRun {
	tmp, err := os.MkdirTemp("", "strom-shortcut-")
	if err != nil {
		return actRun{Code: -1, Stderr: "cannot create a temporary folder: " + err.Error()}
	}
	defer os.RemoveAll(tmp)
	argv := []string{bin, "run", name}
	for _, p := range paths {
		argv = append(argv, "-i", p)
	}
	argv = append(argv, "-o", filepath.Join(tmp, "output"))
	res := actExec(ctx, argv, cwd, paths)
	dirs := []string{cwd}
	for _, p := range paths {
		dirs = append(dirs, filepath.Dir(p))
	}
	var produced []string
	des, _ := os.ReadDir(tmp)
	for _, de := range des {
		p := filepath.Join(tmp, de.Name())
		if de.IsDir() && strings.HasPrefix(de.Name(), "output") {
			sub, _ := os.ReadDir(p)
			for _, s := range sub {
				produced = append(produced, filepath.Join(p, s.Name()))
			}
			continue
		}
		produced = append(produced, p)
	}
	var sel []string
	for _, p := range produced {
		base := filepath.Base(p)
		fi, err := os.Lstat(p)
		if err != nil {
			continue
		}
		generic := filepath.Dir(p) == tmp // "output[.ext]" named after -o
		if generic && fi.Mode().IsRegular() && fi.Size() <= actShortcutOutputMax {
			if data, err := os.ReadFile(p); err == nil && utf8.Valid(data) && !bytes.ContainsRune(data, 0) {
				if found := actPathsFromText(string(data), home); len(found) > 0 {
					sel = actMergeSelect(sel, found)
					continue
				}
				if text := strings.TrimRight(string(data), "\n"); text != "" && strings.TrimSpace(res.Stdout) == "" {
					res.Stdout = text
				}
				continue
			}
		}
		if generic {
			continue
		}
		for _, d := range dirs {
			if q := filepath.Join(d, base); pathExists(q) {
				sel = actMergeSelect(sel, []string{q})
				break
			}
		}
	}
	res.Select = actMergeSelect(res.Select, sel)
	return res
}

// actMaxSelect caps the paths returned in "select".
const actMaxSelect = 10000

// actPathsFromText returns the existing items named by the lines of text:
// absolute paths, ~/ paths or file:// URLs (one per line).
func actPathsFromText(text, home string) []string {
	if text == "" {
		return nil
	}
	var out []string
	seen := map[string]bool{}
	for _, line := range strings.Split(text, "\n") {
		if len(out) >= actMaxSelect {
			break
		}
		line = strings.TrimSuffix(line, "\r")
		for _, cand := range []string{line, strings.TrimSpace(line)} {
			p := cand
			if strings.HasPrefix(p, "file://") {
				u, err := url.Parse(p)
				if err != nil || (u.Host != "" && u.Host != "localhost") {
					continue
				}
				p = u.Path
			}
			if strings.HasPrefix(p, "~/") && home != "" {
				p = filepath.Join(home, p[2:])
			}
			if !filepath.IsAbs(p) || strings.ContainsRune(p, 0) {
				continue
			}
			p = filepath.Clean(strings.TrimSuffix(p, "/"))
			if p == "/" || p == "" {
				continue
			}
			if !pathExists(p) || toolsInArchive(p) {
				continue
			}
			if !seen[p] {
				seen[p] = true
				out = append(out, p)
			}
			break
		}
	}
	return out
}

// actExisting keeps the paths that exist.
func actExisting(paths []string) []string {
	var out []string
	for _, p := range paths {
		if pathExists(p) {
			out = append(out, p)
		}
	}
	return out
}

// actMergeSelect appends b to a without duplicates (capped).
func actMergeSelect(a, b []string) []string {
	if len(b) == 0 {
		return a
	}
	seen := make(map[string]bool, len(a))
	for _, p := range a {
		seen[p] = true
	}
	for _, p := range b {
		if len(a) >= actMaxSelect {
			break
		}
		if !seen[p] {
			seen[p] = true
			a = append(a, p)
		}
	}
	return a
}
