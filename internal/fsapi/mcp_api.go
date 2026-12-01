package fsapi

// MCP routes for Strom's own UI and for the MCP server (DESIGN §19.15):
//
//   GET  /api/mcp/scope           folders MCP clients can see (+ all roots for Settings)
//   GET  /api/mcp/recent          files changed since (mcp_filter.go)
//   POST /api/mcp/claude-desktop  {dryRun:true} | {apply:true}: add Strom to Claude Desktop's config
//
// claude-desktop is not reachable with X-Strom-Client: mcp (agents never
// edit the user's Claude configuration).

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"strom/internal/mind"
)

func init() {
	RegisterExtension(func(a *API, get, post func(string, http.HandlerFunc)) {
		get("/api/mcp/scope", a.mcpScopeHandler)
		get("/api/mcp/recent", a.mcpRecentHandler)
		post("/api/mcp/claude-desktop", a.mcpClaudeDesktop)
	})
}

// ---------------------------------------------------------------- scope

// GET /api/mcp/scope →
//
//	{"roots": [{"path","level"}],           // share roots: where agents start
//	 "allRoots": [{"path","level","visible"}], // every watched root (omitted for MCP requests)
//	 "hiddenRoots": N, "allowLocalOnlyForMCP": bool, "packsDir": "...", // omitted for MCP requests
//	 "packs": ["name", …]}                  // packs agents may read
//
// A share root is a visible watched root, or a visible folder with a
// privacy level of its own inside a root that is not visible (B2-09). For
// agents the answer holds no totals and no setting: only what they can see.
func (a *API) mcpScopeHandler(w http.ResponseWriter, r *http.Request) {
	pol := a.MCPPolicy()
	scope := newMCPScope(pol)
	type root struct {
		Path    string `json:"path"`
		Level   string `json:"level"`
		Visible *bool  `json:"visible,omitempty"`
	}
	roots, all := []root{}, []root{}
	hidden := 0
	seen := map[string]bool{}
	for _, rt := range pol.Roots {
		if rt == "" || !filepath.IsAbs(rt) {
			continue
		}
		rt = filepath.Clean(rt)
		if seen[rt] {
			continue
		}
		seen[rt] = true
		vis := scope.visible(rt)
		v := vis
		all = append(all, root{rt, scope.level(rt), &v})
		if !vis {
			hidden++
		}
	}
	for _, sr := range scope.shareRoots() {
		roots = append(roots, root{Path: sr, Level: scope.level(sr)})
	}
	packs := []string{}
	if m := a.existingMind(); m != nil {
		packs = m.AgentPackNames(mind.Visible(a.MCPVisibleFunc(withMCPHeader(r))))
	}
	resp := map[string]any{"roots": roots, "packs": packs}
	if !IsMCPRequest(r) {
		resp["allRoots"] = all
		resp["hiddenRoots"] = hidden
		resp["allowLocalOnlyForMCP"] = pol.AllowLocal
		resp["packsDir"] = a.mcpPacksDir()
	}
	writeJSON(w, http.StatusOK, resp)
}

// withMCPHeader returns r marked as an agent request (the pack list is
// always the agents' view).
func withMCPHeader(r *http.Request) *http.Request {
	r2 := r.Clone(r.Context())
	r2.Header.Set(MCPClientHeader, MCPClientValue)
	return r2
}

// ---------------------------------------------------------------- Claude Desktop

// mcpExecutable returns the absolute path of this strom-server binary
// (tests may override).
var mcpExecutable = func() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if r, err := filepath.EvalSymlinks(exe); err == nil {
		exe = r
	}
	return exe, nil
}

// claudeDesktopConfigPath is Claude Desktop's config file. Always under
// the API's Home (tests use a temp home, so they never touch a real one):
// macOS ~/Library/Application Support/Claude/claude_desktop_config.json,
// elsewhere ~/.config/Claude/claude_desktop_config.json.
func (a *API) claudeDesktopConfigPath() string {
	if sysGOOS == "darwin" {
		return filepath.Join(a.opts.Home, "Library", "Application Support", "Claude", "claude_desktop_config.json")
	}
	return filepath.Join(a.opts.Home, ".config", "Claude", "claude_desktop_config.json")
}

// POST /api/mcp/claude-desktop
//
//	{"dryRun": true} → {"path", "before", "after", "diff", "unchanged", "exists", "command"}
//	{"apply": true}  → {"ok": true, "path", "backup" ("" when there was no file), "unchanged"}
//
// Merges {"mcpServers":{"strom":{"command":<this binary>,"args":["--mcp"]}}}
// into the file, editing only the "strom" entry's text (other keys, order
// and formatting stay). Invalid JSON (or a non-object root/mcpServers) →
// 409, nothing written. Apply writes <file>.backup-YYYYMMDD-HHMMSS first.
func (a *API) mcpClaudeDesktop(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DryRun bool `json:"dryRun"`
		Apply  bool `json:"apply"`
	}
	if err := decode(w, r, &req); err != nil {
		fail(w, err)
		return
	}
	if !req.DryRun && !req.Apply {
		fail(w, badRequest("Give dryRun:true or apply:true"))
		return
	}
	exe, err := mcpExecutable()
	if err != nil {
		fail(w, fmt.Errorf("cannot find the strom-server executable: %v", err))
		return
	}
	path := a.claudeDesktopConfigPath()
	before, err := os.ReadFile(path)
	exists := err == nil
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		fail(w, err)
		return
	}
	after, unchanged, err := mergeClaudeConfig(before, exe)
	if err != nil {
		writeErr(w, http.StatusConflict, fmt.Sprintf("%s is not valid for Claude Desktop (%v). Fix or remove it, then try again; Strom did not change it.", path, err))
		return
	}
	if !req.Apply {
		writeJSON(w, http.StatusOK, map[string]any{
			"path": path, "exists": exists, "before": string(before), "after": string(after),
			"diff": lineDiff(string(before), string(after)), "unchanged": unchanged,
			"command": exe, "args": []string{"--mcp"},
		})
		return
	}
	if unchanged {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "path": path, "backup": "", "unchanged": true})
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		fail(w, err)
		return
	}
	backup := ""
	mode := os.FileMode(0o600)
	if exists {
		if fi, err := os.Stat(path); err == nil {
			mode = fi.Mode().Perm()
		}
		backup = path + ".backup-" + time.Now().Format("20060102-150405")
		for i := 2; ; i++ {
			if _, err := os.Lstat(backup); errors.Is(err, os.ErrNotExist) {
				break
			}
			backup = fmt.Sprintf("%s.backup-%s-%d", path, time.Now().Format("20060102-150405"), i)
		}
		if err := os.WriteFile(backup, before, 0o600); err != nil {
			fail(w, fmt.Errorf("could not write the backup, nothing changed: %v", err))
			return
		}
	}
	if err := writeFileAtomicMode(path, after, mode); err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "path": path, "backup": backup, "unchanged": false})
}

func writeFileAtomicMode(path string, data []byte, mode os.FileMode) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".strom-claude-*.json")
	if err != nil {
		return err
	}
	tmp := f.Name()
	_, werr := f.Write(data)
	cerr := f.Close()
	if werr == nil {
		werr = cerr
	}
	if werr == nil {
		werr = os.Chmod(tmp, mode)
	}
	if werr == nil {
		werr = os.Rename(tmp, path)
	}
	if werr != nil {
		os.Remove(tmp)
	}
	return werr
}

// jsonMember is a key of a JSON object and the byte range of its value.
type jsonMember struct {
	key        string
	start, end int
}

// objectMembers parses data[base:] as a JSON object and returns its
// members with absolute offsets, plus the offsets of "{" and "}".
func objectMembers(data []byte, base int) (open, close int, ms []jsonMember, err error) {
	dec := json.NewDecoder(bytes.NewReader(data[base:]))
	tok, err := dec.Token()
	if err != nil {
		return 0, 0, nil, err
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return 0, 0, nil, errors.New("not a JSON object")
	}
	open = base + int(dec.InputOffset()) - 1
	for dec.More() {
		kt, err := dec.Token()
		if err != nil {
			return 0, 0, nil, err
		}
		key, _ := kt.(string)
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return 0, 0, nil, err
		}
		end := base + int(dec.InputOffset())
		ms = append(ms, jsonMember{key, end - len(raw), end})
	}
	if _, err := dec.Token(); err != nil { // "}"
		return 0, 0, nil, err
	}
	close = base + int(dec.InputOffset()) - 1
	return open, close, ms, nil
}

// mergeClaudeConfig returns data with mcpServers.strom set to exe --mcp.
func mergeClaudeConfig(data []byte, exe string) ([]byte, bool, error) {
	entry := struct {
		Command string   `json:"command"`
		Args    []string `json:"args"`
	}{exe, []string{"--mcp"}}
	if len(bytes.TrimSpace(data)) == 0 {
		out, _ := json.MarshalIndent(map[string]any{"mcpServers": map[string]any{"strom": entry}}, "", "  ")
		return append(out, '\n'), false, nil
	}
	var whole any
	if err := json.Unmarshal(data, &whole); err != nil {
		return nil, false, fmt.Errorf("invalid JSON: %v", err)
	}
	root, ok := whole.(map[string]any)
	if !ok {
		return nil, false, errors.New("the top level is not an object")
	}
	if servers, ok := root["mcpServers"]; ok {
		sm, ok := servers.(map[string]any)
		if !ok {
			return nil, false, errors.New(`"mcpServers" is not an object`)
		}
		if cur, ok := sm["strom"].(map[string]any); ok && cur["command"] == exe {
			if args, ok := cur["args"].([]any); ok && len(args) == 1 && args[0] == "--mcp" {
				return data, true, nil
			}
		}
	}
	indent := detectIndent(data)
	_, rclose, members, err := objectMembers(data, 0)
	if err != nil {
		return nil, false, fmt.Errorf("invalid JSON: %v", err)
	}
	var serversM *jsonMember
	for i := range members {
		if members[i].key == "mcpServers" {
			serversM = &members[i] // the last one wins, like json.Unmarshal
		}
	}
	var out []byte
	if serversM == nil {
		val := marshalIndented(map[string]any{"strom": entry}, indent, 1)
		if !bytes.ContainsRune(data, '\n') { // a one-line file stays one line
			val, _ = json.Marshal(map[string]any{"strom": entry})
		}
		out = insertMember(data, rclose, len(members) > 0, "mcpServers", val, indent, 1)
	} else {
		_, sclose, sms, err := objectMembers(data, serversM.start)
		if err != nil {
			return nil, false, err
		}
		var stromM *jsonMember
		for i := range sms {
			if sms[i].key == "strom" {
				stromM = &sms[i]
			}
		}
		val := marshalIndented(entry, indent, 2)
		if !bytes.ContainsRune(data[serversM.start:serversM.end], '\n') { // compact mcpServers stays compact
			val, _ = json.Marshal(entry)
		}
		if stromM != nil {
			out = append(append(append([]byte{}, data[:stromM.start]...), val...), data[stromM.end:]...)
		} else {
			out = insertMember(data, sclose, len(sms) > 0, "strom", val, indent, 2)
		}
	}
	var check any
	if json.Unmarshal(out, &check) != nil {
		return nil, false, errors.New("could not merge the Strom entry")
	}
	return out, false, nil
}

// insertMember inserts "key": val before the closing brace at close.
func insertMember(data []byte, close int, nonEmpty bool, key string, val []byte, indent string, depth int) []byte {
	// end of the last member: trim whitespace before "}"
	end := close
	for end > 0 && (data[end-1] == ' ' || data[end-1] == '\t' || data[end-1] == '\n' || data[end-1] == '\r') {
		end--
	}
	k, _ := json.Marshal(key)
	var b bytes.Buffer
	b.Write(data[:end])
	if nonEmpty {
		b.WriteByte(',')
	}
	b.WriteString("\n" + strings.Repeat(indent, depth))
	b.Write(k)
	b.WriteString(": ")
	b.Write(val)
	b.WriteString("\n" + strings.Repeat(indent, depth-1))
	b.Write(data[close:])
	return b.Bytes()
}

// marshalIndented formats v for a position depth levels deep.
func marshalIndented(v any, indent string, depth int) []byte {
	out, _ := json.MarshalIndent(v, strings.Repeat(indent, depth), indent)
	return out
}

// detectIndent returns the indentation unit of a JSON text (default 2 spaces).
func detectIndent(data []byte) string {
	for _, line := range strings.Split(string(data), "\n") {
		t := strings.TrimLeft(line, " \t")
		if n := len(line) - len(t); n > 0 && t != "" {
			if line[0] == '\t' {
				return "\t"
			}
			return strings.Repeat(" ", n)
		}
	}
	return "  "
}

// lineDiff is a minimal unified-style diff ("  " same, "- " removed,
// "+ " added) of two small texts.
func lineDiff(a, b string) string {
	al, bl := splitLines(a), splitLines(b)
	n, m := len(al), len(bl)
	if n*m > 4_000_000 {
		var sb strings.Builder
		for _, l := range al {
			sb.WriteString("- " + l + "\n")
		}
		for _, l := range bl {
			sb.WriteString("+ " + l + "\n")
		}
		return sb.String()
	}
	lcs := make([][]int, n+1)
	for i := range lcs {
		lcs[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if al[i] == bl[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else {
				lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
			}
		}
	}
	var sb strings.Builder
	i, j := 0, 0
	for i < n || j < m {
		switch {
		case i < n && j < m && al[i] == bl[j]:
			sb.WriteString("  " + al[i] + "\n")
			i, j = i+1, j+1
		case i < n && (j == m || lcs[i+1][j] >= lcs[i][j+1]):
			sb.WriteString("- " + al[i] + "\n")
			i++
		default:
			sb.WriteString("+ " + bl[j] + "\n")
			j++
		}
	}
	return sb.String()
}

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}
