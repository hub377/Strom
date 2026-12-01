package fsapi

// Folder rules (DESIGN §16.4): storage, validation and endpoints. The
// engine lives in rules_engine.go, conditions and actions in rules_exec.go.
//
//   GET  /api/rules       → {"rules":[Rule…]}
//   POST /api/rules       {"rules":[Rule…]} → {"ok":true,"rules":[normalized…]}
//   POST /api/rules/test  {"rule":Rule} → {"matches":[{"path","actions":[{"type","target"}]}],"truncated":bool}
//   POST /api/rules/run   {"id"} → {"processed":n,"results":[{"path","action","target","error"?}]}
//   GET  /api/rules/log   → {"entries":[{"time","ruleId","rule","path","action","target","error"?}]} (newest first)
//
// Rules are stored in <ConfigDir>/rules.json (0600, written atomically).

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	rulesFile         = "rules.json"
	rulesMax          = 100
	rulesMaxConds     = 20
	rulesMaxActions   = 20
	rulesMaxNameRunes = 200
)

// RuleCondition is one condition of a rule.
type RuleCondition struct {
	Field string `json:"field"`
	Op    string `json:"op"`
	Value any    `json:"value"`
}

// RuleAction is one step of a rule.
type RuleAction struct {
	Type     string   `json:"type"`
	To       string   `json:"to,omitempty"`
	Mask     string   `json:"mask,omitempty"`
	Tags     []string `json:"tags,omitempty"`
	Shortcut string   `json:"shortcut,omitempty"`
	Script   string   `json:"script,omitempty"`
	Conflict string   `json:"conflict,omitempty"`
	// propose-place (Strom Mind): AutoFile accepts the proposal itself when
	// its confidence ≥ MinConfidence (default 0.9).
	AutoFile      bool    `json:"autoFile,omitempty"`
	MinConfidence float64 `json:"minConfidence,omitempty"`
}

// Rule is a folder rule.
type Rule struct {
	ID         string          `json:"id"`
	Name       string          `json:"name"`
	Enabled    bool            `json:"enabled"`
	Folder     string          `json:"folder"`
	Recursive  bool            `json:"recursive"`
	Match      string          `json:"match"`
	Conditions []RuleCondition `json:"conditions"`
	Actions    []RuleAction    `json:"actions"`
	ApplyTo    string          `json:"applyTo"`
	// EnabledAt (Unix ms, server-managed) is when the rule was last
	// enabled: with applyTo "new", items added before it are left alone.
	EnabledAt int64 `json:"enabledAt,omitempty"`
}

type rulesDoc struct {
	Rules []Rule `json:"rules"`
}

var (
	ruleStringOps = map[string]bool{"is": true, "isNot": true, "contains": true, "startsWith": true, "endsWith": true, "matches": true}
	ruleNumberOps = map[string]bool{"is": true, "isNot": true, "gt": true, "lt": true}
	ruleCmpOps    = map[string]bool{"gt": true, "lt": true}
	ruleFieldOps  = map[string]map[string]bool{
		"name": ruleStringOps, "ext": ruleStringOps, "kind": ruleStringOps, "tag": ruleStringOps,
		"size": ruleNumberOps, "age": ruleNumberOps, "added": ruleNumberOps,
		// §17.8 metadata
		"taken": ruleNumberOps, "width": ruleCmpOps, "height": ruleCmpOps, "duration": ruleCmpOps,
	}
	ruleActionTypes = map[string]bool{"move": true, "copy": true, "rename": true, "tag": true, "untag": true,
		"trash": true, "extract": true, "compress": true, "shortcut": true, "script": true,
		"propose-place": true}
	ruleTokenRe = regexp.MustCompile(`\{[A-Za-z]+\}`)
	ruleTokens  = map[string]bool{"{YYYY}": true, "{MM}": true, "{DD}": true, "{ext}": true, "{name}": true,
		"{T}": true, "{TY}": true, "{TM}": true, "{TD}": true}
)

func init() {
	RegisterExtension(func(a *API, get, post func(string, http.HandlerFunc)) {
		a.mux.HandleFunc("/api/rules", a.rulesHandler) // GET + POST
		post("/api/rules/test", a.rulesTest)
		post("/api/rules/run", a.rulesRun)
		get("/api/rules/log", a.rulesLog)
		a.rulesEngine().start()
	})
	RegisterCloseHook(func(a *API) {
		if v, ok := a.lookupState("rules"); ok {
			v.(*rulesEngine).close()
		}
	})
}

func newRuleID() string {
	b := make([]byte, 8)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func (a *API) rulesPath() string { return filepath.Join(a.opts.ConfigDir, rulesFile) }

// ruleValueString renders a condition value (string or JSON number).
func ruleValueString(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case json.Number:
		return x.String()
	case bool:
		return strconv.FormatBool(x)
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	}
	return fmt.Sprint(v)
}

// ruleErr prefixes a validation error with the rule's name.
func ruleErr(r *Rule, idx int, format string, args ...any) error {
	who := strings.TrimSpace(r.Name)
	if who == "" {
		who = "#" + strconv.Itoa(idx+1)
	}
	return badRequest("Rule “%s”: %s", who, fmt.Sprintf(format, args...))
}

// validateTo checks a destination: absolute or ~, known tokens only.
func validateTo(to string) error {
	if strings.ContainsRune(to, 0) {
		return errors.New("the destination must not contain a NUL character")
	}
	if to != "~" && !strings.HasPrefix(to, "~/") && !strings.HasPrefix(to, "/") {
		return fmt.Errorf("the destination must be an absolute path or start with ~/: %s", to)
	}
	for _, t := range ruleTokenRe.FindAllString(to, -1) {
		if !ruleTokens[t] {
			return fmt.Errorf("unknown token %s (use {YYYY} {MM} {DD} {T} {TY} {TM} {TD} {ext} {name})", t)
		}
	}
	return nil
}

// validateRule normalizes r in place. checkFolder requires the folder to
// exist (enabled rules on save and test).
func (a *API) validateRule(r *Rule, idx int, checkFolder bool) error {
	r.Name = strings.TrimSpace(r.Name)
	if r.Name == "" {
		r.Name = "Rule " + strconv.Itoa(idx+1)
	}
	if utf8.RuneCountInString(r.Name) > rulesMaxNameRunes {
		return ruleErr(r, idx, "the name is too long")
	}
	if r.ID == "" {
		r.ID = newRuleID()
	}
	if len(r.ID) > 64 || strings.ContainsAny(r.ID, "/\x00") {
		return ruleErr(r, idx, "invalid id")
	}
	if r.Folder == "" {
		return ruleErr(r, idx, "choose a folder")
	}
	if r.Folder != "~" && !strings.HasPrefix(r.Folder, "~/") && !strings.HasPrefix(r.Folder, "/") {
		return ruleErr(r, idx, "the folder must be an absolute path: %s", r.Folder)
	}
	p, err := a.cleanPath(r.Folder)
	if err != nil {
		return ruleErr(r, idx, "%s", errMessage(err))
	}
	r.Folder = p
	if isVirtualPath(p) {
		return ruleErr(r, idx, "folders inside archives can't have rules")
	}
	if p == "/" {
		return ruleErr(r, idx, "rules can't watch the root folder")
	}
	if checkFolder {
		fi, err := os.Stat(p)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return ruleErr(r, idx, "the folder doesn't exist: %s", p)
			}
			return ruleErr(r, idx, "%s", errMessage(err))
		}
		if !fi.IsDir() {
			return ruleErr(r, idx, "not a folder: %s", p)
		}
	}
	switch r.Match {
	case "":
		r.Match = "all"
	case "all", "any":
	default:
		return ruleErr(r, idx, "invalid match %q (all, any)", r.Match)
	}
	switch r.ApplyTo {
	case "":
		r.ApplyTo = "new"
	case "new", "all":
	default:
		return ruleErr(r, idx, "invalid applyTo %q (new, all)", r.ApplyTo)
	}
	if len(r.Conditions) == 0 {
		return ruleErr(r, idx, "add at least one condition")
	}
	if len(r.Conditions) > rulesMaxConds {
		return ruleErr(r, idx, "too many conditions (max. %d)", rulesMaxConds)
	}
	for i := range r.Conditions {
		c := &r.Conditions[i]
		ops, ok := ruleFieldOps[c.Field]
		if !ok {
			return ruleErr(r, idx, "unknown condition field %q (name, ext, kind, size, age, tag, added, taken, width, height, duration)", c.Field)
		}
		if !ops[c.Op] {
			return ruleErr(r, idx, "the operator %q can't be used with %s", c.Op, c.Field)
		}
		if _, err := compileCondition(*c); err != nil {
			return ruleErr(r, idx, "%s", err.Error())
		}
	}
	if len(r.Actions) == 0 {
		return ruleErr(r, idx, "add at least one action")
	}
	if len(r.Actions) > rulesMaxActions {
		return ruleErr(r, idx, "too many actions (max. %d)", rulesMaxActions)
	}
	for i := range r.Actions {
		ac := &r.Actions[i]
		if !ruleActionTypes[ac.Type] {
			return ruleErr(r, idx, "unknown action %q", ac.Type)
		}
		switch ac.Conflict {
		case "":
			ac.Conflict = policyKeepBoth
		case policyKeepBoth, policyReplace, policySkip:
		default:
			return ruleErr(r, idx, "invalid conflict policy %q (keepboth, replace, skip)", ac.Conflict)
		}
		switch ac.Type {
		case "move", "copy":
			if strings.TrimSpace(ac.To) == "" {
				return ruleErr(r, idx, "%s needs a destination folder", ac.Type)
			}
			if err := validateTo(ac.To); err != nil {
				return ruleErr(r, idx, "%s", err.Error())
			}
		case "extract", "compress":
			if ac.To != "" {
				if err := validateTo(ac.To); err != nil {
					return ruleErr(r, idx, "%s", err.Error())
				}
			}
		case "rename":
			if strings.TrimSpace(ac.Mask) == "" {
				return ruleErr(r, idx, "rename needs a mask")
			}
		case "tag", "untag":
			var clean []string
			for _, t := range ac.Tags {
				if t = strings.TrimSpace(t); t != "" {
					clean = append(clean, t)
				}
			}
			if len(clean) == 0 {
				return ruleErr(r, idx, "%s needs at least one tag", ac.Type)
			}
			ac.Tags = clean
		case "shortcut":
			ac.Shortcut = strings.TrimSpace(ac.Shortcut)
			ac.Shortcut = strings.TrimPrefix(ac.Shortcut, "shortcut:")
			if ac.Shortcut == "" {
				return ruleErr(r, idx, "choose a shortcut")
			}
		case "script":
			name := strings.TrimPrefix(strings.TrimSpace(ac.Script), "script:")
			if name == "" || strings.ContainsRune(name, '/') || name == "." || name == ".." || strings.HasPrefix(name, ".") {
				return ruleErr(r, idx, "choose a script from the actions folder")
			}
			ac.Script = "script:" + name
		case "propose-place":
			if ac.MinConfidence == 0 {
				ac.MinConfidence = 0.9
			}
			if ac.MinConfidence < 0 || ac.MinConfidence > 1 {
				return ruleErr(r, idx, "minConfidence must be between 0 and 1")
			}
		case "trash":
			if i != len(r.Actions)-1 {
				return ruleErr(r, idx, "Move to Trash must be the last action")
			}
		}
	}
	return nil
}

// validateRules validates a whole list; enabledAt is kept from prev for
// rules that stay enabled on the same folder, set to now for newly
// enabled ones and cleared for disabled ones.
func (a *API) validateRules(in []Rule, prev []Rule, now time.Time) ([]Rule, error) {
	if len(in) > rulesMax {
		return nil, badRequest("Too many rules (max. %d)", rulesMax)
	}
	old := map[string]Rule{}
	for _, r := range prev {
		old[r.ID] = r
	}
	out := make([]Rule, len(in))
	ids := map[string]bool{}
	for i := range in {
		r := in[i]
		if err := a.validateRule(&r, i, r.Enabled); err != nil {
			return nil, err
		}
		if ids[r.ID] {
			return nil, ruleErr(&r, i, "duplicate id %s", r.ID)
		}
		ids[r.ID] = true
		r.EnabledAt = 0
		if r.Enabled {
			if o, ok := old[r.ID]; ok && o.Enabled && o.EnabledAt != 0 && o.Folder == r.Folder {
				r.EnabledAt = o.EnabledAt
			} else {
				r.EnabledAt = now.UnixMilli()
			}
		}
		out[i] = r
	}
	return out, nil
}

var rulesFileMu sync.Mutex

// loadRules reads rules.json. Invalid rules (hand edits) are dropped and
// logged; a missing or corrupt file yields no rules.
func (a *API) loadRules() []Rule {
	rulesFileMu.Lock()
	data, err := os.ReadFile(a.rulesPath())
	rulesFileMu.Unlock()
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			appLog("rules: %v", err)
		}
		return []Rule{}
	}
	var doc rulesDoc
	if err := json.Unmarshal(data, &doc); err != nil {
		appLog("rules: %s is invalid: %v", a.rulesPath(), err)
		return []Rule{}
	}
	out := make([]Rule, 0, len(doc.Rules))
	ids := map[string]bool{}
	for i, r := range doc.Rules {
		if len(out) >= rulesMax {
			break
		}
		if err := a.validateRule(&r, i, false); err != nil {
			appLog("rules: skipping rule: %s", errMessage(err))
			continue
		}
		if ids[r.ID] {
			r.ID = newRuleID()
		}
		ids[r.ID] = true
		if r.Enabled && r.EnabledAt == 0 {
			r.EnabledAt = time.Now().UnixMilli()
		}
		if !r.Enabled {
			r.EnabledAt = 0
		}
		out = append(out, r)
	}
	return out
}

// saveRules writes rules.json atomically (temp file + rename, 0600).
func (a *API) saveRules(rules []Rule) error {
	rulesFileMu.Lock()
	defer rulesFileMu.Unlock()
	if err := os.MkdirAll(a.opts.ConfigDir, 0o700); err != nil {
		return err
	}
	if rules == nil {
		rules = []Rule{}
	}
	data, err := json.MarshalIndent(rulesDoc{Rules: rules}, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(a.opts.ConfigDir, ".rules-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if err = tmp.Chmod(0o600); err == nil {
		_, err = tmp.Write(append(data, '\n'))
	}
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(name, a.rulesPath())
	}
	if err != nil {
		os.Remove(name)
	}
	return err
}

// ---------------------------------------------------------------- handlers

func (a *API) rulesHandler(w http.ResponseWriter, r *http.Request) {
	e := a.rulesEngine()
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, map[string]any{"rules": e.snapshot()})
	case http.MethodPost:
		var req struct {
			Rules []Rule `json:"rules"`
		}
		if err := decodeLimit(w, r, &req, 4<<20); err != nil {
			fail(w, err)
			return
		}
		rules, err := e.save(req.Rules)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "rules": rules})
	default:
		w.Header().Set("Allow", "GET, POST")
		writeErr(w, http.StatusMethodNotAllowed, "Method not allowed")
	}
}

func (a *API) rulesTest(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Rule *Rule `json:"rule"`
	}
	if err := decode(w, r, &req); err != nil {
		fail(w, err)
		return
	}
	if req.Rule == nil {
		fail(w, badRequest("No rule given"))
		return
	}
	rule := *req.Rule
	if err := a.validateRule(&rule, 0, true); err != nil {
		fail(w, err)
		return
	}
	matches, truncated, err := a.rulesEngine().dryRun(r.Context(), rule)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"matches": matches, "truncated": truncated})
}

func (a *API) rulesRun(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID string `json:"id"`
	}
	if err := decode(w, r, &req); err != nil {
		fail(w, err)
		return
	}
	e := a.rulesEngine()
	rule, ok := e.find(req.ID)
	if !ok {
		writeErr(w, http.StatusNotFound, "Unknown rule: "+req.ID)
		return
	}
	if err := requireDir(rule.Folder); err != nil {
		fail(w, err)
		return
	}
	out := e.runRule(rule, runManual)
	results := out.results
	if results == nil {
		results = []RuleResult{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"processed": out.processed, "results": results})
}

func (a *API) rulesLog(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"entries": a.rulesEngine().logEntries()})
}

// ruleGlobOK validates a glob pattern.
func ruleGlobOK(p string) bool {
	_, err := path.Match(p, "")
	return err == nil
}
