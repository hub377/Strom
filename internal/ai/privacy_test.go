package ai

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"strom/internal/store"
)

// ---------------------------------------------------------------- fake volume

type fnode struct {
	id   int
	dir  bool
	link string
	real string // spelling the node was created with
}

// fakeFS simulates a volume whose names are compared through fold (case
// and/or Unicode normalisation insensitive) and counts calls.
type fakeFS struct {
	mu     sync.Mutex
	fold   func(string) string
	nodes  map[string]*fnode
	next   int
	stats  int
	lstats int
	evals  int
	clock  time.Time
	stall  *stallState // like osStall: one per simulated file system
}

func newFakeFS(fold func(string) string) *fakeFS {
	f := &fakeFS{fold: fold, nodes: map[string]*fnode{}, clock: time.Unix(1_700_000_000, 0), stall: newStallState()}
	f.nodes["/"] = &fnode{id: 0, dir: true, real: "/"}
	return f
}

func (f *fakeFS) add(path string, dir bool) {
	f.next++
	f.nodes[f.fold(path)] = &fnode{id: f.next, dir: dir, real: path}
}

func (f *fakeFS) link(path, target string) {
	f.next++
	f.nodes[f.fold(path)] = &fnode{id: f.next, link: target, real: path}
}

// rename moves path (and everything below it) to to, keeping the nodes:
// the same folder under another name, as a rename or move on one volume.
func (f *fakeFS) rename(from, to string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	ff, ft := f.fold(from), f.fold(to)
	for k, n := range f.nodes {
		if k == ff || strings.HasPrefix(k, ff+"/") {
			delete(f.nodes, k)
			n.real = to + n.real[len(from):]
			f.nodes[ft+k[len(ff):]] = n
		}
	}
}

type fakeInfo struct {
	n    *fnode
	name string
}

func (i fakeInfo) Name() string { return i.name }
func (i fakeInfo) Size() int64  { return 0 }
func (i fakeInfo) Mode() fs.FileMode {
	switch {
	case i.n.link != "":
		return fs.ModeSymlink
	case i.n.dir:
		return fs.ModeDir | 0o755
	}
	return 0o644
}
func (i fakeInfo) ModTime() time.Time { return time.Time{} }
func (i fakeInfo) IsDir() bool        { return i.n.dir }
func (i fakeInfo) Sys() any           { return nil }

func (f *fakeFS) resolve(path string, follow bool, depth int) (*fnode, string, error) {
	if depth > 10 {
		return nil, "", errors.New("loop")
	}
	comps := splitComps(path)
	cur := ""
	n := f.nodes["/"]
	real := "/"
	for i, c := range comps {
		key := f.fold(cur + "/" + c)
		nn := f.nodes[key]
		if nn == nil {
			return nil, "", os.ErrNotExist
		}
		if nn.link != "" && (follow || i < len(comps)-1) {
			rest := append([]string{nn.link}, comps[i+1:]...)
			return f.resolve(strings.Join(rest, "/"), follow, depth+1)
		}
		n, cur, real = nn, nn.real, nn.real
	}
	return n, real, nil
}

func (f *fakeFS) ops() fsOps {
	return fsOps{
		stat: func(p string) (os.FileInfo, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.stats++
			n, _, err := f.resolve(p, true, 0)
			if err != nil {
				return nil, err
			}
			return fakeInfo{n, filepath.Base(p)}, nil
		},
		lstat: func(p string) (os.FileInfo, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.lstats++
			n, _, err := f.resolve(p, false, 0)
			if err != nil {
				return nil, err
			}
			return fakeInfo{n, filepath.Base(p)}, nil
		},
		sameFile: func(a, b os.FileInfo) bool { return a.(fakeInfo).n.id == b.(fakeInfo).n.id },
		evalSymlinks: func(p string) (string, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.evals++
			_, real, err := f.resolve(p, true, 0)
			return real, err
		},
		now:   func() time.Time { f.mu.Lock(); defer f.mu.Unlock(); return f.clock },
		key:   func(fi os.FileInfo) (fileKey, bool) { return fileKey{Dev: 1, Ino: uint64(fi.(fakeInfo).n.id)}, true },
		stall: f.stall,
	}
}

func (f *fakeFS) advance(d time.Duration) { f.mu.Lock(); f.clock = f.clock.Add(d); f.mu.Unlock() }

func (f *fakeFS) counts() (st, ls, ev int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.stats, f.lstats, f.evals
}

func (f *fakeFS) reset() { f.mu.Lock(); f.stats, f.lstats, f.evals = 0, 0, 0; f.mu.Unlock() }

// nfcFold lower-cases and composes the one decomposed letter the tests use.
func nfcFold(s string) string {
	return strings.ReplaceAll(strings.ToLower(s), "e\u0301", "\u00e9")
}

func fakePrivacy(t *testing.T, f *fakeFS) *Privacy {
	t.Helper()
	return newPrivacy(filepath.Join(t.TempDir(), "privacy.json"), f.ops())
}

func wantLevel(t *testing.T, p *Privacy, path, level string) {
	t.Helper()
	if got := p.Level(path); got != level {
		t.Errorf("Level(%q) = %q, want %q (%+v)", path, got, level, p.Effective(path))
	}
}

// ---------------------------------------------------------------- tests

// G1-04: Chat = cloud, Chat/Private = off; another spelling must be off.
func TestPrivacyCaseInsensitiveVolumeG104(t *testing.T) {
	f := newFakeFS(strings.ToLower)
	f.add("/Chat", true)
	f.add("/Chat/Private", true)
	f.add("/Chat/Private/secret.txt", false)
	f.add("/Chat/other.txt", false)
	p := fakePrivacy(t, f)
	p.Set("/Chat", LevelCloud)
	p.Set("/Chat/Private", LevelOff)
	wantLevel(t, p, "/Chat/Private/secret.txt", LevelOff)
	wantLevel(t, p, "/Chat/private/secret.txt", LevelOff)
	wantLevel(t, p, "/Chat/PRIVATE/secret.txt", LevelOff)
	wantLevel(t, p, "/chat/private/SECRET.TXT", LevelOff)
	wantLevel(t, p, "/Chat/private", LevelOff)
	if e := p.Effective("/Chat/private"); !e.Explicit {
		t.Errorf("the folder itself is explicit: %+v", e)
	}
	wantLevel(t, p, "/CHAT/other.txt", LevelCloud)
	wantLevel(t, p, "/Elsewhere/x", LocalOrDefault())
}

func LocalOrDefault() string { return DefaultLevel }

func TestPrivacyNormalisationInsensitive(t *testing.T) {
	f := newFakeFS(nfcFold)
	f.add("/Docs", true)
	f.add("/Docs/Café", true) // NFC on disk
	f.add("/Docs/Café/menu.txt", false)
	p := fakePrivacy(t, f)
	p.Set("/Docs", LevelCloud)
	p.Set("/Docs/Café", LevelOff)
	wantLevel(t, p, "/Docs/Café/menu.txt", LevelOff) // NFD spelling
	wantLevel(t, p, "/Docs/CAFÉ/menu.txt", LevelOff)
	// configured with the NFD spelling, requested with NFC
	p2 := fakePrivacy(t, f)
	p2.Set("/Docs/Café", LevelLocal)
	wantLevel(t, p2, "/Docs/Café/menu.txt", LevelLocal)
}

func TestPrivacyIdentityTieMostRestrictive(t *testing.T) {
	f := newFakeFS(strings.ToLower)
	f.add("/Chat", true)
	f.add("/Chat/x.txt", false)
	p := fakePrivacy(t, f)
	p.Set("/Chat", LevelCloud)
	p.Set("/chat", LevelLocal) // second spelling of the same folder
	wantLevel(t, p, "/CHAT/x.txt", LevelLocal)
	p.Set("/CHAT", LevelOff)
	wantLevel(t, p, "/chat/x.txt", LevelOff)
}

func TestPrivacyNestedLevels(t *testing.T) {
	f := newFakeFS(strings.ToLower)
	for _, d := range []string{"/A", "/A/B", "/A/B/C", "/A/B/C/D"} {
		f.add(d, true)
	}
	f.add("/A/B/C/D/f.txt", false)
	f.add("/A/B/g.txt", false)
	f.add("/A/h.txt", false)
	p := fakePrivacy(t, f)
	p.Set("/A", LevelCloud)
	p.Set("/A/B", LevelLocal)
	p.Set("/A/B/C", LevelOff)
	p.Set("/A/B/C/D", LevelCloud)
	wantLevel(t, p, "/a/h.txt", LevelCloud)
	wantLevel(t, p, "/a/b/g.txt", LevelLocal)
	wantLevel(t, p, "/a/b/c/anything-missing", LevelOff)
	wantLevel(t, p, "/a/b/c/d/F.txt", LevelCloud)
	if e := p.Effective("/a/b/c/d/f.txt"); e.Source != "/A/B/C/D" || e.Explicit {
		t.Errorf("source: %+v", e)
	}
	p.Set("/A/B/C", "inherit")
	wantLevel(t, p, "/a/b/c/x", LevelLocal)
}

func TestPrivacyVanishedFileUsesDeepestExistingAncestor(t *testing.T) {
	f := newFakeFS(strings.ToLower)
	f.add("/Chat", true)
	f.add("/Chat/Private", true)
	p := fakePrivacy(t, f)
	p.Set("/Chat", LevelCloud)
	p.Set("/Chat/Private", LevelOff)
	wantLevel(t, p, "/chat/private/gone/deeper/file.txt", LevelOff)
	wantLevel(t, p, "/chat/gone.txt", LevelCloud)
}

func TestPrivacyStringFallbackForMissingFolders(t *testing.T) {
	f := newFakeFS(strings.ToLower)
	f.add("/Vol", true) // exists, the configured folders below do not
	p := fakePrivacy(t, f)
	p.Set("/Vol/Gone/Off", LevelOff)
	wantLevel(t, p, "/vol/gone/off/x.txt", LevelOff)
	wantLevel(t, p, "/vol/gone/Other/x.txt", DefaultLevel)
	// ties on the name rule: the more restrictive level wins
	p.Set("/Vol/Gone/A", LevelCloud)
	p.Set("/Vol/Gone/a", LevelLocal)
	wantLevel(t, p, "/vol/gone/A/x", LevelLocal)
	if got := p.Effective("relative/path").Level; got != DefaultLevel {
		t.Errorf("relative path: %s", got)
	}
}

func TestPrivacyWithin(t *testing.T) {
	f := newFakeFS(strings.ToLower)
	f.add("/Root", true)
	f.add("/Root/Sub", true)
	f.add("/Other", true)
	f.link("/Other/ln", "/Root/Sub")
	p := fakePrivacy(t, f)
	if !p.Within("/root/SUB/x", "/Root") || p.Within("/Other/x", "/Root") {
		t.Error("name/identity containment")
	}
	if !p.Within("/Other/ln/x", "/Root") {
		t.Error("through a symlink")
	}
}

func TestPrivacyOnChangeHook(t *testing.T) {
	f := newFakeFS(strings.ToLower)
	f.add("/A", true)
	f.add("/A/B", true)
	p := fakePrivacy(t, f)
	type call struct{ path, old, new string }
	var calls []call
	OnPrivacyChange = func(path, o, n string) {
		p.Level(path) // must not deadlock: called outside the lock
		calls = append(calls, call{path, o, n})
	}
	defer func() { OnPrivacyChange = nil }()
	p.Set("/A", LevelCloud)
	p.Set("/A/B", LevelCloud) // inherited cloud already: no effective change
	p.Set("/A/B", LevelOff)
	p.Set("/A/B", "inherit")
	p.Set("relative", LevelOff) // rejected
	want := []call{{"/A", "local", "cloud"}, {"/A/B", "cloud", "off"}, {"/A/B", "off", "cloud"}}
	if len(calls) != len(want) {
		t.Fatalf("calls = %+v", calls)
	}
	for i := range want {
		if calls[i] != want[i] {
			t.Errorf("call %d = %+v, want %+v", i, calls[i], want[i])
		}
	}
}

// 5,000 Level calls for files of one folder: one walk, not 5,000.
func TestPrivacyLevelCostBounded(t *testing.T) {
	f := newFakeFS(strings.ToLower)
	f.add("/Cloud", true)
	f.add("/Cloud/Dir", true)
	var paths []string
	for i := 0; i < 5000; i++ {
		pth := "/Cloud/Dir/file" + strings.Repeat("x", i%7) + string(rune('a'+i%26)) + "-" + itoa(i) + ".txt"
		f.add(pth, false)
		paths = append(paths, pth)
	}
	p := fakePrivacy(t, f)
	p.Set("/Cloud", LevelCloud)
	p.Set("/Cloud/Dir/file-sub", LevelOff)
	f.reset()
	for _, pth := range paths {
		if p.Level(pth) != LevelCloud {
			t.Fatalf("wrong level for %s", pth)
		}
	}
	st, ls, ev := f.counts()
	if st > 30 || ev > 10 {
		t.Errorf("5000 calls cost stat=%d evalSymlinks=%d (lstat=%d); want a bounded walk", st, ev, ls)
	}
	if ls > len(paths) {
		t.Errorf("more than one lstat per call: %d", ls)
	}
	t.Logf("5000 Level calls: stat=%d lstat=%d evalSymlinks=%d", st, ls, ev)
	// after the TTL the folder is walked again, once
	f.advance(2 * identityTTL)
	f.reset()
	for _, pth := range paths[:100] {
		p.Level(pth)
	}
	if st, _, _ := f.counts(); st > 30 {
		t.Errorf("refresh walk too expensive: %d stats", st)
	}
	// a change drops the cache
	p.Set("/Cloud/Dir", LevelOff)
	wantLevel(t, p, paths[0], LevelOff)
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	var b []byte
	for ; i > 0; i /= 10 {
		b = append([]byte{byte('0' + i%10)}, b...)
	}
	return string(b)
}

func BenchmarkPrivacyLevel5000(b *testing.B) {
	dir := b.TempDir()
	root := filepath.Join(dir, "Cloud")
	os.MkdirAll(filepath.Join(root, "Dir"), 0o755)
	var paths []string
	for i := 0; i < 5000; i++ {
		pth := filepath.Join(root, "Dir", "f"+itoa(i)+".txt")
		os.WriteFile(pth, nil, 0o644)
		paths = append(paths, pth)
	}
	p := NewPrivacy(filepath.Join(dir, "privacy.json"))
	p.Set(root, LevelCloud)
	p.Set(filepath.Join(root, "Private"), LevelOff)
	b.ResetTimer()
	for n := 0; n < b.N; n++ {
		for _, pth := range paths {
			p.Level(pth)
		}
	}
}

// ---------------------------------------------------------------- real disk

func TestPrivacySymlinkIntoOffFolder(t *testing.T) {
	root := t.TempDir()
	cloud, off := filepath.Join(root, "Cloud"), filepath.Join(root, "Off")
	os.MkdirAll(cloud, 0o755)
	os.MkdirAll(filepath.Join(off, "sub"), 0o755)
	os.WriteFile(filepath.Join(off, "secret.txt"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(off, "sub", "deep.txt"), []byte("x"), 0o644)
	os.Symlink(off, filepath.Join(cloud, "dirlink"))
	os.Symlink(filepath.Join(off, "secret.txt"), filepath.Join(cloud, "filelink.txt"))
	os.WriteFile(filepath.Join(cloud, "plain.txt"), []byte("x"), 0o644)
	p := NewPrivacy(filepath.Join(root, "privacy.json"))
	p.Set(cloud, LevelCloud)
	p.Set(off, LevelOff)
	wantLevel(t, p, filepath.Join(cloud, "plain.txt"), LevelCloud)
	wantLevel(t, p, filepath.Join(cloud, "dirlink"), LevelOff)
	wantLevel(t, p, filepath.Join(cloud, "dirlink", "secret.txt"), LevelOff)
	wantLevel(t, p, filepath.Join(cloud, "dirlink", "sub", "deep.txt"), LevelOff)
	wantLevel(t, p, filepath.Join(cloud, "filelink.txt"), LevelOff)
	wantLevel(t, p, filepath.Join(cloud, "dirlink", "sub", "vanished.txt"), LevelOff)
	// the reverse: a link inside Off that points into Cloud stays Off
	os.Symlink(filepath.Join(cloud, "plain.txt"), filepath.Join(off, "tocloud.txt"))
	wantLevel(t, p, filepath.Join(off, "tocloud.txt"), LevelOff)
}

func TestPrivacyConfiguredThroughSymlinkedPrefix(t *testing.T) {
	root := t.TempDir()
	real := filepath.Join(root, "real")
	link := filepath.Join(root, "link")
	os.MkdirAll(filepath.Join(real, "Private"), 0o755)
	os.WriteFile(filepath.Join(real, "Private", "a.txt"), []byte("x"), 0o644)
	if err := os.Symlink(real, link); err != nil {
		t.Skip(err)
	}
	p := NewPrivacy(filepath.Join(root, "privacy.json"))
	p.Set(filepath.Join(link, "Private"), LevelOff) // configured through the link
	wantLevel(t, p, filepath.Join(real, "Private", "a.txt"), LevelOff)
	wantLevel(t, p, filepath.Join(link, "Private", "a.txt"), LevelOff)
	wantLevel(t, p, filepath.Join(real, "Private", "gone", "b.txt"), LevelOff)
	p2 := NewPrivacy(filepath.Join(root, "privacy2.json"))
	p2.Set(filepath.Join(real, "Private"), LevelLocal) // configured through the real path
	wantLevel(t, p2, filepath.Join(link, "Private", "a.txt"), LevelLocal)
	// a reload keeps working
	p3 := NewPrivacy(filepath.Join(root, "privacy.json"))
	wantLevel(t, p3, filepath.Join(real, "Private", "a.txt"), LevelOff)
}

func TestPrivacyRealDiskVanishedFolderIdentity(t *testing.T) {
	root := t.TempDir()
	off := filepath.Join(root, "Off")
	os.MkdirAll(off, 0o755)
	p := NewPrivacy(filepath.Join(root, "privacy.json"))
	p.Set(off, LevelOff)
	wantLevel(t, p, filepath.Join(off, "new", "later.txt"), LevelOff)
	// the folder is removed: names decide until it is back
	os.RemoveAll(off)
	p2 := NewPrivacy(filepath.Join(root, "privacy.json"))
	wantLevel(t, p2, filepath.Join(strings.ToUpper(root[:1])+root[1:], "Off", "x.txt"), LevelOff)
}

// The name rule speaks only for configured folders that are missing: on a
// case-sensitive volume a different folder whose name differs just in case
// does not inherit the level of a configured folder that exists.
func TestPrivacyNameFallbackOnlyForMissingFolders(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "Vault"), filepath.Join(dir, "vault")
	if err := os.Mkdir(a, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(b, 0o755); err != nil {
		t.Skip("case-insensitive volume: both names are one folder")
	}
	if err := os.WriteFile(filepath.Join(b, "x.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	p := NewPrivacy(filepath.Join(dir, "privacy.json"))
	if err := p.Set(a, LevelCloud); err != nil {
		t.Fatal(err)
	}
	if got := p.Level(filepath.Join(b, "x.txt")); got != DefaultLevel {
		t.Fatalf("a different folder got the level of an existing configured one: %s", got)
	}
	if got := p.Level(filepath.Join(a, "y.txt")); got != LevelCloud {
		t.Fatalf("inside the configured folder: %s", got)
	}
	gone := filepath.Join(dir, "Gone")
	if err := p.Set(gone, LevelOff); err != nil {
		t.Fatal(err)
	}
	if got := p.Level(filepath.Join(dir, "gone", "y.txt")); got != LevelOff {
		t.Fatalf("a missing configured folder is matched by name, any case: %s", got)
	}
}

// A configured folder on a network share that stops answering (a stat that
// never returns) must not hold up privacy checks of other paths, nor
// FailClosed (every Strom Mind route asks it): the refresh of folder
// identities touches the disk outside the lock, gives up on a folder after a
// short wait, keeps its last identity and does not ask it again at once.
func TestPrivacyHungFolderDoesNotBlockOthers(t *testing.T) {
	f := newFakeFS(strings.ToLower)
	for _, d := range []string{"/Volumes", "/Volumes/NAS", "/Volumes/NAS/Private", "/Users", "/Users/me", "/Users/me/Documents"} {
		f.add(d, true)
	}
	f.add("/Users/me/Documents/notes.txt", false)
	f.add("/Volumes/NAS/Private/a.txt", false)
	ops := f.ops()
	var hung atomic.Bool
	var nasStats atomic.Int32
	release := make(chan struct{})
	var once sync.Once
	unhang := func() { once.Do(func() { hung.Store(false); close(release) }) }
	defer unhang()
	stat := ops.stat
	ops.stat = func(p string) (os.FileInfo, error) {
		if strings.HasPrefix(p, "/Volumes/NAS") {
			nasStats.Add(1)
			if hung.Load() {
				<-release
			}
		}
		return stat(p)
	}
	defer func(d time.Duration) { privacyStatTimeout = d }(privacyStatTimeout)
	privacyStatTimeout = 200 * time.Millisecond
	p := newPrivacy(filepath.Join(t.TempDir(), "privacy.json"), ops)
	if err := p.Set("/Volumes/NAS/Private", LevelOff); err != nil {
		t.Fatal(err)
	}
	if err := p.Set("/Users/me/Documents", LevelCloud); err != nil {
		t.Fatal(err)
	}
	hung.Store(true)
	f.advance(2 * identityTTL)
	done := make(chan string, 4)
	go func() { done <- p.Level("/Users/me/Documents/notes.txt") }() // starts the refresh
	time.Sleep(50 * time.Millisecond)
	go func() { done <- p.Level("/Users/me/Documents/notes.txt") }()
	go func() { done <- fmt.Sprint(p.FailClosed()) }()
	go func() { done <- fmt.Sprint(len(p.List())) }()
	deadline := time.After(3 * time.Second)
	got := []string{}
	for i := 0; i < 4; i++ {
		select {
		case v := <-done:
			got = append(got, v)
		case <-deadline:
			t.Fatalf("privacy checks blocked behind a folder that does not answer (answers so far: %v)", got)
		}
	}
	for _, v := range got {
		if v != LevelCloud && v != "false" && v != "2" {
			t.Fatalf("answers %v", got)
		}
	}
	// the share is not asked again on every refresh while it hangs
	n := nasStats.Load()
	for i := 0; i < 2; i++ {
		f.advance(2 * identityTTL)
		wantLevel(t, p, "/Users/me/Documents/notes.txt", LevelCloud)
	}
	if extra := nasStats.Load() - n; extra > 0 {
		t.Errorf("the hung folder was asked %d more times within %s", extra, privacyStallMemory)
	}
	// it kept its identity: once it answers, its files are Off as before
	unhang()
	wantLevel(t, p, "/Volumes/NAS/Private/a.txt", LevelOff)
	wantLevel(t, p, "/volumes/nas/private/a.txt", LevelOff)
}

// PRIVACY.md: the level follows the real file. A folder renamed or moved on
// its volume keeps the level it was given (by its remembered identity, also
// after a restart), but a remembered identity never loosens what applies at
// the new place, and it goes when the owner removes the setting.
func TestPrivacyLevelFollowsRenamedFolder(t *testing.T) {
	f := newFakeFS(strings.ToLower)
	for _, d := range []string{"/Docs", "/Docs/Medical", "/Docs/Work", "/Moved", "/Open", "/Locked"} {
		f.add(d, true)
	}
	f.add("/Docs/Medical/x.pdf", false)
	f.add("/Docs/Work/y.txt", false)
	f.add("/Open/z.txt", false)
	pp := filepath.Join(t.TempDir(), "privacy.json")
	p := newPrivacy(pp, f.ops())
	for _, s := range [][2]string{{"/Docs", LevelCloud}, {"/Docs/Medical", LevelOff}, {"/Docs/Work", LevelLocal},
		{"/Moved", LevelCloud}, {"/Open", LevelCloud}, {"/Locked", LevelOff}} {
		if err := p.Set(s[0], s[1]); err != nil {
			t.Fatal(err)
		}
	}
	wantLevel(t, p, "/Docs/Medical/x.pdf", LevelOff)
	f.rename("/Docs/Medical", "/Docs/Medical 2025")
	f.rename("/Docs/Work", "/Moved/Work")
	f.rename("/Open", "/Locked/Open")
	for _, q := range []*Privacy{p, nil} {
		if q == nil {
			q = newPrivacy(pp, f.ops()) // a restart: the identities come from privacy.json
		}
		f.advance(2 * identityTTL) // past the cached identities
		wantLevel(t, q, "/Docs/Medical 2025/x.pdf", LevelOff)
		wantLevel(t, q, "/Docs/Medical 2025", LevelOff)
		wantLevel(t, q, "/Docs/Medical 2025/not-yet-there.txt", LevelOff)
		wantLevel(t, q, "/Moved/Work/y.txt", LevelLocal)
		wantLevel(t, q, "/Locked/Open/z.txt", LevelOff) // Cloud moved into Off stays Off
		wantLevel(t, q, "/Docs/other.txt", LevelCloud)
	}
	// a choice made at the new place wins over the remembered one
	if err := p.Set("/Docs/Medical 2025", LevelLocal); err != nil {
		t.Fatal(err)
	}
	wantLevel(t, p, "/Docs/Medical 2025/x.pdf", LevelLocal)
	if err := p.Set("/Docs/Medical 2025", "inherit"); err != nil {
		t.Fatal(err)
	}
	wantLevel(t, p, "/Docs/Medical 2025/x.pdf", LevelOff)
	// removing the old setting lets the folder inherit
	if err := p.Set("/Docs/Medical", "inherit"); err != nil {
		t.Fatal(err)
	}
	wantLevel(t, p, "/Docs/Medical 2025/x.pdf", LevelCloud)
}

// The same on the real file system: rename an Off folder inside a Cloud
// folder and look again after the cached identities expired, then restart.
func TestPrivacyRealDiskRenameKeepsLevel(t *testing.T) {
	root := t.TempDir()
	docs := filepath.Join(root, "Documents")
	med := filepath.Join(docs, "Medical")
	os.MkdirAll(med, 0o755)
	os.WriteFile(filepath.Join(med, "x.pdf"), []byte("x"), 0o644)
	var cmu sync.Mutex
	clock := time.Now()
	ops := osFS()
	ops.now = func() time.Time { cmu.Lock(); defer cmu.Unlock(); return clock }
	pp := filepath.Join(root, "privacy.json")
	p := newPrivacy(pp, ops)
	if err := p.Set(docs, LevelCloud); err != nil {
		t.Fatal(err)
	}
	if err := p.Set(med, LevelOff); err != nil {
		t.Fatal(err)
	}
	renamed := filepath.Join(docs, "Medical 2025")
	if err := os.Rename(med, renamed); err != nil {
		t.Fatal(err)
	}
	cmu.Lock()
	clock = clock.Add(2 * identityTTL)
	cmu.Unlock()
	wantLevel(t, p, filepath.Join(renamed, "x.pdf"), LevelOff)
	wantLevel(t, NewPrivacy(pp), filepath.Join(renamed, "x.pdf"), LevelOff)
}

// The agents' filter judges a privacy.json the engine has not read (changed
// outside it) with a view: the same identity rules, the remembered
// identities included, and no writes.
func TestPrivacyViewOfFile(t *testing.T) {
	f := newFakeFS(strings.ToLower)
	for _, d := range []string{"/Docs", "/Docs/Medical"} {
		f.add(d, true)
	}
	f.add("/Docs/Medical/x.pdf", false)
	pp := filepath.Join(t.TempDir(), "privacy.json")
	p := newPrivacy(pp, f.ops())
	p.Set("/Docs", LevelCloud)
	p.Set("/Docs/Medical", LevelOff)
	var doc privacyDoc
	if _, err := store.LoadJSON(pp, privacySpec, &doc); err != nil || len(doc.IDs["/Docs/Medical"]) == 0 {
		t.Fatalf("privacy.json: %+v %v", doc, err)
	}
	if !p.SameSettings(doc.Folders) || p.SameSettings(map[string]string{"/Docs": LevelCloud}) {
		t.Error("SameSettings")
	}
	f.rename("/Docs/Medical", "/Docs/Medical 2025")
	v := newPrivacyView(doc.Folders, doc.IDs, f.ops())
	wantLevel(t, v, "/Docs/Medical 2025/x.pdf", LevelOff)
	wantLevel(t, v, "/DOCS/medical 2025/x.pdf", LevelOff)
	wantLevel(t, v, "/Docs/other.txt", LevelCloud)
	// without the identities the renamed folder can't be known (the old rule)
	wantLevel(t, newPrivacyView(doc.Folders, nil, f.ops()), "/Docs/Medical 2025/x.pdf", LevelCloud)
	if err := v.Set("/Docs", LevelOff); err == nil {
		t.Error("a view accepted Set")
	}
	before, _ := os.ReadFile(pp)
	f.add("/Docs/New", true)
	f.advance(2 * identityTTL) // a refresh that learns nothing new must not write either
	wantLevel(t, v, "/Docs/Medical 2025/x.pdf", LevelOff)
	if after, _ := os.ReadFile(pp); string(after) != string(before) {
		t.Error("a view wrote privacy.json")
	}
}

// A stat of a folder on a share that stopped answering may never return.
// While it hangs, later refreshes (once the stall memory has passed, and a
// Set) wait for that stat instead of starting another one each time: each
// would hold a thread blocked in the kernel.
func TestPrivacyHungFolderStatNotRepeated(t *testing.T) {
	f := newFakeFS(strings.ToLower)
	for _, d := range []string{"/Volumes", "/Volumes/NAS", "/Volumes/NAS/Private", "/Users", "/Users/me"} {
		f.add(d, true)
	}
	f.add("/Users/me/a.txt", false)
	f.add("/Volumes/NAS/Private/x.txt", false)
	ops := f.ops()
	var hung atomic.Bool
	var nasStats atomic.Int32
	release := make(chan struct{})
	var once sync.Once
	unhang := func() { once.Do(func() { hung.Store(false); close(release) }) }
	defer unhang()
	stat := ops.stat
	ops.stat = func(p string) (os.FileInfo, error) {
		if p == "/Volumes/NAS/Private" && hung.Load() {
			nasStats.Add(1)
			<-release
		}
		return stat(p)
	}
	defer func(d time.Duration) { privacyStatTimeout = d }(privacyStatTimeout)
	privacyStatTimeout = 50 * time.Millisecond
	p := newPrivacy(filepath.Join(t.TempDir(), "privacy.json"), ops)
	if err := p.Set("/Volumes/NAS/Private", LevelOff); err != nil {
		t.Fatal(err)
	}
	hung.Store(true)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 4; i++ {
			f.advance(privacyStallMemory + identityTTL)
			wantLevel(t, p, "/Users/me/a.txt", LevelLocal)
		}
		if err := p.Set("/Users/me", LevelCloud); err != nil {
			t.Error(err)
		}
		f.advance(privacyStallMemory + identityTTL)
		wantLevel(t, p, "/Users/me/a.txt", LevelCloud)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("privacy checks blocked behind a folder that does not answer")
	}
	if n := nasStats.Load(); n != 1 {
		t.Errorf("the hung folder was asked %d times while its first stat had not returned, want 1", n)
	}
	// once the share answers, the folder is asked again and keeps its level
	unhang()
	f.advance(privacyStallMemory + identityTTL)
	wantLevel(t, p, "/Volumes/NAS/Private/x.txt", LevelOff)
}

// ScopePaths (Ask vocabulary, gardener digest) looks at every Local folder.
// One on a share that stopped answering must not hold the request up: it
// counts as inside the roots (the request stays local) and is not asked
// again while it does not answer.
func TestPrivacyScopePathsHungLocalFolder(t *testing.T) {
	f := newFakeFS(strings.ToLower)
	for _, d := range []string{"/Volumes", "/Volumes/NAS", "/Volumes/NAS/Work", "/Users", "/Users/me", "/Users/me/Documents", "/Users/me/Documents/Mine"} {
		f.add(d, true)
	}
	ops := f.ops()
	var hung atomic.Bool
	var nasCalls atomic.Int32
	release := make(chan struct{})
	var once sync.Once
	unhang := func() { once.Do(func() { hung.Store(false); close(release) }) }
	defer unhang()
	wait := func(p string) {
		if hung.Load() && strings.HasPrefix(p, "/Volumes/NAS") {
			nasCalls.Add(1)
			<-release
		}
	}
	stat, ev := ops.stat, ops.evalSymlinks
	ops.stat = func(p string) (os.FileInfo, error) { wait(p); return stat(p) }
	ops.evalSymlinks = func(p string) (string, error) { wait(p); return ev(p) }
	defer func(d time.Duration) { privacyStatTimeout = d }(privacyStatTimeout)
	privacyStatTimeout = 50 * time.Millisecond
	p := newPrivacy(filepath.Join(t.TempDir(), "privacy.json"), ops)
	for _, s := range [][2]string{{"/Users/me/Documents", LevelCloud}, {"/Users/me/Documents/Mine", LevelLocal}, {"/Volumes/NAS/Work", LevelLocal}} {
		if err := p.Set(s[0], s[1]); err != nil {
			t.Fatal(err)
		}
	}
	scope := func() []string {
		t.Helper()
		ch := make(chan []string, 1)
		go func() { ch <- p.ScopePaths([]string{"/Users/me/Documents"}) }()
		select {
		case v := <-ch:
			sort.Strings(v)
			return v
		case <-time.After(2 * time.Second):
			t.Fatal("ScopePaths blocked by a Local folder on a share that does not answer")
		}
		return nil
	}
	if got := strings.Join(scope(), ","); got != "/Users/me/Documents,/Users/me/Documents/Mine" {
		t.Fatalf("before the share hangs: %s", got)
	}
	hung.Store(true)
	for i := 0; i < 3; i++ {
		if got := strings.Join(scope(), ","); got != "/Users/me/Documents,/Users/me/Documents/Mine,/Volumes/NAS/Work" {
			t.Fatalf("while the share hangs: %s (the folder that does not answer counts as inside)", got)
		}
	}
	if n := nasCalls.Load(); n != 1 {
		t.Errorf("the hung share was asked %d times, want 1", n)
	}
	unhang()
	f.advance(privacyStallMemory + identityTTL)
	if got := strings.Join(scope(), ","); got != "/Users/me/Documents,/Users/me/Documents/Mine" {
		t.Errorf("once the share answers again: %s", got)
	}
}

// privacy#7: two ScopePaths calls at once (Ask vocabulary and the gardener
// digest) give the same answer: the second waits for the check the first
// started (at most privacyStatTimeout) instead of counting a Local folder
// on a disk that is only slow as inside.
func TestPrivacyScopePathsConcurrentSlowCheck(t *testing.T) {
	f := newFakeFS(strings.ToLower)
	for _, d := range []string{"/Volumes", "/Volumes/Ext", "/Volumes/Ext/Work", "/Users", "/Users/me", "/Users/me/Documents"} {
		f.add(d, true)
	}
	ops := f.ops()
	var slow atomic.Bool
	var asked atomic.Int32
	stat := ops.stat
	ops.stat = func(p string) (os.FileInfo, error) {
		if slow.Load() && strings.HasPrefix(p, "/Volumes/Ext") {
			asked.Add(1)
			time.Sleep(40 * time.Millisecond)
		}
		return stat(p)
	}
	p := newPrivacy(filepath.Join(t.TempDir(), "privacy.json"), ops)
	for _, s := range [][2]string{{"/Users/me/Documents", LevelCloud}, {"/Volumes/Ext/Work", LevelLocal}} {
		if err := p.Set(s[0], s[1]); err != nil {
			t.Fatal(err)
		}
	}
	slow.Store(true)
	for run := 0; run < 3; run++ {
		ch := make(chan []string, 2)
		for i := 0; i < 2; i++ {
			go func() { ch <- p.ScopePaths([]string{"/Users/me/Documents"}) }()
		}
		for i := 0; i < 2; i++ {
			if got := strings.Join(<-ch, ","); got != "/Users/me/Documents" {
				t.Fatalf("run %d: a slow Local folder outside the roots counted as inside: %s", run, got)
			}
		}
	}
}

// privacy#7: the agents' filter may build a view of privacy.json for each
// request (NewPrivacyView). The memory of a folder that does not answer,
// and its stat that has not returned, are the process's, not the view's:
// a hung share is asked once and waited for once, however many views are
// made, and the engine's evaluator shares that memory.
func TestPrivacyViewsShareHungFolderMemory(t *testing.T) {
	f := newFakeFS(strings.ToLower)
	for _, d := range []string{"/Volumes", "/Volumes/NAS", "/Volumes/NAS/Private", "/Users", "/Users/me"} {
		f.add(d, true)
	}
	f.add("/Users/me/a.txt", false)
	f.add("/Volumes/NAS/Private/x.txt", false)
	ops := f.ops()
	var hung atomic.Bool
	var nasStats atomic.Int32
	release := make(chan struct{})
	var once sync.Once
	unhang := func() { once.Do(func() { hung.Store(false); close(release) }) }
	defer unhang()
	stat := ops.stat
	ops.stat = func(p string) (os.FileInfo, error) {
		if p == "/Volumes/NAS/Private" && hung.Load() {
			nasStats.Add(1)
			<-release
		}
		return stat(p)
	}
	defer func(d time.Duration) { privacyStatTimeout = d }(privacyStatTimeout)
	privacyStatTimeout = 200 * time.Millisecond
	p := newPrivacy(filepath.Join(t.TempDir(), "privacy.json"), ops)
	if err := p.Set("/Volumes/NAS/Private", LevelOff); err != nil {
		t.Fatal(err)
	}
	folders := map[string]string{"/Volumes/NAS/Private": LevelOff}
	hung.Store(true)
	start := time.Now()
	const n = 5
	for i := 0; i < n; i++ {
		v := newPrivacyView(folders, nil, ops) // one per agent request
		wantLevel(t, v, "/Users/me/a.txt", LevelLocal)
		wantLevel(t, v, "/Volumes/NAS/Private/x.txt", LevelOff)
		wantLevel(t, p, "/Users/me/a.txt", LevelLocal)
	}
	if el := time.Since(start); el > 2*privacyStatTimeout {
		t.Errorf("each view waited for the hung folder: %v for %d views", el, n)
	}
	if got := nasStats.Load(); got != 1 {
		t.Errorf("the hung folder was asked %d times by %d views, want 1", got, n)
	}
	// the evaluators of the real file system share one memory per process
	if NewPrivacyView(folders, nil).st != NewPrivacyView(nil, nil).st || newPrivacyView(nil, nil, osFS()).st != osFS().stall {
		t.Error("views of the real file system do not share the hung-folder memory")
	}
}
