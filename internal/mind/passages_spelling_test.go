package mind

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
)

// foldsCase reports whether the file system of dir ignores case in names,
// as the default APFS volume does.
func foldsCase(dir string) bool {
	p := filepath.Join(dir, "CaseProbe")
	if os.WriteFile(p, nil, 0o644) != nil {
		return false
	}
	defer os.Remove(p)
	a, err1 := os.Lstat(p)
	b, err2 := os.Lstat(filepath.Join(dir, "caseprobe"))
	return err1 == nil && err2 == nil && os.SameFile(a, b)
}

// caseInsensitiveDir returns an empty folder on a file system that ignores
// case but keeps it: the temp folder where it is one (macOS), else a ciopfs
// mount (Linux, as root, with ciopfs and FUSE). Otherwise the test is skipped.
func caseInsensitiveDir(t *testing.T) string {
	t.Helper()
	if d := filepath.Clean(t.TempDir()); foldsCase(d) {
		return d
	}
	if runtime.GOOS != "linux" || os.Geteuid() != 0 {
		t.Skip("needs a case-insensitive file system (macOS, or ciopfs as root on Linux)")
	}
	bin, err := exec.LookPath("ciopfs")
	if err != nil {
		t.Skip("needs a case-insensitive file system: ciopfs is not installed")
	}
	back, mnt := t.TempDir(), filepath.Clean(t.TempDir())
	// use_ino: one inode for every spelling, as on APFS; no kernel caching
	opts := "use_ino,readdir_ino,hard_remove,entry_timeout=0,negative_timeout=0,attr_timeout=0,direct_io"
	if out, err := exec.Command(bin, back, mnt, "-o", opts).CombinedOutput(); err != nil {
		t.Skipf("ciopfs: %v %s", err, out)
	}
	t.Cleanup(func() { exec.Command("umount", "-l", mnt).Run() })
	if !foldsCase(mnt) {
		t.Skip("the ciopfs mount does not ignore case like APFS")
	}
	return mnt
}

// newCaseFix is newFix with the home folder on a case-insensitive volume.
func newCaseFix(t *testing.T) *fix {
	t.Helper()
	home := filepath.Join(caseInsensitiveDir(t), "home")
	f := &fix{t: t, home: home, docs: filepath.Join(home, "Documents"), dl: filepath.Join(home, "Downloads"),
		dir: filepath.Join(t.TempDir(), "mind"), clock: &clock{t: t0}, meta: &fakeMeta{attrs: map[string]FileMeta{}},
		ops: &fakeOps{trash: t.TempDir()}}
	os.MkdirAll(f.docs, 0o755)
	os.MkdirAll(f.dl, 0o755)
	f.open()
	f.m.SetOSText(nil)
	return f
}

func (f *fix) passagePaths() []string {
	ps := f.m.passages()
	ps.mu.RLock()
	defer ps.mu.RUnlock()
	out := sortedKeys(ps.files)
	sort.Strings(out)
	return out
}

func (f *fix) passagesUnder(dir string) []string {
	var out []string
	for _, p := range f.passagePaths() {
		if strings.HasPrefix(strings.ToLower(p), strings.ToLower(dir)+"/") {
			out = append(out, p)
		}
	}
	return out
}

func (f *fix) chatSources(q, folder string) []string {
	f.t.Helper()
	d, err := f.m.Chat(context.Background(), ChatRequest{Question: q, OnDemand: true, Scope: ChatScope{Kind: "folder", Value: folder}}, ChatEvents{})
	if err != nil {
		f.t.Fatal(err)
	}
	var out []string
	for _, s := range d.Sources {
		out = append(out, s.Path+" "+s.Text)
	}
	return out
}

func rename(t *testing.T, a, b string) {
	t.Helper()
	if err := os.Rename(a, b); err != nil {
		t.Fatal(err)
	}
}

// path-identity#1: after a case-only rename the passages stored under the
// old spelling are dropped at the next reconcile; chat no longer quotes a
// text the file no longer holds.
func TestCaseOnlyRenameDropsOldSpellingPassages(t *testing.T) {
	f := newCaseFix(t)
	old := f.write("Documents/Projects/Report.txt", "alpha budget figure 4711 for Example Ltd", 0)
	f.index()
	f.m.IndexPassagesNow(context.Background())
	if got := f.passagePaths(); !containsStr(got, old) {
		t.Fatalf("setup: passages %v", got)
	}
	nu := filepath.Join(f.docs, "Projects", "report.txt")
	rename(t, old, nu)
	f.write("Documents/Projects/report.txt", "alpha budget figure removed for Example Ltd", 0)
	f.m.ObserveDirs([]string{filepath.Join(f.docs, "Projects")})
	f.m.IndexPassagesNow(context.Background())
	if got := f.passagePaths(); containsStr(got, old) || !containsStr(got, nu) {
		t.Fatalf("passages after the rename: %v", got)
	}
	for _, s := range f.chatSources("What is the budget figure 4711?", f.docs) {
		if strings.Contains(s, "4711") {
			t.Fatalf("chat quotes the removed text: %s", s)
		}
	}
}

// path-identity#1: Forget on the folder's current spelling removes the
// passages stored under the spelling it had before a case-only rename.
func TestForgetAfterCaseOnlyFolderRename(t *testing.T) {
	f := newCaseFix(t)
	f.write("Documents/Projects/notes.txt", "confidential salary table of Example Ltd", 0)
	f.index()
	f.m.IndexPassagesNow(context.Background())
	if len(f.passagesUnder(filepath.Join(f.docs, "Projects"))) == 0 {
		t.Fatal("setup: nothing indexed")
	}
	rename(t, filepath.Join(f.docs, "Projects"), filepath.Join(f.docs, "projects"))
	f.m.ObserveDirs([]string{f.docs})
	if _, err := f.m.ForgetFolder(filepath.Join(f.docs, "projects")); err != nil {
		t.Fatal(err)
	}
	if got := f.passagesUnder(filepath.Join(f.docs, "projects")); len(got) > 0 {
		t.Fatalf("passages left after Forget: %v", got)
	}
	f.m.IndexPassagesNow(context.Background())
	if got := f.passagesUnder(filepath.Join(f.docs, "projects")); len(got) > 0 {
		t.Fatalf("passages back after a reconcile: %v", got)
	}
	for _, s := range f.chatSources("What is the confidential salary table?", f.docs) {
		if strings.Contains(s, "salary") {
			t.Fatalf("chat quotes a forgotten file: %s", s)
		}
	}
}

// path-identity#1: a watched folder opened in chat under another spelling
// (typed in lower case) is indexed under the spelling Strom watches, so no
// second copy is made, and Forget of the listed folder removes everything.
func TestChatVariantSpellingStoresWatchedSpelling(t *testing.T) {
	f := newCaseFix(t)
	f.write("Documents/Taxes/notes.txt", "tax refund code 8150 for Alice", 0)
	f.index()
	variant := filepath.Join(f.home, "documents", "taxes")
	f.chatSources("What is the tax refund code?", variant)
	for _, p := range f.passagePaths() {
		if strings.Contains(p, "/documents/taxes") {
			t.Fatalf("indexed under the typed spelling: %s", p)
		}
	}
	if _, err := f.m.ForgetFolder(filepath.Join(f.docs, "Taxes")); err != nil {
		t.Fatal(err)
	}
	if got := f.passagesUnder(filepath.Join(f.docs, "Taxes")); len(got) > 0 {
		t.Fatalf("passages left after Forget: %v", got)
	}
}

// path-identity#1: passages stored under a spelling that is no longer the
// listed one (written by an earlier version) are found by Forget.
func TestForgetFindsStoredVariantSpelling(t *testing.T) {
	f := newCaseFix(t)
	p := f.write("Documents/Taxes/notes.txt", "tax refund code 8150 for Alice", 0)
	variant := filepath.Join(f.home, "documents", "taxes", "notes.txt")
	f.m.addExtraRoots([]string{filepath.Dir(variant)})
	f.m.indexPassageFile(context.Background(), variant)
	if got := f.passagePaths(); !containsStr(got, variant) {
		t.Fatalf("setup: passages %v", got)
	}
	if _, err := f.m.ForgetFolder(filepath.Dir(p)); err != nil {
		t.Fatal(err)
	}
	if got := f.passagesUnder(filepath.Dir(p)); len(got) > 0 {
		t.Fatalf("passages left after Forget: %v", got)
	}
}

// path-identity#1: the reconcile drops an old spelling of a live node's
// file, but not a second hard link to it, which its folder lists.
func TestReconcileKeepsSecondHardLink(t *testing.T) {
	f := newFix(t)
	f.m.SetOSText(nil)
	a := f.write("Documents/a/notes.txt", "harbour plan for Example Ltd", 0)
	b := filepath.Join(f.docs, "b", "notes.txt")
	os.MkdirAll(filepath.Dir(b), 0o755)
	if err := os.Link(a, b); err != nil {
		t.Skipf("no hard links here: %v", err)
	}
	f.index()
	f.m.IndexPassagesNow(context.Background())
	f.m.indexPassageFile(context.Background(), a)
	f.m.indexPassageFile(context.Background(), b)
	f.m.ReconcilePassages()
	if got := f.passagePaths(); !containsStr(got, a) || !containsStr(got, b) {
		t.Fatalf("passages after a reconcile: %v", got)
	}
}

// path-identity#1: the pre-check of the purge treats case and Unicode-form
// variants of a folder as worth a look on disk, and other folders not.
func TestMayBeWithinSpellings(t *testing.T) {
	for _, c := range []struct {
		p, dir string
		want   bool
	}{
		{"/home/alice/Documents/Projects/a.txt", "/home/alice/Documents/projects", true},
		{"/home/alice/documents/taxes/a.txt", "/home/alice/Documents/Taxes", true},
		{"/home/alice/Café/a.txt", "/home/alice/Café", true}, // NFD stored, NFC asked
		{"/home/alice/Café/a.txt", "/home/alice/Café", true},
		{"/home/alice/Documents/Projects old/a.txt", "/home/alice/Documents/Projects", false},
		{"/home/alice/Documents", "/home/alice/Documents/Projects", false},
		// names without Latin letters keep their letters: unrelated ones differ
		{"/h/Документы/Отчёт/a.txt", "/h/Документы/Налоги", false},
		{"/h/文書/報告/a.txt", "/h/文書/税金", false},
		{"/h/Έγγραφα/a.txt", "/h/Φόροι", false},
		// and their case and Unicode-form variants still match
		{"/h/документы/налоги/a.txt", "/h/Документы/Налоги", true},
		{"/h/Отчёт/a.txt", "/h/Отчёт", true},     // NFD stored, NFC asked
		{"/h/がい/a.txt", "/h/がい", true},           // kana with a voicing mark
		{"/h/한/a.txt", "/h/한", true},            // Hangul jamo vs syllable
		{"/h/Εγγραφα/a.txt", "/h/έγγραφα", false}, // a different accent
	} {
		if got := mayBeWithin(c.p, c.dir); got != c.want {
			t.Errorf("mayBeWithin(%q, %q) = %v", c.p, c.dir, got)
		}
	}
}

// path-identity#1 review: a purge of a folder named in a script without
// Latin letters reads no folder for paths under unrelated sibling names,
// and reads the folders above root once for a whole variant folder.
func TestPurgeSelReadsFewFolders(t *testing.T) {
	f := newFix(t)
	root := filepath.Join(f.docs, "Налоги") // "Налоги"
	os.MkdirAll(root, 0o755)
	sel := f.m.newPurgeSel(root, false)
	for i := 0; i < 50; i++ {
		sib := filepath.Join(f.docs, "Отчёт"+strings.Repeat("а", i)) // "Отчёт…"
		if sel.inside(filepath.Join(sib, "a.txt")) {
			t.Fatalf("%s counted as inside", sib)
		}
	}
	if len(sel.listed) != 0 {
		t.Fatalf("read %d folders for unrelated siblings", len(sel.listed))
	}
	variant := filepath.Join(f.docs, "налоги") // lower case
	for i := 0; i < 50; i++ {
		sel.inside(filepath.Join(variant, "sub", strings.Repeat("x", i+1)+".txt"))
	}
	if len(sel.listedPre) != 1 {
		t.Fatalf("looked up %d prefixes for one variant folder", len(sel.listedPre))
	}
}

// path-identity#1 review: respelling a chat selection reads each folder
// once for all its paths, not once per path.
func TestRespellScopeReadsEachFolderOnce(t *testing.T) {
	f := newFix(t)
	dir := filepath.Join(f.docs, "Many")
	var paths []string
	for i := 0; i < 200; i++ {
		paths = append(paths, f.write(filepath.Join("Documents", "Many", "file"+strings.Repeat("x", i%7)+string(rune('a'+i%26))+".txt"), "x", 0))
	}
	reads := map[string]int{}
	orig := readDirNames
	readDirNames = func(d string) ([]string, error) {
		reads[d]++
		return orig(d)
	}
	t.Cleanup(func() { readDirNames = orig })
	sc := f.m.respellScope(ChatScope{Kind: "selection", Paths: paths}, dirNames{})
	if len(sc.Paths) != len(paths) || sc.Paths[0] != paths[0] {
		t.Fatalf("respelled paths changed: %v", sc.Paths[:1])
	}
	for d, n := range reads {
		if n > 1 {
			t.Fatalf("%s read %d times", d, n)
		}
	}
	if reads[dir] != 1 {
		t.Fatalf("the selection's folder was read %d times", reads[dir])
	}
}
