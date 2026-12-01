package fsapi

// Workspaces = named tab sets (DESIGN §17.4).
//
//   GET  /api/workspaces               → {"workspaces":[Workspace…]}
//   POST /api/workspaces {workspaces}  → {"ok":true,"workspaces":[normalized…]}
//
// Workspace: {"id","name","dual":bool,"panes":[{"tabs":[{"path","view"?}],"active":int}],"created":unixMs}
//
// Stored in the settings domain under the key "workspaces" (kindJSON), so
// /api/settings sees (and validates) the same list. POST replaces the whole
// list; missing ids are generated, missing "created" is set to now.

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	wsMax          = 50
	wsMaxTabs      = 20 // per pane
	wsMaxNameRunes = 80
	wsMaxIDLen     = 64
	wsMaxViewLen   = 32
)

// WorkspaceTab is one tab of a workspace pane.
type WorkspaceTab struct {
	Path string `json:"path"`
	View string `json:"view,omitempty"`
}

// WorkspacePane is one pane (left / right) with its tabs.
type WorkspacePane struct {
	Tabs   []WorkspaceTab `json:"tabs"`
	Active int            `json:"active"`
}

// Workspace is a named tab set.
type Workspace struct {
	ID      string          `json:"id"`
	Name    string          `json:"name"`
	Dual    bool            `json:"dual"`
	Panes   []WorkspacePane `json:"panes"`
	Created int64           `json:"created"`
}

func init() {
	RegisterExtension(func(a *API, get, post func(string, http.HandlerFunc)) {
		a.mux.HandleFunc("/api/workspaces", a.workspacesHandler)
	})
}

// ---------------------------------------------------------------- JSON helpers

// jsonConvert re-decodes v (generic JSON/plist value) into out. Unknown
// fields are dropped (forward compatibility with newer UIs).
func jsonConvert(v any, out any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(out); err != nil {
		return cleanJSONErr(err)
	}
	return nil
}

func cleanJSONErr(err error) error {
	var te *json.UnmarshalTypeError
	if e, ok := err.(*json.UnmarshalTypeError); ok {
		te = e
		if te.Field != "" {
			return fmt.Errorf("%s has the wrong type (%s expected)", te.Field, te.Type.String())
		}
	}
	return err
}

// jsonGeneric turns a typed value into its generic stored form (numbers as
// json.Number, null object members dropped: plists can't hold null).
func jsonGeneric(v any) (any, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var out any
	if err := dec.Decode(&out); err != nil {
		return nil, err
	}
	return dropNulls(out), nil
}

func dropNulls(v any) any {
	switch x := v.(type) {
	case map[string]any:
		for k, e := range x {
			if e == nil {
				delete(x, k)
			} else {
				x[k] = dropNulls(e)
			}
		}
	case []any:
		for i, e := range x {
			x[i] = dropNulls(e)
		}
	}
	return v
}

// stableID derives a deterministic id (stored lists without ids, e.g. hand
// edits, keep the same id on every read).
func stableID(prefix string, i int, name string) string {
	h := sha256.Sum256([]byte(strconv.Itoa(i) + "\x00" + name))
	return prefix + hex.EncodeToString(h[:6])
}

func validID(id string) bool {
	return id != "" && len(id) <= wsMaxIDLen && !strings.ContainsAny(id, "/\x00") && strings.TrimSpace(id) == id
}

// settingPathOK accepts absolute paths and ~ / ~/… (cleaned when absolute).
func settingPathOK(p string) (string, bool) {
	if p == "" || len(p) > settingsMaxPath || strings.ContainsRune(p, 0) {
		return "", false
	}
	if p == "~" || strings.HasPrefix(p, "~/") {
		return p, true
	}
	if !filepath.IsAbs(p) {
		return "", false
	}
	return filepath.Clean(p), true
}

// ---------------------------------------------------------------- validation

// normalizeWorkspaces validates and normalizes a list in place.
func normalizeWorkspaces(list []Workspace) error {
	if len(list) > wsMax {
		return fmt.Errorf("too many workspaces (max. %d)", wsMax)
	}
	ids := map[string]bool{}
	for i := range list {
		w := &list[i]
		w.Name = strings.TrimSpace(w.Name)
		who := w.Name
		if who == "" {
			who = "#" + strconv.Itoa(i+1)
		}
		if w.Name == "" {
			return fmt.Errorf("workspace %s: the name must not be empty", who)
		}
		if utf8.RuneCountInString(w.Name) > wsMaxNameRunes || strings.ContainsRune(w.Name, 0) {
			return fmt.Errorf("workspace “%s”: the name is too long (max. %d characters)", who, wsMaxNameRunes)
		}
		if w.ID == "" {
			w.ID = stableID("w", i, w.Name)
		}
		if !validID(w.ID) {
			return fmt.Errorf("workspace “%s”: invalid id", who)
		}
		if ids[w.ID] {
			return fmt.Errorf("workspace “%s”: duplicate id %s", who, w.ID)
		}
		ids[w.ID] = true
		if len(w.Panes) == 0 || len(w.Panes) > 2 {
			return fmt.Errorf("workspace “%s”: needs one or two panes", who)
		}
		if w.Dual && len(w.Panes) != 2 {
			return fmt.Errorf("workspace “%s”: a dual-pane workspace needs two panes", who)
		}
		for pi := range w.Panes {
			pane := &w.Panes[pi]
			if len(pane.Tabs) == 0 {
				return fmt.Errorf("workspace “%s”: a pane has no tabs", who)
			}
			if len(pane.Tabs) > wsMaxTabs {
				return fmt.Errorf("workspace “%s”: too many tabs (max. %d per pane)", who, wsMaxTabs)
			}
			for ti := range pane.Tabs {
				t := &pane.Tabs[ti]
				p, ok := settingPathOK(t.Path)
				if !ok {
					return fmt.Errorf("workspace “%s”: tab paths must be absolute: %q", who, t.Path)
				}
				t.Path = p
				if len(t.View) > wsMaxViewLen || strings.ContainsRune(t.View, 0) {
					return fmt.Errorf("workspace “%s”: invalid view", who)
				}
			}
			pane.Active = max(0, min(pane.Active, len(pane.Tabs)-1))
		}
		if w.Created < 0 {
			w.Created = 0
		}
	}
	return nil
}

// validateWorkspacesSetting is the settingSpec validator of "workspaces".
func validateWorkspacesSetting(v any) (any, error) {
	var list []Workspace
	if err := jsonConvert(v, &list); err != nil {
		return nil, fmt.Errorf("must be a list of workspaces: %v", err)
	}
	if list == nil {
		list = []Workspace{}
	}
	if err := normalizeWorkspaces(list); err != nil {
		return nil, err
	}
	return jsonGeneric(list)
}

// workspaces returns the stored list (invalid stored data → empty).
func (a *API) workspaces() ([]Workspace, error) {
	eff, err := a.Settings().Effective()
	if err != nil {
		return nil, err
	}
	var list []Workspace
	if err := jsonConvert(eff["workspaces"], &list); err != nil || list == nil {
		list = []Workspace{}
	}
	return list, nil
}

func (a *API) workspacesHandler(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		list, err := a.workspaces()
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "cannot read settings: "+err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"workspaces": list})
	case http.MethodPost:
		var req struct {
			Workspaces *[]Workspace `json:"workspaces"`
		}
		if err := decode(w, r, &req); err != nil {
			fail(w, err)
			return
		}
		if req.Workspaces == nil {
			fail(w, badRequest("Missing workspaces"))
			return
		}
		list := *req.Workspaces
		if list == nil {
			list = []Workspace{}
		}
		now := time.Now().UnixMilli()
		for i := range list {
			if list[i].ID == "" {
				list[i].ID = "w" + newRuleID()
			}
			if list[i].Created <= 0 {
				list[i].Created = now
			}
		}
		if err := normalizeWorkspaces(list); err != nil {
			fail(w, badRequest("%v", err))
			return
		}
		if err := a.saveSettingList("workspaces", list); err != nil {
			fail(w, err)
			return
		}
		out, err := a.workspaces()
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "workspaces": out})
	default:
		w.Header().Set("Allow", "GET, POST")
		writeErr(w, http.StatusMethodNotAllowed, "Method not allowed")
	}
}

// saveSettingList stores a typed list under a kindJSON settings key.
func (a *API) saveSettingList(key string, list any) error {
	g, err := jsonGeneric(list)
	if err != nil {
		return err
	}
	_, err = a.Settings().Update(map[string]any{key: g})
	if err != nil {
		if _, ok := err.(*httpError); ok {
			return err
		}
		return fmt.Errorf("cannot save settings: %v", err)
	}
	return nil
}
