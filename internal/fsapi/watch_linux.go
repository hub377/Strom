//go:build linux

package fsapi

// inotify backend (DESIGN §15.2). One inotify fd for all folders, read
// through the runtime poller (non-blocking fd wrapped in os.File), so
// close() wakes the reader. Falls back to the poll backend if inotify is
// unavailable.

import (
	"os"
	"sync"
	"syscall"
	"unsafe"

	"strom/internal/safego"
)

const inotifyMask = syscall.IN_CREATE | syscall.IN_DELETE | syscall.IN_MOVED_FROM |
	syscall.IN_MOVED_TO | syscall.IN_MODIFY | syscall.IN_ATTRIB | syscall.IN_CLOSE_WRITE |
	syscall.IN_DELETE_SELF | syscall.IN_MOVE_SELF | syscall.IN_ONLYDIR

type inotifyBackend struct {
	fd   int
	f    *os.File
	emit func(string)
	done chan struct{}

	mu   sync.Mutex
	wds  map[int32][]string // a watch may serve several paths (same inode)
	dirs map[string]int32
}

func newWatchBackend(emit func(string)) watchBackend {
	fd, err := syscall.InotifyInit1(syscall.IN_CLOEXEC | syscall.IN_NONBLOCK)
	if err != nil {
		appLog("watch: inotify unavailable (%v), polling instead", err)
		return newPollBackend(emit, 0)
	}
	b := &inotifyBackend{fd: fd, f: os.NewFile(uintptr(fd), "inotify"), emit: emit,
		done: make(chan struct{}), wds: map[int32][]string{}, dirs: map[string]int32{}}
	safego.Go("watch.inotify", b.loop)
	return b
}

func (b *inotifyBackend) set(dirs []string) {
	want := make(map[string]bool, len(dirs))
	for _, d := range dirs {
		want[d] = true
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	for d, wd := range b.dirs {
		if !want[d] {
			b.dropLocked(d, wd, true)
		}
	}
	for d := range want {
		if _, ok := b.dirs[d]; ok {
			continue
		}
		wd, err := syscall.InotifyAddWatch(b.fd, d, inotifyMask)
		if err != nil {
			continue // vanished or unreadable: retried at the next set
		}
		w := int32(wd)
		b.dirs[d] = w
		b.wds[w] = append(b.wds[w], d)
	}
}

// dropLocked forgets path d of watch wd; rm removes the kernel watch when
// no path uses it any more.
func (b *inotifyBackend) dropLocked(d string, wd int32, rm bool) {
	delete(b.dirs, d)
	paths := b.wds[wd]
	for i, p := range paths {
		if p == d {
			paths = append(paths[:i:i], paths[i+1:]...)
			break
		}
	}
	if len(paths) > 0 {
		b.wds[wd] = paths
		return
	}
	delete(b.wds, wd)
	if rm {
		syscall.InotifyRmWatch(b.fd, uint32(wd))
	}
}

// watchCount returns the number of kernel watches (tests).
func (b *inotifyBackend) watchCount() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.wds)
}

func (b *inotifyBackend) loop() {
	defer close(b.done)
	buf := make([]byte, 64<<10)
	for {
		n, err := b.f.Read(buf)
		if err != nil {
			return // closed
		}
		var changed []string
		b.mu.Lock()
		for off := 0; off+syscall.SizeofInotifyEvent <= n; {
			ev := (*syscall.InotifyEvent)(unsafe.Pointer(&buf[off]))
			off += syscall.SizeofInotifyEvent + int(ev.Len)
			if ev.Mask&syscall.IN_Q_OVERFLOW != 0 {
				for d := range b.dirs {
					changed = append(changed, d)
				}
				continue
			}
			paths := append([]string(nil), b.wds[ev.Wd]...)
			switch {
			case ev.Mask&(syscall.IN_DELETE_SELF|syscall.IN_MOVE_SELF) != 0:
				for _, d := range paths {
					changed = append(changed, d)
					if pd := parentDir(d); pd != "" {
						changed = append(changed, pd)
					}
					b.dropLocked(d, ev.Wd, ev.Mask&syscall.IN_MOVE_SELF != 0)
				}
			case ev.Mask&syscall.IN_IGNORED != 0:
				for _, d := range paths {
					b.dropLocked(d, ev.Wd, false)
				}
			default:
				changed = append(changed, paths...)
			}
		}
		b.mu.Unlock()
		for _, d := range changed {
			b.emit(d)
		}
	}
}

func (b *inotifyBackend) close() {
	b.f.Close() // removes every watch and wakes loop
	<-b.done
	b.mu.Lock()
	b.wds = map[int32][]string{}
	b.dirs = map[string]int32{}
	b.mu.Unlock()
}

// kind names the backend in Settings › Health.
func (b *inotifyBackend) kind() string { return "inotify" }
