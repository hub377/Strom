package fsapi

// Smart folders from meaning (PLAN §4, accepted 2026-11-28; DESIGN §22.4):
// a meaning search, an entity or a cluster of Strom Mind, or a narrowed
// Tree/Net view, saved as a Smart Folder. Like every smart folder it is a
// saved question, run again each time it is opened, so it always shows the
// current files.
//
//	"meaning": {"q": "…", "by": "search"?} | {"entity": id} | {"cluster": id}
//	"tree":    {"by": "folder|label|kind|topic|people", "branch": "…", "words": "…"}
//
// A meaning folder with a question runs it again the way it was made: with
// "by": "search" through search by meaning (the Meaning scope: the keyword
// converter, the text of documents, never a model), without it through Ask
// (the built-in engine; a model only in a build that has one). A tree folder reads the
// same files the tree shows (the most recently changed ones in the watched
// folders) and keeps those on the saved branch that contain every saved
// word, matched like the tree matches typing. Both never show anything set
// to Off; agents can't run smart folders (/api/smart/run is closed to them).

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"strom/internal/mind"
)

// SmartMeaning is a smart folder made from Strom Mind.
type SmartMeaning struct {
	Q       string `json:"q,omitempty"`
	By      string `json:"by,omitempty"` // with q: "" Ask, "search" search by meaning
	Entity  string `json:"entity,omitempty"`
	Cluster string `json:"cluster,omitempty"`
}

// SmartTree is a smart folder made from a narrowed Tree/Net view.
type SmartTree struct {
	By     string `json:"by"`
	Branch string `json:"branch,omitempty"`
	Words  string `json:"words,omitempty"`
}

// treeKindLabels are the tree's names of its kinds (treedata.js KINDS).
var treeKindLabels = map[string]string{"doc": "Documents", "sheet": "Sheets", "pdf": "PDFs", "deck": "Slides", "other": "Other"}

func normalizeSmartSource(s *SmartFolder) error {
	if s.Meaning != nil && s.Tree != nil {
		return errors.New("a smart folder is made from a meaning search or from the tree, not both")
	}
	s.Query, s.Contents, s.Kinds, s.Tags, s.ModifiedWithinDays, s.SizeMin = "", false, []string{}, []string{}, nil, nil
	clean := func(v string, max int) (string, error) {
		v = strings.TrimSpace(v)
		if len(v) > max || strings.ContainsRune(v, 0) {
			return "", errors.New("a value is too long")
		}
		return v, nil
	}
	var err error
	if m := s.Meaning; m != nil {
		n := 0
		if m.Q, err = clean(m.Q, smartMaxQuery); err != nil {
			return err
		}
		if m.Entity, err = clean(m.Entity, 512); err != nil {
			return err
		}
		if m.Cluster, err = clean(m.Cluster, 512); err != nil {
			return err
		}
		for _, v := range []string{m.Q, m.Entity, m.Cluster} {
			if v != "" {
				n++
			}
		}
		if n != 1 {
			return errors.New("a meaning smart folder needs exactly one of a search, an entity or a cluster")
		}
		switch {
		case m.By != "" && m.By != "search":
			return errors.New("unknown kind of meaning search: " + m.By)
		case m.By != "" && m.Q == "":
			return errors.New("only a search can be run by meaning")
		}
		return nil
	}
	t := s.Tree
	switch t.By {
	case "folder", "label", "kind", "topic", "people":
	default:
		return errors.New("unknown way of branching: " + t.By)
	}
	if t.Branch, err = clean(t.Branch, 512); err != nil {
		return err
	}
	if t.Words, err = clean(t.Words, smartMaxQuery); err != nil {
		return err
	}
	if t.By == "kind" && t.Branch != "" && treeKindLabels[t.Branch] == "" {
		return errors.New("unknown kind: " + t.Branch)
	}
	if t.Branch == "" && t.Words == "" {
		return errors.New("narrow the tree first: choose a branch or type a word")
	}
	return nil
}

// smartRunSource runs a meaning or tree smart folder.
func (a *API) smartRunSource(w http.ResponseWriter, r *http.Request, sf *SmartFolder, showHidden bool, limit int) {
	home := a.opts.Home
	var paths []string
	truncated := false
	engine := "meaning"
	off := a.treeOff()
	if sf.Meaning != nil {
		m := a.Mind()
		if m == nil {
			fail(w, &httpError{http.StatusServiceUnavailable, "Strom Mind is not available"})
			return
		}
		mq := sf.Meaning
		if mq.Q != "" && mq.By == "search" {
			res, err := m.SearchMeaning(mq.Q, mind.MeaningOptions{Limit: min(limit, mind.MeaningMaxLimit)})
			if err != nil {
				mindFail(w, err)
				return
			}
			for _, x := range res.Results {
				paths = append(paths, x.Path)
			}
		} else if mq.Q != "" {
			res, err := m.Ask(r.Context(), mq.Q, min(limit, 500))
			if err != nil {
				mindFail(w, err)
				return
			}
			for _, x := range res.Results {
				paths = append(paths, x.Path)
			}
		} else {
			id := mq.Entity
			if id == "" {
				id = mq.Cluster
			}
			vl, err := m.List(id, "")
			if errors.Is(err, mind.ErrNotFound) {
				writeErr(w, http.StatusNotFound, "This topic is no longer in Strom Mind")
				return
			}
			if err != nil {
				mindFail(w, err)
				return
			}
			paths = vl.Paths
		}
	} else {
		engine = "tree"
		ts := a.treeCollect(r.Context(), false)
		truncated = ts.partial || ts.total > len(ts.files)
		for _, f := range ts.files {
			if treeFileOn(ts, f, *sf.Tree) {
				paths = append(paths, f.Full)
			}
		}
	}
	entries := []Entry{}
	for _, p := range paths {
		if len(entries) >= limit {
			truncated = true
			break
		}
		name := filepath.Base(p)
		if off(p) || (!showHidden && strings.HasPrefix(name, ".")) {
			continue
		}
		if _, err := os.Lstat(p); err != nil {
			continue
		}
		entries = append(entries, makeEntry(filepath.Dir(p), name))
	}
	a.markCloud(entries)
	writeJSON(w, http.StatusOK, map[string]any{"path": home, "q": "", "name": sf.Name,
		"entries": entries, "truncated": truncated, "engine": engine})
}

// treeFileOn reports whether a tree file is on the saved branch and holds
// every saved word, as the tree decides it (treedata.js keyOf and matches).
func treeFileOn(ts treeSet, f treeFile, t SmartTree) bool {
	topic := ""
	if f.Topic >= 0 && f.Topic < len(ts.topics) {
		topic, _ = ts.topics[f.Topic]["name"].(string)
	}
	if t.Branch != "" {
		key := ""
		switch t.By {
		case "label":
			key = "No tag"
			if len(f.Labels) > 0 {
				key = f.Labels[0]
			}
		case "people":
			if len(f.People) > 0 {
				key = f.People[0]
			}
		case "kind":
			key = f.Kind
		default: // folder, topic: the branch the engine named
			key = topic
		}
		if key != t.Branch {
			return false
		}
	}
	words := strings.Fields(mind.Fold(t.Words))
	if len(words) == 0 {
		return true
	}
	place := ""
	if f.Place >= 0 && f.Place < len(ts.places) {
		place = ts.places[f.Place].Name
	}
	var segs []string
	if parts := strings.Split(f.Path, "/"); len(parts) > 1 {
		segs = parts[1:]
	}
	parts := []string{f.Name + "." + f.Ext}
	if Experimental() {
		parts = append(parts, topic, strings.Join(f.People, " "))
	} else {
		parts = append(parts, strings.Join(segs, " "))
	}
	parts = append(parts, strings.Join(f.Labels, " "), place, treeKindLabels[f.Kind])
	hay := mind.Fold(strings.Join(parts, " "))
	for _, w := range words {
		if !strings.Contains(hay, w) {
			return false
		}
	}
	return true
}
