package ai

import (
	"path/filepath"
	"testing"
	"time"
)

func TestTransLogForgetUnder(t *testing.T) {
	dir := t.TempDir()
	l := NewTransLog(filepath.Join(dir, "ai-log.jsonl"))
	l.Append(LogEntry{Time: time.Now(), Provider: "ollama", Task: "extract", Paths: []string{"/home/demo/Vault/a.txt", "/home/demo/Other/b.txt"}, Bytes: 10})
	l.Append(LogEntry{Time: time.Now(), Provider: "ollama", Task: "embed", Paths: []string{"/home/demo/Vault/Sub/c.txt"}, Bytes: 5})
	l.Append(LogEntry{Time: time.Now(), Provider: "ollama", Task: "label", Paths: []string{"/home/demo/Vaults/d.txt"}, Bytes: 7})
	if n := l.ForgetUnder("/home/demo/Vault"); n != 2 {
		t.Errorf("changed %d entries, want 2", n)
	}
	got := l.Read(LogFilter{})
	if len(got) != 3 {
		t.Fatalf("entries %d, want 3 (entries stay, without the paths)", len(got))
	}
	for _, e := range got {
		for _, p := range e.Paths {
			if under(p, "/home/demo/Vault") {
				t.Errorf("the log still names %s", p)
			}
		}
	}
	if len(l.Read(LogFilter{Path: "/home/demo/Other"})) != 1 || len(l.Read(LogFilter{Path: "/home/demo/Vaults"})) != 1 {
		t.Error("paths of other folders were removed")
	}
	if n := l.ForgetUnder("/home/demo/Vault"); n != 0 {
		t.Errorf("second forget changed %d entries", n)
	}
}
