package fsapi

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

const (
	maxPins       = 50
	maxPinNameLen = 255 // runes
	pinsFile      = "pins.json"
)

// Pin is a folder pinned to Quick access.
type Pin struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

type pinsDoc struct {
	Pins []Pin `json:"pins"`
}

// DefaultConfigDir returns os.UserConfigDir()/Strom, or <tmp>/strom-config
// if the user config dir is unknown.
func DefaultConfigDir() string {
	if d, err := os.UserConfigDir(); err == nil && d != "" {
		return filepath.Join(d, "Strom")
	}
	return filepath.Join(os.TempDir(), "strom-config")
}

func (a *API) pinsPath() string { return filepath.Join(a.opts.ConfigDir, pinsFile) }

// loadPins reads pins.json. A missing or corrupt file yields no pins.
func (a *API) loadPins() []Pin {
	a.pinsMu.Lock()
	defer a.pinsMu.Unlock()
	return a.loadPinsLocked()
}

func (a *API) loadPinsLocked() []Pin {
	data, err := os.ReadFile(a.pinsPath())
	if err != nil {
		return []Pin{}
	}
	var doc pinsDoc
	if json.Unmarshal(data, &doc) != nil || doc.Pins == nil {
		return []Pin{}
	}
	// Re-validate: the file may have been edited by hand.
	if pins, err := a.normalizePins(doc.Pins); err == nil {
		return pins
	}
	return []Pin{}
}

// normalizePins validates and cleans a pin list: absolute paths (~ is
// expanded), at most maxPins, non-empty names (default: base name).
// Duplicate paths are dropped, keeping the first occurrence.
func (a *API) normalizePins(in []Pin) ([]Pin, error) {
	if len(in) > maxPins {
		return nil, badRequest("At most %d pinned items", maxPins)
	}
	out := make([]Pin, 0, len(in))
	seen := map[string]bool{}
	for _, p := range in {
		path, err := a.cleanPath(p.Path)
		if err != nil {
			return nil, err
		}
		if strings.ContainsRune(path, 0) {
			return nil, badRequest("Invalid path")
		}
		if seen[path] {
			continue
		}
		seen[path] = true
		name := strings.TrimSpace(p.Name)
		if name == "" {
			name = filepath.Base(path)
		}
		if strings.ContainsRune(name, 0) || !utf8.ValidString(name) {
			return nil, badRequest("Invalid name")
		}
		if utf8.RuneCountInString(name) > maxPinNameLen {
			return nil, badRequest("Name is too long")
		}
		out = append(out, Pin{Name: name, Path: path})
	}
	return out, nil
}

// savePinsLocked writes pins.json atomically (temp file + rename).
func (a *API) savePinsLocked(pins []Pin) error {
	if err := os.MkdirAll(a.opts.ConfigDir, 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(pinsDoc{Pins: pins}, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(a.opts.ConfigDir, ".pins-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	_, err = tmp.Write(append(data, '\n'))
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(tmpName, 0o600)
	}
	if err == nil {
		err = os.Rename(tmpName, a.pinsPath())
	}
	if err != nil {
		os.Remove(tmpName)
	}
	return err
}

func (a *API) pins(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, pinsDoc{Pins: a.loadPins()})
	case http.MethodPost:
		var req struct {
			Pins *[]Pin `json:"pins"`
		}
		if err := decode(w, r, &req); err != nil {
			fail(w, err)
			return
		}
		if req.Pins == nil {
			fail(w, badRequest("Field pins is missing"))
			return
		}
		pins, err := a.normalizePins(*req.Pins)
		if err != nil {
			fail(w, err)
			return
		}
		a.pinsMu.Lock()
		err = a.savePinsLocked(pins)
		a.pinsMu.Unlock()
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "Couldn't save pinned items: "+errMessage(err))
			return
		}
		writeJSON(w, http.StatusOK, pinsDoc{Pins: pins})
	default:
		w.Header().Set("Allow", "GET, POST")
		writeErr(w, http.StatusMethodNotAllowed, "Method not allowed")
	}
}
