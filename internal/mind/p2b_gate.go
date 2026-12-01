package mind

// The one read gate of Strom Mind (AD-6, B-02). Every place that reads file
// content, or asks an external tool to read it, calls checkReadable first.
// It uses platform.Readable, which never opens the file, so a cloud-only
// placeholder is never downloaded and a FIFO never blocks.

import (
	"context"
	"os"
	"sort"
	"syscall"

	"strom/internal/platform"
)

// UnreadableError says why a file's content was not read. It is not a
// failure of the file: the next rescan tries again.
type UnreadableError struct{ Reason string }

func (e *UnreadableError) Error() string { return e.Reason }

// Is makes errors.Is(err, ErrUnreadable) work for every UnreadableError.
func (e *UnreadableError) Is(target error) bool { return target == ErrUnreadable }

// ErrUnreadable matches any *UnreadableError.
var ErrUnreadable error = &UnreadableError{Reason: "not readable"}

// checkReadable stats path (following links, so the target decides) and asks
// the platform gate. A missing file returns the stat error.
func checkReadable(path string) (os.FileInfo, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if ok, reason := platform.Readable(path, fi); !ok {
		return fi, &UnreadableError{Reason: reason}
	}
	return fi, nil
}

// openRegular opens a file that checkReadable has approved. O_NONBLOCK keeps
// a file that was swapped for a FIFO after the check from blocking; the
// opened descriptor is checked again.
func openRegular(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	fi, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	if !fi.Mode().IsRegular() {
		f.Close()
		return nil, &UnreadableError{Reason: platform.ReasonNotRegular}
	}
	return f, nil
}

// unreadableReason returns the reason when err is an UnreadableError.
func unreadableReason(err error) (string, bool) {
	if u, ok := err.(*UnreadableError); ok {
		return u.Reason, true
	}
	return "", false
}

// noteUnreadable records that the content of path was not read.
func (m *Mind) noteUnreadable(path, reason string) {
	ps := m.ps
	ps.mu.Lock()
	ps.ensureLocked()
	if ps.unread[path] != reason {
		ps.unread[path] = reason
	}
	ps.mu.Unlock()
}

func (m *Mind) clearUnreadable(path string) {
	ps := m.ps
	ps.mu.Lock()
	delete(ps.unread, path)
	ps.mu.Unlock()
}

// gatedMeta wraps the Metadata source of a Mind: Text goes through the read
// gate (whatever the implementation), records skipped files for the index
// status, and never reaches a tool for a file that must not be read.
type gatedMeta struct {
	Metadata
	m *Mind
}

func (g gatedMeta) Text(ctx context.Context, path string, max int) (string, error) {
	if _, err := checkReadable(path); err != nil {
		if reason, ok := unreadableReason(err); ok {
			g.m.noteUnreadable(path, reason)
		}
		return "", err
	}
	g.m.clearUnreadable(path)
	return g.Metadata.Text(ctx, path, max)
}

// retryUnreadable is called by the rescan: files that are now readable
// (downloaded) are cleared from the status and queued again for the
// per-file analysis, which skipped their text before.
func (m *Mind) retryUnreadable() {
	ps := m.passages()
	ps.mu.RLock()
	paths := make([]string, 0, len(ps.unread))
	for p, r := range ps.unread {
		if r != ReasonPrivateFolder { // decided by privacy, not by availability
			paths = append(paths, p)
		}
	}
	ps.mu.RUnlock()
	sort.Strings(paths)
	var ids []string
	for _, p := range paths {
		fi, err := os.Stat(p)
		if err == nil {
			if ok, _ := platform.Readable(p, fi); !ok {
				continue
			}
		}
		m.clearUnreadable(p) // readable now, or gone
		if err != nil {
			continue
		}
		m.mu.Lock()
		if id, ok := m.g.byPath[p]; ok {
			if n := m.g.Nodes[id]; n != nil && n.Kind == KindFile && n.Gone == 0 && n.IdxAt != 0 {
				n.IdxAt = 0
				ids = append(ids, id)
			}
		}
		m.mu.Unlock()
	}
	for _, id := range ids {
		m.q.push(id, PriorityBacklog)
	}
}
