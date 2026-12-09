package mind

// Context packs (§19.6): CONTEXT.md + context.json (+ symlinks/copies).

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// PackCopyLimit caps the bytes copied into a pack in "copies" mode.
var PackCopyLimit int64 = 50 << 20

const packMaxFiles = 500

// PackRequest is POST /api/mind/pack. Exactly one source: paths, entity,
// cluster, q (Ask) or query.
type PackRequest struct {
	Name    string           `json:"name,omitempty"`
	Purpose string           `json:"purpose,omitempty"`
	Paths   []string         `json:"paths,omitempty"`
	Entity  string           `json:"entity,omitempty"`
	Cluster string           `json:"cluster,omitempty"`
	Q       string           `json:"q,omitempty"`
	Query   *StructuredQuery `json:"query,omitempty"`
	Mode    string           `json:"mode,omitempty"`   // none|symlinks|copies ("" = setting)
	DryRun  bool             `json:"dryRun,omitempty"` // "Copy as Context": markdown only, nothing written
}

// PackResult describes a created pack.
type PackResult struct {
	Name     string   `json:"name"`
	Path     string   `json:"path,omitempty"`
	Markdown string   `json:"markdown"`
	Files    int      `json:"files"`
	Mode     string   `json:"mode"`
	Copied   int      `json:"copied"`
	Warnings []string `json:"warnings"`
}

// PackFile is one file in context.json.
type PackFile struct {
	Path     string      `json:"path"`
	Name     string      `json:"name"`
	Size     int64       `json:"size"`
	Mtime    string      `json:"mtime"`
	Kind     string      `json:"kind"`
	Doctype  string      `json:"doctype,omitempty"`
	Summary  string      `json:"summary,omitempty"`
	Entities []EntityRef `json:"entities"`
	Why      string      `json:"why,omitempty"`
	PackPath string      `json:"packPath,omitempty"`
}

// PackRelation is one relation between pack files.
type PackRelation struct {
	Kind  string `json:"kind"`
	From  string `json:"from"`
	To    string `json:"to"`
	Label string `json:"label,omitempty"`
	Why   string `json:"why"`
}

// PackJSON is context.json.
type PackJSON struct {
	Format    string            `json:"format"` // "strom-context-pack/1"
	Name      string            `json:"name"`
	Created   string            `json:"created"`
	Purpose   string            `json:"purpose"`
	Source    map[string]string `json:"source"`
	Files     []PackFile        `json:"files"`
	Relations []PackRelation    `json:"relations"`
	Timeline  []Group           `json:"timeline"`
	Mode      string            `json:"mode"`
}

// MakePack builds a context pack.
func (m *Mind) MakePack(req PackRequest, scope ...Visible) (PackResult, error) {
	s := m.GetSettings()
	mode := req.Mode
	if mode == "" {
		mode = s.PackMode
	}
	switch mode {
	case "none", "symlinks", "copies":
	default:
		return PackResult{}, errBad("mode must be none, symlinks or copies")
	}
	vis := firstVis(scope)
	paths, srcKind, srcVal, defName, err := m.packSources(req, scope)
	if err != nil {
		return PackResult{}, err
	}
	if len(paths) == 0 {
		return PackResult{}, errBad("No files for the context pack")
	}
	res := PackResult{Mode: mode, Warnings: []string{}}
	if len(paths) > packMaxFiles {
		res.Warnings = append(res.Warnings, sprintf("Only the first %d of %d files were included", packMaxFiles, len(paths)))
		paths = paths[:packMaxFiles]
	}
	name := sanitizePackName(req.Name)
	if name == "" {
		name = sanitizePackName(defName)
	}
	if name == "" {
		name = "Context"
	}
	res.Name = name
	now := m.now()
	pj := PackJSON{Format: "strom-context-pack/1", Name: name, Created: now.Format(time.RFC3339), Purpose: strings.TrimSpace(req.Purpose),
		Source: map[string]string{"kind": srcKind}, Files: []PackFile{}, Relations: []PackRelation{}, Mode: mode}
	if srcVal != "" {
		pj.Source["value"] = srcVal
	}
	if pj.Purpose == "" {
		pj.Purpose = "Files about " + name + ", collected by Strom as context for a conversation with an assistant."
	}
	// collect file facts under the lock
	m.mu.RLock()
	idx := map[string]string{} // node id → path
	var nodes []*Node
	for _, p := range paths {
		fi, ok := statOK(p)
		if !ok || fi.IsDir() {
			continue
		}
		pf := PackFile{Path: p, Name: filepath.Base(p), Size: fi.Size(), Mtime: fi.ModTime().Format("2006-01-02 15:04"),
			Kind: fileKindFor(extOf(p)), Entities: []EntityRef{}}
		if n := m.g.byPathNode(p); n != nil {
			idx[n.ID] = p
			nodes = append(nodes, n)
			pf.Doctype, pf.Summary = n.Doctype, n.Summary
			for _, e := range m.g.edgesOf(n.ID, EdgeAbout) {
				if en := m.g.Nodes[e.To]; en != nil && e.From == n.ID && en.Type != TypeDoctype && m.agentLinkShownLocked(e, n, en, vis) {
					pf.Entities = append(pf.Entities, EntityRef{Name: m.agentEntityNameLocked(en, vis), Type: en.Type})
				}
			}
			if vis != nil {
				pf.Why = m.agentWhyLocked(n, vis)
			} else {
				pf.Why = m.whySummaryLocked(n)
			}
		}
		pj.Files = append(pj.Files, pf)
	}
	seen := map[string]bool{}
	for _, n := range nodes {
		for _, e := range m.g.edgesOf(n.ID, EdgeVersionOf, EdgeDerived, EdgeCoUsed, EdgeSimilar, EdgeLinked) {
			k := edgeKey(e.Kind, e.From, e.To)
			if seen[k] {
				continue
			}
			fp, okf := idx[e.From]
			tp, okt := idx[e.To]
			if !okf || !okt {
				continue
			}
			seen[k] = true
			pj.Relations = append(pj.Relations, PackRelation{Kind: e.Kind, From: fp, To: tp, Label: e.Label, Why: m.whyEdgeLocked(e, e.From)})
		}
	}
	m.mu.RUnlock()
	sort.Slice(pj.Relations, func(i, j int) bool {
		a, b := pj.Relations[i], pj.Relations[j]
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		if a.From != b.From {
			return a.From < b.From
		}
		return a.To < b.To
	})
	// timeline (oldest month first)
	sorted := append([]PackFile(nil), pj.Files...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Mtime < sorted[j].Mtime })
	idxM := map[string]int{}
	for _, f := range sorted {
		k := f.Mtime[:7]
		i, ok := idxM[k]
		if !ok {
			t, _ := time.Parse("2006-01", k)
			i = len(pj.Timeline)
			idxM[k] = i
			pj.Timeline = append(pj.Timeline, Group{Key: k, Label: t.Format("January 2006")})
		}
		pj.Timeline[i].Paths = append(pj.Timeline[i].Paths, f.Path)
	}
	if pj.Timeline == nil {
		pj.Timeline = []Group{}
	}
	res.Files = len(pj.Files)
	if req.DryRun {
		res.Markdown = renderContextMD(pj, now, m.opts.Home)
		return res, nil
	}
	base := s.PackDir
	if err := os.MkdirAll(base, 0o755); err != nil {
		return res, err
	}
	dir, err := uniqueDir(base, name+" "+now.Format("2006-01-02"))
	if err != nil {
		return res, err
	}
	res.Path = dir
	if mode != "none" {
		filesDir := filepath.Join(dir, "files")
		if err := os.Mkdir(filesDir, 0o755); err != nil {
			return res, err
		}
		var copied int64
		used := map[string]bool{}
		for i := range pj.Files {
			f := &pj.Files[i]
			target := uniqueName(used, f.Name)
			dst := filepath.Join(filesDir, target)
			switch mode {
			case "symlinks":
				if err := os.Symlink(f.Path, dst); err != nil {
					res.Warnings = append(res.Warnings, sprintf("Couldn't link “%s”: %v", f.Name, err))
					continue
				}
			case "copies":
				if copied+f.Size > PackCopyLimit {
					res.Warnings = append(res.Warnings, sprintf("“%s” was not copied (the 50 MB limit for copies was reached)", f.Name))
					continue
				}
				if err := copyFile(f.Path, dst); err != nil {
					res.Warnings = append(res.Warnings, sprintf("Couldn't copy “%s”: %v", f.Name, err))
					continue
				}
				copied += f.Size
			}
			f.PackPath = "files/" + target
			res.Copied++
		}
	}
	res.Markdown = renderContextMD(pj, now, m.opts.Home)
	b, _ := json.MarshalIndent(pj, "", "  ")
	if err := os.WriteFile(filepath.Join(dir, "context.json"), append(b, '\n'), 0o644); err != nil {
		return res, err
	}
	if err := os.WriteFile(filepath.Join(dir, "CONTEXT.md"), []byte(res.Markdown), 0o644); err != nil {
		return res, err
	}
	// read-only artifact
	os.Chmod(filepath.Join(dir, "context.json"), 0o444)
	os.Chmod(filepath.Join(dir, "CONTEXT.md"), 0o444)
	return res, nil
}

func (m *Mind) packSources(req PackRequest, scope []Visible) (paths []string, kind, val, name string, err error) {
	n := 0
	for _, b := range []bool{len(req.Paths) > 0, req.Entity != "", req.Cluster != "", req.Q != "", req.Query != nil} {
		if b {
			n++
		}
	}
	if n != 1 {
		return nil, "", "", "", errBad("Give exactly one of paths, entity, cluster, q or query")
	}
	switch {
	case len(req.Paths) > 0:
		vis := firstVis(scope)
		for _, p := range req.Paths {
			x, err := m.expand(p)
			if err != nil {
				return nil, "", "", "", errBad("%v", err)
			}
			if vis != nil && !vis(x) {
				continue
			}
			paths = append(paths, x)
		}
		name = "Selection"
		if len(paths) == 1 {
			name = strings.TrimSuffix(filepath.Base(paths[0]), filepath.Ext(paths[0]))
		}
		return paths, "selection", "", name, nil
	case req.Entity != "", req.Cluster != "":
		id := req.Entity
		kind = "entity"
		if req.Cluster != "" {
			id, kind = req.Cluster, "cluster"
		}
		vl, err := m.List(id, "", scope...)
		if err != nil {
			return nil, "", "", "", err
		}
		return vl.Paths, kind, vl.ID, vl.Title, nil
	default:
		var rs []Result
		if req.Query != nil {
			rs, err = m.Query(*req.Query, scope...)
			kind, val, name = "query", req.Query.Text, "Query"
		} else {
			var ar AskResult
			ar, err = m.Ask(bg(), req.Q, 200, scope...)
			rs, kind, val, name = ar.Results, "ask", req.Q, req.Q
		}
		if err != nil {
			return nil, "", "", "", err
		}
		for _, r := range rs {
			paths = append(paths, r.Path)
		}
		return paths, kind, val, name, nil
	}
}

func sanitizePackName(s string) string {
	s = strings.Map(func(r rune) rune {
		switch r {
		case '/', ':', '\\', 0, '\n', '\r', '\t':
			return ' '
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	s = strings.TrimLeft(s, ".")
	if len(s) > 80 {
		s = strings.TrimSpace(s[:80])
	}
	return s
}

func uniqueDir(base, name string) (string, error) {
	for i := 1; i < 1000; i++ {
		n := name
		if i > 1 {
			n = sprintf("%s (%d)", name, i)
		}
		p := filepath.Join(base, n)
		err := os.Mkdir(p, 0o755)
		if err == nil {
			return p, nil
		}
		if !errors.Is(err, os.ErrExist) {
			return "", err
		}
	}
	return "", errors.New("too many packs with this name")
}

func uniqueName(used map[string]bool, name string) string {
	n := name
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for i := 2; used[strings.ToLower(n)]; i++ {
		n = sprintf("%s (%d)%s", stem, i, ext)
	}
	used[strings.ToLower(n)] = true
	return n
}

func copyFile(src, dst string) error {
	if _, err := checkReadable(src); err != nil {
		return err
	}
	in, err := openRegular(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(dst)
		return err
	}
	return out.Close()
}

func humanSize(n int64) string {
	switch {
	case n < 1000:
		return fmt.Sprintf("%d bytes", n)
	case n < 1000*1000:
		return fmt.Sprintf("%.0f KB", float64(n)/1000)
	case n < 1000*1000*1000:
		return fmt.Sprintf("%.1f MB", float64(n)/1e6)
	}
	return fmt.Sprintf("%.1f GB", float64(n)/1e9)
}

var relWords = map[string]string{
	EdgeVersionOf: "is an older version of",
	EdgeDerived:   "was made from",
	EdgeCoUsed:    "is often opened together with",
	EdgeSimilar:   "is similar to",
	EdgeLinked:    "is linked to",
}

func renderContextMD(pj PackJSON, now time.Time, home string) string {
	var b strings.Builder
	w := func(format string, args ...any) { fmt.Fprintf(&b, format, args...) }
	w("# Context: %s\n\n", pj.Name)
	w("Created by Strom on %s. A read-only snapshot of file facts; Strom never sends it anywhere by itself.\n\n", now.Format("2 January 2006, 15:04"))
	w("## Purpose\n\n%s\n\n", pj.Purpose)
	w("## Files (%d)\n\n", len(pj.Files))
	for i, f := range pj.Files {
		w("### %d. %s\n\n", i+1, f.Name)
		w("- Path: `%s`\n", f.Path)
		if f.PackPath != "" {
			w("- In this pack: `%s`\n", f.PackPath)
		}
		meta := []string{"modified " + f.Mtime, f.Kind, humanSize(f.Size)}
		if f.Doctype != "" {
			meta = append(meta, f.Doctype)
		}
		w("- %s\n", strings.Join(meta, " · "))
		if f.Summary != "" {
			w("- Summary: %s\n", f.Summary)
		}
		if len(f.Entities) > 0 {
			var es []string
			for _, e := range f.Entities {
				es = append(es, e.Name+" ("+e.Type+")")
			}
			w("- Entities: %s\n", strings.Join(es, ", "))
		}
		if f.Why != "" {
			w("- Why it belongs: %s\n", f.Why)
		}
		w("\n")
	}
	if len(pj.Relations) > 0 {
		w("## Relations\n\n")
		for _, r := range pj.Relations {
			verb := relWords[r.Kind]
			if verb == "" {
				verb = r.Kind
			}
			line := sprintf("- “%s” %s “%s”", filepath.Base(r.From), verb, filepath.Base(r.To))
			if r.Label != "" {
				line += " (" + r.Label + ")"
			}
			w("%s\n", line)
		}
		w("\n")
	}
	if len(pj.Timeline) > 0 {
		w("## Timeline\n\n")
		for _, g := range pj.Timeline {
			var ns []string
			for _, p := range g.Paths {
				ns = append(ns, filepath.Base(p))
			}
			w("- %s: %s\n", g.Label, strings.Join(ns, ", "))
		}
		w("\n")
	}
	return b.String()
}

// PackInfo describes an existing pack.
type PackInfo struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	Created int64  `json:"created"`
}

// Packs lists the packs in the pack folder (newest first).
func (m *Mind) Packs() []PackInfo {
	base := m.GetSettings().PackDir
	des, _ := os.ReadDir(base)
	out := []PackInfo{}
	for _, de := range des {
		if !de.IsDir() {
			continue
		}
		p := filepath.Join(base, de.Name())
		fi, err := os.Stat(filepath.Join(p, "CONTEXT.md"))
		if err != nil {
			continue
		}
		out = append(out, PackInfo{Name: de.Name(), Path: p, Created: fi.ModTime().UnixMilli()})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Created > out[j].Created })
	return out
}

// PackMarkdown returns CONTEXT.md of the pack folder called name.
func (m *Mind) PackMarkdown(name string) (string, error) {
	if name == "" || strings.ContainsAny(name, "/\x00") || name == "." || name == ".." {
		return "", ErrNotFound
	}
	b, err := os.ReadFile(filepath.Join(m.GetSettings().PackDir, name, "CONTEXT.md"))
	if err != nil {
		return "", ErrNotFound
	}
	return string(b), nil
}

// PackFiles returns the file paths listed in the context.json of the pack
// folder called name (for scoping who may read the pack).
func (m *Mind) PackFiles(name string) ([]string, error) {
	if name == "" || strings.ContainsAny(name, "/\x00") || name == "." || name == ".." {
		return nil, ErrNotFound
	}
	b, err := os.ReadFile(filepath.Join(m.GetSettings().PackDir, name, "context.json"))
	if err != nil {
		return nil, ErrNotFound
	}
	var pj PackJSON
	if err := json.Unmarshal(b, &pj); err != nil {
		return nil, ErrNotFound
	}
	out := []string{}
	for _, f := range pj.Files {
		out = append(out, f.Path)
	}
	return out, nil
}

// PackDirNow is the folder new packs are written into.
func (m *Mind) PackDirNow() string { return m.GetSettings().PackDir }
