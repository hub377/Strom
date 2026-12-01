// Package ai is Strom Mind's model-provider layer (DESIGN §19.8, §19.9,
// §19.14): providers (Ollama, OpenAI-compatible, OpenAI, Anthropic, Apple
// on-device bridge, built-in lexical), hardware tiers, task routing with
// fallback chains, per-folder privacy enforcement, API keys, the
// transparency log, the Gardener and the Ask converter.
//
// The package does not import internal/mind; fsapi adapts it to mind's
// interfaces (internal/fsapi/ai_api.go).
package ai

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"
)

// Schema is the JSON-schema subset Strom sends to models and validates
// their answers against: type (object|array|string|number|integer|boolean),
// properties, required, enum (strings), items, maxItems, maxLength,
// minimum/maximum, additionalProperties:false.
type Schema struct {
	Type                 string             `json:"type"`
	Description          string             `json:"description,omitempty"`
	Properties           map[string]*Schema `json:"properties,omitempty"`
	Required             []string           `json:"required,omitempty"`
	Enum                 []string           `json:"enum,omitempty"`
	Items                *Schema            `json:"items,omitempty"`
	MaxItems             int                `json:"maxItems,omitempty"`
	MaxLength            int                `json:"maxLength,omitempty"`
	Minimum              *float64           `json:"minimum,omitempty"`
	Maximum              *float64           `json:"maximum,omitempty"`
	AdditionalProperties *bool              `json:"additionalProperties,omitempty"`
}

// F returns a pointer to f (schema bounds).
func F(f float64) *float64 { return &f }

// ParseSchema decodes a JSON schema (subset); unknown keywords are ignored.
func ParseSchema(raw json.RawMessage) (*Schema, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var s Schema
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, fmt.Errorf("schema: %w", err)
	}
	return &s, nil
}

// MarshalSchema renders s for a provider request.
func MarshalSchema(s *Schema) json.RawMessage {
	if s == nil {
		return nil
	}
	b, _ := json.Marshal(s)
	return b
}

// ValidateJSON parses text (tolerating a ```json fence or leading prose
// around one JSON value) and validates it against s. It returns the
// canonical JSON of the value.
func ValidateJSON(text string, s *Schema) (json.RawMessage, error) {
	body := extractJSONText(text)
	if body == "" {
		return nil, fmt.Errorf("the answer contains no JSON value")
	}
	var v any
	dec := json.NewDecoder(strings.NewReader(body))
	dec.UseNumber()
	if err := dec.Decode(&v); err != nil {
		return nil, fmt.Errorf("invalid JSON: %v", err)
	}
	if s != nil {
		if err := s.Validate(v); err != nil {
			return nil, err
		}
	}
	out, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return out, nil
}

// extractJSONText strips code fences and prose around the first JSON
// object/array.
func extractJSONText(t string) string {
	t = strings.TrimSpace(t)
	if strings.HasPrefix(t, "```") {
		t = strings.TrimPrefix(t, "```json")
		t = strings.TrimPrefix(t, "```JSON")
		t = strings.TrimPrefix(t, "```")
		if i := strings.LastIndex(t, "```"); i >= 0 {
			t = t[:i]
		}
		t = strings.TrimSpace(t)
	}
	if t == "" {
		return ""
	}
	if t[0] == '{' || t[0] == '[' {
		return t
	}
	i := strings.IndexAny(t, "{[")
	if i < 0 {
		return t
	}
	open := t[i]
	closeCh := byte('}')
	if open == '[' {
		closeCh = ']'
	}
	j := strings.LastIndexByte(t, closeCh)
	if j <= i {
		return t[i:]
	}
	return t[i : j+1]
}

// Validate checks v (decoded with UseNumber or plain float64) against s.
func (s *Schema) Validate(v any) error { return s.validate(v, "$") }

func (s *Schema) validate(v any, at string) error {
	if s == nil {
		return nil
	}
	switch s.Type {
	case "object":
		m, ok := v.(map[string]any)
		if !ok {
			return fmt.Errorf("%s must be an object", at)
		}
		for _, r := range s.Required {
			if x, ok := m[r]; !ok || x == nil {
				return fmt.Errorf("%s.%s is required", at, r)
			}
		}
		keys := make([]string, 0, len(m))
		for k := range m {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			ps, ok := s.Properties[k]
			if !ok {
				if s.AdditionalProperties != nil && !*s.AdditionalProperties {
					return fmt.Errorf("%s.%s is not allowed", at, k)
				}
				continue
			}
			if m[k] == nil && !contains(s.Required, k) {
				continue // optional null
			}
			if err := ps.validate(m[k], at+"."+k); err != nil {
				return err
			}
		}
	case "array":
		a, ok := v.([]any)
		if !ok {
			return fmt.Errorf("%s must be an array", at)
		}
		if s.MaxItems > 0 && len(a) > s.MaxItems {
			return fmt.Errorf("%s has %d items, at most %d allowed", at, len(a), s.MaxItems)
		}
		for i, x := range a {
			if err := s.Items.validate(x, fmt.Sprintf("%s[%d]", at, i)); err != nil {
				return err
			}
		}
	case "string":
		str, ok := v.(string)
		if !ok {
			return fmt.Errorf("%s must be a string", at)
		}
		if s.MaxLength > 0 && utf8.RuneCountInString(str) > s.MaxLength {
			return fmt.Errorf("%s is longer than %d characters", at, s.MaxLength)
		}
		if len(s.Enum) > 0 && !contains(s.Enum, str) {
			return fmt.Errorf("%s must be one of %s", at, strings.Join(s.Enum, ", "))
		}
	case "number", "integer":
		var f float64
		switch n := v.(type) {
		case json.Number:
			x, err := n.Float64()
			if err != nil {
				return fmt.Errorf("%s must be a number", at)
			}
			f = x
		case float64:
			f = n
		case int:
			f = float64(n)
		default:
			return fmt.Errorf("%s must be a number", at)
		}
		if s.Type == "integer" && f != float64(int64(f)) {
			return fmt.Errorf("%s must be an integer", at)
		}
		if s.Minimum != nil && f < *s.Minimum {
			return fmt.Errorf("%s must be ≥ %v", at, *s.Minimum)
		}
		if s.Maximum != nil && f > *s.Maximum {
			return fmt.Errorf("%s must be ≤ %v", at, *s.Maximum)
		}
	case "boolean":
		if _, ok := v.(bool); !ok {
			return fmt.Errorf("%s must be true or false", at)
		}
	case "":
		// any
	default:
		return fmt.Errorf("%s: unsupported schema type %q", at, s.Type)
	}
	return nil
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
