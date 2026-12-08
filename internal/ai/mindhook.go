package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"sort"

	"strom/internal/mind"
)

// Wiring into Mind (§19.13 contract): every Mind gets the service of its
// directory as Models, LoadPolicy, Ask converter, status extra and
// gardener source.
func init() {
	mind.RegisterInitHook(func(m *mind.Mind) {
		s := ForDir(m.Dir())
		m.SetModels(&MindModels{S: s})
		m.SetLoadPolicy(&LoadPolicy{S: s})
		m.SetAskConverter(func(ctx context.Context, q string, vis mind.Visible) (mind.StructuredQuery, error) {
			return MindAsk(ctx, s, m, q, vis)
		})
		m.SetStatusExtra(func() map[string]any {
			o := s.Overview(context.Background(), nil, false)
			b, _ := json.Marshal(o)
			var out map[string]any
			json.Unmarshal(b, &out)
			return out
		})
		m.SetKeepChatHistory(func() bool { return s.Settings().Chat.KeepHistory })
		// AD-5: a folder set to Off loses everything derived from it at once.
		// A folder that leaves Off is read again.
		s.Privacy.OnChange = func(path, oldLevel, newLevel string) {
			switch {
			case newLevel == LevelOff:
				m.PurgeDerived(path)
			case oldLevel == LevelOff:
				m.Reindex(path)
			}
		}
		s.Garden.SetSource(&mindGarden{m: m, s: s})
		s.AutoStartOllama() // §19.14 1.0.1: Mind starts → start an installed Ollama
	})
}

// MindModels implements mind.Models.
type MindModels struct{ S *Service }

func pathsOf(path string) []string {
	if path == "" {
		return nil
	}
	return []string{path}
}

// Embed implements mind.Models.
func (x *MindModels) Embed(ctx context.Context, path string, texts []string) ([][]float32, string, error) {
	if path != "" && x.S.Privacy.Level(path) == LevelOff {
		return nil, "", mind.ErrNoModel
	}
	vecs, meta, err := x.S.Embed(ctx, pathsOf(path), texts)
	if errors.Is(err, ErrBuiltin) {
		return mind.Lexical{}.Embed(ctx, path, texts)
	}
	if err != nil {
		if modelFailed(err) {
			return nil, "", &mindModelError{err} // Mind tries again later (WP G)
		}
		return nil, "", fmt.Errorf("%w: %v", mind.ErrNoModel, err)
	}
	return vecs, meta.Provider + ":" + meta.Model, nil
}

// ExtractJSON implements mind.Models.
func (x *MindModels) ExtractJSON(ctx context.Context, path, task, system, user string, schema map[string]any, out any) error {
	return x.ExtractJSONPaths(ctx, pathsOf(path), task, system, user, schema, out)
}

// ExtractJSONPaths is ExtractJSON for a prompt built from several files
// (cluster labels, B-04): the most restrictive level of all of them decides
// which providers may see it, and all of them are logged.
func (x *MindModels) ExtractJSONPaths(ctx context.Context, paths []string, task, system, user string, schema map[string]any, out any) error {
	var sc *Schema
	if schema != nil {
		b, err := json.Marshal(schema)
		if err != nil {
			return err
		}
		if sc, err = ParseSchema(b); err != nil {
			return err
		}
	}
	if task != TaskExtract && task != TaskLabel {
		task = TaskExtract
	}
	raw, _, err := x.S.ChatJSON(ctx, ChatRequestSpec{Task: task, Paths: paths, System: system, User: user,
		Schema: sc, SchemaName: task, MaxTokens: 1024})
	if err != nil {
		if modelFailed(err) {
			return &mindModelError{err} // Mind tries again later (WP G)
		}
		if errors.Is(err, ErrNoModel) {
			return fmt.Errorf("%w: %v", mind.ErrNoModel, err)
		}
		return err
	}
	return json.Unmarshal(raw, out)
}

// Allowed implements mind.Models.
func (x *MindModels) Allowed(path string) (bool, bool) {
	switch x.S.Privacy.Level(path) {
	case LevelOff:
		return false, false
	case LevelCloud:
		return true, true
	}
	return true, false
}

// OffFolders implements mind.OffLister: the folders explicitly set to Off.
func (x *MindModels) OffFolders() []string {
	var out []string
	for _, fl := range x.S.Privacy.List() {
		if fl.Level == LevelOff {
			out = append(out, fl.Path)
		}
	}
	return out
}

// pathGate decides, per path, whether the destination of a graph-wide
// prompt may see it (level not Off) and remembers the answers for one
// build. The level of the request itself follows from the paths of what
// was included (privacyGate: Off never, Local only this-Mac providers,
// Cloud any).
type pathGate struct {
	p    *Privacy
	memo map[string]string
}

func newPathGate(p *Privacy) *pathGate { return &pathGate{p: p, memo: map[string]string{}} }

func (g *pathGate) level(path string) string {
	if l, ok := g.memo[path]; ok {
		return l
	}
	l := g.p.Level(path)
	g.memo[path] = l
	return l
}

// allow is the predicate handed to Mind: a file may feed a prompt unless it is Off.
func (g *pathGate) allow(path string) bool { return g.level(path) != LevelOff }

// sourcePaths turns the files behind a prompt into the paths that decide
// its privacy level and fill the transparency log: their folders (sorted,
// deduplicated) plus any file whose own level differs from its folder's.
// Folders given as sources stay as they are.
func (g *pathGate) sourcePaths(sources []string) []string {
	seen := map[string]bool{}
	var out []string
	add := func(p string) {
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	for _, f := range sources {
		dir := filepath.Dir(f)
		add(dir)
		if g.level(f) != g.level(dir) {
			add(f)
		}
	}
	sort.Strings(out)
	return out
}

// uniquePaths appends b to a without duplicates.
func uniquePaths(a []string, b ...string) []string {
	seen := map[string]bool{}
	for _, x := range a {
		seen[x] = true
	}
	for _, x := range b {
		if !seen[x] {
			seen[x] = true
			a = append(a, x)
		}
	}
	return a
}

// MindAsk converts q into a mind.StructuredQuery with the ask model. The
// vocabulary holds only what comes from files the model may see: roots,
// entities and doctypes of Off folders are left out (B-03), and the
// folders the entity names came from decide the request's level and are
// what the transparency log lists (B-09).
func MindAsk(ctx context.Context, s *Service, m *mind.Mind, q string, vis mind.Visible) (mind.StructuredQuery, error) {
	gate := newPathGate(s.Privacy)
	allow := gate.allow
	if vis != nil {
		// a scoped client (an agent): only what it may see goes into the
		// vocabulary, by the names it knows (mind.AgentAskEntities)
		allow = func(p string) bool { return vis(p) && gate.allow(p) }
	}
	var roots []string
	for _, r := range m.Roots() {
		if allow(r) {
			roots = append(roots, r)
		}
	}
	voc := AskVocabulary{Roots: roots}
	var ents []mind.EntityInfo
	var sources []string
	if vis != nil {
		ents, sources = m.AgentAskEntities(400, vis, gate.allow)
	} else {
		ents, sources = m.EntitiesFor("", 400, gate.allow)
	}
	for _, e := range ents {
		if e.Type == mind.TypeYear || e.Type == mind.TypeDoctype {
			continue
		}
		voc.Entities = append(voc.Entities, e.Name)
		if len(voc.Entities) >= 200 {
			break
		}
	}
	// doctypes are generic words (invoice, contract …); keep those with at least one allowed file
	for _, e := range m.Entities("", mind.TypeDoctype, 100, allow) {
		voc.Doctypes = append(voc.Doctypes, e.Name)
	}
	scope := m.Roots()
	if vis != nil {
		scope = roots
	}
	voc.Paths = uniquePaths(s.Privacy.ScopePaths(scope), gate.sourcePaths(sources)...)
	if vis != nil && len(voc.Paths) == 0 {
		// nothing the agent sees decides the request's level: never send it
		// at the level of "/"; Mind.Ask uses the keyword converter instead
		return mind.StructuredQuery{}, fmt.Errorf("%w: no privacy paths for a scoped question", mind.ErrNoModel)
	}
	aq, _, err := s.Ask(ctx, q, voc)
	if err != nil {
		return mind.StructuredQuery{}, err
	}
	return mind.StructuredQuery{Text: aq.Text, Entities: aq.Entities, Doctypes: aq.Doctypes, From: aq.From, To: aq.To, Folders: aq.Folders}, nil
}

// mindGarden adapts Mind to GardenSource.
type mindGarden struct {
	m *mind.Mind
	s *Service
}

// Digest builds the gardener digest from allowed files only (B-03): an
// entity, cluster label or decision title that came from an Off file never
// appears. paths lists the roots that govern the level plus the folders of
// the files behind everything in the digest (privacy + transparency log).
func (g *mindGarden) Digest(max int) (json.RawMessage, map[string]bool, []string) {
	gate := newPathGate(g.s.Privacy)
	d, sources := g.m.DigestFor(max, gate.allow)
	known := map[string]bool{}
	for _, c := range d.Clusters {
		known[c.ID] = true
		for _, p := range c.Samples {
			known[p] = true
		}
	}
	for _, e := range d.Entities {
		known[e.ID] = true
	}
	for _, p := range d.Orphans {
		known[p] = true
	}
	for _, f := range d.Folders {
		known[f.Path] = true
	}
	b, _ := json.Marshal(d)
	paths := uniquePaths(g.s.Privacy.ScopePaths(g.m.Roots()), gate.sourcePaths(sources)...)
	return b, known, paths
}

func (g *mindGarden) Add(ps []GardenProposal) (int, error) {
	if len(ps) == 0 {
		return 0, nil
	}
	mps := make([]mind.Proposal, 0, len(ps))
	for _, p := range ps {
		mp := mind.Proposal{Kind: p.Kind, Title: p.Title, Detail: p.Detail, Targets: p.Targets, To: p.To,
			Dest: p.Dest, NewName: p.NewName, Label: p.Label, Confidence: p.Confidence, Evidence: p.Evidence}
		if p.Entity != nil {
			mp.Entity = &mind.EntityRef{Name: p.Entity.Name, Type: p.Entity.Type}
		}
		mps = append(mps, mp)
	}
	added, err := g.m.AddProposals(mps, "gardener")
	return len(added), err
}
