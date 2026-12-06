package appdirs

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sync"
)

// Log rotation defaults: strom.log grows to 1 MB, then becomes strom.log.1
// (older ones shift to .2); at most LogKeep files exist in total.
const (
	LogMaxSize = 1 << 20
	LogKeep    = 3
)

// secretPattern matches things that must never reach a log file: the
// 64-hex-digit per-launch secrets (page, client and shell tokens, launch keys;
// alone, as a t= query value or as a k= launch key) and
// X-Strom-Token header values.
var secretPattern = regexp.MustCompile(`(?i)\b[0-9a-f]{64}\b|([?&][tk]=)[^&\s"]+|(x-strom-token:\s*)\S+`)

// Redact replaces tokens in s with "[redacted]".
func Redact(s string) string {
	return secretPattern.ReplaceAllStringFunc(s, func(m string) string {
		sub := secretPattern.FindStringSubmatch(m)
		switch {
		case sub[1] != "":
			return sub[1] + "[redacted]"
		case sub[2] != "":
			return sub[2] + "[redacted]"
		}
		return "[redacted]"
	})
}

// LogWriter is an io.Writer that appends to a log file, rotates it at
// MaxSize keeping Keep files, and redacts secrets. Safe for concurrent use.
// Each Write is expected to be one log record (as log.Logger does).
type LogWriter struct {
	Path    string
	MaxSize int64
	Keep    int
	// OnRotate, if set, is called after each rotation, outside the lock
	// (main points the runtime's crash output at the new file).
	OnRotate func()

	mu   sync.Mutex
	f    *os.File
	size int64
}

// OpenLog opens (creating 0700/0600 as needed) the log file at path.
func OpenLog(path string) (*LogWriter, error) {
	w := &LogWriter{Path: path, MaxSize: LogMaxSize, Keep: LogKeep}
	if err := EnsurePrivateDir(filepath.Dir(path)); err != nil {
		return nil, err
	}
	if err := w.open(); err != nil {
		return nil, err
	}
	return w, nil
}

func (w *LogWriter) open() error {
	f, err := os.OpenFile(w.Path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	os.Chmod(w.Path, 0o600)
	fi, err := f.Stat()
	if err != nil {
		f.Close()
		return err
	}
	w.f, w.size = f, fi.Size()
	return nil
}

func (w *LogWriter) rotate() error {
	if w.f != nil {
		w.f.Close()
		w.f = nil
	}
	keep := max(w.Keep, 1)
	os.Remove(fmt.Sprintf("%s.%d", w.Path, keep-1))
	for i := keep - 2; i >= 1; i-- {
		os.Rename(fmt.Sprintf("%s.%d", w.Path, i), fmt.Sprintf("%s.%d", w.Path, i+1))
	}
	if keep > 1 {
		os.Rename(w.Path, w.Path+".1")
	} else {
		os.Remove(w.Path)
	}
	return w.open()
}

// Write implements io.Writer.
func (w *LogWriter) Write(p []byte) (int, error) {
	n := len(p)
	clean := []byte(Redact(string(p)))
	rotated := false
	err := func() error {
		w.mu.Lock()
		defer w.mu.Unlock()
		if w.f == nil {
			if err := w.open(); err != nil {
				return err
			}
		}
		if w.MaxSize > 0 && w.size > 0 && w.size+int64(len(clean)) > w.MaxSize {
			if err := w.rotate(); err != nil {
				return err
			}
			rotated = true
		}
		m, err := w.f.Write(clean)
		w.size += int64(m)
		return err
	}()
	if rotated && w.OnRotate != nil {
		w.OnRotate()
	}
	if err != nil {
		return 0, err
	}
	return n, nil
}

// Close closes the file.
func (w *LogWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.f == nil {
		return nil
	}
	err := w.f.Close()
	w.f = nil
	return err
}

// RedactWriter redacts secrets before passing each write to W.
type RedactWriter struct {
	W interface{ Write([]byte) (int, error) }
}

func (r RedactWriter) Write(p []byte) (int, error) {
	if _, err := r.W.Write([]byte(Redact(string(p)))); err != nil {
		return 0, err
	}
	return len(p), nil
}
