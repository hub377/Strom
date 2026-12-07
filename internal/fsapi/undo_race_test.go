package fsapi

import (
	"reflect"
	"strings"
	"testing"
)

// The Undo History panel confirms "Undo N steps?" for the list it shows.
// A job finishing or a folder rule firing while the dialog is open adds a
// newer entry; that entry must not be undone along with the N the user
// confirmed. The page sends the newest id it showed ("top").

func TestUndoToRefusesWhenANewerStepArrivedAfterTheList(t *testing.T) {
	f := newFixture(t)
	var ran []string
	rec := func(label, source string) {
		f.api.RecordUndoEx(label, source, nil, func() error { ran = append(ran, label); return nil })
	}
	rec("rename a", UndoSourceUser)
	rec("rename b", UndoSourceUser)
	rec("rename c", UndoSourceUser)
	var list undoListResp
	f.get("/api/undo", nil, &list)
	top, oldest := list.Items[0].ID, list.Items[len(list.Items)-1].ID // the dialog says "Undo 3 steps?"
	rec("Rule “Downloads”: “x.pdf”", UndoSourceRule)                  // fires while the dialog is open
	var r undoToResp
	c := f.post("/api/undo", map[string]any{"id": oldest, "top": top}, &r)
	if c != 409 || r.OK || len(r.Undone) != 0 || len(ran) != 0 {
		t.Fatalf("undo-to after a newer step arrived: %d %+v ran=%v", c, r, ran)
	}
	if !strings.Contains(r.Error, "changed") {
		t.Errorf("error text: %q", r.Error)
	}
	f.get("/api/undo", nil, &list)
	if len(list.Items) != 4 {
		t.Fatalf("the journal changed: %d entries", len(list.Items))
	}
	// with the list shown again, the same request works
	top = list.Items[0].ID
	if c := f.post("/api/undo", map[string]any{"id": oldest, "top": top}, &r); c != 200 || len(r.Undone) != 4 {
		t.Fatalf("undo-to with the current list: %d %+v", c, r)
	}
}

func TestUndoToNeverUndoesAStepRecordedWhileItRuns(t *testing.T) {
	f := newFixture(t)
	var ran []string
	f.api.RecordUndo("a", func() error { ran = append(ran, "a"); return nil })
	f.api.RecordUndo("b", func() error {
		ran = append(ran, "b")
		// a rule fires while the undo runs
		f.api.RecordUndoEx("rule", UndoSourceRule, nil, func() error { ran = append(ran, "rule"); return nil })
		return nil
	})
	var list undoListResp
	f.get("/api/undo", nil, &list)
	var r undoToResp
	c := f.post("/api/undo", map[string]any{"id": list.Items[1].ID}, &r)
	if c != 409 || !reflect.DeepEqual(r.Undone, []string{"b"}) || !reflect.DeepEqual(ran, []string{"b"}) {
		t.Fatalf("undo-to with a step recorded meanwhile: %d %+v ran=%v", c, r, ran)
	}
	f.get("/api/undo", nil, &list)
	if len(list.Items) != 2 || list.Items[0].Label != "rule" || list.Items[1].Label != "a" {
		t.Fatalf("journal: %+v", list.Items)
	}
}

func TestPlainUndoWithTopRefusesANewerStep(t *testing.T) {
	f := newFixture(t)
	var ran []string
	f.api.RecordUndo("rename", func() error { ran = append(ran, "rename"); return nil })
	var list undoListResp
	f.get("/api/undo", nil, &list)
	top := list.Items[0].ID
	f.api.RecordUndoEx("rule", UndoSourceRule, nil, func() error { ran = append(ran, "rule"); return nil })
	var r map[string]any
	if c := f.post("/api/undo", map[string]any{"top": top}, &r); c != 409 || len(ran) != 0 {
		t.Fatalf("plain undo with an old top: %d %v ran=%v", c, r, ran)
	}
	// without "top": the newest entry, as documented
	if c := f.post("/api/undo", map[string]any{}, &r); c != 200 || r["label"] != "rule" {
		t.Fatalf("plain undo: %d %v", c, r)
	}
}
