package fsapi

import (
	"crypto/sha256"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"strom/internal/platform"
)

// finderLikePlatform behaves like Finder: it moves the item into a trash
// folder and reports where it went. fail makes every trash call fail.
type finderLikePlatform struct {
	platform.Test
	fail bool
}

func (p *finderLikePlatform) TrashEx(path string) (platform.TrashResult, error) {
	if p.fail {
		return platform.TrashResult{}, errors.New("Finder is busy")
	}
	return p.Test.TrashEx(path)
}
func (p *finderLikePlatform) Trash(path string) (string, error) {
	r, err := p.TrashEx(path)
	return r.Target, err
}

func newFFixture(t *testing.T, fail bool) (*fixture, *finderLikePlatform) {
	t.Helper()
	root, trash := t.TempDir(), t.TempDir()
	p := &finderLikePlatform{Test: *platform.NewTest(nil), fail: fail}
	p.Dir = trash
	f := &fixture{t: t, root: root, trash: trash, api: New(Options{Platform: p, Home: root, ConfigDir: t.TempDir()})}
	t.Cleanup(f.api.Close)
	return f, p
}

func noTemps(t *testing.T, dir string) {
	t.Helper()
	des, _ := os.ReadDir(dir)
	for _, de := range des {
		if strings.HasPrefix(de.Name(), ".strom-tmp-") {
			t.Errorf("temp name left behind: %s", de.Name())
		}
	}
}

// A-02: when moving the old target to the Trash fails, the old file stays.
func TestFReplaceKeepsOldWhenTrashFails(t *testing.T) {
	f, p := newFFixture(t, true)
	src := f.write("src/a.txt", "NEW")
	f.write("dest/a.txt", "OLD")
	dest := filepath.Join(f.root, "dest")
	v := f.runJob(map[string]any{"kind": "copy", "sources": []string{src}, "dest": dest, "conflict": "replace"})
	if len(v.Results) != 1 || v.Results[0].Error == "" {
		t.Fatalf("expected an error result: %+v", v)
	}
	if got := readFile(t, filepath.Join(dest, "a.txt")); got != "OLD" {
		t.Fatalf("old target destroyed: %q", got)
	}
	noTemps(t, dest)
	// and a move-replace restores the source
	p.fail = true
	v = f.runJob(map[string]any{"kind": "move", "sources": []string{src}, "dest": dest, "conflict": "replace"})
	if got := readFile(t, src); got != "NEW" {
		t.Fatalf("source lost: %q", got)
	}
	if got := readFile(t, filepath.Join(dest, "a.txt")); got != "OLD" {
		t.Fatalf("old target destroyed by move: %q", got)
	}
	noTemps(t, dest)
}

// A-02: the new content cannot be written (source vanishes): old stays.
func TestFReplaceKeepsOldWhenCopyFails(t *testing.T) {
	f, _ := newFFixture(t, false)
	target := f.write("dest/a.txt", "OLD")
	_, err := f.api.replaceInto(filepath.Join(f.root, "missing.txt"), target, false, nil)
	if err == nil {
		t.Fatal("expected an error")
	}
	if readFile(t, target) != "OLD" {
		t.Fatal("old target destroyed")
	}
	noTemps(t, filepath.Dir(target))
	des, _ := os.ReadDir(f.trash)
	if len(des) != 0 {
		t.Fatalf("old target was trashed although the copy failed: %v", des)
	}
}

// A-02 + A-03: a replace trashes the old file only after the new one is
// complete, journals it with its Trash location, and undo puts it back.
func TestFReplaceJournalsRestorableTrash(t *testing.T) {
	f, _ := newFFixture(t, false)
	src := f.write("src/a.txt", "NEW")
	target := f.write("dest/a.txt", "OLD")
	v := f.runJob(map[string]any{"kind": "copy", "sources": []string{src}, "dest": filepath.Dir(target), "conflict": "replace"})
	if v.Results[0].Error != "" || readFile(t, target) != "NEW" {
		t.Fatalf("replace: %+v", v)
	}
	noTemps(t, filepath.Dir(target))
	var u undoListResp
	f.get("/api/undo", nil, &u)
	if len(u.Items) == 0 {
		t.Fatal("no undo entry")
	}
	var ur undoToResp
	if c := f.post("/api/undo", map[string]any{"id": u.Items[0].ID}, &ur); c != 200 {
		t.Fatalf("undo %d %+v", c, ur)
	}
	if readFile(t, target) != "OLD" {
		t.Fatal("undo did not put the replaced file back")
	}
}

// A-03: Move to Trash through a Finder-like platform records an undo entry.
func TestFTrashThroughFinderIsUndoable(t *testing.T) {
	f, _ := newFFixture(t, false)
	p := f.write("a.txt", "keep me")
	var r opResp
	f.post("/api/trash", map[string]any{"paths": []string{p}}, &r)
	if len(r.Results) != 1 || r.Results[0].Error != "" || exists(p) {
		t.Fatalf("%+v", r)
	}
	var u undoListResp
	f.get("/api/undo", nil, &u)
	if len(u.Items) != 1 || !strings.HasPrefix(u.Items[0].Label, "Move to Trash") {
		t.Fatalf("undo list %+v", u)
	}
	var ur undoToResp
	f.post("/api/undo", map[string]any{"id": u.Items[0].ID}, &ur)
	if readFile(t, p) != "keep me" {
		t.Fatalf("not restored: %+v", ur)
	}
}

// A-05: the reviewer's case. Plan "copy f.txt left to right", then somebody
// creates a newer R/f.txt; running the stale plan must not overwrite it.
func TestFSyncStalePlanDoesNotOverwriteNewerDestination(t *testing.T) {
	f := newFixture(t)
	left, right := f.mkdir("L"), f.mkdir("R")
	old := time.Now().Add(-time.Hour)
	lp := f.write("L/f.txt", "from-left")
	os.Chtimes(lp, old, old)
	var plan syncPlanResp
	f.post("/api/sync/plan", map[string]any{"left": left, "right": right, "mode": "update"}, &plan)
	if len(plan.Items) != 1 || plan.Items[0].Op != syncCopyRight {
		t.Fatalf("plan %+v", plan)
	}
	f.write("R/f.txt", "PRECIOUS-NEW") // created after the plan
	var st jobStart
	f.post("/api/sync/run", map[string]any{"left": left, "right": right,
		"items": []map[string]string{{"rel": "f.txt", "op": syncCopyRight}}}, &st)
	v := f.waitJob(st.ID, finished)
	if got := readFile(t, filepath.Join(right, "f.txt")); got != "PRECIOUS-NEW" {
		t.Fatalf("a newer destination was overwritten: %q", got)
	}
	if len(v.Results) != 1 || !v.Results[0].Skipped || !strings.Contains(v.Results[0].Warning, "changed since the plan") {
		t.Fatalf("conflict not reported: %+v", v.Results)
	}
	des, _ := os.ReadDir(f.trash)
	if len(des) != 0 {
		t.Fatalf("something was trashed: %v", des)
	}
}

// A-05: a delete is skipped when the target was edited after the plan; an
// unchanged plan still runs.
func TestFSyncStaleDeleteSkipped(t *testing.T) {
	f := newFixture(t)
	left, right := f.mkdir("L"), f.mkdir("R")
	rp := f.write("R/extra.txt", "v1")
	var plan syncPlanResp
	f.post("/api/sync/plan", map[string]any{"left": left, "right": right, "mode": "mirror", "deleteExtra": true}, &plan)
	if len(plan.Items) != 1 || plan.Items[0].Op != syncDeleteRight {
		t.Fatalf("plan %+v", plan)
	}
	if err := os.WriteFile(rp, []byte("v2 edited later"), 0o644); err != nil {
		t.Fatal(err)
	}
	var st jobStart
	f.post("/api/sync/run", map[string]any{"left": left, "right": right,
		"items": []map[string]string{{"rel": "extra.txt", "op": syncDeleteRight}}}, &st)
	v := f.waitJob(st.ID, finished)
	if !exists(rp) || len(v.Results) != 1 || !v.Results[0].Skipped {
		t.Fatalf("edited file deleted: %+v", v.Results)
	}
}

// A-07 through the API: a rename never overwrites.
func TestFRenameNeverOverwrites(t *testing.T) {
	f := newFixture(t)
	a := f.write("a.txt", "A")
	f.write("b.txt", "B")
	if _, err := renameItem(a, "b.txt"); err == nil {
		t.Fatal("rename onto an existing name succeeded")
	}
	if readFile(t, filepath.Join(f.root, "b.txt")) != "B" {
		t.Fatal("overwritten")
	}
}

// A-08: nothing from a .savedSearch can become an mdfind option.
func TestFSavedSearchOptionInjection(t *testing.T) {
	mk := func(query, scope string) []byte {
		return []byte(`<plist version="1.0"><dict><key>RawQuery</key><string>` + query + `</string>` +
			`<key>SearchCriteria</key><dict><key>FXScopeArrayOfPaths</key><array><string>` + scope + `</string></array></dict></dict></plist>`)
	}
	for _, q := range []string{"-live", " -0", "-onlyin /", "-attr x"} {
		if _, err := parseSavedSearch(mk(q, "/tmp"), "/h"); err == nil {
			t.Errorf("query %q accepted", q)
		}
	}
	if _, err := parseSavedSearch(mk("kMDItemFSName == \"a\"", "/tmp"), "/h"); err != nil {
		t.Errorf("normal query refused: %v", err)
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "f.txt")
	os.WriteFile(file, nil, 0o644)
	got, err := existingScopes([]string{"-onlyin", "relative", filepath.Join(dir, "gone"), file, dir})
	if err != nil || len(got) != 1 || got[0] != dir {
		t.Errorf("scopes %v %v", got, err)
	}
	if _, err := existingScopes([]string{"-live"}); err == nil {
		t.Error("option-like scope accepted")
	}
}

// A-11: a call that never returns gives up with a clear error, and the
// volume is remembered as stalled.
func TestFRunBoundedGivesUp(t *testing.T) {
	block := make(chan struct{})
	t.Cleanup(func() { close(block) })
	start := time.Now()
	_, err := runBounded(t.Context(), 50*time.Millisecond, func() (int, error) { <-block; return 1, nil })
	if err != errVolumeStalled {
		t.Fatalf("got %v", err)
	}
	if time.Since(start) > 5*time.Second {
		t.Fatal("did not give up")
	}
	if v, err := runBounded(t.Context(), time.Second, func() (int, error) { return 7, nil }); v != 7 || err != nil {
		t.Fatalf("%v %v", v, err)
	}
}

func TestFStalledVolumeFailsFast(t *testing.T) {
	f := newFixture(t)
	old := volumesRoot
	volumesRoot = f.mkdir("Volumes")
	t.Cleanup(func() { volumesRoot = old })
	share := filepath.Join(volumesRoot, "NAS")
	f.api.markStalled(filepath.Join(share, "deep", "dir"))
	if !f.api.isStalled(share) || f.api.isStalled(filepath.Join(volumesRoot, "Other")) {
		t.Fatal("stall memory wrong")
	}
	var e struct {
		Error string `json:"error"`
	}
	os.MkdirAll(share, 0o755)
	if c := f.get("/api/list", url.Values{"path": {share}}, &e); c != http.StatusGatewayTimeout || !strings.Contains(e.Error, "isn't responding") {
		t.Fatalf("%d %+v", c, e)
	}
}

// G1-10: response security headers.
func TestFSecurityHeaders(t *testing.T) {
	h := Guard("tok", 1234, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	req := httptest.NewRequest(http.MethodGet, "/api/ping", nil)
	req.Host = "127.0.0.1:1234"
	req.Header.Set("X-Strom-Token", "tok")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	csp := rec.Header().Get("Content-Security-Policy")
	for _, want := range []string{"base-uri 'none'", "form-action 'none'", "object-src 'none'", "frame-ancestors 'none'"} {
		if !strings.Contains(csp, want) {
			t.Errorf("CSP %q lacks %q", csp, want)
		}
	}
	if rec.Header().Get("Cross-Origin-Opener-Policy") != "same-origin" || rec.Header().Get("Cross-Origin-Resource-Policy") != "same-origin" {
		t.Errorf("COOP/CORP missing: %v", rec.Header())
	}
	if !strings.Contains(UICSPHardening, "base-uri 'none'") {
		t.Error("UICSPHardening")
	}
}

// A-01: cloud-only files are never read by background features.
func TestFCloudOnlyNeverRead(t *testing.T) {
	f := newFixture(t)
	old := cloudStatFlags
	t.Cleanup(func() { cloudStatFlags = old })
	cloudStatFlags = func(fi os.FileInfo) uint32 {
		if strings.HasPrefix(fi.Name(), "cloud") {
			return sfDataless
		}
		return 0
	}
	f.write("d/cloud1.txt", "same content")
	f.write("d/cloud2.txt", "same content")
	f.write("d/local1.txt", "other content")
	f.write("d/local2.txt", "other content")
	var dr struct {
		Groups       []dupGroup `json:"groups"`
		SkippedCloud int        `json:"skippedCloud"`
	}
	f.post("/api/duplicates", map[string]any{"path": filepath.Join(f.root, "d")}, &dr)
	if dr.SkippedCloud != 2 || len(dr.Groups) != 1 {
		t.Fatalf("duplicates: %+v", dr)
	}
	var tr textResp
	if c := f.get("/api/text", url.Values{"path": {filepath.Join(f.root, "d", "cloud1.txt")}}, &tr); c != 200 || !tr.CloudOnly || tr.Text != "" {
		t.Fatalf("text: %d %+v", c, tr)
	}
	if c := f.get("/api/thumb", url.Values{"path": {filepath.Join(f.root, "d", "cloud1.txt")}}, nil); c == 200 {
		t.Fatalf("thumb read a cloud file: %d", c)
	}
	if _, err := toolsHashFile(t.Context(), filepath.Join(f.root, "d", "cloud1.txt"), sha256.New); err != errCloudOnly {
		t.Fatalf("hash: %v", err)
	}
	if m := readLocalMeta(filepath.Join(f.root, "d", "cloud1.txt")); m != (metaData{}) {
		t.Fatalf("meta: %+v", m)
	}
}
