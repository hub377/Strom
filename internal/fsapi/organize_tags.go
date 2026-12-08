package fsapi

// Tidy Folder with Finder tags (DESIGN §22.5): a messy folder is organised
// with tags instead of, or as well as, subfolders. The tags come from the
// same grouping as the folder plan (Strom Mind's topics, kinds, years),
// model-free. The plan keeps the tag set small and readable: a few tags per
// file, a cap on distinct new tags, near-duplicates and word forms merged
// ("Invoice" and "Invoices"), and a tag the user already has (in Finder's
// list, in Strom's list or on a file in the folder) reused under its own
// name and colour instead of a variant. Nothing is read but names, dates,
// Strom Mind's graph and the tags themselves (an extended attribute), so a
// cloud-only file is never downloaded, and a folder set to Off is never
// grouped by topic.
//
// Applying adds the tags first (a file keeps every tag it has, its colour
// too: finder.AddTags), then moves (mode both); the one undo entry of the
// job moves back and then removes exactly the tags it added (tagEdit.undo,
// which never writes an old list back). Tags that Finder does not list yet
// are kept in Strom's own list (ConfigDir/organize-tags.json) so that the
// sidebar's Tags section shows them; undo takes them off that list again.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"strom/internal/finder"
	"strom/internal/mind"
)

const (
	orgTagsPerFile   = 3  // tags a file gets at most (counting proposed tags it has already)
	orgMaxNewTags    = 12 // distinct new tags a plan proposes at most
	orgMaxPlanTags   = 20 // distinct tags a plan proposes at most (new and reused)
	orgMinTagTopic   = 2  // files that share a topic before it becomes a tag
	orgMaxTagNameLen = 60 // runes of a proposed tag name
	orgMaxApplyTags  = 8  // tags one file may get in one apply
	orgMaxApplyNames = 64 // distinct tags one apply may add
	orgMaxListTags   = 200
)

// TidyTag is a tag the plan proposes.
type TidyTag struct {
	Name   string `json:"name"`
	Color  string `json:"color"`           // none, or the colour of the tag it reuses
	Reason string `json:"reason"`          // topic|kind|year
	Topic  string `json:"topic,omitempty"` // the entity or cluster id
	Count  int    `json:"count"`           // files that carry it afterwards
	Add    int    `json:"add"`             // files that get it now
	Exists bool   `json:"exists"`          // a tag the user has already: reused as it is
}

// TidyTagFile is a loose file with the tags it gets.
type TidyTagFile struct {
	Path   string   `json:"path"`
	Name   string   `json:"name"`
	Cloud  bool     `json:"cloud,omitempty"`
	Tags   []string `json:"tags"`             // proposed tags it gets (names of TidyTagPlan.Tags)
	Has    []string `json:"has,omitempty"`    // proposed tags it has already: kept as they are
	Own    []string `json:"own,omitempty"`    // every tag it has now
	Folder string   `json:"folder,omitempty"` // mode both: the folder it moves into ("" = it stays)
}

// TidyTagPlan is the tag half of a Tidy plan.
type TidyTagPlan struct {
	Tags    []TidyTag     `json:"tags"`
	Files   []TidyTagFile `json:"files"`
	Dropped int           `json:"dropped"` // candidate tags the caps left out
}

// tidyPlanMode is the Tidy plan of dir in one of the modes folders, tags
// or both.
func (a *API) tidyPlanMode(dir, by, mode string) (TidyPlan, error) {
	plan := TidyPlan{Path: dir, By: by, Mode: mode, Groups: []TidyGroup{}, Stays: []TidyItem{}}
	files, existing, kept, err := tidyFiles(dir)
	if err != nil {
		return plan, err
	}
	plan.Kept = kept
	var folders map[string]string
	if mode != "tags" {
		plan = a.tidyGroups(plan, files, existing)
		if mode == "folders" {
			return plan, nil
		}
		folders = map[string]string{}
		for _, g := range plan.Groups {
			for _, it := range g.Items {
				folders[it.Path] = g.Folder
			}
		}
	}
	tp, topics := a.tidyTagPlan(dir, by, files, folders)
	plan.Tagging = &tp
	plan.Topics = plan.Topics || topics
	return plan, nil
}

// tidyTopicsTest replaces Strom Mind's topics in tests (nil: ask Strom
// Mind). The privacy check stays in force.
var tidyTopicsTest func(paths []string) map[string][]mind.TopicRef

// tagCand is a tag the plan considers, with the files it would go on.
type tagCand struct {
	name, color, reason, topic string
	entity, exists             bool
	files                      map[int]bool
}

func (c *tagCand) rank() int {
	switch {
	case c.reason == "topic" && c.entity:
		return 0
	case c.reason == "topic":
		return 1
	case c.reason == "kind":
		return 2
	}
	return 3
}

// sortTagCands orders proposals by how much they say: entities (a customer
// or a project) first, then the tag more files share, then topics before
// kinds before years, then the name. The caps keep the head of this order.
func sortTagCands(list []*tagCand) {
	sort.SliceStable(list, func(i, j int) bool {
		if ei, ej := list[i].rank() == 0, list[j].rank() == 0; ei != ej {
			return ei
		}
		if len(list[i].files) != len(list[j].files) {
			return len(list[i].files) > len(list[j].files)
		}
		if ri, rj := list[i].rank(), list[j].rank(); ri != rj {
			return ri < rj
		}
		return foldName(list[i].name) < foldName(list[j].name)
	})
}

func sameFiles(a, b map[int]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !b[i] {
			return false
		}
	}
	return true
}

// orgTagName turns a topic's name into a tag name: one line, trimmed, not
// too long ("" = no usable name).
func orgTagName(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return ' '
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > orgMaxTagNameLen {
		s = strings.TrimSpace(string(r[:orgMaxTagNameLen]))
	}
	return s
}

// tidyTagPlan proposes the tags for files; folders (mode both) maps a file
// to the folder it moves into. It also reports whether Strom Mind's topics
// were available.
func (a *API) tidyTagPlan(dir, by string, files []TidyItem, folders map[string]string) (TidyTagPlan, bool) {
	tp := TidyTagPlan{Tags: []TidyTag{}, Files: make([]TidyTagFile, len(files))}
	own := make([][]finder.Tag, len(files))
	for i, f := range files {
		tp.Files[i] = TidyTagFile{Path: f.Path, Name: f.Name, Cloud: f.Cloud, Tags: []string{}, Folder: folders[f.Path]}
		if ts, err := finder.ReadTags(f.Path); err == nil { // an extended attribute: the contents are not read
			own[i] = ts
			for _, t := range ts {
				tp.Files[i].Own = append(tp.Files[i].Own, t.Name)
			}
		}
	}
	if len(files) == 0 {
		return tp, false
	}
	var cands []*tagCand
	segs := strings.Split(dir, string(filepath.Separator))
	isSeg := func(name string) bool {
		for _, s := range segs {
			if s != "" && (foldName(s) == foldName(name) || mind.SameName(s, name)) {
				return true
			}
		}
		return false
	}

	// topics: what Strom Mind already knows (never for a folder set to Off)
	topics := false
	if by == "auto" || by == "topic" {
		var ft map[string][]mind.TopicRef
		if !a.orgOff()(dir) {
			paths := make([]string, len(files))
			for i, f := range files {
				paths[i] = f.Path
			}
			if tidyTopicsTest != nil {
				ft, topics = tidyTopicsTest(paths), true
			} else if m := a.Mind(); m != nil {
				ft, topics = m.TagTopics(paths), true // no mail threads, addresses or where-from links as tags
			}
		}
		if topics {
			byID := map[string]*tagCand{}
			var order []*tagCand
			for i, f := range files {
				for _, t := range ft[f.Path] {
					name := orgTagName(t.Name)
					if name == "" || isSeg(name) {
						continue
					}
					c := byID[t.ID]
					if c == nil {
						c = &tagCand{name: name, color: "none", reason: "topic", topic: t.ID, entity: t.Kind == mind.KindEntity, files: map[int]bool{}}
						byID[t.ID] = c
						order = append(order, c)
					}
					c.files[i] = true
				}
			}
			for _, c := range order {
				// a topic every file shares says nothing about how to tell them apart
				if len(c.files) >= orgMinTagTopic && (len(c.files) < len(files) || len(files) <= orgMinTagTopic) {
					cands = append(cands, c)
				}
			}
		}
	}
	// kinds and years: from the name and the date alone
	if by == "auto" || by == "kind" {
		byKind := map[string]*tagCand{}
		var kinds []*tagCand
		for i, f := range files {
			if k := tidyKind(f.Name); k != "" && !isSeg(k) {
				if byKind[k] == nil {
					byKind[k] = &tagCand{name: k, color: "none", reason: "kind", files: map[int]bool{}}
					kinds = append(kinds, byKind[k])
				}
				byKind[k].files[i] = true
			}
		}
		for _, c := range kinds {
			// one kind for every file says nothing (unless kinds were asked for)
			if by == "kind" || len(c.files) < len(files) {
				cands = append(cands, c)
			}
		}
	}
	if by == "auto" || by == "year" {
		byYear := map[string]*tagCand{}
		var years []string
		for i, f := range files {
			y := strconv.Itoa(time.UnixMilli(f.Mtime).Year())
			if byYear[y] == nil {
				byYear[y] = &tagCand{name: y, color: "none", reason: "year", files: map[int]bool{}}
				years = append(years, y)
			}
			byYear[y].files[i] = true
		}
		// one year for every file says nothing (unless years were asked for)
		if by == "year" || len(years) > 1 {
			sort.Strings(years)
			for _, y := range years {
				cands = append(cands, byYear[y])
			}
		}
	}
	minFiles := 1
	if by == "auto" {
		minFiles = 2
	}

	// merge near-duplicates and word forms ("Invoice", "invoices")
	sortTagCands(cands)
	var kept []*tagCand
	for _, c := range cands {
		if len(c.files) < minFiles {
			continue
		}
		var into *tagCand
		for _, k := range kept {
			if foldName(k.name) == foldName(c.name) || mind.SameName(k.name, c.name) {
				into = k
				break
			}
			if sameFiles(k.files, c.files) {
				into = k // a second tag on exactly the same files tells nothing new
				break
			}
		}
		if into == nil {
			kept = append(kept, c)
			continue
		}
		for i := range c.files {
			into.files[i] = true
		}
	}
	// reuse a tag the user has already (same name in any case first, then
	// another form of the same words)
	known := a.orgKnownTags(own)
	for _, c := range kept {
		match := -1
		for i, t := range known {
			if strings.EqualFold(t.Name, c.name) {
				match = i
				break
			}
		}
		for i, t := range known {
			if match >= 0 {
				break
			}
			if mind.SameName(t.Name, c.name) {
				match = i
			}
		}
		if match >= 0 {
			c.name, c.color, c.exists = known[match].Name, known[match].Color, true
		}
	}
	// two proposals that now reuse one tag become one
	merged := kept[:0]
	for _, c := range kept {
		var into *tagCand
		for _, k := range merged {
			if strings.EqualFold(k.name, c.name) {
				into = k
				break
			}
		}
		if into == nil {
			merged = append(merged, c)
			continue
		}
		for i := range c.files {
			into.files[i] = true
		}
	}
	kept = merged
	sortTagCands(kept)

	// the caps: few distinct tags, few tags per file
	var chosen []*tagCand
	newTags := 0
	for _, c := range kept {
		if len(chosen) >= orgMaxPlanTags || (!c.exists && newTags >= orgMaxNewTags) {
			tp.Dropped++
			continue
		}
		if !c.exists {
			newTags++
		}
		chosen = append(chosen, c)
	}
	assigned := make([][]*tagCand, len(files))
	for i := range files {
		var mine []*tagCand
		for _, c := range chosen {
			if c.files[i] {
				mine = append(mine, c)
			}
		}
		// the strongest topic, then the kind, then the year, then more topics
		slot := func(c *tagCand) int {
			switch c.reason {
			case "kind":
				return 1
			case "year":
				return 2
			}
			for _, x := range mine {
				if x.reason == "topic" {
					if x == c {
						return 0
					}
					break
				}
			}
			return 3
		}
		sort.SliceStable(mine, func(x, y int) bool { return slot(mine[x]) < slot(mine[y]) })
		if len(mine) > orgTagsPerFile {
			mine = mine[:orgTagsPerFile]
		}
		assigned[i] = mine
	}
	count := map[*tagCand]int{}
	for _, mine := range assigned {
		for _, c := range mine {
			count[c]++
		}
	}
	use := map[*tagCand]bool{}
	for _, c := range chosen {
		if count[c] < minFiles || count[c] == 0 {
			tp.Dropped++
			continue
		}
		use[c] = true
	}
	adds := map[*tagCand]int{}
	for i, mine := range assigned {
		f := &tp.Files[i]
		for _, c := range mine {
			if !use[c] {
				continue
			}
			has := false
			for _, t := range own[i] {
				has = has || strings.EqualFold(t.Name, c.name)
			}
			if has {
				f.Has = append(f.Has, c.name) // kept exactly as it is
				continue
			}
			f.Tags = append(f.Tags, c.name)
			adds[c]++
		}
	}
	for _, c := range chosen {
		if use[c] {
			tp.Tags = append(tp.Tags, TidyTag{Name: c.name, Color: c.color, Reason: c.reason, Topic: c.topic, Count: count[c], Add: adds[c], Exists: c.exists})
		}
	}
	return tp, topics
}

// orgKnownTags are the tags the user has already: Finder's list, the tags
// Strom listed, and the tags on the folder's files.
func (a *API) orgKnownTags(own [][]finder.Tag) []finder.Tag {
	var out []finder.Tag
	seen := map[string]bool{}
	add := func(t finder.Tag) {
		t = finder.NormalizeTag(t)
		if k := strings.ToLower(t.Name); t.Name != "" && !seen[k] {
			seen[k] = true
			out = append(out, t)
		}
	}
	for _, t := range finder.KnownTags(a.opts.Home) {
		add(t)
	}
	for _, t := range a.stromTags() {
		add(t)
	}
	for _, ts := range own {
		for _, t := range ts {
			add(t)
		}
	}
	return out
}

// ---------------------------------------------------------------- apply

// tidyTagReq is one file of a Tidy apply with the tags it gets.
type tidyTagReq struct {
	Source string       `json:"source"`
	Tags   []finder.Tag `json:"tags"`
}

// orgTagStep adds tags to one item of an organize job.
type orgTagStep struct {
	path string
	item os.FileInfo
	add  []finder.Tag
}

// tidyTagSteps checks the tags of a Tidy apply: only items directly in
// dir, valid names and colours, a few per file, and a name the user has
// already (any case) spelt as the user spells it. It also returns the tags
// Finder does not list, for Strom's own list.
func (a *API) tidyTagSteps(dir string, reqs []tidyTagReq) ([]orgTagStep, []finder.Tag, error) {
	if len(reqs) == 0 {
		return nil, nil, nil
	}
	finderTags := finder.KnownTags(a.opts.Home)
	known := append(append([]finder.Tag(nil), finderTags...), a.stromTags()...)
	spell := func(name string) string {
		for _, t := range known {
			if strings.EqualFold(t.Name, name) {
				return t.Name
			}
		}
		return name
	}
	var steps []orgTagStep
	names := map[string]finder.Tag{}
	var order []string
	seen := map[string]bool{}
	for _, rq := range reqs {
		src, err := a.tidySource(dir, rq.Source, seen)
		if err != nil {
			return nil, nil, err
		}
		if len(rq.Tags) > orgMaxApplyTags {
			return nil, nil, badRequest("Too many tags for “%s” (max. %d)", filepath.Base(src), orgMaxApplyTags)
		}
		st := orgTagStep{path: src}
		st.item, _ = os.Lstat(src)
		for _, t := range rq.Tags {
			name := strings.TrimSpace(t.Name)
			if name == "" || len(name) > 255 || strings.ContainsAny(name, "\x00\n\r") {
				return nil, nil, badRequest("Invalid tag name: %q", t.Name)
			}
			color := t.Color
			if color == "" {
				color = "none"
			}
			if finder.NormalizeTag(finder.Tag{Name: name, Color: color}).Color != color {
				return nil, nil, badRequest("Invalid tag colour: %s", t.Color)
			}
			name = spell(name)
			dup := false
			for _, x := range st.add {
				dup = dup || strings.EqualFold(x.Name, name)
			}
			if dup {
				continue
			}
			k := strings.ToLower(name)
			if _, ok := names[k]; !ok {
				names[k] = finder.Tag{Name: name, Color: color}
				order = append(order, k)
			}
			st.add = append(st.add, finder.Tag{Name: name, Color: color})
		}
		if len(st.add) > 0 {
			steps = append(steps, st)
		}
	}
	if len(order) > orgMaxApplyNames {
		return nil, nil, badRequest("Too many different tags (max. %d)", orgMaxApplyNames)
	}
	var list []finder.Tag
	for _, k := range order {
		inFinder := false
		for _, t := range finderTags {
			inFinder = inFinder || strings.EqualFold(t.Name, names[k].Name)
		}
		if !inFinder {
			list = append(list, names[k])
		}
	}
	return steps, list, nil
}

// orgAddTags adds the step's tags its item does not have yet; nil edit when
// it has them all. The item must still be the one the plan named.
func orgAddTags(t orgTagStep) (*tagEdit, []string, error) {
	fi, err := os.Lstat(t.path)
	if err != nil {
		return nil, nil, errGone(t.path)
	}
	if (t.item != nil && !os.SameFile(t.item, fi)) || fi.Mode()&os.ModeSymlink != 0 {
		return nil, nil, conflict("“%s” has been replaced by another item since", filepath.Base(t.path))
	}
	before, after, err := finder.AddTags(t.path, t.add)
	if err != nil {
		return nil, nil, conflict("%s", tagErr(err))
	}
	if finder.TagsEqual(before, after) {
		return nil, nil, nil
	}
	var added []string
	for _, x := range after {
		if _, had := findTagName(before, x.Name); !had {
			added = append(added, x.Name)
		}
	}
	e := tagEdit{path: t.path, item: fi, before: before, after: after}
	return &e, added, nil
}

func findTagName(list []finder.Tag, name string) (finder.Tag, bool) {
	for _, t := range list {
		if strings.EqualFold(t.Name, name) {
			return t, true
		}
	}
	return finder.Tag{}, false
}

// undoOrganizeTags removes the tags an organize job added, as the change
// each was, and takes the tags it listed off Strom's list. Items that could
// not be reverted but are still there stay undoable in an entry of their
// own (like recordTagUndo).
func (a *API) undoOrganizeTags(label string, edits []tagEdit, listed string, dirs *[]string) error {
	var failed []tagEdit
	var first error
	for _, e := range edits {
		if err := e.undo(); err != nil {
			if first == nil {
				first = err
			}
			if e.check() == nil {
				failed = append(failed, e)
			}
			continue
		}
		*dirs = append(*dirs, filepath.Dir(e.path))
	}
	a.removeStromTagRefs(listed)
	if len(failed) > 0 {
		a.recordTagUndo(label, failed)
	}
	return first
}

// ---------------------------------------------------------------- Strom's tag list

// orgTagList is the list of tags Strom wrote that Finder does not list
// (yet): the sidebar's Tags section shows them next to Finder's.
type orgTagList struct {
	mu sync.Mutex
}

func (a *API) orgTagList() *orgTagList {
	return a.State("organize.tags", func() any { return &orgTagList{} }).(*orgTagList)
}

func (a *API) orgTagsPath() string { return filepath.Join(a.opts.ConfigDir, "organize-tags.json") }

// stromTagEntry is a tag in Strom's list with the jobs that wrote it and
// the folder each wrote it in: undo of one job takes off only its own
// reference (another job's files may carry the tag too), and a folder set
// to Off or forgotten takes off the references in it.
type stromTagEntry struct {
	Name  string        `json:"name"`
	Color string        `json:"color"`
	Refs  []stromTagRef `json:"refs,omitempty"`
}

type stromTagRef struct {
	Job string `json:"job"`
	Dir string `json:"dir"`
}

var stromTagJobSeq atomic.Int64

func (a *API) readStromTags() []stromTagEntry {
	var f struct {
		Tags []stromTagEntry `json:"tags"`
	}
	readJSONFile(a.orgTagsPath(), &f)
	var out []stromTagEntry
	for _, e := range f.Tags {
		t := finder.NormalizeTag(finder.Tag{Name: e.Name, Color: e.Color})
		if t.Name != "" && len(out) < orgMaxListTags {
			e.Name, e.Color = t.Name, t.Color
			out = append(out, e)
		}
	}
	return out
}

func (a *API) writeStromTags(tags []stromTagEntry) error {
	if tags == nil {
		tags = []stromTagEntry{}
	}
	data, err := json.MarshalIndent(map[string]any{"tags": tags}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(a.opts.ConfigDir, 0o700); err != nil {
		return err
	}
	return writeFileAtomicMode(a.orgTagsPath(), data, 0o600)
}

// stromTags returns Strom's own tag list.
func (a *API) stromTags() []finder.Tag {
	l := a.orgTagList()
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []finder.Tag
	for _, e := range a.readStromTags() {
		out = append(out, finder.Tag{Name: e.Name, Color: e.Color})
	}
	return out
}

// addStromTags lists the tags of want that the edits actually added to a
// file, with a reference for this job and its folder dir; it returns the
// job's token for undo ("" when it listed nothing).
func (a *API) addStromTags(want []finder.Tag, edits []tagEdit, dir string) string {
	if len(want) == 0 || len(edits) == 0 {
		return ""
	}
	// the tags as they were written (the first file's spelling and colour)
	var used []finder.Tag
	for _, e := range edits {
		for _, t := range e.after {
			if _, had := findTagName(e.before, t.Name); had {
				continue
			}
			if _, wanted := findTagName(want, t.Name); !wanted {
				continue
			}
			if _, dup := findTagName(used, t.Name); !dup {
				used = append(used, t)
			}
		}
	}
	if len(used) == 0 {
		return ""
	}
	job := strconv.FormatInt(time.Now().UnixNano(), 36) + "-" + strconv.FormatInt(stromTagJobSeq.Add(1), 36)
	ref := stromTagRef{Job: job, Dir: dir}
	l := a.orgTagList()
	l.mu.Lock()
	defer l.mu.Unlock()
	cur := a.readStromTags()
	refs, added := 0, 0
	for _, t := range used {
		i := -1
		for k := range cur {
			if strings.EqualFold(cur[k].Name, t.Name) {
				i = k
				break
			}
		}
		if i < 0 {
			if len(cur) >= orgMaxListTags {
				continue
			}
			t = finder.NormalizeTag(t)
			cur = append(cur, stromTagEntry{Name: t.Name, Color: t.Color})
			i = len(cur) - 1
			added++
		}
		cur[i].Refs = append(cur[i].Refs, ref)
		refs++
	}
	if refs == 0 || a.writeStromTags(cur) != nil {
		return ""
	}
	if added > 0 {
		a.finderBroadcast()
	}
	return job
}

// dropStromTagRefs takes off the references gone selects; a tag that loses
// its last reference leaves the list (one with no references, from before
// they were kept, stays).
func (a *API) dropStromTagRefs(gone func(stromTagRef) bool) {
	l := a.orgTagList()
	l.mu.Lock()
	defer l.mu.Unlock()
	cur := a.readStromTags()
	next := make([]stromTagEntry, 0, len(cur))
	changed, removed := false, false
	for _, e := range cur {
		if len(e.Refs) == 0 {
			next = append(next, e)
			continue
		}
		keep := e.Refs[:0:0]
		for _, r := range e.Refs {
			if gone(r) {
				changed = true
			} else {
				keep = append(keep, r)
			}
		}
		if len(keep) == 0 {
			removed = true
			continue
		}
		e.Refs = keep
		next = append(next, e)
	}
	if changed && a.writeStromTags(next) == nil && removed {
		a.finderBroadcast()
	}
}

// removeStromTagRefs takes off a job's references (its undo).
func (a *API) removeStromTagRefs(job string) {
	if job == "" {
		return
	}
	a.dropStromTagRefs(func(r stromTagRef) bool { return r.Job == job })
}

// purgeStromTags takes off the references in folders off reports (a
// folder set to Off: Off folders forget names too).
func (a *API) purgeStromTags(off func(string) bool) {
	a.dropStromTagRefs(func(r stromTagRef) bool { return r.Dir != "" && off(r.Dir) })
}

// forgetStromTags takes off the references in dir and below ("Forget this
// folder").
func (a *API) forgetStromTags(dir string) {
	a.purgeStromTags(func(x string) bool { return x == dir || strings.HasPrefix(x, dir+"/") })
}

// withStromTags adds Strom's listed tags to Finder's (for GET /api/finder):
// a tag Finder lists already (any case) is not listed twice.
func (a *API) withStromTags(tags []finder.Tag) []finder.Tag {
	out := append([]finder.Tag(nil), tags...)
	for _, t := range a.stromTags() {
		if _, there := findTagName(out, t.Name); !there {
			out = append(out, t)
		}
	}
	return out
}
