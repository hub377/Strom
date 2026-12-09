package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"
)

// toolFunc runs a tool. It returns the structured result (an object) and
// optionally a text rendering ("" = indented JSON of the structured
// result). An *rpcError is a protocol error (invalid params); any other
// error becomes a tool result with isError:true.
type toolFunc func(ctx context.Context, s *Server, a args) (map[string]any, string, error)

// Tool is one MCP tool.
type Tool struct {
	Name        string
	Title       string
	Description string
	Input       *Schema
	Output      *Schema // nil: no outputSchema (shape owned by the mind API)
	ReadOnly    bool
	Idempotent  bool
	Timeout     time.Duration
	run         toolFunc
}

// mindMissing is the message when the mind API is not in this Strom.
const mindMissing = "Strom Mind (the meaning layer) is not available in the running Strom: it needs Strom 1.0 with Intelligence enabled"

// fileItem is the output schema of one file in results.
var fileItem = openObj(map[string]*Schema{
	"path":     str("absolute path"),
	"name":     str("file name"),
	"isDir":    {Type: "boolean"},
	"size":     {Type: "integer", Description: "bytes (0 for folders)"},
	"modified": str("RFC 3339 modification time"),
	"kind":     str("kind label, e.g. PDF Document"),
	"summary":  str("one-sentence summary from Strom Mind, when known"),
}, "path", "name")

var passageItem = openObj(map[string]*Schema{
	"n":        {Type: "integer", Description: "source number (cite as [n])"},
	"path":     str("absolute path of the file"),
	"name":     str("file name"),
	"loc":      str("location: page:N, sheet:Name, slide:N, heading:Title or empty"),
	"locLabel": str("location for people, e.g. p. 4"),
	"snippet":  str("the relevant text"),
	"score":    {Type: "number", Description: "retrieval score (higher is better)"},
}, "path", "snippet")

var resultsOut = openObj(map[string]*Schema{
	"results":   arr("matching files, best first", fileItem),
	"truncated": {Type: "boolean", Description: "more matches exist than returned"},
	"note":      str("hint for the user, e.g. when nothing is shared with agents"),
}, "results")

func limitArg(def, max int) *Schema {
	return integer("maximum number of results", 1, float64(max), def)
}

// tools is the tool list (§19.7). Order = tools/list order.
var tools = []*Tool{
	{
		Name: "strom_search", Title: "Search files",
		Description: "Search the user's files that are shared with agents. mode \"name\" matches file names (default), " +
			"\"content\" uses Spotlight full-text search (macOS), \"semantic\" asks Strom Mind for files about the query. " +
			"Optional filters: a folder (path), an entity from Strom Mind (entity) and a file extension (ext). " +
			"Give query, entity or both.",
		Input: obj(map[string]*Schema{
			"query":  str("text to search for"),
			"path":   str("folder to search in (absolute or ~/…); default: all folders shared with agents"),
			"entity": str("only files about this Strom Mind entity (customer, project, person, topic …)"),
			"ext":    str("only files with this extension, e.g. pdf"),
			"mode":   enum("search mode", "name", "name", "content", "semantic"),
			"limit":  limitArg(50, 500),
		}),
		Output: resultsOut, ReadOnly: true, Idempotent: true, run: toolSearch,
	},
	{
		Name: "strom_ask", Title: "Ask about files",
		Description: "Ask a natural-language question about the user's files (\"contracts with <customer> from 2026\"). " +
			"Strom Mind turns it into a structured query over entities, document types, dates and text and returns the matching files.",
		Input:    obj(map[string]*Schema{"question": nonEmpty("the question"), "limit": limitArg(50, 500)}, "question"),
		ReadOnly: true, Idempotent: true, Timeout: 120 * time.Second, run: toolAsk,
	},
	{
		Name: "strom_related", Title: "Related files",
		Description: "Files related to a file: its contexts (entities, clusters), versions, derived files, files used together with it and similar files — each with the reason.",
		Input:       obj(map[string]*Schema{"path": nonEmpty("absolute path of the file")}, "path"),
		ReadOnly:    true, Idempotent: true, run: mindGet("/api/mind/related", "path", "path"),
	},
	{
		Name: "strom_explain", Title: "Why is this file here?",
		Description: "Explain a file or folder in Strom Mind: its node, edges and the human-readable evidence for each (\"same project code · opened together with Contract.pdf 3×\").",
		Input:       obj(map[string]*Schema{"path": nonEmpty("absolute path")}, "path"),
		ReadOnly:    true, Idempotent: true, run: mindGet("/api/mind/node", "path", "path"),
	},
	{
		Name: "strom_entities", Title: "List entities",
		Description: "List Strom Mind entities (customers, projects, people, topics, years, document types), optionally filtered by text and type.",
		Input: obj(map[string]*Schema{
			"query": str("filter text (part of the name)"),
			"type":  enum("entity type", "", "customer", "project", "person", "topic", "year", "doctype"),
			"limit": limitArg(100, 1000),
		}),
		ReadOnly: true, Idempotent: true, run: toolEntities,
	},
	{
		Name: "strom_entity", Title: "Entity details",
		Description: "One Strom Mind entity by name or id: its files and a timeline by month.",
		Input:       obj(map[string]*Schema{"name": nonEmpty("entity name or id (as strom_entities gives it)")}, "name"),
		ReadOnly:    true, Idempotent: true, run: mindGet("/api/mind/entity", "name", "name"),
	},
	{
		Name: "strom_clusters", Title: "Clusters",
		Description: "Strom Mind clusters: computed groups of files with a label (e.g. a project), with size, top entities and location (kind local, cloud or network: a cluster never mixes files on this Mac with files in a cloud or on a network share). Use strom://cluster/<id> for the files of one.",
		Input:       obj(nil),
		ReadOnly:    true, Idempotent: true, run: toolClusters,
	},
	{
		Name: "strom_recent_changes", Title: "Recent changes",
		Description: "Files created or modified since a time, newest first, in the folders shared with agents (or one folder), plus Strom Mind's change log (deletions, moves) when available. " +
			"since: RFC 3339 time, a date (YYYY-MM-DD), or a duration back from now such as 24h, 7d or 2w (default 24h).",
		Input: obj(map[string]*Schema{
			"since": str("RFC 3339 time, YYYY-MM-DD, or duration like 24h / 7d / 2w"),
			"path":  str("only this folder (absolute or ~/…)"),
			"limit": limitArg(100, 1000),
		}),
		Output: openObj(map[string]*Schema{
			"results":   arr("files modified since, newest first", fileItem),
			"truncated": {Type: "boolean"},
			"since":     str("the resolved start time (RFC 3339)"),
			"changes": arr("Strom Mind's change log since then (also deletions and moves), when available", openObj(map[string]*Schema{
				"time": str("RFC 3339"), "op": str("what happened (Strom Mind's operation name)"), "path": str("absolute path"), "from": str("previous path"),
			})),
			"note": str("hint for the user"),
		}, "results"),
		ReadOnly: true, Idempotent: true, run: toolRecent,
	},
	{
		Name: "strom_context_pack", Title: "Make a context pack",
		Description: "Create a context pack: a reference list (CONTEXT.md with purpose, files with summaries, entities, relations and timeline, plus context.json) " +
			"for files, an entity, a cluster or a question, limited to files shared with agents. Strom stores only this list, never copies of the files, " +
			"keeps at most 10 agent packs and removes each after 7 days. Returns the CONTEXT.md text; read it again later as strom://pack/<packName>. " +
			"Strom never sends the pack anywhere.",
		Input: obj(map[string]*Schema{
			"name":     str("pack name (default: derived from the content)"),
			"paths":    arr("files to include", nonEmpty("absolute path")),
			"entity":   str("include the files of this entity"),
			"cluster":  str("include the files of this cluster (id)"),
			"question": str("include the result of this question (like strom_ask)"),
			"purpose":  str("purpose line written at the top of CONTEXT.md"),
			"files":    enum("ignored: agents cannot make copies or links of files", "none", "none", "symlinks", "copies"),
		}),
		Output: openObj(map[string]*Schema{
			"packName":  str("name to read the pack again as strom://pack/<packName>"),
			"contextMd": str("the CONTEXT.md text"),
		}, "contextMd"),
		Timeout: 120 * time.Second, run: toolPack,
	},
	{
		Name: "strom_list", Title: "List a folder",
		Description: "List a folder's items (name, kind, size, modified). Without path: the folders shared with agents.",
		Input: obj(map[string]*Schema{
			"path":  str("folder (absolute or ~/…); omit for the shared folders"),
			"limit": limitArg(200, 5000),
		}),
		Output: openObj(map[string]*Schema{
			"path":      str("the folder listed (empty for the shared folders)"),
			"results":   arr("items, folders first", fileItem),
			"total":     {Type: "integer", Description: "number of items in the folder"},
			"truncated": {Type: "boolean"},
			"note":      str("hint for the user"),
		}, "results"),
		ReadOnly: true, Idempotent: true, run: toolList,
	},
	{
		Name: "strom_read_summary", Title: "File summary",
		Description: "Metadata and summary of one file: kind, size, dates, media metadata (dimensions, duration, pages, camera …), " +
			"Strom Mind summary and entities when known, and for text files a short excerpt (≤ 1000 characters). Never returns full or binary content.",
		Input: obj(map[string]*Schema{"path": nonEmpty("absolute path")}, "path"),
		Output: openObj(map[string]*Schema{
			"path":     str("absolute path"),
			"name":     str("file name"),
			"kind":     str("kind label"),
			"isDir":    {Type: "boolean"},
			"size":     {Type: "integer"},
			"items":    {Type: "integer", Description: "items inside (folders)"},
			"modified": str("RFC 3339"),
			"metadata": openObj(nil),
			"summary":  str("Strom Mind summary"),
			"entities": arr("Strom Mind entities", &Schema{Type: "string"}),
			"excerpt":  str("first characters of a text file"),
		}, "path", "name"),
		ReadOnly: true, Idempotent: true, run: toolReadSummary,
	},
	{
		Name: "strom_propose", Title: "Propose a change",
		Description: "Submit a proposal into Strom's inbox for the user to accept or reject — agents never change anything directly. " +
			"targets are the absolute paths of files shared with agents or, for merge, entity names. Per kind: " +
			"link — files are about an entity or belong to a cluster (give to: entity/cluster name or id, or entity: {name, type}); " +
			"entity — a new entity for these files (entity: {name, type}); merge — these entities are the same (≥ 2 targets); " +
			"name — rename one file (newName); place — move files into a folder (dest: an existing folder shared with agents); " +
			"cluster — these files form a group (label, ≥ 2 files); version — these files are versions of one document (≥ 2 files).",
		Input: obj(map[string]*Schema{
			"kind":    enum("proposal kind", "", "link", "entity", "merge", "name", "place", "cluster", "version"),
			"title":   str("one line shown in the inbox (default: generated)"),
			"detail":  str("explanation for the user"),
			"targets": {Type: "array", Description: "files (absolute paths) or, for merge, entity names", Items: nonEmpty("absolute path or entity name"), MaxItems: intp(500)},
			"to":      str("link: the entity or cluster (name or id); cluster: an existing cluster id to add to"),
			"entity": obj(map[string]*Schema{
				"name": nonEmpty("entity name"),
				"type": enum("entity type", "", "customer", "project", "person", "topic", "year", "doctype"),
			}, "name", "type"),
			"newName":    str("name: the new file name"),
			"dest":       str("place: destination folder (absolute)"),
			"label":      str("cluster: the group's label"),
			"confidence": {Type: "number", Description: "0..1", Minimum: num(0), Maximum: num(1)},
			"evidence":   arr("reasons, one per item (≤ 10)", &Schema{Type: "string"}),
		}, "kind", "targets"),
		Output: openObj(map[string]*Schema{
			"id":     str("proposal id"),
			"status": str("open: waiting for the user in Strom's inbox"),
		}, "id"),
		run: toolPropose,
	},
	{
		Name: "strom_open", Title: "Show in Strom",
		Description: "Show a file or folder in the Strom window: \"reveal\" selects it in its folder (default), \"open\" opens a folder in a new tab. Never launches the file itself.",
		Input: obj(map[string]*Schema{
			"path": nonEmpty("absolute path"),
			"mode": enum("how to show it", "reveal", "reveal", "open"),
		}, "path"),
		Output: openObj(map[string]*Schema{
			"ok":     {Type: "boolean"},
			"shown":  {Type: "boolean", Description: "a Strom window received it (false: queued for the next window)"},
			"action": str("reveal or open"),
		}, "ok"),
		Idempotent: true, run: toolOpen,
	},
	{
		Name: "strom_passages", Title: "Find passages",
		Description: "Find the passages (text excerpts) in the user's files that best answer a question — hybrid full-text + semantic search over " +
			"the contents of PDFs, Office documents, e-mails and text files shared with agents. Each passage has the file path, its location " +
			"(page, sheet, slide or heading) and a snippet: use them to ground your own answer and cite the files.",
		Input: obj(map[string]*Schema{
			"question": nonEmpty("the question or search text"),
			"k":        integer("number of passages", 1, 20, 8),
			"path":     str("only files in this folder (absolute or ~/…)"),
		}, "question"),
		Output: openObj(map[string]*Schema{
			"passages": arr("best passages first", passageItem),
			"note":     str("hint for the user"),
		}, "passages"),
		ReadOnly: true, Idempotent: true, Timeout: 60 * time.Second, run: toolPassages,
	},
	{
		Name: "strom_chat", Title: "Ask Strom for an answer",
		Description: "Ask Strom's own model (as configured by the user, e.g. a local Ollama model) to answer a question from the user's files, " +
			"with numbered sources. Available only when the user turned on \"Agents may use Strom's model\" in Strom's settings; otherwise use strom_passages.",
		Input: obj(map[string]*Schema{
			"question": nonEmpty("the question"),
			"k":        integer("number of passages to give the model", 1, 20, 8),
			"path":     str("only files in this folder (absolute or ~/…)"),
		}, "question"),
		Output: openObj(map[string]*Schema{
			"answer":     str("the answer with [n] citations"),
			"sources":    arr("numbered passages", passageItem),
			"citations":  arr("cited source numbers", &Schema{Type: "integer"}),
			"model":      str("model that answered (empty for passages-only answers)"),
			"provider":   str("provider, or \"extractive\" when no model answered"),
			"extractive": {Type: "boolean", Description: "true: no model answered; the answer lists the most relevant passages"},
			"note":       str("hint, e.g. sources skipped for privacy"),
		}, "answer"),
		ReadOnly: true, Timeout: 180 * time.Second, run: toolChat,
	},
}

var toolByName = func() map[string]*Tool {
	m := map[string]*Tool{}
	for _, t := range tools {
		m[t.Name] = t
	}
	return m
}()

func (s *Server) toolsList() (any, error) {
	out := make([]map[string]any, 0, len(tools))
	for _, t := range tools {
		d := map[string]any{"name": t.Name, "description": t.Description, "inputSchema": t.Input}
		if s.atLeast("2025-06-18") {
			d["title"] = t.Title
			if t.Output != nil {
				d["outputSchema"] = t.Output
			}
		}
		if s.atLeast("2025-03-26") {
			d["annotations"] = map[string]any{
				"title":           t.Title,
				"readOnlyHint":    t.ReadOnly,
				"destructiveHint": false,
				"idempotentHint":  t.Idempotent,
				"openWorldHint":   false,
			}
		}
		out = append(out, d)
	}
	return map[string]any{"tools": out}, nil
}

func (s *Server) toolsCall(ctx context.Context, raw json.RawMessage) (any, error) {
	var p struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := decodeParams(raw, &p); err != nil {
		return nil, err
	}
	if p.Name == "" {
		return nil, errf(codeInvalidParams, "Invalid params: name is required")
	}
	t := toolByName[p.Name]
	if t == nil {
		return nil, errf(codeInvalidParams, "Unknown tool: %s", p.Name)
	}
	var a map[string]any
	if len(p.Arguments) == 0 || string(p.Arguments) == "null" {
		a = map[string]any{}
	} else if err := json.Unmarshal(p.Arguments, &a); err != nil || a == nil {
		return nil, errf(codeInvalidParams, "Invalid params: arguments must be an object")
	}
	if err := t.Input.Validate(a); err != nil {
		return nil, errf(codeInvalidParams, "Invalid params for %s: %v", t.Name, err)
	}
	timeout := t.Timeout
	if timeout == 0 {
		timeout = 30 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	structured, text, err := t.run(ctx, s, args(a))
	if err != nil {
		var re *rpcError
		if errors.As(err, &re) {
			return nil, re
		}
		return map[string]any{
			"content": []map[string]any{{"type": "text", "text": toolErrText(err)}},
			"isError": true,
		}, nil
	}
	if structured == nil {
		structured = map[string]any{}
	}
	if text == "" {
		b, _ := json.MarshalIndent(structured, "", "  ")
		text = string(b)
	}
	res := map[string]any{"content": []map[string]any{{"type": "text", "text": text}}, "isError": false}
	if s.atLeast("2025-06-18") {
		res["structuredContent"] = structured
	}
	return res, nil
}

// toolErrText turns a backend error into a message for the model.
func toolErrText(err error) string {
	switch {
	case isMissingRoute(err):
		return mindMissing + "."
	case errors.Is(err, context.DeadlineExceeded):
		return "Strom did not answer in time."
	}
	var ae *APIError
	if errors.As(err, &ae) {
		return ae.Msg
	}
	return err.Error()
}

// ---------------------------------------------------------------- args

type args map[string]any

func (a args) str(k string) string {
	s, _ := a[k].(string)
	return strings.TrimSpace(s)
}

func (a args) int(k string, def int) int {
	if f, ok := a[k].(float64); ok {
		return int(f)
	}
	return def
}

func (a args) strs(k string) []string {
	var out []string
	if l, ok := a[k].([]any); ok {
		for _, x := range l {
			if s, ok := x.(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, strings.TrimSpace(s))
			}
		}
	}
	return out
}

// ---------------------------------------------------------------- helpers

// uiOnly are fields of mind answers that only the UI needs (the fsapi
// entry duplicated next to "path", similarity-index internals).
var uiOnly = map[string]bool{"entry": true, "toks": true, "idxMtime": true, "idxSize": true, "idxAt": true, "virtual": true}

// trimUI removes uiOnly fields from objects in v (in place) and turns
// unix-ms "mtime"/"updated"/"created" numbers into RFC 3339 strings.
func trimUI(v any) any {
	switch x := v.(type) {
	case []any:
		for i, e := range x {
			x[i] = trimUI(e)
		}
	case map[string]any:
		for k, e := range x {
			if uiOnly[k] && (k != "entry" || x["path"] != nil) {
				delete(x, k)
				continue
			}
			if f, ok := e.(float64); ok && f > 1e11 && (k == "mtime" || k == "updated" || k == "created" || k == "decided" || k == "lastUsed") {
				x[k] = time.UnixMilli(int64(f)).UTC().Format(time.RFC3339)
				continue
			}
			x[k] = trimUI(e)
		}
	}
	return v
}

// asObject wraps a non-object JSON value so structuredContent is an object.
func asObject(v any) map[string]any {
	v = trimUI(v)
	if m, ok := v.(map[string]any); ok {
		return m
	}
	return map[string]any{"result": v}
}

// fileFrom compacts a file object of any Strom answer.
func fileFrom(m map[string]any) map[string]any {
	p, _ := m["path"].(string)
	if p == "" {
		return nil
	}
	name, _ := m["name"].(string)
	if name == "" {
		name = path.Base(p)
	}
	out := map[string]any{"path": p, "name": name}
	if e, ok := m["entry"].(map[string]any); ok { // mind results carry the fsapi entry
		for _, k := range []string{"isDir", "kind", "size", "mtime"} {
			if _, has := m[k]; !has || k == "isDir" || k == "kind" {
				if v, ok := e[k]; ok {
					m[k] = v
				}
			}
		}
	}
	if b, ok := m["isDir"].(bool); ok {
		out["isDir"] = b
	}
	if f, ok := m["size"].(float64); ok {
		out["size"] = int64(f)
	}
	if f, ok := m["mtime"].(float64); ok && f > 0 {
		out["modified"] = time.UnixMilli(int64(f)).UTC().Format(time.RFC3339)
	} else if s, ok := m["modified"].(string); ok {
		out["modified"] = s
	}
	for _, k := range []string{"kind", "summary", "why", "score", "doctype", "entities"} {
		if v, ok := m[k]; ok && v != nil && v != "" {
			out[k] = v
		}
	}
	return out
}

// filesIn finds the list of files in an answer: the first array under
// results / entries / files / items (or the value itself).
func filesIn(v any) []map[string]any {
	var list []any
	switch x := v.(type) {
	case []any:
		list = x
	case map[string]any:
		for _, k := range []string{"results", "entries", "files", "items"} {
			if l, ok := x[k].([]any); ok {
				list = l
				break
			}
		}
		if list == nil {
			for _, k := range []string{"listing", "list"} { // mind entity page / virtual list
				if inner, ok := x[k].(map[string]any); ok {
					return filesIn(inner)
				}
			}
		}
	}
	out := []map[string]any{}
	for _, e := range list {
		if m, ok := e.(map[string]any); ok {
			if f := fileFrom(m); f != nil {
				out = append(out, f)
			}
		}
	}
	return out
}

// allPaths collects every "path" in a value (entity files etc.).
func allPaths(v any, into map[string]bool) {
	switch x := v.(type) {
	case []any:
		for _, e := range x {
			allPaths(e, into)
		}
	case map[string]any:
		if p, ok := x["path"].(string); ok && strings.HasPrefix(p, "/") {
			into[p] = true
		}
		if l, ok := x["paths"].([]any); ok {
			for _, e := range l {
				if p, ok := e.(string); ok && strings.HasPrefix(p, "/") {
					into[p] = true
				}
			}
		}
		for _, e := range x {
			allPaths(e, into)
		}
	}
}

// scope returns the folders shared with agents.
type scopeInfo struct {
	Roots []struct {
		Path  string `json:"path"`
		Level string `json:"level"`
	} `json:"roots"`
	HiddenRoots int      `json:"hiddenRoots"`
	AllowLocal  bool     `json:"allowLocalOnlyForMCP"`
	PacksDir    string   `json:"packsDir"`
	Packs       []string `json:"packs"`
}

func getScope(ctx context.Context, s *Server) (*scopeInfo, error) {
	var sc scopeInfo
	if err := s.Backend.Do(ctx, http.MethodGet, "/api/mcp/scope", nil, nil, &sc); err != nil {
		if isMissingRoute(err) {
			return nil, errors.New("the running Strom is older than 1.0 and has no agent support; update Strom")
		}
		return nil, err
	}
	return &sc, nil
}

const noScopeNote = "No folders are shared with agents. In Strom, open Settings › Intelligence: add watched folders and set their " +
	"privacy level to \"cloud\", or turn on \"Allow MCP clients for local-only folders\"."

// ---------------------------------------------------------------- tools

func toolSearch(ctx context.Context, s *Server, a args) (map[string]any, string, error) {
	q, entity, mode := a.str("query"), a.str("entity"), a.str("mode")
	limit := a.int("limit", 50)
	ext := strings.ToLower(strings.TrimPrefix(a.str("ext"), "."))
	if q == "" && entity == "" {
		return nil, "", errf(codeInvalidParams, "Invalid params for strom_search: give query, entity or both")
	}
	if mode == "" {
		mode = "name"
	}
	var entityFiles map[string]bool
	var entityList []map[string]any
	if entity != "" {
		var ent any
		if err := s.Backend.Do(ctx, http.MethodGet, "/api/mind/entity", url.Values{"name": {entity}}, nil, &ent); err != nil {
			if isMissingRoute(err) {
				return nil, "", errors.New("the entity filter needs Strom Mind, which is not available in the running Strom (it needs Strom 1.0 with Intelligence enabled)")
			}
			return nil, "", err
		}
		entityFiles = map[string]bool{}
		allPaths(ent, entityFiles)
		entityList = filesIn(ent)
		if len(entityList) == 0 {
			for p := range entityFiles {
				entityList = append(entityList, map[string]any{"path": p, "name": path.Base(p)})
			}
			sort.Slice(entityList, func(i, j int) bool { return entityList[i]["path"].(string) < entityList[j]["path"].(string) })
		}
	}
	keep := func(f map[string]any) bool {
		p := f["path"].(string)
		if ext != "" && !strings.EqualFold(strings.TrimPrefix(path.Ext(p), "."), ext) {
			return false
		}
		return entityFiles == nil || entityFiles[p]
	}
	var results []map[string]any
	truncated := false
	note := ""
	engine := mode
	switch {
	case q == "":
		results = entityList
		engine = "entity"
	case mode == "semantic":
		var res any
		body := map[string]any{"q": q, "limit": limit, "mode": "semantic"}
		if err := s.Backend.Do(ctx, http.MethodPost, "/api/mind/ask", nil, body, &res); err != nil {
			return nil, "", err
		}
		results = filesIn(res)
	default:
		var starts []string
		if p := a.str("path"); p != "" {
			starts = []string{p}
		} else {
			sc, err := getScope(ctx, s)
			if err != nil {
				return nil, "", err
			}
			for _, r := range sc.Roots {
				starts = append(starts, r.Path)
			}
			if len(starts) == 0 {
				note = noScopeNote
			}
		}
		seen := map[string]bool{}
		for _, start := range starts {
			qv := url.Values{"path": {start}, "q": {q}, "limit": {strconv.Itoa(min(limit*4, 2000))}}
			if mode == "content" {
				qv.Set("content", "1")
			}
			var res struct {
				Entries   []map[string]any `json:"entries"`
				Truncated bool             `json:"truncated"`
				Engine    string           `json:"engine"`
			}
			if err := s.Backend.Do(ctx, http.MethodGet, "/api/search", qv, nil, &res); err != nil {
				if len(starts) == 1 {
					return nil, "", err
				}
				s.Logger.Printf("search in %s: %v", start, err)
				continue
			}
			truncated = truncated || res.Truncated
			if res.Engine != "" {
				engine = res.Engine
			}
			for _, e := range res.Entries {
				if f := fileFrom(e); f != nil && !seen[f["path"].(string)] {
					seen[f["path"].(string)] = true
					results = append(results, f)
				}
			}
		}
	}
	out := []map[string]any{}
	for _, f := range results {
		if keep(f) {
			out = append(out, f)
		}
	}
	if len(out) > limit {
		out, truncated = out[:limit], true
	}
	res := map[string]any{"results": out, "truncated": truncated, "engine": engine}
	if note != "" {
		res["note"] = note
	}
	return res, "", nil
}

func toolAsk(ctx context.Context, s *Server, a args) (map[string]any, string, error) {
	var res any
	if err := s.Backend.Do(ctx, http.MethodPost, "/api/mind/ask", nil, map[string]any{"q": a.str("question"), "limit": a.int("limit", 50)}, &res); err != nil {
		return nil, "", err
	}
	files := filesIn(res) // before asObject drops the entries
	m := asObject(res)
	if _, ok := m["results"]; ok {
		m["results"] = files
	}
	delete(m, "path") // "mind:ask", the UI's virtual folder id
	return m, "", nil
}

// mindGet is a tool that passes one argument to a GET mind endpoint.
func mindGet(endpoint, argName, param string) toolFunc {
	return func(ctx context.Context, s *Server, a args) (map[string]any, string, error) {
		var res any
		if err := s.Backend.Do(ctx, http.MethodGet, endpoint, url.Values{param: {a.str(argName)}}, nil, &res); err != nil {
			if isNotFound(err) {
				return nil, "", fmt.Errorf("not found in Strom Mind: %s (%s)", a.str(argName), toolErrText(err))
			}
			return nil, "", err
		}
		return asObject(res), "", nil
	}
}

func toolEntities(ctx context.Context, s *Server, a args) (map[string]any, string, error) {
	q := url.Values{"q": {a.str("query")}, "limit": {strconv.Itoa(a.int("limit", 100))}}
	if t := a.str("type"); t != "" {
		q.Set("type", t)
	}
	var res any
	if err := s.Backend.Do(ctx, http.MethodGet, "/api/mind/entities", q, nil, &res); err != nil {
		return nil, "", err
	}
	return asObject(res), "", nil
}

func toolClusters(ctx context.Context, s *Server, a args) (map[string]any, string, error) {
	var res any
	if err := s.Backend.Do(ctx, http.MethodGet, "/api/mind/clusters", nil, nil, &res); err != nil {
		return nil, "", err
	}
	return asObject(res), "", nil
}

func toolRecent(ctx context.Context, s *Server, a args) (map[string]any, string, error) {
	q := url.Values{"since": {a.str("since")}, "limit": {strconv.Itoa(a.int("limit", 100))}}
	if p := a.str("path"); p != "" {
		q.Set("path", p)
	}
	var res struct {
		Since     string           `json:"since"`
		Folder    string           `json:"folder"`
		Entries   []map[string]any `json:"entries"`
		Truncated bool             `json:"truncated"`
	}
	if err := s.Backend.Do(ctx, http.MethodGet, "/api/mcp/recent", q, nil, &res); err != nil {
		var ae *APIError
		if errors.As(err, &ae) && ae.Status == http.StatusBadRequest && strings.HasPrefix(ae.Msg, "Invalid since") {
			return nil, "", errf(codeInvalidParams, "Invalid params for strom_recent_changes: %s", ae.Msg)
		}
		if isMissingRoute(err) {
			return nil, "", errors.New("the running Strom is older than 1.0 and has no agent support; update Strom")
		}
		return nil, "", err
	}
	out := []map[string]any{}
	for _, e := range res.Entries {
		if f := fileFrom(e); f != nil {
			out = append(out, f)
		}
	}
	r := map[string]any{"results": out, "truncated": res.Truncated, "since": res.Since}
	// Strom Mind's event log adds what a walk cannot see: deletions, moves, renames.
	if t, err := time.Parse(time.RFC3339, res.Since); err == nil {
		var ch struct {
			Changes []map[string]any `json:"changes"`
		}
		cq := url.Values{"since": {strconv.FormatInt(t.UnixMilli(), 10)}, "limit": {strconv.Itoa(a.int("limit", 100))}}
		if err := s.Backend.Do(ctx, http.MethodGet, "/api/mind/changes", cq, nil, &ch); err == nil {
			changes := []map[string]any{}
			for _, c := range ch.Changes {
				p, _ := c["path"].(string)
				if res.Folder != "" && p != res.Folder && !strings.HasPrefix(p, strings.TrimSuffix(res.Folder, "/")+"/") {
					continue
				}
				if f, ok := c["time"].(float64); ok {
					c["time"] = time.UnixMilli(int64(f)).UTC().Format(time.RFC3339)
				}
				delete(c, "id")
				changes = append(changes, c)
			}
			r["changes"] = changes
		}
	}
	if a.str("path") == "" {
		if sc, err := getScope(ctx, s); err == nil && len(sc.Roots) == 0 {
			r["note"] = noScopeNote
		}
	}
	return r, "", nil
}

func toolPack(ctx context.Context, s *Server, a args) (map[string]any, string, error) {
	// The "files" argument is ignored: an agent never makes copies or links
	// of files (the server enforces it too).
	body := map[string]any{}
	n := 0
	// MCP argument → mind PackRequest field
	for k, field := range map[string]string{"name": "name", "entity": "entity", "cluster": "cluster", "question": "q", "purpose": "purpose"} {
		if v := a.str(k); v != "" {
			body[field] = v
			if k == "entity" || k == "cluster" || k == "question" {
				n++
			}
		}
	}
	if ps := a.strs("paths"); len(ps) > 0 {
		body["paths"] = ps
		n++
	}
	if n == 0 {
		return nil, "", errf(codeInvalidParams, "Invalid params for strom_context_pack: give paths, entity, cluster or question")
	}
	var res any
	if err := s.Backend.Do(withIdempotencyKey(ctx), http.MethodPost, "/api/mind/pack", nil, body, &res); err != nil {
		return nil, "", err
	}
	m := asObject(res)
	md := firstStr(m, "contextMd", "context", "markdown", "md")
	pack := firstStr(m, "packName")
	delete(m, "path")
	delete(m, "folder")
	m["contextMd"] = md
	text := md
	if pack != "" {
		text += "\n\n---\nRead this pack again as " + resourceURI("pack", pack)
	}
	return m, text, nil
}

func firstStr(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if s, ok := m[k].(string); ok && s != "" {
			return s
		}
	}
	return ""
}

func toolList(ctx context.Context, s *Server, a args) (map[string]any, string, error) {
	limit := a.int("limit", 200)
	p := a.str("path")
	if p == "" {
		sc, err := getScope(ctx, s)
		if err != nil {
			return nil, "", err
		}
		out := []map[string]any{}
		for _, r := range sc.Roots {
			out = append(out, map[string]any{"path": r.Path, "name": path.Base(r.Path), "isDir": true, "kind": "Folder", "privacy": r.Level})
		}
		res := map[string]any{"path": "", "results": out, "total": len(out), "truncated": false}
		if len(out) == 0 {
			res["note"] = noScopeNote
		}
		return res, "", nil
	}
	var res struct {
		Path    string           `json:"path"`
		Entries []map[string]any `json:"entries"`
	}
	if err := s.Backend.Do(ctx, http.MethodGet, "/api/list", url.Values{"path": {p}}, nil, &res); err != nil {
		return nil, "", err
	}
	out := []map[string]any{}
	for _, e := range res.Entries {
		if f := fileFrom(e); f != nil {
			out = append(out, f)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		di, _ := out[i]["isDir"].(bool)
		dj, _ := out[j]["isDir"].(bool)
		return di && !dj
	})
	total := len(out)
	if len(out) > limit {
		out = out[:limit]
	}
	return map[string]any{"path": res.Path, "results": out, "total": total, "truncated": total > len(out)}, "", nil
}

// excerptMax is the longest text excerpt strom_read_summary returns.
const excerptMax = 1000

func toolReadSummary(ctx context.Context, s *Server, a args) (map[string]any, string, error) {
	p := a.str("path")
	var info struct {
		Entry map[string]any `json:"entry"`
		Items int64          `json:"items"`
		Size  int64          `json:"size"`
	}
	if err := s.Backend.Do(ctx, http.MethodGet, "/api/info", url.Values{"path": {p}}, nil, &info); err != nil {
		return nil, "", err
	}
	out := fileFrom(info.Entry)
	if out == nil {
		return nil, "", errors.New("no information about " + p)
	}
	full := out["path"].(string)
	isDir, _ := out["isDir"].(bool)
	if isDir {
		out["items"] = info.Items // entries shared with agents; no size
	} else {
		out["size"] = info.Size
	}
	// Media metadata (Spotlight on macOS).
	var meta struct {
		Items []map[string]any `json:"items"`
	}
	if !isDir {
		if err := s.Backend.Do(ctx, http.MethodPost, "/api/meta", nil, map[string]any{"paths": []string{full}}, &meta); err == nil && len(meta.Items) == 1 {
			md := meta.Items[0]
			delete(md, "path")
			if len(md) > 0 {
				out["metadata"] = md
			}
		}
	}
	// Strom Mind summary and entities (optional).
	var node map[string]any
	if err := s.Backend.Do(ctx, http.MethodGet, "/api/mind/node", url.Values{"path": {full}}, nil, &node); err == nil {
		n := node
		if inner, ok := node["node"].(map[string]any); ok {
			n = inner
		}
		if v := firstStr(n, "summary"); v != "" {
			out["summary"] = v
		}
		if v := firstStr(n, "doctype"); v != "" {
			out["doctype"] = v
		}
		if ents := entityNames(node); len(ents) > 0 {
			out["entities"] = ents
		}
	}
	// Short excerpt of text files.
	if !isDir {
		var t struct {
			Text   string `json:"text"`
			Binary bool   `json:"binary"`
		}
		if err := s.Backend.Do(ctx, http.MethodGet, "/api/text", url.Values{"path": {full}, "max": {strconv.Itoa(excerptMax * 4)}}, nil, &t); err == nil && !t.Binary && strings.TrimSpace(t.Text) != "" {
			ex := []rune(t.Text)
			if len(ex) > excerptMax {
				ex = append(ex[:excerptMax], '…')
			}
			out["excerpt"] = string(ex)
		}
	}
	return out, "", nil
}

// entityNames collects entity names from a mind node answer: an
// "entities" list of strings or objects with "name".
func entityNames(v map[string]any) []string {
	var out []string
	add := func(l []any) {
		for _, e := range l {
			switch x := e.(type) {
			case string:
				out = append(out, x)
			case map[string]any:
				if n, ok := x["name"].(string); ok && n != "" {
					out = append(out, n)
				}
			}
		}
	}
	if l, ok := v["entities"].([]any); ok {
		add(l)
	} else if n, ok := v["node"].(map[string]any); ok {
		if l, ok := n["entities"].([]any); ok {
			add(l)
		}
	}
	if len(out) == 0 { // mind NodeView: about-edges to entities
		edges, _ := v["edges"].([]any)
		for _, e := range edges {
			em, _ := e.(map[string]any)
			other, _ := em["other"].(map[string]any)
			if em["kind"] == "about" && other["kind"] == "entity" {
				if n, ok := other["name"].(string); ok && n != "" {
					out = append(out, n)
				}
			}
		}
	}
	return out
}

func toolPropose(ctx context.Context, s *Server, a args) (map[string]any, string, error) {
	targets := a.strs("targets")
	if len(targets) == 0 {
		return nil, "", errf(codeInvalidParams, "Invalid params for strom_propose: targets must not be empty")
	}
	client := s.sourceName()
	prop := map[string]any{"kind": a.str("kind"), "targets": targets, "evidence": a.strs("evidence")}
	for _, k := range []string{"title", "detail", "to", "newName", "dest", "label"} {
		if v := a.str(k); v != "" {
			prop[k] = v
		}
	}
	if e, ok := a["entity"].(map[string]any); ok {
		prop["entity"] = e
	}
	if c, ok := a["confidence"].(float64); ok {
		prop["confidence"] = c
	}
	body := map[string]any{"proposals": []any{prop}, "createdBy": "agent:" + client}
	var res any
	if err := s.Backend.Do(withIdempotencyKey(ctx), http.MethodPost, "/api/mind/proposals", nil, body, &res); err != nil {
		return nil, "", err
	}
	m := asObject(res)
	added, hasAdded := m["added"].([]any)
	if hasAdded && len(added) == 0 {
		m["id"], m["status"] = "", "not added"
		return m, "Strom did not add the proposal: the same proposal is already in the inbox, or the user rejected a similar one.\n", nil
	}
	for _, k := range []string{"added", "proposals"} {
		if l, ok := m[k].([]any); ok && len(l) > 0 {
			if p, ok := l[0].(map[string]any); ok {
				m["proposal"] = p
				break
			}
		}
	}
	if p, ok := m["proposal"].(map[string]any); ok {
		for k, v := range p {
			if _, exists := m[k]; !exists {
				m[k] = v
			}
		}
	}
	if id, ok := m["id"]; ok && id != nil {
		m["id"] = fmt.Sprint(id)
	} else {
		m["id"] = ""
	}
	if _, ok := m["status"]; !ok {
		m["status"] = "open"
	}
	return m, fmt.Sprintf("Proposal %v submitted to Strom's inbox; the user decides whether to accept it.\n", m["id"]), nil
}

func toolOpen(ctx context.Context, s *Server, a args) (map[string]any, string, error) {
	mode := a.str("mode")
	if mode == "" {
		mode = "reveal"
	}
	var res struct {
		OK      bool   `json:"ok"`
		Event   string `json:"event"`
		Clients int    `json:"clients"`
	}
	if err := s.Backend.Do(ctx, http.MethodPost, "/api/remote", nil, map[string]any{"cmd": mode, "path": a.str("path")}, &res); err != nil {
		var ae *APIError
		if errors.As(err, &ae) && ae.Status == http.StatusTooManyRequests {
			return nil, "", errors.New("Strom limits how often an agent can show items in its window; try again in a minute")
		}
		return nil, "", err
	}
	return map[string]any{"ok": res.OK, "shown": res.Clients > 0, "action": res.Event}, "", nil
}

// compactPassages keeps the fields agents need from Source objects.
func compactPassages(v any) []map[string]any {
	list, _ := v.([]any)
	out := []map[string]any{}
	for _, x := range list {
		m, ok := x.(map[string]any)
		if !ok {
			continue
		}
		p, _ := m["path"].(string)
		if p == "" {
			continue
		}
		c := map[string]any{"path": p}
		for _, k := range []string{"n", "name", "loc", "locLabel", "snippet", "score"} {
			if v, ok := m[k]; ok && v != nil {
				c[k] = v
			}
		}
		out = append(out, c)
	}
	return out
}

func chatScopeArg(a args) map[string]any {
	if p := a.str("path"); p != "" {
		return map[string]any{"kind": "folder", "value": p}
	}
	return map[string]any{"kind": "all"}
}

func toolPassages(ctx context.Context, s *Server, a args) (map[string]any, string, error) {
	var res map[string]any
	body := map[string]any{"question": a.str("question"), "k": a.int("k", 8), "scope": chatScopeArg(a)}
	if err := s.Backend.Do(ctx, http.MethodPost, "/api/mind/passages", nil, body, &res); err != nil {
		return nil, "", err
	}
	out := map[string]any{"passages": compactPassages(res["passages"])}
	if len(out["passages"].([]map[string]any)) == 0 && out["note"] == nil {
		out["note"] = "No passages found in the files shared with agents (Strom indexes file contents in the background; new files may take a moment)."
	}
	return out, "", nil
}

func toolChat(ctx context.Context, s *Server, a args) (map[string]any, string, error) {
	var res map[string]any
	body := map[string]any{"question": a.str("question"), "k": a.int("k", 8), "scope": chatScopeArg(a), "stream": false}
	if err := s.Backend.Do(ctx, http.MethodPost, "/api/mind/chat", nil, body, &res); err != nil {
		var ae *APIError
		if errors.As(err, &ae) && ae.Status == http.StatusForbidden && strings.Contains(ae.Msg, "Strom's model") {
			return nil, "", errors.New("Strom's own model is not available to agents: the user can allow it in Settings › Intelligence › Agents (“Agents may use Strom's model”). Use strom_passages to get the relevant passages instead")
		}
		return nil, "", err
	}
	out := map[string]any{"answer": res["answer"], "sources": compactPassages(res["sources"])}
	for _, k := range []string{"citations", "model", "provider", "extractive", "note"} {
		if v, ok := res[k]; ok && v != nil {
			out[k] = v
		}
	}
	return out, "", nil
}
