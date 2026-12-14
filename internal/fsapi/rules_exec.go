package fsapi

// Folder rules: condition evaluation, token expansion, action execution
// and undo (DESIGN §16.4).

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"strom/internal/finder"
	"strom/internal/platform"
)

// ---------------------------------------------------------------- conditions

// ruleKinds maps kind categories to extensions ("folder" is special).
var ruleKinds = map[string][]string{
	"image":       {"jpg", "jpeg", "png", "gif", "heic", "heif", "tif", "tiff", "bmp", "webp", "svg", "ico", "psd", "raw", "dng", "cr2", "cr3", "nef", "arw", "orf", "rw2", "avif"},
	"video":       {"mp4", "mov", "m4v", "avi", "mkv", "webm", "wmv", "flv", "mpg", "mpeg", "3gp", "mts"},
	"audio":       {"mp3", "m4a", "aac", "wav", "aif", "aiff", "flac", "ogg", "opus", "wma", "caf", "m4b"},
	"pdf":         {"pdf"},
	"document":    {"pdf", "doc", "docx", "odt", "rtf", "txt", "md", "pages", "xls", "xlsx", "ods", "numbers", "ppt", "pptx", "odp", "key", "csv", "epub"},
	"text":        {"txt", "md", "markdown", "csv", "tsv", "json", "xml", "yaml", "yml", "log", "ini", "conf"},
	"archive":     {"zip", "rar", "7z", "tar", "gz", "tgz", "bz2", "tbz", "tbz2", "xz", "txz", "zst", "lz", "lzma", "cpio", "xar"},
	"diskimage":   {"dmg", "iso", "img", "sparseimage", "sparsebundle"},
	"installer":   {"pkg", "mpkg"},
	"application": {"app"},
	"code":        {"go", "js", "mjs", "ts", "tsx", "jsx", "py", "rb", "sh", "zsh", "bash", "swift", "c", "h", "m", "mm", "cpp", "hpp", "cc", "java", "kt", "rs", "php", "html", "htm", "css", "scss", "sql", "lua", "pl"},
}

type ruleCond struct {
	field, op string
	strs      []string // folded string values (is/isNot accept comma lists for ext/kind)
	glob      string
	num       float64   // size bytes / age days
	day       time.Time // added: local start of day
}

// ruleItem is what conditions are evaluated against.
type ruleItem struct {
	path  string
	name  string
	isDir bool // navigable folder (not a package)
	fi    os.FileInfo
	tags  []finder.Tag
	tagOK bool
	// metadata (§17.8), looked up on first use; metaFn nil = stdlib only
	meta   metaData
	metaOK bool
	metaFn func(string) metaData
}

func (it *ruleItem) loadMeta() metaData {
	if !it.metaOK {
		if it.metaFn != nil {
			it.meta = it.metaFn(it.path)
		} else {
			it.meta = readLocalMeta(it.path)
		}
		it.metaOK = true
	}
	return it.meta
}

func (it *ruleItem) ext() string {
	if it.isDir {
		return ""
	}
	return extOf(it.name)
}

func (it *ruleItem) added() time.Time { return ruleDateAdded(it.fi) }

// ageFrom is where the age condition starts counting: the newest of the date
// added, the modification time and the status change time. Each of the
// first two can lie far in the past for an item that has just arrived (a
// Finder copy keeps both dates, curl -R and unpacked archives set an old
// modification date, which on macOS also moves the birth time back), and an
// old file edited yesterday is not old. The status change time is set by
// the arrival itself and by every change, so an item that just arrived or
// changed is never old, and "Downloads older than 30 days → Trash" never
// trashes it.
func (it *ruleItem) ageFrom() time.Time {
	t := ruleDateAdded(it.fi)
	for _, u := range []time.Time{it.fi.ModTime(), ruleChangeTime(it.fi)} {
		if u.After(t) {
			t = u
		}
	}
	return t
}

var ruleSizeRe = regexp.MustCompile(`^(?i)\s*([0-9]+(?:\.[0-9]+)?)\s*([kmgt]?i?b?|bytes?)?\s*$`)

// parseRuleSize parses "10", "10 MB", "1.5GB", "500k", "2 MiB" (decimal
// units like Finder; KiB/MiB/GiB binary).
func parseRuleSize(s string) (float64, error) {
	m := ruleSizeRe.FindStringSubmatch(s)
	if m == nil {
		return 0, fmt.Errorf("invalid size %q (e.g. 10 MB)", s)
	}
	v, _ := strconv.ParseFloat(m[1], 64)
	u := strings.ToLower(m[2])
	mult := 1.0
	if u != "" && !strings.HasPrefix(u, "byte") && u != "b" {
		base := 1000.0
		if strings.Contains(u, "i") {
			base = 1024
		}
		switch u[0] {
		case 'k':
			mult = base
		case 'm':
			mult = base * base
		case 'g':
			mult = base * base * base
		case 't':
			mult = base * base * base * base
		}
	}
	return v * mult, nil
}

var ruleDaysRe = regexp.MustCompile(`^\s*([0-9]+(?:\.[0-9]+)?)\s*(d|days?)?\s*$`)

func parseRuleDays(s string) (float64, error) {
	m := ruleDaysRe.FindStringSubmatch(strings.ToLower(s))
	if m == nil {
		return 0, fmt.Errorf("invalid number of days %q", s)
	}
	v, _ := strconv.ParseFloat(m[1], 64)
	return v, nil
}

// parseRuleDay parses YYYY-MM-DD, "today" or "yesterday" (local time).
// Relative days are resolved at evaluation time.
func parseRuleDay(s string) (rel int, day time.Time, err error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "today":
		return 1, time.Time{}, nil
	case "yesterday":
		return 2, time.Time{}, nil
	}
	t, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(s), time.Local)
	if err != nil {
		return 0, t, fmt.Errorf("invalid date %q (YYYY-MM-DD, today, yesterday)", s)
	}
	return 0, t, nil
}

func startOfDay(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

func compileCondition(c RuleCondition) (ruleCond, error) {
	rc := ruleCond{field: c.Field, op: c.Op}
	v := strings.TrimSpace(ruleValueString(c.Value))
	switch c.Field {
	case "name", "ext", "kind", "tag":
		if v == "" {
			return rc, fmt.Errorf("the %s condition needs a value", c.Field)
		}
		if c.Op == "matches" {
			rc.glob = foldName(v)
			if c.Field == "ext" {
				rc.glob = strings.TrimPrefix(rc.glob, ".")
			}
			if !ruleGlobOK(rc.glob) {
				return rc, fmt.Errorf("invalid pattern %q", v)
			}
			return rc, nil
		}
		vals := []string{v}
		if (c.Field == "ext" || c.Field == "kind") && (c.Op == "is" || c.Op == "isNot") {
			vals = strings.Split(v, ",")
		}
		for _, s := range vals {
			s = foldName(strings.TrimSpace(s))
			if c.Field == "ext" {
				s = strings.TrimPrefix(s, ".")
			}
			if s != "" {
				rc.strs = append(rc.strs, s)
			}
		}
		if len(rc.strs) == 0 {
			return rc, fmt.Errorf("the %s condition needs a value", c.Field)
		}
	case "size":
		n, err := parseRuleSize(v)
		if err != nil {
			return rc, err
		}
		rc.num = n
	case "age":
		n, err := parseRuleDays(v)
		if err != nil {
			return rc, err
		}
		rc.num = n
	case "added", "taken":
		rel, day, err := parseRuleDay(v)
		if err != nil {
			return rc, err
		}
		rc.num = float64(rel)
		rc.day = day
	case "width", "height":
		n, err := strconv.ParseFloat(v, 64)
		if err != nil || n < 0 || math.IsInf(n, 0) || math.IsNaN(n) {
			return rc, fmt.Errorf("invalid number of pixels %q", v)
		}
		rc.num = n
	case "duration":
		n, err := parseDurationValue(v)
		if err != nil {
			return rc, fmt.Errorf("invalid duration %q (seconds or mm:ss)", v)
		}
		rc.num = n
	default:
		return rc, fmt.Errorf("unknown field %q", c.Field)
	}
	return rc, nil
}

func ruleStrMatch(op string, s string, vals []string, glob string) bool {
	switch op {
	case "matches":
		ok, _ := path.Match(glob, s)
		return ok
	case "isNot":
		for _, v := range vals {
			if s == v {
				return false
			}
		}
		return true
	}
	for _, v := range vals {
		switch op {
		case "is":
			if s == v {
				return true
			}
		case "contains":
			if strings.Contains(s, v) {
				return true
			}
		case "startsWith":
			if strings.HasPrefix(s, v) {
				return true
			}
		case "endsWith":
			if strings.HasSuffix(s, v) {
				return true
			}
		}
	}
	return false
}

func ruleNumMatch(op string, x, v float64) bool {
	switch op {
	case "gt":
		return x > v
	case "lt":
		return x < v
	case "is":
		return x == v
	case "isNot":
		return x != v
	}
	return false
}

// kindOf reports whether the item belongs to category cat (or its kind
// label equals cat).
func (it *ruleItem) kindIs(cat string) bool {
	if cat == "folder" {
		return it.isDir
	}
	if it.isDir {
		return false
	}
	ext := it.ext()
	for _, e := range ruleKinds[cat] {
		if e == ext {
			return true
		}
	}
	return false
}

func (it *ruleItem) kindLabel() string {
	pkg := it.fi.IsDir() && !it.isDir
	return foldName(kindFor(it.ext(), it.isDir, pkg))
}

func (it *ruleItem) loadTags() []finder.Tag {
	if !it.tagOK {
		it.tags, _ = finder.ReadTags(it.path)
		it.tagOK = true
	}
	return it.tags
}

func (c *ruleCond) eval(it *ruleItem, now time.Time) bool {
	switch c.field {
	case "name":
		return ruleStrMatch(c.op, foldName(it.name), c.strs, c.glob)
	case "ext":
		return ruleStrMatch(c.op, it.ext(), c.strs, c.glob)
	case "kind":
		if c.op == "is" || c.op == "isNot" {
			hit := false
			label := it.kindLabel()
			for _, v := range c.strs {
				if it.kindIs(v) || label == v {
					hit = true
					break
				}
			}
			return hit == (c.op == "is")
		}
		return ruleStrMatch(c.op, it.kindLabel(), c.strs, c.glob)
	case "tag":
		tags := it.loadTags()
		if c.op == "isNot" {
			for _, t := range tags {
				if foldName(t.Name) == c.strs[0] {
					return false
				}
			}
			return true
		}
		for _, t := range tags {
			if ruleStrMatch(c.op, foldName(t.Name), c.strs, c.glob) {
				return true
			}
		}
		return false
	case "size":
		if it.isDir {
			return false
		}
		return ruleNumMatch(c.op, float64(it.fi.Size()), c.num)
	case "age":
		days := now.Sub(it.ageFrom()).Hours() / 24
		if c.op == "is" || c.op == "isNot" {
			days = math.Floor(days)
		}
		return ruleNumMatch(c.op, days, c.num)
	case "width", "height", "duration":
		m := it.loadMeta()
		x := float64(m.width)
		switch c.field {
		case "height":
			x = float64(m.height)
		case "duration":
			x = m.duration
		}
		if x <= 0 {
			return false // unknown
		}
		return ruleNumMatch(c.op, x, c.num)
	case "added", "taken":
		day := c.day
		switch c.num {
		case 1:
			day = startOfDay(now)
		case 2:
			day = startOfDay(now).AddDate(0, 0, -1)
		}
		var added time.Time
		if c.field == "taken" {
			added = it.loadMeta().taken
			if added.IsZero() {
				return c.op == "isNot" // no date taken
			}
			added = added.Local()
		} else {
			added = it.added()
		}
		next := day.AddDate(0, 0, 1)
		switch c.op {
		case "is":
			return !added.Before(day) && added.Before(next)
		case "isNot":
			return added.Before(day) || !added.Before(next)
		case "gt":
			return !added.Before(next)
		case "lt":
			return added.Before(day)
		}
	}
	return false
}

type compiledRule struct {
	Rule
	conds []ruleCond
	// hiddenOK/tempOK: a condition names hidden items / temp extensions
	hiddenOK bool
	tempOK   map[string]bool
}

var ruleTempExts = []string{"download", "crdownload", "part", "tmp"}

// ruleTempName reports whether name has the extension of a download in
// progress or a temp file.
func ruleTempName(name string) bool {
	ext := extOf(name)
	for _, t := range ruleTempExts {
		if ext == t {
			return true
		}
	}
	return false
}

func compileRule(r Rule) (*compiledRule, error) {
	cr := &compiledRule{Rule: r, tempOK: map[string]bool{}}
	for _, c := range r.Conditions {
		rc, err := compileCondition(c)
		if err != nil {
			return nil, err
		}
		cr.conds = append(cr.conds, rc)
		v := strings.ToLower(ruleValueString(c.Value))
		if c.Field == "name" && strings.HasPrefix(strings.TrimSpace(v), ".") {
			cr.hiddenOK = true
		}
		if c.Field == "name" || c.Field == "ext" {
			for _, t := range ruleTempExts {
				if strings.Contains(v, t) {
					cr.tempOK[t] = true
				}
			}
		}
	}
	return cr, nil
}

// skipName reports items the engine ignores unless a condition names them:
// hidden items, downloads in progress and temp files.
func (cr *compiledRule) skipName(name string) bool {
	if strings.HasPrefix(name, ".strom-") {
		return true
	}
	if strings.HasPrefix(name, ".") && !cr.hiddenOK {
		return true
	}
	return ruleTempName(name) && !cr.tempOK[extOf(name)]
}

func (cr *compiledRule) matches(it *ruleItem, now time.Time) bool {
	if len(cr.conds) == 0 {
		return false
	}
	any := cr.Match == "any"
	for i := range cr.conds {
		ok := cr.conds[i].eval(it, now)
		if any && ok {
			return true
		}
		if !any && !ok {
			return false
		}
	}
	return !any
}

// ---------------------------------------------------------------- tokens

// expandRuleTokens replaces {YYYY} {MM} {DD} (date added, fallback mtime)
// {T} {TY} {TM} {TD} (date taken from the stdlib EXIF reader, fallback
// mtime), {ext} and {name} for the item at p.
func expandRuleTokens(s, p string, fi os.FileInfo) string {
	return expandRuleTokensMeta(s, p, fi, nil)
}

// ruleNeedsTaken reports whether s uses a date-taken token.
func ruleNeedsTaken(s string) bool {
	return strings.Contains(s, "{T}") || strings.Contains(s, "{TY}") || strings.Contains(s, "{TM}") || strings.Contains(s, "{TD}")
}

// expandRuleTokensMeta is expandRuleTokens with a metadata lookup (nil =
// stdlib reader).
func expandRuleTokensMeta(s, p string, fi os.FileInfo, metaFn func(string) metaData) string {
	return expandRuleTokensEsc(s, p, fi, metaFn, func(v string) string { return v })
}

// expandRuleTokensMask is expandRuleTokensMeta for a rename mask. {name} and
// {ext} are the item's own text, not tokens: a "[" in them is written as
// "[[]", which the mask engine turns back into "[", so "T-Shirt [M].pdf"
// keeps its "[M]" instead of getting the month.
func expandRuleTokensMask(s, p string, fi os.FileInfo, metaFn func(string) metaData) string {
	return expandRuleTokensEsc(s, p, fi, metaFn, func(v string) string { return strings.ReplaceAll(v, "[", "[[]") })
}

// expandRuleTokensEsc expands the tokens; esc rewrites the item's name and
// extension before they are inserted.
func expandRuleTokensEsc(s, p string, fi os.FileInfo, metaFn func(string) metaData, esc func(string) string) string {
	if !strings.Contains(s, "{") {
		return s
	}
	if ruleNeedsTaken(s) {
		var t time.Time
		if metaFn != nil {
			t = metaFn(p).taken
		} else {
			t = readLocalMeta(p).taken
		}
		if t.IsZero() && fi != nil {
			t = fi.ModTime()
		}
		if t.IsZero() {
			t = time.Now()
		}
		t = t.Local()
		s = strings.NewReplacer(
			"{T}", strconv.Itoa(t.Year())+"-"+pad2(int(t.Month()))+"-"+pad2(t.Day()),
			"{TY}", strconv.Itoa(t.Year()),
			"{TM}", pad2(int(t.Month())),
			"{TD}", pad2(t.Day()),
		).Replace(s)
	}
	var d time.Time
	if fi != nil {
		d = ruleDateAdded(fi)
	}
	if d.IsZero() || d.Unix() <= 0 {
		if fi != nil {
			d = fi.ModTime()
		} else {
			d = time.Now()
		}
	}
	d = d.Local()
	isDir := fi != nil && fi.IsDir() && !isPackageName(filepath.Base(p))
	base, ext := maskSplitName(filepath.Base(p), isDir)
	if base == "." || base == ".." {
		base = "_"
	}
	return strings.NewReplacer(
		"{YYYY}", strconv.Itoa(d.Year()),
		"{MM}", pad2(int(d.Month())),
		"{DD}", pad2(d.Day()),
		"{ext}", esc(strings.ToLower(ext)),
		"{name}", esc(base),
	).Replace(s)
}

// ---------------------------------------------------------------- undo

type ruleUndoStep struct {
	kind       string // move | created | trash | tags | mkdir
	from, to   string // move: from → to; trash: orig → trash location
	sig        treeSig
	id         os.FileInfo // trash: what was at to right after the move (sameItem)
	restorable bool
	tagEdit    tagEdit // tags: the change the step made
}

// ruleTrashStep records that orig went to the Trash (tr), with what it is
// there, so undo puts back only that item.
func ruleTrashStep(orig string, tr platform.TrashResult) ruleUndoStep {
	s := ruleUndoStep{kind: "trash", from: orig, to: tr.Target, restorable: tr.Restorable && tr.Target != ""}
	if s.restorable {
		s.id = itemID(tr.Target)
	}
	return s
}

// ruleUndoStepHook runs before each step of a rule undo (tests: a slow undo).
var ruleUndoStepHook func(s ruleUndoStep)

func (a *API) undoRuleStep(s ruleUndoStep) error {
	if h := ruleUndoStepHook; h != nil {
		h(s)
	}
	switch s.kind {
	case "move":
		if !pathExists(s.to) {
			return errGone(s.to)
		}
		if fi, err := os.Lstat(s.from); err == nil {
			ti, _ := os.Lstat(s.to)
			if ti == nil || !os.SameFile(fi, ti) {
				return errOccupied(s.from)
			}
		}
		if !isDirPath(filepath.Dir(s.from)) {
			return conflict("The original folder “%s” no longer exists", filepath.Dir(s.from))
		}
		if err := platform.MovePath(s.to, s.from); err != nil {
			return errors.New(errMessage(err))
		}
		a.NotifyChanged(filepath.Dir(s.from), filepath.Dir(s.to))
	case "created":
		if err := checkUnchanged(s.to, s.sig); err != nil {
			return err
		}
		if _, _, err := a.trashItem(s.to); err != nil {
			return errors.New(errMessage(err))
		}
		a.NotifyChanged(filepath.Dir(s.to))
	case "trash":
		if !s.restorable {
			return nil // Finder owns Put Back for it
		}
		if !sameItem(s.to, s.id) {
			return errNotInTrash(s.from)
		}
		if pathExists(s.from) {
			return errOccupied(s.from)
		}
		if err := platform.RestoreFromTrash(s.to, s.from); err != nil {
			return errors.New(errMessage(err))
		}
		a.NotifyChanged(filepath.Dir(s.from))
	case "tags":
		if err := s.tagEdit.undo(); err != nil {
			return err
		}
		a.NotifyChanged(filepath.Dir(s.from))
	case "mkdir":
		if os.Remove(s.to) == nil { // only if empty
			a.NotifyChanged(filepath.Dir(s.to))
		}
	}
	return nil
}

// recordRuleUndo registers one undo entry for a run of rule ruleID. An item
// the undo puts back where the run found it (a move, rename or trash step
// undone) is noted in that rule's memo (rulesEngine.noteUndone): otherwise
// the rule would count it as new and handle it again at its next run. The
// rule holds those paths (holdUndone) from before the first step until the
// note: every restored item schedules the rule's folder, and an undo can
// outlast the debounce and stable wait (a large move back across volumes).
func (a *API) recordRuleUndo(ruleID, label string, steps []ruleUndoStep) {
	if len(steps) == 0 {
		return
	}
	steps = append([]ruleUndoStep(nil), steps...)
	var paths []string
	for _, s := range steps {
		p := s.to
		if s.kind == "move" || s.kind == "tags" || s.kind == "trash" {
			p = s.from
		}
		if s.kind != "mkdir" && p != "" && len(paths) < undoMaxPaths {
			paths = append(paths, p)
		}
	}
	a.RecordUndoEx(label, UndoSourceRule, paths, func() error {
		// put back by this undo: a later step of the same run moved or
		// trashed the item and undoing that brought it back, possibly as a
		// new file (a move across volumes), so a tag step on it skips the
		// identity check
		restored := map[string]bool{}
		var held []string
		for _, s := range steps {
			if s.kind == "move" || (s.kind == "trash" && s.restorable) {
				held = append(held, s.from)
			}
		}
		e := a.runningRulesEngine()
		if e != nil {
			e.holdUndone(ruleID, held)
			defer e.releaseUndone(ruleID, held)
		}
		for i := len(steps) - 1; i >= 0; i-- {
			s := steps[i]
			if s.kind == "tags" && restored[s.from] {
				s.tagEdit.item = nil
			}
			if err := a.undoRuleStep(s); err != nil {
				e.noteUndone(ruleID, restored)
				a.recordRuleUndo(ruleID, label, steps[:i+1]) // QA2-13: the rest stays undoable
				return err
			}
			if s.kind == "move" || (s.kind == "trash" && s.restorable) {
				restored[s.from] = true
			}
		}
		e.noteUndone(ruleID, restored)
		return nil
	})
}

// runningRulesEngine returns the rules engine if it has been created (nil
// otherwise; its methods accept a nil receiver where noted).
func (a *API) runningRulesEngine() *rulesEngine {
	if v, ok := a.lookupState("rules"); ok {
		return v.(*rulesEngine)
	}
	return nil
}

// ---------------------------------------------------------------- actions

// RuleResult is one applied (or failed) action step.
type RuleResult struct {
	Path   string `json:"path"`
	Action string `json:"action"`
	Target string `json:"target,omitempty"`
	Error  string `json:"error,omitempty"`
}

// ruleExec carries the state of one rule run.
type ruleExec struct {
	a        *API
	e        *rulesEngine
	ctx      context.Context
	rule     *compiledRule
	steps    []ruleUndoStep
	dirs     []string
	produced []string // items created or moved by the run (loop guard)
	planned  map[string]bool
	dry      bool
	origin   string // dry runs: the item being planned (its later paths don't exist yet)
	// cloudSkipped: items skipped because they are cloud-only (AD-6).
	cloudSkipped map[string]bool
	// noSuggestion: items Strom Mind found no place for (propose-place);
	// like a failed item they are not retried while Strom runs but after a
	// restart, when Strom Mind may know more
	noSuggestion map[string]bool
	// cut: the last apply stopped because the run was cancelled.
	cut bool
}

// mkdirAll creates dir (recording the folders it created for undo).
func (x *ruleExec) mkdirAll(dir string) error {
	if isDirPath(dir) {
		return nil
	}
	var missing []string
	for d := dir; d != "/" && d != "." && !pathExists(d); d = filepath.Dir(d) {
		missing = append(missing, d)
	}
	if x.dry {
		return nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	// parents first, so undo (reverse order) removes children first
	for i := len(missing) - 1; i >= 0; i-- {
		x.steps = append(x.steps, ruleUndoStep{kind: "mkdir", to: missing[i]})
		x.dirs = append(x.dirs, filepath.Dir(missing[i]))
	}
	return nil
}

// metaOf reads the metadata of the item that is at cur. A dry run plans
// paths that don't exist (after a planned move or rename), so the metadata
// comes from the item itself: Test shows the date taken that Run Now uses.
func (x *ruleExec) metaOf(cur string) metaData {
	if x.dry && x.origin != "" {
		return x.a.metaOne(x.origin)
	}
	return x.a.metaOne(cur)
}

func (x *ruleExec) dest(to, cur string, fi os.FileInfo) (string, error) {
	p, err := x.a.cleanPath(expandRuleTokensMeta(to, cur, fi, x.metaOf))
	if err != nil {
		return "", err
	}
	if err := guardWritable(p); err != nil {
		return "", err
	}
	return p, nil
}

// freeTarget resolves the target path dir/name with the conflict policy.
// skip=true: leave the item alone. replaceOld: existing item to trash.
func (x *ruleExec) freeTarget(src, dir, name, policy string, isDir bool) (target string, skip bool, replaceOld string, err error) {
	target = filepath.Join(dir, name)
	taken := x.planned[target]
	ti, lerr := os.Lstat(target)
	if lerr != nil && !errors.Is(lerr, fs.ErrNotExist) {
		return "", false, "", lerr
	}
	if lerr == nil {
		if si, err := os.Lstat(src); err == nil && os.SameFile(si, ti) {
			if target == src {
				return target, false, "", nil // already there
			}
			lerr = fs.ErrNotExist // case-only rename of itself
		} else {
			taken = true
		}
	}
	if !taken {
		return target, false, "", nil
	}
	switch policy {
	case policySkip:
		return target, true, "", nil
	case policyReplace:
		if lerr == nil {
			if ti.IsDir() != isDir {
				return "", false, "", badRequest("A folder and a file can't replace each other")
			}
			if ti.IsDir() {
				return "", false, "", badRequest("An existing folder isn't replaced by folder rules: %s", target)
			}
			return target, false, target, nil
		}
		return target, false, "", nil
	}
	t := platform.UniquePath(dir, name, isDir)
	for n := 2; x.planned[t] && n < 10000; n++ {
		t = filepath.Join(dir, numberedName(name, n, isDir))
	}
	return t, false, "", nil
}

// replaceOld puts cur at target over the existing old item without
// destroying old before the new content is complete (A-02), and records the
// Trash step for undo.
func (x *ruleExec) replaceOld(cur, target, old string, move bool) error {
	rr, err := x.a.replaceInto(cur, target, move, nil)
	if err != nil {
		return err
	}
	x.steps = append(x.steps, ruleTrashStep(old, rr.trash))
	x.dirs = append(x.dirs, filepath.Dir(old))
	return nil
}

// ruleRenameMask returns the mask of a rename action as the mask engine
// takes it: the new name without the extension, which the item keeps. Until
// 1.2.0 the rule editor's placeholder and the user guide showed
// "{YYYY}-{MM}-{DD} {name}.{ext}", so a mask that ends in ".{ext}" (or
// ".[E]") would give the item its extension twice: that ending is dropped.
func ruleRenameMask(m string) string {
	for _, suffix := range []string{".{ext}", ".[E]"} {
		if strings.HasSuffix(m, suffix) && len(m) > len(suffix) {
			return strings.TrimSuffix(m, suffix)
		}
	}
	return m
}

// ruleMaskCounterMax bounds the search for a free [C] number.
const ruleMaskCounterMax = 10000

// ruleMaskName is the name the rename mask gives the item at me.Path. A
// rule renames one item at a time, so [C] can't count the items of a
// selection as in Multi-Rename: it is the first number from 1 that gives a
// name not taken in the folder (nor planned earlier in this run). With a
// fixed number every item would get the first item's name, and "Replace"
// would send each earlier one to the Trash.
func (x *ruleExec) ruleMaskName(me maskEntry, mask string) (string, error) {
	nth := func(n int) (string, error) {
		return maskRenameEntry(me, &MaskOptions{Mask: &mask, Start: jsNum{text: strconv.Itoa(n), isNum: true, num: float64(n)}})
	}
	name, err := nth(1)
	if err != nil || !strings.Contains(mask, "[C]") {
		return name, err
	}
	if second, err := nth(2); err != nil || second == name {
		return name, err // "[C]" is not a counter token here (written as text)
	}
	dir := filepath.Dir(me.Path)
	ci, _ := os.Lstat(me.Path)
	for n := 1; n <= ruleMaskCounterMax; n++ {
		if n > 1 {
			if name, err = nth(n); err != nil {
				return "", err
			}
		}
		target := filepath.Join(dir, name)
		if target == me.Path {
			return name, nil // it has that name already
		}
		if x.planned[target] {
			continue
		}
		ti, err := os.Lstat(target)
		if errors.Is(err, fs.ErrNotExist) || err == nil && ci != nil && os.SameFile(ci, ti) {
			return name, nil
		}
	}
	return name, nil // all taken: the rule's conflict policy decides
}

// renameKeepingOthers renames cur to target; an existing, different item
// at target is never overwritten (a case-only rename of the same file is
// fine).
func renameKeepingOthers(cur, target string) error {
	if ti, err := os.Lstat(target); err == nil {
		if ci, cerr := os.Lstat(cur); cerr != nil || !os.SameFile(ci, ti) {
			return errExists("An item named “%s” already exists", filepath.Base(target))
		}
		return os.Rename(cur, target)
	}
	return platform.RenameNoReplace(cur, target)
}

// apply runs the rule's actions on p. It returns the results and whether
// anything changed.
func (x *ruleExec) apply(p string) ([]RuleResult, bool) {
	var out []RuleResult
	cur := p
	changed := false
	var dryFi os.FileInfo // dry runs: the item's info at its planned path
	x.cut = false
	for _, ac := range x.rule.Actions {
		if x.ctx.Err() != nil {
			out = append(out, RuleResult{Path: cur, Action: ac.Type, Error: "Cancelled"})
			x.cut = true
			break
		}
		fi, err := os.Lstat(cur)
		if x.dry && dryFi != nil {
			fi, err = dryFi, nil
		}
		if err != nil {
			out = append(out, RuleResult{Path: cur, Action: ac.Type, Error: errMessage(err)})
			break
		}
		if x.dry {
			if dryFi == nil {
				x.origin = cur
			}
			dryFi = fi
		}
		res := RuleResult{Path: cur, Action: ac.Type}
		next, did, stop, err := x.step(ac, cur, fi, &res)
		if err != nil {
			res.Error = errMessage(err)
			out = append(out, res)
			x.cut = x.ctx.Err() != nil
			break
		}
		if did || x.dry || res.Error != "" {
			out = append(out, res)
		}
		changed = changed || did
		cur = next
		if stop {
			break
		}
	}
	return out, changed
}

// step performs (or, dry, plans) one action. next is the item's path
// afterwards; stop ends the chain for this item.
func (x *ruleExec) step(ac RuleAction, cur string, fi os.FileInfo, res *RuleResult) (next string, did, stop bool, err error) {
	isDir := fi.IsDir()
	switch ac.Type {
	case "move", "copy":
		dir, err := x.dest(ac.To, cur, fi)
		if err != nil {
			return cur, false, true, err
		}
		if isDir && intoItself(cur, dir) {
			return cur, false, true, badRequest("A folder can't be placed into itself: %s", filepath.Base(cur))
		}
		if ac.Type == "move" && sameDir(filepath.Dir(cur), dir) {
			res.Target = cur
			return cur, false, false, nil // already there
		}
		// leave guard: a rule runs unattended, so it only writes into a
		// synced folder or onto a share the owner allowed (asked when the
		// rule is saved; Settings › Privacy & Security). The dry run says so.
		if lerr := x.a.leaveUnattended([]string{x.leaveSource(cur)}, dir, leaveFiles); lerr != nil {
			res.Target = filepath.Join(dir, filepath.Base(cur))
			res.Error = ruleLeaveText(lerr)
			return cur, false, true, nil
		}
		if err := x.mkdirAll(dir); err != nil {
			return cur, false, true, err
		}
		target, skip, old, err := x.freeTarget(cur, dir, filepath.Base(cur), ac.Conflict, isDir)
		if err != nil {
			return cur, false, true, err
		}
		res.Target = target
		if skip {
			res.Error = "Skipped: an item with this name already exists"
			return cur, false, true, nil
		}
		if x.dry {
			x.planned[target] = true
			if ac.Type == "move" {
				return target, false, false, nil
			}
			return cur, false, false, nil
		}
		replaced := false
		if old != "" {
			if err := x.replaceOld(cur, target, old, ac.Type == "move"); err != nil {
				return cur, false, true, err
			}
			replaced = true
		}
		if ac.Type == "move" {
			if !replaced {
				if _, err := platform.MovePathReport(cur, target); err != nil {
					var pe *platform.PartialMoveError
					if !errors.As(err, &pe) {
						return cur, false, true, err
					}
				}
			}
			x.steps = append(x.steps, ruleUndoStep{kind: "move", from: cur, to: target})
			x.dirs = append(x.dirs, filepath.Dir(cur), dir)
			x.produced = append(x.produced, target)
			return target, true, false, nil
		}
		if !replaced {
			if _, err := platform.CopyTreeCtl(cur, target, nil); err != nil {
				return cur, false, true, err
			}
		}
		x.created(target)
		x.dirs = append(x.dirs, dir)
		return cur, true, false, nil

	case "rename":
		mask := expandRuleTokensMask(ruleRenameMask(ac.Mask), cur, fi, x.metaOf)
		me := maskEntry{Path: cur, Name: filepath.Base(cur), IsDir: isDir && !isPackageName(filepath.Base(cur)), Mtime: fi.ModTime()}
		if maskNeedsMeta(&MaskOptions{Mask: &mask}) {
			m := x.metaOf(cur)
			me.Meta = &m
		}
		name, err := x.ruleMaskName(me, mask)
		if err != nil {
			return cur, false, true, err
		}
		dir := filepath.Dir(cur)
		if name == filepath.Base(cur) {
			res.Target = cur
			return cur, false, false, nil
		}
		target, skip, old, err := x.freeTarget(cur, dir, name, ac.Conflict, isDir)
		if err != nil {
			return cur, false, true, err
		}
		res.Target = target
		if skip {
			res.Error = "Skipped: an item with this name already exists"
			return cur, false, true, nil
		}
		if x.dry {
			x.planned[target] = true
			return target, false, false, nil
		}
		if old != "" {
			if err := x.replaceOld(cur, target, old, true); err != nil {
				return cur, false, true, err
			}
		} else if err := renameKeepingOthers(cur, target); err != nil {
			return cur, false, true, err
		}
		x.steps = append(x.steps, ruleUndoStep{kind: "move", from: cur, to: target})
		x.dirs = append(x.dirs, dir)
		x.produced = append(x.produced, target)
		return target, true, false, nil

	case "tag", "untag":
		res.Target = strings.Join(ac.Tags, ", ")
		x.a.finderState() // test-mode attribute naming
		var add []finder.Tag
		var rm []string
		if ac.Type == "tag" {
			for _, n := range ac.Tags {
				add = append(add, x.a.ruleTag(n))
			}
		} else {
			rm = ac.Tags
		}
		if x.dry {
			// leave guard: say that the tag would not be written (the
			// item may be a planned path: its tags are the origin's)
			if old, err := finder.ReadTags(x.leaveSource(cur)); ac.Type == "tag" && (err != nil || tagsWouldChange(old, add, nil)) {
				if lerr := x.a.leaveUnattendedTags(filepath.Dir(cur)); lerr != nil {
					res.Error = ruleLeaveText(lerr)
					return cur, false, true, nil
				}
			}
			return cur, false, false, nil
		}
		old, err := finder.ReadTags(cur)
		if err != nil {
			return cur, false, true, errors.New(tagErr(err))
		}
		if !tagsWouldChange(old, add, rm) {
			return cur, false, false, nil
		}
		// leave guard: a tag written onto a synced file travels with it, and
		// a rule runs unattended: only in a folder the owner allowed (asked
		// when the rule is saved). Untag sends nothing new.
		if ac.Type == "tag" {
			if lerr := x.a.leaveUnattendedTags(filepath.Dir(cur)); lerr != nil {
				res.Error = ruleLeaveText(lerr)
				return cur, false, true, nil
			}
		}
		before, after, err := finder.UpdateTags(cur, add, rm)
		if err != nil {
			return cur, false, true, errors.New(tagErr(err))
		}
		if finder.TagsEqual(before, after) {
			return cur, false, false, nil
		}
		x.steps = append(x.steps, ruleUndoStep{kind: "tags", from: cur, tagEdit: newTagEdit(cur, before, after)})
		x.dirs = append(x.dirs, filepath.Dir(cur))
		return cur, true, false, nil

	case "trash":
		res.Target = "Trash"
		if x.dry {
			return cur, false, true, nil
		}
		tr, warn, err := x.a.trashItem(cur)
		if err != nil {
			return cur, false, true, err
		}
		if tr.Target != "" {
			res.Target = tr.Target
		}
		if warn != "" {
			res.Error = warn
		}
		x.steps = append(x.steps, ruleTrashStep(cur, tr))
		x.dirs = append(x.dirs, filepath.Dir(cur))
		return cur, true, true, nil

	case "extract":
		if isDir || supportedArchive(cur) == "" {
			return cur, false, true, badRequest("Not an archive Strom can extract: %s", filepath.Base(cur))
		}
		if skip, err := x.skipCloudOnly(cur, fi, res); skip || err != nil {
			return cur, false, true, err
		}
		dir := filepath.Dir(cur)
		if ac.To != "" {
			if dir, err = x.dest(ac.To, cur, fi); err != nil {
				return cur, false, true, err
			}
			if lerr := x.a.leaveUnattended([]string{x.leaveSource(cur)}, dir, leaveFiles); lerr != nil { // leave guard
				res.Error = ruleLeaveText(lerr)
				return cur, false, true, nil
			}
		}
		if err := x.mkdirAll(dir); err != nil {
			return cur, false, true, err
		}
		if x.dry {
			if err := x.a.ruleExtractCheck(cur, dir); err != nil {
				return cur, false, true, err
			}
			t, _, _, _ := x.freeTarget(cur, dir, archiveBaseName(cur), policyKeepBoth, true)
			x.planned[t] = true
			res.Target = t
			return cur, false, false, nil
		}
		target, err := x.a.ruleExtract(x.ctx, cur, dir)
		if err != nil {
			return cur, false, true, err
		}
		res.Target = target
		x.created(target)
		x.dirs = append(x.dirs, dir)
		return cur, true, false, nil

	case "compress":
		if skip, err := x.skipCloudOnly(cur, fi, res); skip || err != nil {
			return cur, false, true, err
		}
		dir := filepath.Dir(cur)
		if ac.To != "" {
			if dir, err = x.dest(ac.To, cur, fi); err != nil {
				return cur, false, true, err
			}
			if lerr := x.a.leaveUnattended([]string{x.leaveSource(cur)}, dir, leaveFiles); lerr != nil { // leave guard
				res.Error = ruleLeaveText(lerr)
				return cur, false, true, nil
			}
		}
		if err := x.mkdirAll(dir); err != nil {
			return cur, false, true, err
		}
		name := filepath.Base(cur) + ".zip"
		if x.dry {
			t, _, _, _ := x.freeTarget(cur, dir, name, policyKeepBoth, false)
			x.planned[t] = true
			res.Target = t
			return cur, false, false, nil
		}
		// under a hidden temp name until complete, like a compress job
		// (adverse-storage#1): never a partial archive under the real name
		created, err := stageNew(dir, name, false, func(tmp string) error {
			return writeZipNew(tmp, []string{cur}, filepath.Dir(cur), nil)
		}, false)
		if err != nil {
			return cur, false, true, err
		}
		res.Target = created
		x.created(created)
		x.dirs = append(x.dirs, dir)
		return cur, true, false, nil

	case "propose-place":
		return x.proposePlace(ac, cur, fi, res)

	case "shortcut", "script":
		label := ac.Shortcut
		if ac.Type == "script" {
			label = strings.TrimPrefix(ac.Script, "script:")
		}
		res.Target = label
		if x.dry {
			return cur, false, false, nil
		}
		var r actRun
		if ac.Type == "shortcut" {
			r = x.e.shortcut(x.ctx, ac.Shortcut, []string{cur}, filepath.Dir(cur))
		} else {
			act, ok := x.a.findAction(ac.Script)
			switch {
			case !ok:
				return cur, false, true, badRequest("The script %s was not found in the actions folder", label)
			case act.Blocked != "":
				return cur, false, true, badRequest("The script %s was not run: %s", label, act.Blocked)
			case act.file == "":
				return cur, false, true, badRequest("Not a script: %s", label)
			}
			argv, err := actInterpreter(act.file)
			if err != nil {
				return cur, false, true, err
			}
			r = actExec(x.ctx, append(argv, cur), filepath.Dir(cur), []string{cur})
		}
		x.dirs = append(x.dirs, filepath.Dir(cur))
		if fi.IsDir() {
			x.dirs = append(x.dirs, cur)
		}
		if !r.OK {
			msg := strings.TrimSpace(r.Stderr)
			if msg == "" {
				msg = fmt.Sprintf("exit code %d", r.Code)
			}
			return cur, false, true, errors.New(msg)
		}
		if !pathExists(cur) { // the shortcut/script moved or deleted it
			return cur, true, true, nil
		}
		return cur, true, false, nil
	}
	return cur, false, true, badRequest("Unknown action %s", ac.Type)
}

func (x *ruleExec) created(p string) {
	if s, err := signature(p); err == nil {
		x.steps = append(x.steps, ruleUndoStep{kind: "created", to: p, sig: s})
	}
	x.produced = append(x.produced, p)
}

// tagsWouldChange reports whether ChangeTags(add, rm) would modify cur.
func tagsWouldChange(cur []finder.Tag, add []finder.Tag, rm []string) bool {
	for _, n := range rm {
		for _, t := range cur {
			if strings.EqualFold(t.Name, strings.TrimSpace(n)) {
				return true
			}
		}
	}
	for _, a := range add {
		found := false
		for _, t := range cur {
			if strings.EqualFold(t.Name, a.Name) {
				found = true
				break
			}
		}
		if !found {
			return true
		}
	}
	return false
}

// ruleTag resolves a tag name to a Tag with Finder's colour for the
// standard colour tags and the user's known tags.
func (a *API) ruleTag(name string) finder.Tag {
	for _, t := range finder.KnownTags(a.opts.Home) {
		if strings.EqualFold(t.Name, name) {
			return finder.Tag{Name: name, Color: t.Color}
		}
	}
	for _, t := range finder.DefaultTags {
		if strings.EqualFold(t.Name, name) {
			return finder.Tag{Name: name, Color: t.Color}
		}
	}
	return finder.Tag{Name: name, Color: "none"}
}

// skipCloudOnly reports whether a compress, extract or propose-place of cur
// must be skipped because it would read cloud-only content (AD-6); the
// reason goes into the rule log. The chain stops for the item, so a later
// action (for example trashing the archive after extracting it) never runs
// on it.
func (x *ruleExec) skipCloudOnly(cur string, fi os.FileInfo, res *RuleResult) (bool, error) {
	n, err := ruleCloudOnly(x.ctx, cur, fi)
	if err != nil {
		return false, err
	}
	if n == 0 {
		return false, nil
	}
	res.Error = ruleCloudSkipText(fi.IsDir(), n)
	if !x.dry {
		if x.cloudSkipped == nil {
			x.cloudSkipped = map[string]bool{}
		}
		x.cloudSkipped[cur] = true
	}
	return true, nil
}

// Limits of extraction by folder rules (tests lower them). A rule runs
// unattended, often on whatever lands in Downloads, so it extracts an
// archive only when everything in it adds up to at most rulesExtractMax and
// still leaves rulesExtractReserve free on the destination volume. Zip and
// tar members can't write more than they declare (the readers enforce it),
// so the check before extracting bounds what is written; "Extract to
// folder" has no such limit.
var (
	rulesExtractMax     int64 = 16e9
	rulesExtractReserve int64 = 1e9
	rulesFreeSpace            = volumeFree
)

// ruleExtractFits reports why ix (the index of arch) must not be extracted
// into dest by a rule, or nil.
func ruleExtractFits(ix *archIndex, arch, dest string) error {
	_, total := ix.subtreeSize(ix.root)
	name := filepath.Base(arch)
	if total > rulesExtractMax {
		return badRequest("Not extracted: “%s” would take %s; folder rules extract archives up to %s (use Extract to folder)", name, ruleSize(total), ruleSize(rulesExtractMax))
	}
	d := dest
	for d != "/" && d != "." && !pathExists(d) {
		d = filepath.Dir(d)
	}
	if free, ok := rulesFreeSpace(d); ok && total > free-rulesExtractReserve {
		return badRequest("Not extracted: “%s” would take %s, and only %s are free on the volume (folder rules leave %s free)", name, ruleSize(total), ruleSize(max(free, 0)), ruleSize(rulesExtractReserve))
	}
	return nil
}

// ruleExtractCheck is ruleExtractFits for a dry run.
func (a *API) ruleExtractCheck(arch, dest string) error {
	ix, err := a.archives().acquire(archRef{Archive: arch, Format: supportedArchive(arch)})
	if err != nil {
		return err
	}
	defer ix.release()
	return ruleExtractFits(ix, arch, dest)
}

// ruleSize formats n bytes like Finder (decimal units).
func ruleSize(n int64) string {
	f := func(v float64, unit string) string {
		return strings.TrimSuffix(strconv.FormatFloat(v, 'f', 1, 64), ".0") + " " + unit
	}
	switch {
	case n >= 1e9:
		return f(float64(n)/1e9, "GB")
	case n >= 1e6:
		return f(float64(n)/1e6, "MB")
	case n >= 1e3:
		return f(float64(n)/1e3, "KB")
	}
	return strconv.FormatInt(n, 10) + " bytes"
}

// ruleExtract extracts arch into a new folder in dest (like /api/extract
// mode "folder") and returns that folder. It stops when ctx ends (Strom
// quits) and removes what it had written.
func (a *API) ruleExtract(ctx context.Context, arch, dest string) (string, error) {
	format := supportedArchive(arch)
	if format == "" {
		return "", errUnsupportedArchive(filepath.Base(arch))
	}
	ix, err := a.archives().acquire(archRef{Archive: arch, Format: format})
	if err != nil {
		return "", err
	}
	defer ix.release()
	if err := ruleExtractFits(ix, arch, dest); err != nil {
		return "", err
	}
	target, err := createUnique(dest, archiveBaseName(arch), true)
	if err != nil {
		return "", err
	}
	ctl := &platform.CopyControl{Ctx: ctx, Wait: ctx.Err}
	if _, _, err := ix.extractNodeCtl(ix.root, target, ctl); err != nil {
		os.RemoveAll(target)
		if ctx.Err() != nil {
			return "", errors.New("Cancelled")
		}
		return "", errArchive(err)
	}
	return target, nil
}

// proposePlace asks Strom Mind where the item belongs and adds a "place"
// proposal to the inbox (§19.11 iPhone Inbox). With autoFile and a
// confidence ≥ minConfidence the proposal is accepted right away through
// the normal accept path (regular move with its own undo entry). Dry runs
// report the suggested folder without adding anything. No suggestion is
// not an error: the chain continues.
func (x *ruleExec) proposePlace(ac RuleAction, cur string, fi os.FileInfo, res *RuleResult) (string, bool, bool, error) {
	if fi.IsDir() {
		return cur, false, true, badRequest("Only files can be placed: %s", filepath.Base(cur))
	}
	// A cloud-only file (AD-6) would reach Strom Mind as a placeholder whose
	// content can't be read, so the place would be guessed from the name, or
	// not found and the file marked as handled for good. It is skipped like
	// extract and compress do, and handled once it has been downloaded.
	if skip, err := x.skipCloudOnly(cur, fi, res); skip || err != nil {
		return cur, false, true, err
	}
	m := x.a.Mind()
	if m == nil {
		return cur, false, true, badRequest("Strom Mind is not available")
	}
	minConf := ac.MinConfidence
	if minConf == 0 {
		minConf = 0.9
	}
	if x.dry {
		p, ok, err := m.PlaceCandidate(cur)
		if err != nil {
			return cur, false, true, err
		}
		if !ok {
			res.Target = "No suggestion"
			return cur, false, false, nil
		}
		res.Target = p.Dest
		if lerr := x.a.leaveUnattended([]string{x.leaveSource(cur)}, p.Dest, leaveFiles); lerr != nil && ac.AutoFile {
			res.Error = ruleLeaveText(lerr)
			return cur, false, false, nil
		}
		if ac.AutoFile && p.Confidence >= minConf {
			// the item would be moved: later steps see it there
			return filepath.Join(p.Dest, filepath.Base(cur)), false, false, nil
		}
		return cur, false, false, nil
	}
	p, ok, err := m.ProposePlace(cur)
	if err != nil {
		return cur, false, true, err
	}
	if !ok {
		res.Target = "No suggestion"
		if x.noSuggestion == nil {
			x.noSuggestion = map[string]bool{}
		}
		x.noSuggestion[cur] = true
		return cur, false, false, nil
	}
	res.Target = "Proposal " + p.ID + ": " + p.Dest
	if !ac.AutoFile || p.Confidence < minConf {
		return cur, false, false, nil
	}
	// leave guard: filed automatically only into a destination that is on
	// this Mac or that the owner allowed; otherwise the proposal waits in
	// the inbox, where accepting it asks
	if lerr := x.a.leaveUnattended([]string{cur}, p.Dest, leaveFiles); lerr != nil {
		res.Error = ruleLeaveText(lerr)
		return cur, false, false, nil
	}
	ar, err := m.Accept(p.ID)
	if err != nil {
		return cur, false, true, err
	}
	next := cur
	if len(ar.Paths) == 1 {
		next = ar.Paths[0]
	}
	res.Target = next
	x.dirs = append(x.dirs, filepath.Dir(cur), filepath.Dir(next))
	return next, true, false, nil
}

// leaveSource is the path that decides where an item comes from: in a dry
// run cur may be a planned path that does not exist, the item itself counts.
func (x *ruleExec) leaveSource(cur string) string {
	if x.dry && x.origin != "" {
		return x.origin
	}
	return cur
}

// ruleLeaveText is the rule-log and dry-run reason for a destination the
// owner has not allowed (leaveguard.go).
func ruleLeaveText(err error) string {
	var le *leaveError
	if !errors.As(err, &le) {
		return "Skipped: " + err.Error()
	}
	what := "destination"
	if le.info.What == leaveRuleTags {
		what = "folder"
	}
	return "Not done: " + le.info.Text() + " A rule runs by itself, so allow this " + what + " first (save the rule again, or Settings › Privacy & Security)."
}
