package mind

import (
	"archive/zip"
	"bytes"
	"compress/zlib"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// ---------------------------------------------------------------- WP G fixtures

// flakyModels is a model server that can be down. While down, every call
// fails with ErrModelFailed (what internal/ai returns for a model that did
// not answer).
type flakyModels struct {
	mu       sync.Mutex
	down     bool
	embeds   int
	extracts int
	entity   string // entity the extraction reports
	etype    string
	off      string // path prefix that is "off"
}

func (x *flakyModels) set(down bool, entity string) {
	x.mu.Lock()
	x.down, x.entity = down, entity
	x.mu.Unlock()
}

func (x *flakyModels) counts() (int, int) {
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.embeds, x.extracts
}

func (x *flakyModels) Embed(_ context.Context, path string, texts []string) ([][]float32, string, error) {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.embeds++
	if x.down {
		return nil, "", fmt.Errorf("%w: connection refused", ErrModelFailed)
	}
	out := make([][]float32, len(texts))
	for i, t := range texts {
		out[i] = LexicalVector(t)[:64]
	}
	return out, "fake:emb", nil
}

func (x *flakyModels) ExtractJSON(_ context.Context, path, task, sys, user string, schema map[string]any, out any) error {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.extracts++
	if x.down {
		return fmt.Errorf("%w: connection refused", ErrModelFailed)
	}
	if task != "extract" {
		return ErrNoModel
	}
	typ := x.etype
	if typ == "" {
		typ = TypeCustomer
	}
	b, _ := json.Marshal(map[string]any{"summary": "A file.", "doctype": "Notes", "lang": "en",
		"entities": []map[string]string{{"name": x.entity, "type": typ}}})
	return json.Unmarshal(b, out)
}

func (x *flakyModels) Allowed(p string) (bool, bool) {
	if x.off != "" && (p == x.off || strings.HasPrefix(p, x.off+"/")) {
		return false, false
	}
	return true, false
}

func (f *fix) vecModel(p string) string {
	f.t.Helper()
	n := f.node(p)
	f.m.mu.RLock()
	defer f.m.mu.RUnlock()
	return f.m.vecs[n.ID].Model
}

func (f *fix) gone(p string) bool {
	f.m.mu.RLock()
	defer f.m.mu.RUnlock()
	n := f.m.g.byPathNode(p)
	return n == nil || n.Gone != 0
}

// ---------------------------------------------------------------- retry

func TestBackoff(t *testing.T) {
	for _, c := range []struct {
		n    int
		want time.Duration
	}{{0, 2 * time.Minute}, {1, 2 * time.Minute}, {2, 4 * time.Minute}, {4, 16 * time.Minute}, {20, 6 * time.Hour}} {
		if got := backoff(2*time.Minute, 6*time.Hour, c.n); got != c.want {
			t.Errorf("backoff(%d) = %v, want %v", c.n, got, c.want)
		}
	}
	if !isModelFailure(fmt.Errorf("x: %w", ErrModelFailed)) || !isModelFailure(context.DeadlineExceeded) ||
		isModelFailure(ErrNoModel) || isModelFailure(errors.New("ollama down")) || isModelFailure(nil) {
		t.Error("isModelFailure")
	}
}

func TestRetryAfterModelFailure(t *testing.T) {
	f := newFix(t)
	fm := &flakyModels{down: true, entity: "Examplecorp"}
	f.m.SetModels(fm)
	a := f.write("Documents/x/offer.txt", "offer for the payroll project", 0)
	f.index()
	// indexed with what is there: lexical vector, rules
	if n := f.node(a); n.IdxAt == 0 || f.vecModel(a) != LexicalModelID {
		t.Fatalf("not indexed after a model failure: %+v %s", n, f.vecModel(a))
	}
	if e, x := fm.counts(); e != 1 || x != 0 {
		t.Errorf("calls embed %d extract %d: no extraction after the embedding failed", e, x)
	}
	pending, paused := f.m.RetryStatus()
	if pending != 1 || paused == 0 {
		t.Fatalf("retry status %d %d", pending, paused)
	}
	if st := f.m.Status(); st.RetryPending != 1 || st.ModelPausedUntil == 0 {
		t.Errorf("status %+v", st)
	}
	// during the pause no model is asked: the next file waits too
	b := f.write("Documents/x/notes.txt", "meeting notes", 0)
	f.index()
	if e, _ := fm.counts(); e != 1 {
		t.Errorf("model asked during the pause (%d embeds)", e)
	}
	if p, _ := f.m.RetryStatus(); p != 2 {
		t.Errorf("pending %d, want 2", p)
	}
	if n := f.m.requeueRetries(); n != 0 {
		t.Errorf("requeued %d during the pause", n)
	}
	// still down after the pause: one more attempt, then a longer pause
	// (no hot loop)
	f.clock.add(retryBase + time.Second)
	if n := f.m.requeueRetries(); n != 2 {
		t.Fatalf("requeued %d, want 2", n)
	}
	f.m.ProcessAll()
	if e, _ := fm.counts(); e != 2 {
		t.Errorf("embeds %d: only the first file of the batch asks the model, the rest waits for the pause", e)
	}
	if n := f.m.requeueRetries(); n != 0 {
		t.Errorf("requeued %d right after a failure", n)
	}
	_, until := f.m.RetryStatus()
	if d := time.UnixMilli(until).Sub(f.clock.now()); d < 3*time.Minute {
		t.Errorf("pause %v did not grow", d)
	}
	// the server is back: everything is done, nothing waits any more
	fm.set(false, "Examplecorp")
	f.clock.add(retryMax + time.Minute)
	if n := f.m.requeueRetries(); n != 2 {
		t.Fatalf("requeued %d after the pause", n)
	}
	f.m.ProcessAll()
	for _, p := range []string{a, b} {
		if f.vecModel(p) != "fake:emb" {
			t.Errorf("%s: vector %s after the retry", p, f.vecModel(p))
		}
	}
	if !has(f.aboutNames(a), "customer:Examplecorp") {
		t.Errorf("extraction after the retry: %v", f.aboutNames(a))
	}
	if p, u := f.m.RetryStatus(); p != 0 || u != 0 {
		t.Errorf("after success: pending %d paused %d", p, u)
	}
}

func TestRetryStateSurvivesRestart(t *testing.T) {
	f := newFix(t)
	fm := &flakyModels{down: true}
	f.m.SetModels(fm)
	a := f.write("Documents/x/offer.txt", "offer", 0)
	f.index()
	if err := f.m.Save(); err != nil {
		t.Fatal(err)
	}
	f.reopen()
	if p, _ := f.m.RetryStatus(); p != 1 {
		t.Fatalf("pending after restart %d", p)
	}
	// a file that is gone is not tried again
	os.Remove(a)
	f.m.Scan()
	f.clock.add(retryMax)
	f.m.SetModels(fm)
	if n := f.m.requeueRetries(); n != 0 {
		t.Errorf("requeued a deleted file")
	}
	if p, _ := f.m.RetryStatus(); p != 0 {
		t.Errorf("pending %d after the file was deleted", p)
	}
	// a snapshot without retry state (written before 1.2.0) loads
	f.m.Save()
	f.reopen()
	if p, _ := f.m.RetryStatus(); p != 0 {
		t.Errorf("pending %d", p)
	}
}

// ---------------------------------------------------------------- learned facts

func TestModelFactsReplacedNotDecayed(t *testing.T) {
	f := newFix(t)
	fm := &flakyModels{entity: "Examplecorp"}
	f.m.SetModels(fm)
	a := f.write("Documents/x/offer.txt", "offer for the payroll project", 0)
	f.index()
	if !has(f.aboutNames(a), "customer:Examplecorp") {
		t.Fatalf("entities %v", f.aboutNames(a))
	}
	if _, err := f.m.Link(a, "Person A", "", TypePerson); err != nil {
		t.Fatal(err)
	}
	// a year later the fact is still there (no decay of learned facts)
	f.clock.add(365 * 24 * time.Hour)
	f.m.mu.Lock()
	f.m.g.decay(f.clock.now(), HalfLife, t0)
	f.m.mu.Unlock()
	if !has(f.aboutNames(a), "customer:Examplecorp") {
		t.Fatalf("learned fact decayed: %v", f.aboutNames(a))
	}
	// the file changes and is about something else now: the model's old
	// link goes, the owner's link stays
	fm.set(false, "Testco")
	f.write("Documents/x/offer.txt", "offer for the testco project", time.Hour)
	f.index()
	got := f.aboutNames(a)
	if has(got, "customer:Examplecorp") || !has(got, "customer:Testco") || !has(got, "person:Person A") {
		t.Errorf("after re-extraction %v", got)
	}
}

// ---------------------------------------------------------------- offline / symlinked roots

func TestRootOffline(t *testing.T) {
	tmp := t.TempDir()
	enoent := fs.ErrNotExist
	if rootOffline(filepath.Join(tmp, "Gone"), nil) {
		t.Error("nil error")
	}
	if rootOffline(filepath.Join(tmp, "Gone"), enoent) {
		t.Error("a removed folder on a volume that is there is not offline")
	}
	if !rootOffline(filepath.Join(tmp, "NoDrive", "Projects"), enoent) {
		t.Error("parent missing too: offline")
	}
	if !rootOffline("/Volumes/StromTestDrive", enoent) || !rootOffline("/media/StromTestDrive", enoent) {
		t.Error("mount point: offline")
	}
	if !rootOffline(filepath.Join(tmp, "x"), errors.New("input/output error")) {
		t.Error("I/O error: offline")
	}
}

func TestOfflineRootKept(t *testing.T) {
	f := newFix(t)
	drive := filepath.Join(t.TempDir(), "Drive")
	root := filepath.Join(drive, "Projects")
	a := filepath.Join(root, "Examplecorp", "plan.txt")
	os.MkdirAll(filepath.Dir(a), 0o755)
	os.WriteFile(a, []byte("plan"), 0o644)
	if _, err := f.m.UpdateSettings(SettingsPatch{Roots: append(f.m.Roots(), root)}); err != nil {
		t.Fatal(err)
	}
	f.index()
	if f.gone(a) {
		t.Fatal("not indexed")
	}
	// unplugged: the drive's folder is gone with its parent
	if err := os.Rename(drive, drive+".away"); err != nil {
		t.Fatal(err)
	}
	f.m.Scan()
	f.m.rescanDir(filepath.Dir(a))
	if f.gone(a) {
		t.Error("a file on an unplugged drive was forgotten")
	}
	if off := f.m.Status().OfflineRoots; len(off) != 1 || off[0] != root {
		t.Errorf("offline roots %v", off)
	}
	// back again
	os.Rename(drive+".away", drive)
	f.m.Scan()
	if f.gone(a) || len(f.m.OfflineRoots()) != 0 {
		t.Error("after plugging in again")
	}
	// the folder itself was removed from a drive that is there: forgotten
	os.RemoveAll(root)
	f.m.Scan()
	if !f.gone(a) {
		t.Error("a removed root is still known")
	}
}

func TestSymlinkedRoot(t *testing.T) {
	f := newFix(t)
	real := filepath.Join(t.TempDir(), "RealProjects")
	os.MkdirAll(filepath.Join(real, "sub"), 0o755)
	os.WriteFile(filepath.Join(real, "sub", "a.txt"), []byte("alpha"), 0o644)
	link := filepath.Join(f.home, "Linked")
	if err := os.Symlink(real, link); err != nil {
		t.Skip("no symlinks:", err)
	}
	if _, err := f.m.UpdateSettings(SettingsPatch{Roots: append(f.m.Roots(), link)}); err != nil {
		t.Fatal(err)
	}
	f.index()
	if !f.known(filepath.Join(link, "sub", "a.txt")) {
		t.Fatal("file below a symlinked root not indexed")
	}
	if f.known(filepath.Join(real, "sub", "a.txt")) {
		t.Error("indexed under the link target's spelling")
	}
	// a watcher reports the real spelling: mapped back into the root
	rs := resolveExistingPath(real)
	if got := f.m.toRootFrame(filepath.Join(rs, "sub")); got != filepath.Join(link, "sub") {
		t.Errorf("toRootFrame = %s", got)
	}
	os.WriteFile(filepath.Join(real, "sub", "b.txt"), []byte("beta"), 0o644)
	f.m.ObserveDirs([]string{filepath.Join(rs, "sub")})
	if !f.known(filepath.Join(link, "sub", "b.txt")) {
		t.Error("change reported at the real path not picked up")
	}
}

// ---------------------------------------------------------------- bounded extraction

func zipBytes(t *testing.T, files map[string][]byte) []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, b := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		w.Write(b)
	}
	zw.Close()
	return buf.Bytes()
}

func TestZipWithinCaps(t *testing.T) {
	oldMax, oldEntries := MaxDecompressed, maxZipEntries
	defer func() { MaxDecompressed, maxZipEntries = oldMax, oldEntries }()
	MaxDecompressed = 4 << 10
	small := zipBytes(t, map[string][]byte{"word/document.xml": []byte(`<w:document><w:t>hello</w:t></w:document>`),
		"word/media/big.png": make([]byte, 64<<10)})
	zr, _ := zip.NewReader(bytes.NewReader(small), int64(len(small)))
	if err := zipWithinCaps(zr); err != nil {
		t.Errorf("small archive refused (media parts do not count): %v", err)
	}
	bomb := zipBytes(t, map[string][]byte{"word/document.xml": make([]byte, 64<<10)})
	zr, _ = zip.NewReader(bytes.NewReader(bomb), int64(len(bomb)))
	if err := zipWithinCaps(zr); !errors.Is(err, errExpandsTooMuch) {
		t.Errorf("expanding archive: %v", err)
	}
	// through the extractor: refused before anything is read
	p := filepath.Join(t.TempDir(), "bomb.docx")
	os.WriteFile(p, bomb, 0o644)
	if _, err := extractOffice(context.Background(), p, "docx"); !errors.Is(err, errExpandsTooMuch) {
		t.Errorf("extractOffice: %v", err)
	}
	maxZipEntries = 2
	many := zipBytes(t, map[string][]byte{"a.xml": nil, "b.xml": nil, "c.xml": nil})
	zr, _ = zip.NewReader(bytes.NewReader(many), int64(len(many)))
	if err := zipWithinCaps(zr); err == nil {
		t.Error("too many entries accepted")
	}
}

func TestPDFInflateBudget(t *testing.T) {
	old := MaxDecompressed
	defer func() { MaxDecompressed = old }()
	MaxDecompressed = 4 << 10
	var buf bytes.Buffer
	zw := zlib.NewWriter(&buf)
	zw.Write(make([]byte, 10<<10))
	zw.Close()
	d := &pdfDoc{}
	out, _ := d.inflateBudget(buf.Bytes())
	if len(out) != 4<<10 {
		t.Errorf("first stream %d bytes, want the budget", len(out))
	}
	if _, err := d.inflateBudget(buf.Bytes()); !errors.Is(err, errExpandsTooMuch) {
		t.Errorf("budget spent: %v", err)
	}
}

func TestGoExtractorSlots(t *testing.T) {
	// all slots held by work that has not stopped yet: a new extraction
	// waits and gives up at its own timeout instead of piling up
	for i := 0; i < cap(goExtractSlots); i++ {
		goExtractSlots <- struct{}{}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	p := filepath.Join(t.TempDir(), "a.docx")
	os.WriteFile(p, zipBytes(t, map[string][]byte{"word/document.xml": []byte("<w:t>x</w:t>")}), 0o644)
	_, err := runGoExtractor(ctx, p, "docx")
	for i := 0; i < cap(goExtractSlots); i++ {
		<-goExtractSlots
	}
	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Errorf("err = %v", err)
	}
	if _, err := runGoExtractor(context.Background(), p, "docx"); err != nil {
		t.Errorf("free slot: %v", err)
	}
}

// ---------------------------------------------------------------- store caps

func TestStoreCapsOnLoad(t *testing.T) {
	f := newFix(t)
	a := f.write("Documents/x/a.txt", "a", 0)
	f.index()
	old := t0.Add(-400 * 24 * time.Hour).UnixMilli()
	f.m.mu.Lock()
	f.m.props = append(f.m.props,
		&Proposal{ID: "p-old", Kind: PropLink, Status: StatusRejected, Created: old, Decided: old},
		&Proposal{ID: "p-new", Kind: PropLink, Status: StatusRejected, Created: t0.UnixMilli(), Decided: t0.UnixMilli()},
		&Proposal{ID: "p-open", Kind: PropLink, Status: StatusOpen, Created: old})
	f.m.rejected["s1"] = t0.Add(-3 * 365 * 24 * time.Hour).UnixMilli()
	f.m.rejected["s2"] = t0.UnixMilli() - 2
	f.m.rejected["s3"] = t0.UnixMilli() - 1
	f.m.rejected["s4"] = t0.UnixMilli()
	id := f.m.g.byPathNode(a).ID
	f.m.never["block|"+id+"|e-gone"] = true
	f.m.never["link|"+filepath.Dir(a)] = true
	f.m.dirty = true
	f.m.mu.Unlock()
	f.m.Save()
	oldMax := maxRejectedSigs
	maxRejectedSigs = 2
	defer func() { maxRejectedSigs = oldMax }()
	f.reopen()
	f.m.mu.RLock()
	defer f.m.mu.RUnlock()
	ids := map[string]bool{}
	for _, p := range f.m.props {
		ids[p.ID] = true
	}
	if ids["p-old"] || !ids["p-new"] || !ids["p-open"] {
		t.Errorf("proposals after load %v", ids)
	}
	if len(f.m.rejected) != 2 || f.m.rejected["s3"] == 0 || f.m.rejected["s4"] == 0 {
		t.Errorf("rejected %v", f.m.rejected)
	}
	if f.m.never["block|"+id+"|e-gone"] || !f.m.never["link|"+filepath.Dir(a)] {
		t.Errorf("never %v", f.m.never)
	}
}

func TestChatStoreCaps(t *testing.T) {
	dir := t.TempDir()
	c := newChatStore(dir)
	oldMax := maxChats
	maxChats = 3
	defer func() { maxChats = oldMax }()
	base := time.Now().Add(-time.Hour)
	var ids []string
	for i := 0; i < 5; i++ {
		id := fmt.Sprintf("c-20261201-%06x", i)
		ids = append(ids, id)
		p := filepath.Join(dir, id+".json")
		os.WriteFile(p, []byte(`{"id":"`+id+`"}`), 0o600)
		mt := base.Add(time.Duration(i) * time.Minute)
		os.Chtimes(p, mt, mt)
	}
	os.WriteFile(filepath.Join(dir, "notes.txt"), nil, 0o600)
	if n := c.prune(); n != 2 {
		t.Errorf("removed %d, want 2", n)
	}
	for i, id := range ids {
		_, err := os.Stat(filepath.Join(dir, id+".json"))
		if (i < 2) != (err != nil) {
			t.Errorf("%s: kept=%v", id, err == nil)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "notes.txt")); err != nil {
		t.Error("an unrelated file was removed")
	}
	// turns: the oldest question/answer pairs go
	oldTurns := maxChatTurns
	maxChatTurns = 4
	defer func() { maxChatTurns = oldTurns }()
	cv := &Conversation{}
	for i := 0; i < 7; i++ {
		cv.Turns = append(cv.Turns, Turn{Text: fmt.Sprint(i)})
	}
	capTurns(cv)
	if len(cv.Turns) != 3 || cv.Turns[0].Text != "4" {
		t.Errorf("turns %+v", cv.Turns)
	}
}

// ---------------------------------------------------------------- passages

func TestOrphanPassageSweep(t *testing.T) {
	f := newFix(t)
	a := f.write("Documents/x/a.txt", "alpha passage text about the payroll kickoff", 0)
	f.index()
	f.m.IndexPassagesNow(context.Background())
	ps := f.m.passages()
	ps.mu.RLock()
	meta := ps.files[a]
	ps.mu.RUnlock()
	if meta == nil {
		t.Fatal("no passages for a")
	}
	dir := filepath.Join(ps.dir, "files")
	old := time.Now().Add(-2 * time.Hour)
	mk := func(name string, mt time.Time) string {
		p := filepath.Join(dir, name)
		os.WriteFile(p, []byte("x"), 0o600)
		os.Chtimes(p, mt, mt)
		return p
	}
	orphan := mk("0123456789abcdef.gob.gz", old)
	fresh := mk("fedcba9876543210.gob.gz", time.Now())
	tmp := mk(".0123456789abcdef.gob.gz.tmp42", old)
	known := filepath.Join(dir, meta.Key+".gob.gz")
	os.Chtimes(known, old, old)
	if n := f.m.sweepOrphanPassages(true); n != 2 {
		t.Errorf("removed %d, want 2", n)
	}
	for p, want := range map[string]bool{orphan: false, tmp: false, fresh: true, known: true} {
		if _, err := os.Stat(p); (err == nil) != want {
			t.Errorf("%s: exists=%v, want %v", filepath.Base(p), err == nil, want)
		}
	}
	// at most every orphanSweepEvery unless forced
	mk("00000000000000aa.gob.gz", old)
	if n := f.m.sweepOrphanPassages(false); n != 0 {
		t.Errorf("unforced sweep right after one removed %d", n)
	}
}

func TestReconcilePassagesDecidesOnTheRealFile(t *testing.T) {
	f := newFix(t)
	private := filepath.Join(f.docs, "Private")
	fm := &flakyModels{off: private}
	f.m.SetModels(fm)
	secret := f.write("Documents/Private/secret.txt", "secret salary text", 0)
	plain := f.write("Documents/Work/plain.txt", "plain text", 0)
	work := filepath.Join(f.docs, "Work")
	link := filepath.Join(work, "alias.txt")
	if err := os.Symlink(secret, link); err != nil {
		t.Skip("no symlinks:", err)
	}
	aliasDir := filepath.Join(work, "AliasDir")
	os.Symlink(private, aliasDir)
	ra := f.m.newRealAllower()
	if !ra.allowed(plain) || ra.allowed(secret) || ra.allowed(link) || ra.allowed(filepath.Join(aliasDir, "secret.txt")) {
		t.Errorf("realAllower plain=%v secret=%v link=%v dir=%v", ra.allowed(plain), ra.allowed(secret), ra.allowed(link),
			ra.allowed(filepath.Join(aliasDir, "secret.txt")))
	}
	// a passage entry stored for the link (e.g. on demand) is dropped
	f.index()
	ps := f.m.passages()
	ps.mu.Lock()
	ps.files[link] = &PassageFileMeta{Path: link, Key: passageKey(link)}
	ps.mu.Unlock()
	f.m.ReconcilePassages()
	ps.mu.RLock()
	_, kept := ps.files[link]
	ps.mu.RUnlock()
	if kept {
		t.Error("passages of a link into an Off folder kept")
	}
}

// ---------------------------------------------------------------- years

func TestBareYears(t *testing.T) {
	for s, want := range map[string]bool{"2024": true, "1987": true, " 2024 ": true, "1800": false, "20245": false, "PYCH": false, "2O24": false} {
		if isBareYear(s) != want {
			t.Errorf("isBareYear(%q) = %v", s, !want)
		}
	}
	g := newGraph()
	if e := g.ensureEntity(TypeTopic, "2024", "llm", t0.UnixMilli()); e == nil || e.Type != TypeYear {
		t.Errorf("bare year as topic: %+v", e)
	}
	f := newFix(t)
	if _, err := f.m.UpdateSettings(SettingsPatch{CustomerRoots: []string{"~/Documents/Customers"}}); err != nil {
		t.Fatal(err)
	}
	fm := &flakyModels{entity: "2025"}
	f.m.SetModels(fm)
	a := f.write("Documents/Customers/2024/report.txt", "yearly report", 0)
	f.index()
	got := f.aboutNames(a)
	if has(got, "customer:2024") || has(got, "customer:2025") {
		t.Errorf("a year became a customer: %v", got)
	}
	// a proposal for a new entity that is a year is refused
	_, err := f.m.AddProposals([]Proposal{{Kind: PropEntity, Targets: []string{a}, Entity: &EntityRef{Name: "2023", Type: TypeTopic}}}, "agent")
	if err == nil || !strings.Contains(err.Error(), "year") {
		t.Errorf("year entity proposal: %v", err)
	}
}

// ---------------------------------------------------------------- read gate

func TestVerifyUsesReadGate(t *testing.T) {
	// m_verify opens through openRegular: a FIFO is refused, not waited on
	dir := t.TempDir()
	p := filepath.Join(dir, "fifo")
	if err := syscall.Mkfifo(p, 0o600); err != nil {
		t.Skip("no FIFOs:", err)
	}
	done := make(chan error, 1)
	go func() {
		f, err := openRegular(p)
		if f != nil {
			f.Close()
		}
		if err == nil {
			_, err = hashRegular(p, 0)
		}
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Error("FIFO opened")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("openRegular blocked on a FIFO")
	}
}
