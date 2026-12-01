package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// AskQuery is the structured graph query an Ask question is converted to
// (same JSON shape as mind.StructuredQuery).
type AskQuery struct {
	Text     string   `json:"text,omitempty"`
	Entities []string `json:"entities,omitempty"`
	Doctypes []string `json:"doctypes,omitempty"`
	From     string   `json:"from,omitempty"`
	To       string   `json:"to,omitempty"`
	Folders  []string `json:"folders,omitempty"`
}

// AskVocabulary is what the converter may reference.
type AskVocabulary struct {
	Entities []string // known entity names (bounded)
	Doctypes []string
	Roots    []string // watched folders
	// Paths decide the privacy level of the request (the vocabulary is
	// derived from files under them); see Service.ScopePaths.
	Paths []string
	Today time.Time
}

// AskSchema is the answer schema of the ask task.
func AskSchema() *Schema {
	f := false
	str := func(n int) *Schema { return &Schema{Type: "string", MaxLength: n} }
	return &Schema{Type: "object", AdditionalProperties: &f, Properties: map[string]*Schema{
		"text":     {Type: "string", MaxLength: 200, Description: "remaining keywords to match in names, summaries and content"},
		"entities": {Type: "array", MaxItems: 5, Items: str(100), Description: "names of known entities (customers, projects, people, topics)"},
		"doctypes": {Type: "array", MaxItems: 5, Items: str(40)},
		"from":     {Type: "string", MaxLength: 10, Description: "YYYY, YYYY-MM or YYYY-MM-DD"},
		"to":       {Type: "string", MaxLength: 10, Description: "YYYY, YYYY-MM or YYYY-MM-DD (inclusive)"},
		"folders":  {Type: "array", MaxItems: 5, Items: str(4096)},
	}}
}

var askDateRe = regexp.MustCompile(`^\d{4}(-\d{2}(-\d{2})?)?$`)

const askSystem = `You convert a question about the user's files into a structured search query for Strom, a file manager.
Fields (all optional; all given fields must match): text = keywords left after removing everything expressed by other fields; entities = names copied exactly from the known entity list; doctypes = from the known doctype list; from/to = date range on modification time as YYYY, YYYY-MM or YYYY-MM-DD; folders = absolute folder paths from the watched folders.
Resolve relative dates ("last month", "this year") using today's date. Never invent entity names: if a name is not in the list, put it into text instead. Answer only with JSON.`

// Ask converts a natural-language question with the ask task's model.
func (s *Service) Ask(ctx context.Context, q string, voc AskVocabulary) (AskQuery, Meta, error) {
	q = strings.TrimSpace(q)
	if q == "" {
		return AskQuery{}, Meta{}, fmt.Errorf("question is empty")
	}
	if voc.Today.IsZero() {
		voc.Today = s.now()
	}
	known := map[string]bool{}
	for _, e := range voc.Entities {
		known[strings.ToLower(e)] = true
	}
	dts := map[string]bool{}
	for _, d := range voc.Doctypes {
		dts[strings.ToLower(d)] = true
	}
	check := func(raw json.RawMessage) error {
		var aq AskQuery
		if err := json.Unmarshal(raw, &aq); err != nil {
			return err
		}
		for _, e := range aq.Entities {
			if !known[strings.ToLower(e)] {
				return fmt.Errorf("entity %q is not in the known entity list (put unknown names into text)", e)
			}
		}
		for _, d := range aq.Doctypes {
			if len(dts) > 0 && !dts[strings.ToLower(d)] {
				return fmt.Errorf("doctype %q is not in the known doctype list", d)
			}
		}
		for _, d := range []string{aq.From, aq.To} {
			if d != "" && !askDateRe.MatchString(d) {
				return fmt.Errorf("date %q must be YYYY, YYYY-MM or YYYY-MM-DD", d)
			}
		}
		if aq.Text == "" && len(aq.Entities) == 0 && len(aq.Doctypes) == 0 && aq.From == "" && aq.To == "" && len(aq.Folders) == 0 {
			return fmt.Errorf("the query is empty; put the question's keywords into text")
		}
		return nil
	}
	var user strings.Builder
	fmt.Fprintf(&user, "Today: %s\n", voc.Today.Format("2006-01-02 (Monday)"))
	fmt.Fprintf(&user, "Known entities: %s\n", jsonList(voc.Entities))
	fmt.Fprintf(&user, "Known doctypes: %s\n", jsonList(voc.Doctypes))
	fmt.Fprintf(&user, "Watched folders: %s\n", jsonList(voc.Roots))
	fmt.Fprintf(&user, "Question: %s", q)
	raw, meta, err := s.ChatJSON(ctx, ChatRequestSpec{
		Task: TaskAsk, Paths: voc.Paths, System: askSystem, User: user.String(),
		Schema: AskSchema(), SchemaName: "strom_query", MaxTokens: 512, Check: check,
	})
	if err != nil {
		return AskQuery{}, meta, err
	}
	var aq AskQuery
	if err := json.Unmarshal(raw, &aq); err != nil {
		return AskQuery{}, meta, err
	}
	// folders outside the watched roots are dropped
	var fs []string
	for _, f := range aq.Folders {
		for _, r := range voc.Roots {
			if s.Privacy.Within(f, r) {
				fs = append(fs, f)
				break
			}
		}
	}
	aq.Folders = fs
	return aq, meta, nil
}

func jsonList(l []string) string {
	if l == nil {
		l = []string{}
	}
	b, _ := json.Marshal(l)
	return string(b)
}
