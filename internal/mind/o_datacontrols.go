package mind

// Strom Mind data controls (WP O, PLAN E7): "Forget this folder" and
// "Delete Strom Mind data". Neither touches the user's files: they only
// remove what Strom Mind keeps in its own folder (ConfigDir/mind).

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"strom/internal/store"
)

// ForgetResult is the answer of ForgetFolder.
type ForgetResult struct {
	// Files is the number of files Strom Mind forgot (file nodes and
	// files with stored passages).
	Files int `json:"files"`
	// Unwatched lists the watched folders that were removed (the folder
	// itself, or watched folders inside it).
	Unwatched []string `json:"unwatched"`
	// Excluded is true when the folder lies inside a watched folder that
	// stays: it is added to the ignore list ("<folder>/**") so that it is
	// no longer read.
	Excluded bool `json:"excluded"`
	// Chats is the number of chat conversations that drew on files of the
	// folder and were deleted.
	Chats int `json:"chats"`
}

// ForgetFolder makes Strom Mind forget everything it knows about the files
// inside dir and stops reading it:
//
//   - dir and every watched folder inside it leave the watched folders (and
//     the customer folders); when dir lies inside a watched folder that stays,
//     dir is added to the ignore list instead;
//   - everything derived from its files goes, as when a folder is set to Off
//     (PurgeDerived): their names and locations, text, passages, vectors,
//     summaries, links, entities that only they kept alive, proposals about
//     them, their lines in events.log, recent changes, copies in context
//     packs;
//   - what the folder learner noticed inside it (learn.json), recent opens of
//     its files (co-use), and chat conversations that cited its files.
//
// The files themselves are not touched. Idempotent.
func (m *Mind) ForgetFolder(dir string) (ForgetResult, error) {
	res := ForgetResult{Unwatched: []string{}}
	x, err := m.expand(dir) // never trimmed: "Project " and "Project" are different folders
	if err != nil {
		return res, errBad("%v", err)
	}
	dir = x
	if dir == "/" || (m.opts.Home != "" && dir == m.opts.Home) {
		return res, errBad("Choose a folder inside your home folder, not %s itself", dir)
	}

	// 1. stop reading it (before the purge, so no scan brings it back)
	m.cfgMu.Lock()
	old := m.settings
	s := old
	s.Roots, s.CustomerRoots, s.Learned, s.Ignores = nil, nil, nil, append([]string{}, old.Ignores...)
	for _, r := range old.Roots {
		if within(r, dir) {
			res.Unwatched = append(res.Unwatched, r)
			continue
		}
		s.Roots = append(s.Roots, r)
	}
	for _, r := range old.CustomerRoots {
		if !within(r, dir) {
			s.CustomerRoots = append(s.CustomerRoots, r)
		}
	}
	if s.Roots == nil {
		s.Roots = []string{}
	}
	if s.CustomerRoots == nil {
		s.CustomerRoots = []string{}
	}
	s.Learned = keepIn(old.Learned, s.Roots)
	if m.rootOf(s, dir) != "" {
		pat := dir + "/**"
		if !containsStr(s.Ignores, pat) {
			s.Ignores = append(s.Ignores, pat)
		}
		res.Excluded = true
	}
	changed := len(res.Unwatched) > 0 || len(s.CustomerRoots) != len(old.CustomerRoots) || len(s.Ignores) != len(old.Ignores)
	if len(res.Unwatched) > 0 {
		s.Chosen = true // the owner changed the folders himself
	}
	if changed {
		m.settings = s
	}
	m.cfgMu.Unlock()
	if changed {
		rp := filepath.Join(m.dir, "roots.json")
		if err := store.SaveJSON(rp, rootsSpec, s); err != nil {
			return res, err
		}
		// the previous generation still watches (or does not ignore) the
		// folder: restoring it would read the folder again
		if err := store.DropCopies(rp); err != nil {
			logf("mind: forget: old copies of roots.json: %v", err)
		}
		m.learnSettingsChanged(old, s)
		// no purgeOutOfScopeLocked: everything that left the scope lies inside dir, and PurgeDerived
		// below also removes the entities that only those files kept alive
	}

	// 2. what the folder learner noticed inside it
	m.learnMu.Lock()
	if m.learn != nil {
		for f := range m.learn.Folders {
			if within(f, dir) {
				delete(m.learn.Folders, f)
				m.learnDirty = true
			}
		}
	}
	m.learnMu.Unlock()

	// 3. everything derived from its files, names included
	res.Files = m.PurgeDerived(dir)

	// 4. recent opens of files that are gone (co-use sessions)
	m.mu.Lock()
	keep := m.uses[:0:0]
	for _, u := range m.uses {
		if m.g.Nodes[u.id] != nil {
			keep = append(keep, u)
		}
	}
	m.uses = keep
	m.mu.Unlock()

	// 5. chat conversations that drew on its files
	res.Chats = m.chatHist.forgetUnder(dir)

	if err := m.Save(); err != nil {
		logf("mind: forget: save: %v", err)
	}
	// damaged copies of the index and of what the folder learner noticed,
	// set aside by internal/store, still hold the folder's files
	for _, n := range []string{"graph.json.gz", "learn.json"} {
		if err := store.DropCopies(filepath.Join(m.dir, n)); err != nil {
			logf("mind: forget: old copies of %s: %v", n, err)
		}
	}
	if changed {
		m.requestScan()
	}
	m.emit("graph", nil)
	return res, nil
}

// forgetUnder deletes the conversations (stored and of this session) whose
// scope or sources name a path inside dir. Returns how many.
func (c *chatStore) forgetUnder(dir string) int {
	names := func(cv *Conversation) bool {
		for _, t := range cv.Turns {
			if t.Scope != nil {
				if filepath.IsAbs(t.Scope.Value) && within(filepath.Clean(t.Scope.Value), dir) {
					return true
				}
				for _, p := range t.Scope.Paths {
					if within(filepath.Clean(p), dir) {
						return true
					}
				}
			}
			for _, s := range t.Sources {
				if s.Path != "" && within(filepath.Clean(s.Path), dir) {
					return true
				}
			}
		}
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	gone := map[string]bool{}
	for id, cv := range c.mem {
		if names(cv) {
			delete(c.mem, id)
			gone[id] = true
		}
	}
	if ents, err := os.ReadDir(c.dir); err == nil {
		for _, e := range ents {
			id := strings.TrimSuffix(e.Name(), ".json")
			if !strings.HasSuffix(e.Name(), ".json") || !chatIDRe.MatchString(id) {
				continue
			}
			if cv := c.load(id); cv != nil && names(cv) && os.Remove(c.file(id)) == nil {
				gone[id] = true
			}
		}
	}
	return len(gone)
}

// storeKeep are the files of ConfigDir/mind that "Delete Strom Mind data"
// keeps: the owner's settings, which say nothing about his files' content
// (privacy levels, model settings and keys, this month's cloud token count,
// the gardener's schedule) and the output of an Ollama that Strom started.
// roots.json is rewritten without the folder choice (ResetStore).
var storeKeep = map[string]bool{
	"privacy.json":     true,
	"ai-settings.json": true,
	"ai-usage.json":    true,
	"keys.json":        true,
	"garden.json":      true,
	"ollama-serve.log": true,
	"roots.json":       true,
}

// storeKeepCopies are the files of storeKeep whose previous generation
// (.bak) and quarantined copies (.corrupt-*) stay too. privacy.json fails
// closed (store.Spec.FailClosed): while it is damaged, its quarantined copy
// or .bak is what tells the next start that the owner's levels exist but
// can't be used. Deleting them would make the next start read "never
// written" and put every Off folder back at the default level, which only
// Start Over may do (DESIGN §12.1).
var storeKeepCopies = []string{"privacy.json"}

// keptCopy reports whether name is a copy that storeKeepCopies keeps.
func keptCopy(name string) bool {
	for _, k := range storeKeepCopies {
		if store.IsCopyName(name, k) {
			return true
		}
	}
	return false
}

// ResetStore deletes what Strom Mind keeps in dir (ConfigDir/mind) while no
// Mind runs on it: the index (graph, vectors, passages and their texts),
// events.log, learned folders, proposals, entities, links, chat
// conversations, the model request log and every kept copy of an older
// format. It keeps the files of storeKeep, and the previous generation and
// quarantined copies of privacy.json (storeKeepCopies). The folder choice
// in roots.json (watched folders, customer folders, ignore list, learned and never-suggest
// folders, suggestions) goes back to the start, so that Strom Mind reads no
// folder until the owner chooses again; the context pack settings and the
// file limit stay. With pickedOnly (the app, Options.PickedOnly) roots.json
// says "no folders" outright, so that nothing that reads the file directly
// (the agents' fallback policy) falls back to default folders; without it
// the default folders apply, as on a first start. The user's files are never
// touched: nothing outside dir is removed. A Mind created on dir afterwards
// starts empty.
func ResetStore(dir string, pickedOnly bool) error {
	dir = filepath.Clean(dir)
	if !filepath.IsAbs(dir) {
		return errBad("mind: store folder must be absolute")
	}
	des, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var first error
	for _, de := range des {
		name := de.Name()
		if storeKeep[name] || keptCopy(name) {
			continue
		}
		if strings.HasPrefix(name, ".") && keptTemp(name) {
			continue // a settings file being written right now
		}
		if err := os.RemoveAll(filepath.Join(dir, name)); err != nil && first == nil {
			first = err
		}
	}
	// the folder choice starts over; the pack settings and the file limit stay
	rp := filepath.Join(dir, "roots.json")
	nu := map[string]json.RawMessage{}
	if b, err := os.ReadFile(rp); err == nil {
		var old map[string]json.RawMessage
		if json.Unmarshal(b, &old) == nil {
			for _, k := range []string{"packMode", "packDir", "maxFilesPerRoot"} {
				if v, ok := old[k]; ok {
					nu[k] = v
				}
			}
		}
	}
	if pickedOnly {
		nu["roots"] = json.RawMessage("[]")
		nu["chosen"] = json.RawMessage("false")
	}
	if len(nu) == 0 {
		if err := os.Remove(rp); err != nil && !os.IsNotExist(err) && first == nil {
			first = err
		}
	} else if err := writeFileAtomic(rp, mustJSON(nu), 0o600); err != nil && first == nil {
		first = err
	}
	return first
}

// keptTemp reports whether a dot file is the temporary file of one of the
// kept settings files (".roots.json.tmp123" here, ".tmp-privacy.json-123"
// in internal/ai).
func keptTemp(name string) bool {
	for k := range storeKeep {
		if strings.HasPrefix(name, "."+k+".tmp") || strings.HasPrefix(name, ".tmp-"+k+"-") {
			return true
		}
	}
	return false
}
