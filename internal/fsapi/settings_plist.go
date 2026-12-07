package fsapi

// A small XML property-list reader/writer, used to parse
// `defaults export cz.strom.app -` and to build XML value fragments for
// `defaults write` (arrays and dictionaries of unknown settings keys).
//
// Mapping: dict ↔ map[string]any, array ↔ []any, string ↔ string,
// integer ↔ int64, real ↔ float64, true/false ↔ bool, date ↔ time.Time,
// data ↔ []byte.

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const plistMaxDepth = 64

// xmlChar reports whether an XML 1.0 document can hold r: tab, newline,
// carriage return and everything from U+0020 up except surrogates, U+FFFE
// and U+FFFF.
func xmlChar(r rune) bool {
	return r == '\t' || r == '\n' || r == '\r' ||
		(r >= 0x20 && r <= 0xD7FF) || (r >= 0xE000 && r <= 0xFFFD) || (r >= 0x10000 && r <= utf8.MaxRune)
}

// plistTextOK reports whether s can go through the defaults domain and
// come back: `defaults export` writes text as it is (it escapes only < > &),
// and one character that XML can't hold makes the whole export unreadable.
func plistTextOK(s string) bool {
	if !utf8.ValidString(s) {
		return false
	}
	for _, r := range s {
		if !xmlChar(r) {
			return false
		}
	}
	return true
}

// plistSanitize replaces every character that XML can't hold (and invalid
// UTF-8) with U+FFFD.
func plistSanitize(data []byte) []byte {
	return bytes.Map(func(r rune) rune {
		if xmlChar(r) {
			return r
		}
		return utf8.RuneError
	}, data)
}

// parsePlistXML parses an XML property list document.
func parsePlistXML(data []byte) (any, error) {
	d := xml.NewDecoder(bytes.NewReader(data))
	d.Strict = true
	for {
		tok, err := d.Token()
		if err != nil {
			if err == io.EOF {
				return nil, errors.New("plist: no <plist> element")
			}
			return nil, fmt.Errorf("plist: %w", err)
		}
		if se, ok := tok.(xml.StartElement); ok {
			if se.Name.Local != "plist" {
				return nil, fmt.Errorf("plist: unexpected root <%s>", se.Name.Local)
			}
			v, end, err := plistNext(d, 0)
			if err != nil {
				return nil, err
			}
			if end {
				return map[string]any{}, nil // empty <plist/>
			}
			return v, nil
		}
	}
}

// plistNext reads the next value element. end is true when the enclosing
// element closed instead.
func plistNext(d *xml.Decoder, depth int) (v any, end bool, err error) {
	if depth > plistMaxDepth {
		return nil, false, errors.New("plist: nesting too deep")
	}
	for {
		tok, err := d.Token()
		if err != nil {
			return nil, false, fmt.Errorf("plist: %w", err)
		}
		switch t := tok.(type) {
		case xml.EndElement:
			return nil, true, nil
		case xml.CharData:
			if len(bytes.TrimSpace(t)) != 0 {
				return nil, false, errors.New("plist: unexpected text")
			}
		case xml.StartElement:
			v, err := plistValue(d, t, depth)
			return v, false, err
		}
	}
}

func plistText(d *xml.Decoder) (string, error) {
	var b strings.Builder
	for {
		tok, err := d.Token()
		if err != nil {
			return "", fmt.Errorf("plist: %w", err)
		}
		switch t := tok.(type) {
		case xml.CharData:
			b.Write(t)
		case xml.EndElement:
			return b.String(), nil
		case xml.StartElement:
			return "", fmt.Errorf("plist: unexpected <%s> in text", t.Name.Local)
		}
	}
}

func plistValue(d *xml.Decoder, se xml.StartElement, depth int) (any, error) {
	switch se.Name.Local {
	case "dict":
		m := map[string]any{}
		for {
			tok, err := d.Token()
			if err != nil {
				return nil, fmt.Errorf("plist: %w", err)
			}
			switch t := tok.(type) {
			case xml.EndElement:
				return m, nil
			case xml.CharData:
				if len(bytes.TrimSpace(t)) != 0 {
					return nil, errors.New("plist: unexpected text in dict")
				}
			case xml.StartElement:
				if t.Name.Local != "key" {
					return nil, fmt.Errorf("plist: expected <key>, got <%s>", t.Name.Local)
				}
				k, err := plistText(d)
				if err != nil {
					return nil, err
				}
				v, end, err := plistNext(d, depth+1)
				if err != nil {
					return nil, err
				}
				if end {
					return nil, fmt.Errorf("plist: key %q without value", k)
				}
				m[k] = v
			}
		}
	case "array":
		arr := []any{}
		for {
			v, end, err := plistNext(d, depth+1)
			if err != nil {
				return nil, err
			}
			if end {
				return arr, nil
			}
			arr = append(arr, v)
		}
	case "true", "false":
		if _, err := plistText(d); err != nil {
			return nil, err
		}
		return se.Name.Local == "true", nil
	}
	s, err := plistText(d)
	if err != nil {
		return nil, err
	}
	switch se.Name.Local {
	case "string":
		return s, nil
	case "integer":
		s = strings.TrimSpace(s)
		if n, err := strconv.ParseInt(s, 0, 64); err == nil {
			return n, nil
		}
		if u, err := strconv.ParseUint(s, 0, 64); err == nil {
			return float64(u), nil
		}
		return nil, fmt.Errorf("plist: bad integer %q", s)
	case "real":
		f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
		if err != nil {
			return nil, fmt.Errorf("plist: bad real %q", s)
		}
		return f, nil
	case "date":
		t, err := time.Parse(time.RFC3339, strings.TrimSpace(s))
		if err != nil {
			return nil, fmt.Errorf("plist: bad date %q", s)
		}
		return t.UTC(), nil
	case "data":
		clean := strings.Map(func(r rune) rune {
			if r == ' ' || r == '\n' || r == '\r' || r == '\t' {
				return -1
			}
			return r
		}, s)
		b, err := base64.StdEncoding.DecodeString(clean)
		if err != nil {
			return nil, errors.New("plist: bad data")
		}
		return b, nil
	}
	return nil, fmt.Errorf("plist: unknown element <%s>", se.Name.Local)
}

// plistFragment encodes v as an XML plist value (no header), e.g.
// "<array><string>a</string></array>".
func plistFragment(v any) (string, error) {
	var b strings.Builder
	if err := writePlistValue(&b, v, 0); err != nil {
		return "", err
	}
	return b.String(), nil
}

// marshalPlistXML encodes a complete XML plist document.
func marshalPlistXML(v any) ([]byte, error) {
	frag, err := plistFragment(v)
	if err != nil {
		return nil, err
	}
	return []byte(xml.Header + `<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">` +
		"\n<plist version=\"1.0\">\n" + frag + "\n</plist>\n"), nil
}

func plistEscape(s string) string {
	var b strings.Builder
	xml.EscapeText(&b, []byte(s))
	return b.String()
}

func writePlistValue(b *strings.Builder, v any, depth int) error {
	if depth > plistMaxDepth {
		return errors.New("plist: nesting too deep")
	}
	switch x := v.(type) {
	case nil:
		return errors.New("plist: null is not representable")
	case bool:
		if x {
			b.WriteString("<true/>")
		} else {
			b.WriteString("<false/>")
		}
	case string:
		b.WriteString("<string>" + plistEscape(x) + "</string>")
	case int:
		b.WriteString("<integer>" + strconv.Itoa(x) + "</integer>")
	case int64:
		b.WriteString("<integer>" + strconv.FormatInt(x, 10) + "</integer>")
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return errors.New("plist: non-finite number")
		}
		if x == math.Trunc(x) && math.Abs(x) < 1<<53 {
			b.WriteString("<integer>" + strconv.FormatInt(int64(x), 10) + "</integer>")
		} else {
			b.WriteString("<real>" + strconv.FormatFloat(x, 'g', -1, 64) + "</real>")
		}
	case json.Number:
		if n, err := x.Int64(); err == nil {
			b.WriteString("<integer>" + strconv.FormatInt(n, 10) + "</integer>")
		} else if f, err := x.Float64(); err == nil {
			b.WriteString("<real>" + strconv.FormatFloat(f, 'g', -1, 64) + "</real>")
		} else {
			return fmt.Errorf("plist: bad number %q", x)
		}
	case time.Time:
		b.WriteString("<date>" + x.UTC().Format("2006-01-02T15:04:05Z") + "</date>")
	case []byte:
		b.WriteString("<data>" + base64.StdEncoding.EncodeToString(x) + "</data>")
	case []any:
		b.WriteString("<array>")
		for _, e := range x {
			if err := writePlistValue(b, e, depth+1); err != nil {
				return err
			}
		}
		b.WriteString("</array>")
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		b.WriteString("<dict>")
		for _, k := range keys {
			b.WriteString("<key>" + plistEscape(k) + "</key>")
			if err := writePlistValue(b, x[k], depth+1); err != nil {
				return err
			}
		}
		b.WriteString("</dict>")
	default:
		return fmt.Errorf("plist: unsupported type %T", v)
	}
	return nil
}
