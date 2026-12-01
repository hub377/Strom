package mcp

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
)

// Schema is the subset of JSON Schema used for tool inputs and outputs.
type Schema struct {
	Type                 string             `json:"type"`
	Description          string             `json:"description,omitempty"`
	Properties           map[string]*Schema `json:"properties,omitempty"`
	Required             []string           `json:"required,omitempty"`
	Items                *Schema            `json:"items,omitempty"`
	Enum                 []string           `json:"enum,omitempty"`
	Minimum              *float64           `json:"minimum,omitempty"`
	Maximum              *float64           `json:"maximum,omitempty"`
	MinLength            *int               `json:"minLength,omitempty"`
	MaxItems             *int               `json:"maxItems,omitempty"`
	Default              any                `json:"default,omitempty"`
	AdditionalProperties *bool              `json:"additionalProperties,omitempty"`
}

func num(f float64) *float64 { return &f }
func intp(n int) *int        { return &n }
func boolp(b bool) *bool     { return &b }

// obj builds an object schema that rejects unknown properties.
func obj(props map[string]*Schema, required ...string) *Schema {
	if props == nil {
		props = map[string]*Schema{}
	}
	return &Schema{Type: "object", Properties: props, Required: required, AdditionalProperties: boolp(false)}
}

// openObj is an object schema that allows other properties (outputs).
func openObj(props map[string]*Schema, required ...string) *Schema {
	return &Schema{Type: "object", Properties: props, Required: required}
}

func str(desc string) *Schema { return &Schema{Type: "string", Description: desc} }

func nonEmpty(desc string) *Schema {
	return &Schema{Type: "string", Description: desc, MinLength: intp(1)}
}

func integer(desc string, lo, hi float64, def int) *Schema {
	return &Schema{Type: "integer", Description: desc, Minimum: num(lo), Maximum: num(hi), Default: def}
}

func enum(desc string, def string, vals ...string) *Schema {
	s := &Schema{Type: "string", Description: desc, Enum: vals}
	if def != "" {
		s.Default = def
	}
	return s
}

func arr(desc string, items *Schema) *Schema {
	return &Schema{Type: "array", Description: desc, Items: items}
}

// Validate checks v (decoded JSON) against s and returns the first problem.
func (s *Schema) Validate(v any) error { return s.validate(v, "arguments") }

func (s *Schema) validate(v any, at string) error {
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
					return fmt.Errorf("%s.%s is not a known parameter (known: %s)", at, k, strings.Join(s.propNames(), ", "))
				}
				continue
			}
			if m[k] == nil {
				continue // null = not given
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
		if s.MaxItems != nil && len(a) > *s.MaxItems {
			return fmt.Errorf("%s has more than %d items", at, *s.MaxItems)
		}
		if s.Items != nil {
			for i, e := range a {
				if err := s.Items.validate(e, fmt.Sprintf("%s[%d]", at, i)); err != nil {
					return err
				}
			}
		}
	case "string":
		x, ok := v.(string)
		if !ok {
			return fmt.Errorf("%s must be a string", at)
		}
		if s.MinLength != nil && len(strings.TrimSpace(x)) < *s.MinLength {
			return fmt.Errorf("%s must not be empty", at)
		}
		if len(s.Enum) > 0 {
			found := false
			for _, e := range s.Enum {
				found = found || e == x
			}
			if !found {
				return fmt.Errorf("%s must be one of: %s", at, strings.Join(s.Enum, ", "))
			}
		}
	case "integer", "number":
		f, ok := v.(float64)
		if !ok {
			return fmt.Errorf("%s must be a number", at)
		}
		if s.Type == "integer" && f != math.Trunc(f) {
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
	}
	return nil
}

func (s *Schema) propNames() []string {
	out := make([]string, 0, len(s.Properties))
	for k := range s.Properties {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// MarshalJSON always writes "properties" for objects (some clients
// require it even when empty).
func (s *Schema) MarshalJSON() ([]byte, error) {
	type plain Schema
	if s.Type != "object" || len(s.Properties) > 0 {
		return json.Marshal((*plain)(s))
	}
	return json.Marshal(struct {
		*plain
		Properties map[string]*Schema `json:"properties"`
	}{(*plain)(s), map[string]*Schema{}})
}
