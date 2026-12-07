package fsapi

// Settings storage backends (DESIGN §12.1):
//   - darwin: the user-defaults domain cz.strom.app, accessed only through
//     the `defaults` CLI (export / write / delete), so cfprefsd's cache stays
//     coherent. The plist file is never touched directly.
//   - Linux and --test: a JSON file <config>/cz.strom.app.json (0600).

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"strom/internal/appdirs"
	"strom/internal/execx"
	"strom/internal/platform"
	"strom/internal/store"
)

// SettingsStore persists the raw preference values.
type SettingsStore interface {
	// Kind is "defaults" or "file".
	Kind() string
	// Load returns all stored keys (a missing domain/file is empty).
	Load() (map[string]any, error)
	// Apply writes set and removes del.
	Apply(set map[string]any, del []string) error
	// Reset removes every stored key.
	Reset() error
}

// NewSettingsStore returns the defaults-domain store when useDefaults is
// true (darwin, not --test), else the JSON file store under configDir.
func NewSettingsStore(configDir string, useDefaults bool) SettingsStore {
	if useDefaults {
		return &defaultsStore{bin: settingsDefaultsBin, domain: appdirs.BundleID}
	}
	return &fileStore{path: filepath.Join(configDir, appdirs.BundleID+".json")}
}

// ---------------------------------------------------------------- JSON file

type fileStore struct {
	mu   sync.Mutex
	path string
}

func (s *fileStore) Kind() string { return "file" }

func (s *fileStore) Load() (map[string]any, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loadLocked()
}

func (s *fileStore) loadLocked() (map[string]any, error) {
	var m map[string]any
	_, err := store.Load(s.path, settingsFileSpec, func(body []byte) error {
		v, err := decodeJSONObject(body)
		if err == nil {
			m = v
		}
		return err
	})
	if err != nil && !errors.Is(err, store.ErrNewer) {
		// A damaged file must not brick the app: it was moved aside (the
		// previous copy is used when there is one); start with defaults.
		settingsLog("settings file %s: %v", s.path, err)
	}
	if m == nil {
		m = map[string]any{}
	}
	return m, nil
}

func (s *fileStore) save(m map[string]any) error {
	data, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return store.Save(s.path, settingsFileSpec, data)
}

func (s *fileStore) Apply(set map[string]any, del []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, err := s.loadLocked()
	if err != nil {
		return err
	}
	for k, v := range set {
		m[k] = v
	}
	for _, k := range del {
		delete(m, k)
	}
	return s.save(m)
}

func (s *fileStore) Reset() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	err := os.Remove(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// decodeJSONObject decodes a JSON object keeping numbers as json.Number.
func decodeJSONObject(data []byte) (map[string]any, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var m map[string]any
	if err := dec.Decode(&m); err != nil {
		return nil, err
	}
	if m == nil {
		return nil, errors.New("not an object")
	}
	return m, nil
}

// ---------------------------------------------------------------- defaults CLI

// settingsDefaultsBin is the defaults tool (tests point it at a fake).
var settingsDefaultsBin = "/usr/bin/defaults"

var settingsDefaultsTimeout = platform.ExecTimeout("defaults")

type defaultsStore struct {
	mu     sync.Mutex
	bin    string
	domain string
}

func (s *defaultsStore) Kind() string { return "defaults" }

func (s *defaultsStore) run(args ...string) ([]byte, error) {
	res, err := execx.Run(context.Background(), execx.Spec{Name: s.bin, Args: args, Timeout: settingsDefaultsTimeout})
	out := res.Stdout
	if err != nil {
		msg := strings.TrimSpace(string(res.Stderr))
		if msg == "" {
			msg = err.Error()
		}
		return out, &defaultsError{args: args, msg: msg}
	}
	return out, nil
}

type defaultsError struct {
	args []string
	msg  string
}

func (e *defaultsError) Error() string {
	verb := ""
	if len(e.args) > 0 {
		verb = e.args[0]
	}
	return "defaults " + verb + ": " + e.msg
}

// notFound reports `defaults` complaining about a missing domain or key.
func (e *defaultsError) notFound() bool {
	m := strings.ToLower(e.msg)
	return strings.Contains(m, "does not exist") || strings.Contains(m, "not found")
}

func isDefaultsNotFound(err error) bool {
	var de *defaultsError
	return errors.As(err, &de) && de.notFound()
}

func (s *defaultsStore) Load() (map[string]any, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out, err := s.run("export", s.domain, "-")
	if err != nil {
		if isDefaultsNotFound(err) {
			return map[string]any{}, nil
		}
		return nil, err
	}
	if len(bytes.TrimSpace(out)) == 0 {
		return map[string]any{}, nil
	}
	v, err := parsePlistXML(out)
	if err != nil {
		// A control character in one value (stored by an older Strom, or
		// by hand) is exported as it is and would make every setting
		// unreadable and unsaveable. Read the domain with U+FFFD in place
		// of such characters instead.
		if v2, err2 := parsePlistXML(plistSanitize(out)); err2 == nil {
			settingsLog("defaults export: %v (read with U+FFFD in place of such characters)", err)
			v, err = v2, nil
		}
	}
	if err != nil {
		return nil, err
	}
	m, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("defaults export: root is %T, not a dictionary", v)
	}
	return m, nil
}

// defaultsWriteArgs returns the `defaults write` value arguments for v.
func defaultsWriteArgs(v any) ([]string, error) {
	switch x := v.(type) {
	case bool:
		return []string{"-bool", strconv.FormatBool(x)}, nil
	case string:
		return []string{"-string", x}, nil
	case int:
		return []string{"-int", strconv.Itoa(x)}, nil
	case int64:
		return []string{"-int", strconv.FormatInt(x, 10)}, nil
	case json.Number:
		if n, err := x.Int64(); err == nil {
			return []string{"-int", strconv.FormatInt(n, 10)}, nil
		}
		f, err := x.Float64()
		if err != nil {
			return nil, err
		}
		return []string{"-float", strconv.FormatFloat(f, 'g', -1, 64)}, nil
	case float64:
		if x == float64(int64(x)) {
			return []string{"-int", strconv.FormatInt(int64(x), 10)}, nil
		}
		return []string{"-float", strconv.FormatFloat(x, 'g', -1, 64)}, nil
	}
	// arrays, dictionaries, dates, data: an XML plist fragment, which
	// `defaults write` parses as a property list.
	frag, err := plistFragment(v)
	if err != nil {
		return nil, err
	}
	return []string{frag}, nil
}

func (s *defaultsStore) Apply(set map[string]any, del []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, k := range settingsSortedKeys(set) {
		args, err := defaultsWriteArgs(set[k])
		if err != nil {
			return fmt.Errorf("%s: %w", k, err)
		}
		if _, err := s.run(append([]string{"write", s.domain, k}, args...)...); err != nil {
			return err
		}
	}
	for _, k := range del {
		if _, err := s.run("delete", s.domain, k); err != nil && !isDefaultsNotFound(err) {
			return err
		}
	}
	return nil
}

func (s *defaultsStore) Reset() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.run("delete", s.domain); err != nil && !isDefaultsNotFound(err) {
		return err
	}
	return nil
}
