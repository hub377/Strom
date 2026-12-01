package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
)

// Resources (§19.7): strom://entity/<name>, strom://cluster/<id>,
// strom://pack/<name> (the pack's CONTEXT.md). Names are percent-encoded
// in URIs.

const resourceScheme = "strom://"

func resourceURI(kind, name string) string {
	return resourceScheme + kind + "/" + url.PathEscape(name)
}

func (s *Server) resourceTemplates() any {
	return map[string]any{"resourceTemplates": []map[string]any{
		{"uriTemplate": "strom://entity/{name}", "name": "Strom Mind entity", "title": "Entity",
			"description": "An entity (customer, project, person, topic, year, document type) with its files and timeline, as JSON.", "mimeType": "application/json"},
		{"uriTemplate": "strom://cluster/{id}", "name": "Strom Mind cluster", "title": "Cluster",
			"description": "A cluster (computed group of files with a label) with its files, as JSON.", "mimeType": "application/json"},
		{"uriTemplate": "strom://pack/{name}", "name": "Context pack", "title": "Context pack",
			"description": "CONTEXT.md of a context pack (a reference list of files shared with agents).", "mimeType": "text/markdown"},
	}}
}

// resourcesList lists the context packs and (when Strom Mind runs) the
// entities. Failures of the optional parts are ignored.
func (s *Server) resourcesList(ctx context.Context) (any, error) {
	out := []map[string]any{}
	if sc, err := getScope(ctx, s); err == nil {
		for _, p := range sc.Packs {
			out = append(out, map[string]any{
				"uri": resourceURI("pack", p), "name": p, "title": "Context pack: " + p,
				"description": "CONTEXT.md of the context pack " + p, "mimeType": "text/markdown",
			})
		}
	} else if !isMissingRoute(err) {
		return nil, errf(codeInternal, "Cannot reach Strom: %s", toolErrText(err))
	}
	var ents any
	if err := s.Backend.Do(ctx, http.MethodGet, "/api/mind/entities", url.Values{"limit": {"200"}}, nil, &ents); err == nil {
		var list []any
		switch x := ents.(type) {
		case []any:
			list = x
		case map[string]any:
			list, _ = x["entities"].([]any)
		}
		for _, e := range list {
			m, ok := e.(map[string]any)
			if !ok {
				continue
			}
			name, _ := m["name"].(string)
			if name == "" {
				continue
			}
			typ, _ := m["type"].(string)
			d := map[string]any{"uri": resourceURI("entity", name), "name": name, "mimeType": "application/json"}
			if typ != "" {
				d["description"] = "Strom Mind " + typ
			}
			out = append(out, d)
		}
	}
	return map[string]any{"resources": out}, nil
}

func (s *Server) resourcesRead(ctx context.Context, raw json.RawMessage) (any, error) {
	var p struct {
		URI string `json:"uri"`
	}
	if err := decodeParams(raw, &p); err != nil {
		return nil, err
	}
	if p.URI == "" {
		return nil, errf(codeInvalidParams, "Invalid params: uri is required")
	}
	rest, ok := strings.CutPrefix(p.URI, resourceScheme)
	kind, encName, ok2 := strings.Cut(rest, "/")
	if !ok || !ok2 || encName == "" {
		return nil, errf(codeInvalidParams, "Unknown resource URI: %s (use strom://entity/<name>, strom://cluster/<id> or strom://pack/<name>)", p.URI)
	}
	name, err := url.PathUnescape(encName)
	if err != nil || strings.Contains(name, "\x00") {
		return nil, errf(codeInvalidParams, "Invalid resource URI: %s", p.URI)
	}
	var mime, text string
	switch kind {
	case "entity", "cluster":
		// both ask the scoped endpoints: only files shared with agents count
		endpoint, q := "/api/mind/entity", url.Values{"name": {name}}
		if kind == "cluster" {
			endpoint, q = "/api/mind/list", url.Values{"id": {name}}
		}
		var res any
		if err := s.Backend.Do(ctx, http.MethodGet, endpoint, q, nil, &res); err != nil {
			return nil, resourceErr(p.URI, err)
		}
		if kind == "cluster" { // a list answers for entities too: only clusters here
			if m, ok := res.(map[string]any); !ok || m["kind"] != "cluster" {
				return nil, &rpcError{Code: codeNotFound, Message: "Resource not found: " + p.URI, Data: map[string]any{"uri": p.URI}}
			}
		}
		b, _ := json.MarshalIndent(res, "", "  ")
		mime, text = "application/json", string(b)
	case "pack":
		if strings.Contains(name, "/") || name == "." || name == ".." || strings.HasPrefix(name, ".") {
			return nil, errf(codeInvalidParams, "Invalid pack name: %s", name)
		}
		// the pack route checks every file listed in the pack against what
		// agents may see now; a hidden pack answers like a missing one
		var t struct {
			Markdown string `json:"markdown"`
		}
		if err := s.Backend.Do(ctx, http.MethodGet, "/api/mind/pack", url.Values{"name": {name}}, nil, &t); err != nil {
			return nil, resourceErr(p.URI, err)
		}
		mime, text = "text/markdown", t.Markdown
	default:
		return nil, errf(codeInvalidParams, "Unknown resource URI: %s (use strom://entity/<name>, strom://cluster/<id> or strom://pack/<name>)", p.URI)
	}
	return map[string]any{"contents": []map[string]any{{"uri": p.URI, "mimeType": mime, "text": text}}}, nil
}

func resourceErr(uri string, err error) error {
	switch {
	case isMissingRoute(err):
		return errf(codeInternal, "%s", mindMissing)
	case isNotFound(err):
		return &rpcError{Code: codeNotFound, Message: "Resource not found: " + uri, Data: map[string]any{"uri": uri}}
	}
	var ae *APIError
	if errors.As(err, &ae) && ae.Status == http.StatusForbidden {
		return &rpcError{Code: codeNotFound, Message: "Resource not found: " + uri + " (" + ae.Msg + ")", Data: map[string]any{"uri": uri}}
	}
	return errf(codeInternal, "%s", toolErrText(err))
}
