package mind

import (
	"context"
	"strings"
	"sync"
	"testing"
)

// countModels counts embeddings and refuses a path set to Off.
type countModels struct {
	mu     sync.Mutex
	embeds int
	off    string
}

func (x *countModels) Embed(_ context.Context, _ string, texts []string) ([][]float32, string, error) {
	x.mu.Lock()
	x.embeds++
	x.mu.Unlock()
	out := make([][]float32, len(texts))
	for i, t := range texts {
		out[i] = LexicalVector(t)
	}
	return out, LexicalModelID, nil
}

func (x *countModels) ExtractJSON(context.Context, string, string, string, string, map[string]any, any) error {
	return ErrNoModel
}

func (x *countModels) Allowed(p string) (bool, bool) {
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.off == "" || !within(p, x.off), false
}

func (x *countModels) n() int { x.mu.Lock(); defer x.mu.Unlock(); return x.embeds }

// Search by meaning and Find Similar never ask a model (search as you type
// must not wait for one, and a build without models has none), drop files
// whose level is Off and show a scoped client only its files.
func TestMeaningModelFreeAndPrivate(t *testing.T) {
	f := newFix(t)
	alpha := f.write("Documents/Alpha/Alpha budget.txt", "budget of project alpha for the harbour", 0)
	plan := f.write("Documents/Alpha/Alpha plan.txt", "plan of project alpha for the harbour", 0)
	secret := f.write("Documents/Secret/Alpha harbour notes.txt", "project alpha harbour notes", 0)
	f.write("Documents/Other/Recipes.txt", "bread and soup", 0)
	f.index()
	cm := &countModels{}
	f.m.SetModels(cm)
	before := cm.n()

	res, err := f.m.SearchMeaning("alpha harbour", MeaningOptions{})
	if err != nil || len(res.Results) < 3 {
		t.Fatalf("search %v %+v", err, res)
	}
	for _, r := range res.Results {
		if strings.Contains(r.Name, "Recipes") || !strings.Contains(r.Why, "“alpha”") {
			t.Errorf("result %+v", r)
		}
	}
	sim, err := f.m.Similar(alpha, 0)
	if err != nil || len(sim.Results) == 0 || sim.Results[0].Path != plan || !strings.Contains(sim.Results[0].Why, "shares") {
		t.Fatalf("similar %v %+v", err, sim)
	}
	if cm.n() != before {
		t.Errorf("a model was asked %d times", cm.n()-before)
	}

	// Off: gone from both, and the Off file itself is unknown to Similar
	cm.mu.Lock()
	cm.off = f.docs + "/Secret"
	cm.mu.Unlock()
	res, _ = f.m.SearchMeaning("alpha harbour", MeaningOptions{})
	sim, _ = f.m.Similar(alpha, 0)
	for _, r := range append(res.Results, sim.Results...) {
		if r.Path == secret {
			t.Errorf("Off file listed: %+v", r)
		}
	}
	if _, err := f.m.Similar(secret, 0); err != ErrNotFound {
		t.Errorf("Similar of an Off file: %v", err)
	}

	// a scoped client: only its files, no cluster names, no engine ids
	vis := Visible(func(p string) bool { return within(p, f.docs+"/Alpha") })
	res, _ = f.m.SearchMeaning("alpha", MeaningOptions{}, vis)
	for _, r := range res.Results {
		if !vis(r.Path) || strings.Contains(r.Why, "in “") {
			t.Errorf("scoped result %+v", r)
		}
	}
	if len(res.Query.Entities) != 0 {
		t.Errorf("entities for a scoped client: %v", res.Query.Entities)
	}
	if _, err := f.m.Similar(secret, 0, vis); err != ErrNotFound {
		t.Errorf("Similar of a hidden file for a scoped client: %v", err)
	}

	// folder and bad input
	res, _ = f.m.SearchMeaning("harbour", MeaningOptions{Folder: "~/Documents/Alpha"})
	for _, r := range res.Results {
		if !within(r.Path, f.docs+"/Alpha") {
			t.Errorf("outside the folder: %+v", r)
		}
	}
	if _, err := f.m.SearchMeaning(" ", MeaningOptions{}); !IsBadRequest(err) {
		t.Errorf("empty: %v", err)
	}
	if _, err := f.m.SearchMeaning("x", MeaningOptions{Folder: "relative"}); !IsBadRequest(err) {
		t.Errorf("relative folder: %v", err)
	}
}

// A link that turned a machine-made link into yours is undone back to the
// machine-made one, not removed.
func TestLinkUndoRestoresPreviousEdge(t *testing.T) {
	f := newFix(t)
	a := f.write("Documents/Alpha/Alpha budget.txt", "budget of project alpha", 0)
	b := f.write("Documents/Alpha/Alpha plan.txt", "plan of project alpha", 0)
	f.index()
	f.m.mu.Lock()
	na, nb := f.m.g.byPathNode(a), f.m.g.byPathNode(b)
	f.m.g.setEdge(EdgeLinked, na.ID, nb.ID, 0.4, SrcInferred, f.m.nowMs())
	f.m.mu.Unlock()
	_, u, err := f.m.LinkUndoable(a, b, "same project", "")
	if err != nil {
		t.Fatal(err)
	}
	if e := f.m.g.edge(EdgeLinked, na.ID, nb.ID); e == nil || e.Source != SrcUser || e.Label != "same project" {
		t.Fatalf("edge after link %+v", e)
	}
	if _, err := f.m.UndoLink(u); err != nil {
		t.Fatal(err)
	}
	if e := f.m.g.edge(EdgeLinked, na.ID, nb.ID); e == nil || e.Source != SrcInferred || e.Weight != 0.4 || e.Label != "" {
		t.Fatalf("edge after undo %+v", e)
	}
	if _, err := f.m.UndoLink(nil); !IsBadRequest(err) {
		t.Errorf("nil undo: %v", err)
	}
}
