package fsapi

import (
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"
)

// On a volume that ignores case (the default APFS, HFS+, exFAT),
// "Report.pdf" and "report.pdf" are one item. After a case-only rename on
// the left, mirror sync with "delete extra items" planned a copy of
// Report.pdf and a delete of report.pdf: the copy was skipped (its target
// "existed") and the delete moved the backup's only copy to the Trash.

// caseSyncTree makes L and R on a case-insensitive file system, each with
// report.pdf (same content and date) and photos/a.jpg, then renames both
// on the left to Report.pdf and Photos as the user would in Finder.
func caseSyncTree(t *testing.T) (left, right string) {
	t.Helper()
	ci := caseInsensitiveDir(t)
	left, right = filepath.Join(ci, "L"), filepath.Join(ci, "R")
	old := time.Now().Add(-time.Hour)
	for _, side := range []string{left, right} {
		for rel, body := range map[string]string{"report.pdf": "REPORT", "photos/a.jpg": "JPG"} {
			p := filepath.Join(side, rel)
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
			os.Chtimes(p, old, old)
		}
	}
	for from, to := range map[string]string{"report.pdf": "Report.pdf", "photos": "Photos"} {
		if err := os.Rename(filepath.Join(left, from), filepath.Join(left, to)); err != nil {
			t.Fatal(err)
		}
	}
	return left, right
}

func dirNames(dir string) []string {
	ents, _ := os.ReadDir(dir)
	var out []string
	for _, e := range ents {
		out = append(out, e.Name())
	}
	sort.Strings(out)
	return out
}

// assertBackupKept checks that the right side still holds both items.
func assertBackupKept(t *testing.T, right string) {
	t.Helper()
	for rel, want := range map[string]string{"report.pdf": "REPORT", "photos/a.jpg": "JPG"} {
		// the volume ignores case: either spelling reads the item
		if b, err := os.ReadFile(filepath.Join(right, rel)); err != nil || string(b) != want {
			t.Fatalf("the backup lost %s (right now holds %v): %q %v", rel, dirNames(right), b, err)
		}
	}
}

func TestSyncMirrorAfterACaseOnlyRenameKeepsTheBackup(t *testing.T) {
	left, right := caseSyncTree(t)
	f := newFixture(t)
	var plan syncPlanResp
	if c := f.post("/api/sync/plan", map[string]any{"left": left, "right": right, "mode": "mirror", "deleteExtra": true}, &plan); c != 200 {
		t.Fatalf("plan: %d %+v", c, plan)
	}
	items := []map[string]string{}
	for _, it := range plan.Items {
		if it.Op == syncDeleteRight {
			t.Errorf("plan deletes %q, which this volume treats as the same item as a name on the left", it.Rel)
		}
		items = append(items, map[string]string{"rel": it.Rel, "op": it.Op})
	}
	if len(items) > 0 {
		var st jobStart
		if c := f.post("/api/sync/run", map[string]any{"left": left, "right": right, "items": items}, &st); c != 202 {
			t.Fatalf("run: %d %+v", c, st)
		}
		f.waitJob(st.ID, finished)
	}
	assertBackupKept(t, right)
	// Compare Folders shows one row per item, not one only-left and one
	// only-right row
	var cmp struct {
		Items []cmpItem `json:"items"`
	}
	f.post("/api/compare", map[string]any{"left": left, "right": right}, &cmp)
	for _, it := range cmp.Items {
		if it.Status == "only-left" || it.Status == "only-right" {
			t.Errorf("compare: %s is %s", it.Rel, it.Status)
		}
	}
}

func TestSyncMirrorAfterACaseOnlyRenameCopiesNewerContent(t *testing.T) {
	left, right := caseSyncTree(t)
	if err := os.WriteFile(filepath.Join(left, "Report.pdf"), []byte("REPORT v2"), 0o644); err != nil {
		t.Fatal(err)
	}
	f := newFixture(t)
	var plan syncPlanResp
	f.post("/api/sync/plan", map[string]any{"left": left, "right": right, "mode": "mirror", "deleteExtra": true}, &plan)
	if len(plan.Items) != 1 || plan.Items[0].Op != syncCopyRight {
		t.Fatalf("plan: %+v", plan.Items)
	}
	var st jobStart
	f.post("/api/sync/run", map[string]any{"left": left, "right": right,
		"items": []map[string]string{{"rel": plan.Items[0].Rel, "op": syncCopyRight}}}, &st)
	if v := f.waitJob(st.ID, finished); v.State != jobDone || v.Results[0].Skipped || v.Results[0].Error != "" {
		t.Fatalf("job: %+v", v)
	}
	if b, _ := os.ReadFile(filepath.Join(right, "report.pdf")); string(b) != "REPORT v2" {
		t.Fatalf("right: %q", b)
	}
}

// With no plan on record (engine restarted, or a client sending its own
// steps), the copy replaced report.pdf by Report.pdf and the delete of
// report.pdf then trashed that fresh copy.
func TestSyncRunNeverDeletesWhatItCopiedUnderAnotherCase(t *testing.T) {
	left, right := caseSyncTree(t)
	if err := os.WriteFile(filepath.Join(left, "Report.pdf"), []byte("REPORT"), 0o644); err != nil {
		t.Fatal(err)
	}
	f := newFixture(t)
	var st jobStart
	if c := f.post("/api/sync/run", map[string]any{"left": left, "right": right, "items": []map[string]string{
		{"rel": "Photos", "op": syncCopyRight}, {"rel": "Report.pdf", "op": syncCopyRight},
		{"rel": "photos", "op": syncDeleteRight}, {"rel": "report.pdf", "op": syncDeleteRight},
	}}, &st); c != 202 {
		t.Fatalf("run: %d %+v", c, st)
	}
	v := f.waitJob(st.ID, finished)
	assertBackupKept(t, right)
	for _, r := range v.Results[2:] {
		if !r.Skipped || r.Warning == "" {
			t.Errorf("delete step not skipped: %+v", r)
		}
	}
}

// Only the left side ignores case: its "Report.pdf" is what the right side
// lists as "report.pdf", so the rows pair under the right side's name.
func TestCompareTwinsWhenOnlyTheLeftIgnoresCase(t *testing.T) {
	left := filepath.Join(caseInsensitiveDir(t), "L")
	right := filepath.Join(t.TempDir(), "R")
	if foldsCase(filepath.Dir(right)) {
		t.Skip("the temp folder ignores case too")
	}
	old := time.Now().Add(-time.Hour)
	for p, body := range map[string]string{filepath.Join(left, "Report.pdf"): "R", filepath.Join(right, "report.pdf"): "R"} {
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(body), 0o644)
		os.Chtimes(p, old, old)
	}
	items, _ := compareDirs(t.Context(), left, right, true, true, false, cmpBudget)
	if len(items) != 1 || items[0].Rel != "report.pdf" || items[0].Status != "same" ||
		items[0].Left == nil || items[0].Left.Name != "Report.pdf" || items[0].Right == nil || items[0].Right.Name != "report.pdf" {
		t.Fatalf("compare: %+v", items)
	}
}

// A replace writes under the spelling the destination folder lists, not
// the plan's spelling from the other side: sync never renames, and undo
// puts the old item back under the name it had. Before, the right side
// took the left's spelling when the content differed, but kept its own
// when the content was equal or only the left ignored case.
func TestSyncReplaceKeepsTheDestinationSpelling(t *testing.T) {
	left, right := caseSyncTree(t)
	if err := os.WriteFile(filepath.Join(left, "Report.pdf"), []byte("REPORT v2"), 0o644); err != nil {
		t.Fatal(err)
	}
	f := newFixture(t)
	var plan syncPlanResp
	if c := f.post("/api/sync/plan", map[string]any{"left": left, "right": right, "mode": "mirror", "deleteExtra": true}, &plan); c != 200 {
		t.Fatalf("plan: %d %+v", c, plan)
	}
	items := []map[string]string{}
	for _, it := range plan.Items {
		items = append(items, map[string]string{"rel": it.Rel, "op": it.Op})
	}
	var st jobStart
	if c := f.post("/api/sync/run", map[string]any{"left": left, "right": right, "items": items}, &st); c != 202 {
		t.Fatalf("run: %d %+v", c, st)
	}
	v := f.waitJob(st.ID, finished)
	for _, r := range v.Results {
		if r.Error != "" || r.Skipped {
			t.Errorf("step: %+v", r)
		}
		if r.Target != "" && filepath.Dir(r.Target) == right && filepath.Base(r.Target) != "report.pdf" {
			t.Errorf("result names %q, not the item's own spelling", r.Target)
		}
	}
	if got := dirNames(right); len(got) != 2 || got[0] != "photos" || got[1] != "report.pdf" {
		t.Fatalf("right side after the sync: %v", got)
	}
	if b, _ := os.ReadFile(filepath.Join(right, "report.pdf")); string(b) != "REPORT v2" {
		t.Fatalf("right: %q", b)
	}
	if c := f.post("/api/undo", map[string]any{}, nil); c != 200 {
		t.Fatalf("undo: %d", c)
	}
	if got := dirNames(right); len(got) != 2 || got[0] != "photos" || got[1] != "report.pdf" {
		t.Fatalf("right side after undo: %v", got)
	}
	if b, _ := os.ReadFile(filepath.Join(right, "report.pdf")); string(b) != "REPORT" {
		t.Fatalf("right after undo: %q", b)
	}
}

// Only the left side ignores case and the right side's report.pdf is
// newer: a two-way sync updates the left's Report.pdf under its own name.
func TestSyncTwoWayKeepsTheLeftSpellingWhenOnlyTheLeftIgnoresCase(t *testing.T) {
	left := filepath.Join(caseInsensitiveDir(t), "L")
	right := filepath.Join(t.TempDir(), "R")
	if foldsCase(filepath.Dir(right)) {
		t.Skip("the temp folder ignores case too")
	}
	for p, age := range map[string]time.Duration{filepath.Join(left, "Report.pdf"): 2 * time.Hour, filepath.Join(right, "report.pdf"): time.Hour} {
		os.MkdirAll(filepath.Dir(p), 0o755)
		body := "OLD"
		if age == time.Hour {
			body = "NEW"
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		at := time.Now().Add(-age)
		os.Chtimes(p, at, at)
	}
	f := newFixture(t)
	var plan syncPlanResp
	f.post("/api/sync/plan", map[string]any{"left": left, "right": right, "mode": "two-way"}, &plan)
	items := []map[string]string{}
	for _, it := range plan.Items {
		items = append(items, map[string]string{"rel": it.Rel, "op": it.Op})
	}
	var st jobStart
	if c := f.post("/api/sync/run", map[string]any{"left": left, "right": right, "items": items}, &st); c != 202 {
		t.Fatalf("run: %d %+v (plan %+v)", c, st, plan.Items)
	}
	f.waitJob(st.ID, finished)
	if got := dirNames(left); len(got) != 1 || got[0] != "Report.pdf" {
		t.Fatalf("left side after the sync: %v (plan %+v)", got, plan.Items)
	}
	if b, _ := os.ReadFile(filepath.Join(left, "Report.pdf")); string(b) != "NEW" {
		t.Fatalf("left: %q", b)
	}
	if got := dirNames(right); len(got) != 1 || got[0] != "report.pdf" {
		t.Fatalf("right side after the sync: %v", got)
	}
}
