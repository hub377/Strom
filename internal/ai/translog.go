package ai

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"
)

// LogEntry is one model request in the transparency log
// (ConfigDir/mind/ai-log.jsonl). Keys, prompts and answers are never
// logged — only what was sent where and how much.
type LogEntry struct {
	Time       time.Time `json:"time"`
	Provider   string    `json:"provider"`
	Model      string    `json:"model"`
	Task       string    `json:"task"`
	Paths      []string  `json:"paths"`
	Bytes      int       `json:"bytes"`
	TokensIn   int       `json:"tokensIn,omitempty"`
	TokensOut  int       `json:"tokensOut,omitempty"`
	Cloud      bool      `json:"cloud"`    // the request left this Mac (locality network or cloud)
	Locality   string    `json:"locality"` // this-mac | network | cloud
	OK         bool      `json:"ok"`
	Error      string    `json:"error,omitempty"`
	DurationMs int64     `json:"durationMs"`
}

// TransLog appends entries; rotates at 5 MB (one .1 file kept).
type TransLog struct {
	mu   sync.Mutex
	path string
	max  int64
}

// NewTransLog returns a log at path.
func NewTransLog(path string) *TransLog { return &TransLog{path: path, max: 5 << 20} }

// maxLogPaths bounds the paths listed per entry.
const maxLogPaths = 50

// Append writes e.
func (l *TransLog) Append(e LogEntry) {
	if len(e.Paths) > maxLogPaths {
		n := len(e.Paths)
		e.Paths = append(append([]string(nil), e.Paths[:maxLogPaths]...), "… "+strconv.Itoa(n-maxLogPaths)+" more")
	}
	if e.Paths == nil {
		e.Paths = []string{}
	}
	if len(e.Error) > 300 {
		e.Error = e.Error[:300] + "…"
	}
	b, err := json.Marshal(e)
	if err != nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	os.MkdirAll(filepath.Dir(l.path), 0o700)
	if fi, err := os.Stat(l.path); err == nil && fi.Size() > l.max {
		os.Rename(l.path, l.path+".1")
	}
	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	f.Write(append(b, '\n'))
	f.Close()
}

// LogFilter selects entries for Read.
type LogFilter struct {
	Limit    int
	Task     string
	Provider string
	Path     string // entries touching this path or anything inside it
}

// Read returns the newest entries first.
func (l *TransLog) Read(f LogFilter) []LogEntry {
	if f.Limit <= 0 || f.Limit > 1000 {
		f.Limit = 200
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	var all []LogEntry
	for _, p := range []string{l.path + ".1", l.path} {
		file, err := os.Open(p)
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(file)
		sc.Buffer(make([]byte, 64<<10), 4<<20)
		for sc.Scan() {
			var e LogEntry
			if json.Unmarshal(sc.Bytes(), &e) != nil {
				continue
			}
			if f.Task != "" && e.Task != f.Task || f.Provider != "" && e.Provider != f.Provider {
				continue
			}
			if f.Path != "" {
				hit := false
				for _, x := range e.Paths {
					if under(x, f.Path) {
						hit = true
						break
					}
				}
				if !hit {
					continue
				}
			}
			all = append(all, e)
		}
		file.Close()
	}
	out := make([]LogEntry, 0, f.Limit)
	for i := len(all) - 1; i >= 0 && len(out) < f.Limit; i-- {
		out = append(out, all[i])
	}
	return out
}

// ForgetUnder removes the paths inside dir from every entry ("Forget this
// folder"). The entries stay, so the log still shows that a request was
// sent, when, where and how much; they no longer name the folder's files.
// Returns the number of entries changed.
func (l *TransLog) ForgetUnder(dir string) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	changed := 0
	for _, p := range []string{l.path, l.path + ".1"} {
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var out []byte
		n := 0
		sc := bufio.NewScanner(bytes.NewReader(b))
		sc.Buffer(make([]byte, 64<<10), 4<<20)
		for sc.Scan() {
			line := sc.Bytes()
			var e LogEntry
			if json.Unmarshal(line, &e) == nil {
				keep := e.Paths[:0:0]
				for _, x := range e.Paths {
					if !under(x, dir) {
						keep = append(keep, x)
					}
				}
				if len(keep) != len(e.Paths) {
					e.Paths = keep
					if nb, err := json.Marshal(e); err == nil {
						line = nb
						n++
					}
				}
			}
			out = append(append(out, line...), '\n')
		}
		if n == 0 {
			continue
		}
		if err := writeFileAtomic(p, out); err == nil {
			os.Chmod(p, 0o600)
			changed += n
		}
	}
	return changed
}
