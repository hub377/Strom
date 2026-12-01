package finder

// XML property list reader, used for `defaults export <domain> -` output
// and for plists that are stored as XML. Produces the same value model as
// ParseBplist (see bplist.go).

import (
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"time"
)

// ParsePlist decodes a binary ("bplist00") or XML property list.
func ParsePlist(data []byte) (any, error) {
	if IsBplist(data) {
		return ParseBplist(data)
	}
	return ParseXMLPlist(data)
}

// ParseXMLPlist decodes an XML property list (<plist version="1.0">).
func ParseXMLPlist(data []byte) (any, error) {
	if len(data) > bpMaxFile {
		return nil, fmt.Errorf("plist: file too large (%d bytes)", len(data))
	}
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = false
	dec.Entity = xml.HTMLEntity
	// The DOCTYPE is ignored; no external entities are ever resolved.
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return nil, errors.New("plist: no <plist> element")
		}
		if err != nil {
			return nil, fmt.Errorf("plist: %v", err)
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		if se.Name.Local != "plist" {
			// Tolerate a bare value without the <plist> wrapper.
			return xmlValue(dec, se, 0)
		}
		for {
			tok, err := dec.Token()
			if err != nil {
				if err == io.EOF {
					return nil, errors.New("plist: empty <plist>")
				}
				return nil, fmt.Errorf("plist: %v", err)
			}
			switch t := tok.(type) {
			case xml.StartElement:
				return xmlValue(dec, t, 0)
			case xml.EndElement:
				return nil, errors.New("plist: empty <plist>")
			}
		}
	}
}

func xmlText(dec *xml.Decoder, name string) (string, error) {
	var sb strings.Builder
	for {
		tok, err := dec.Token()
		if err != nil {
			return "", fmt.Errorf("plist: unterminated <%s>: %v", name, err)
		}
		switch t := tok.(type) {
		case xml.CharData:
			sb.Write(t)
		case xml.EndElement:
			return sb.String(), nil
		case xml.StartElement:
			return "", fmt.Errorf("plist: unexpected <%s> inside <%s>", t.Name.Local, name)
		}
	}
}

func xmlValue(dec *xml.Decoder, se xml.StartElement, depth int) (any, error) {
	if depth > bpMaxDepth {
		return nil, errors.New("plist: nesting too deep")
	}
	name := se.Name.Local
	switch name {
	case "true", "false":
		if err := dec.Skip(); err != nil {
			return nil, err
		}
		return name == "true", nil
	case "string":
		return xmlText(dec, name)
	case "integer":
		s, err := xmlText(dec, name)
		if err != nil {
			return nil, err
		}
		s = strings.TrimSpace(s)
		if n, err := strconv.ParseInt(s, 0, 64); err == nil {
			return n, nil
		}
		if u, err := strconv.ParseUint(s, 0, 64); err == nil {
			return int64(u), nil
		}
		return nil, fmt.Errorf("plist: bad integer %q", s)
	case "real":
		s, err := xmlText(dec, name)
		if err != nil {
			return nil, err
		}
		s = strings.TrimSpace(s)
		switch strings.ToLower(s) {
		case "nan":
			return math.NaN(), nil
		case "inf", "+inf", "infinity":
			return math.Inf(1), nil
		case "-inf", "-infinity":
			return math.Inf(-1), nil
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return nil, fmt.Errorf("plist: bad real %q", s)
		}
		return f, nil
	case "date":
		s, err := xmlText(dec, name)
		if err != nil {
			return nil, err
		}
		t, err := time.Parse(time.RFC3339, strings.TrimSpace(s))
		if err != nil {
			return nil, fmt.Errorf("plist: bad date %q", s)
		}
		return t.UTC(), nil
	case "data":
		s, err := xmlText(dec, name)
		if err != nil {
			return nil, err
		}
		s = strings.Map(func(r rune) rune {
			if r == ' ' || r == '\t' || r == '\n' || r == '\r' {
				return -1
			}
			return r
		}, s)
		b, err := base64.StdEncoding.DecodeString(s)
		if err != nil {
			if b2, err2 := base64.RawStdEncoding.DecodeString(strings.TrimRight(s, "=")); err2 == nil {
				return b2, nil
			}
			return nil, fmt.Errorf("plist: bad base64 data: %v", err)
		}
		return b, nil
	case "array":
		arr := []any{}
		for {
			tok, err := dec.Token()
			if err != nil {
				return nil, fmt.Errorf("plist: unterminated <array>: %v", err)
			}
			switch t := tok.(type) {
			case xml.StartElement:
				v, err := xmlValue(dec, t, depth+1)
				if err != nil {
					return nil, err
				}
				arr = append(arr, v)
			case xml.EndElement:
				return arr, nil
			}
		}
	case "dict":
		m := map[string]any{}
		var key *string
		for {
			tok, err := dec.Token()
			if err != nil {
				return nil, fmt.Errorf("plist: unterminated <dict>: %v", err)
			}
			switch t := tok.(type) {
			case xml.StartElement:
				if t.Name.Local == "key" {
					k, err := xmlText(dec, "key")
					if err != nil {
						return nil, err
					}
					key = &k
					continue
				}
				if key == nil {
					return nil, fmt.Errorf("plist: <%s> without <key> in <dict>", t.Name.Local)
				}
				v, err := xmlValue(dec, t, depth+1)
				if err != nil {
					return nil, err
				}
				m[*key] = v
				key = nil
			case xml.EndElement:
				// XML plists encode CF$UID as a one-key dict; keep it as UID.
				if u, ok := uidOf(m); ok {
					return UID(u), nil
				}
				return m, nil
			}
		}
	}
	return nil, fmt.Errorf("plist: unknown element <%s>", name)
}
