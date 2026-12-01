//go:build darwin

package fsapi

// macOS backend (DESIGN §15.2): kqueue EVFILT_VNODE on every folder, opened
// with O_EVTONLY (doesn't keep volumes from unmounting), reports entries
// added/removed/renamed; a 2 s signature poll of folders with ≤ 5 000
// entries catches in-place edits, which change no folder vnode.

import (
	"sync"
	"syscall"
	"time"
)

// oEvtOnly is O_EVTONLY from <fcntl.h> (not in package syscall).
const oEvtOnly = 0x8000

const kqVnodeFlags = syscall.NOTE_WRITE | syscall.NOTE_DELETE | syscall.NOTE_RENAME |
	syscall.NOTE_EXTEND | syscall.NOTE_ATTRIB | syscall.NOTE_LINK | syscall.NOTE_REVOKE

const kqGoneFlags = syscall.NOTE_DELETE | syscall.NOTE_RENAME | syscall.NOTE_REVOKE

type kqueueBackend struct {
	kq   int
	emit func(string)
	poll *dirPoller
	stop chan struct{}
	done chan struct{}

	mu   sync.Mutex
	fds  map[string]int
	byFD map[int]string
}

func newWatchBackend(emit func(string)) watchBackend {
	kq, err := syscall.Kqueue()
	if err != nil {
		appLog("watch: kqueue unavailable (%v), polling instead", err)
		return newPollBackend(emit, 0)
	}
	syscall.CloseOnExec(kq)
	b := &kqueueBackend{kq: kq, emit: emit, stop: make(chan struct{}), done: make(chan struct{}),
		fds: map[string]int{}, byFD: map[int]string{}}
	b.poll = newDirPoller(emit, watchPollEntries, func() time.Duration { _, p, _ := watchTunables(); return p }())
	go b.loop()
	return b
}

func (b *kqueueBackend) set(dirs []string) {
	b.poll.set(dirs)
	want := make(map[string]bool, len(dirs))
	for _, d := range dirs {
		want[d] = true
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	for d, fd := range b.fds {
		if !want[d] {
			b.dropLocked(d, fd)
		}
	}
	for d := range want {
		if _, ok := b.fds[d]; ok {
			continue
		}
		fd, err := syscall.Open(d, oEvtOnly|syscall.O_CLOEXEC, 0)
		if err != nil {
			continue // retried at the next set
		}
		var ev syscall.Kevent_t
		syscall.SetKevent(&ev, fd, syscall.EVFILT_VNODE, syscall.EV_ADD|syscall.EV_ENABLE|syscall.EV_CLEAR)
		ev.Fflags = kqVnodeFlags
		if _, err := syscall.Kevent(b.kq, []syscall.Kevent_t{ev}, nil, nil); err != nil {
			syscall.Close(fd)
			continue
		}
		b.fds[d] = fd
		b.byFD[fd] = d
	}
}

// dropLocked closes fd (which also removes its kevent).
func (b *kqueueBackend) dropLocked(d string, fd int) {
	delete(b.fds, d)
	delete(b.byFD, fd)
	syscall.Close(fd)
}

func (b *kqueueBackend) loop() {
	defer close(b.done)
	events := make([]syscall.Kevent_t, 64)
	ts := syscall.NsecToTimespec(int64(500 * time.Millisecond))
	for {
		select {
		case <-b.stop:
			return
		default:
		}
		n, err := syscall.Kevent(b.kq, nil, events, &ts)
		if err != nil {
			if err == syscall.EINTR {
				continue
			}
			time.Sleep(100 * time.Millisecond)
			continue
		}
		var changed, resync []string
		b.mu.Lock()
		for i := 0; i < n; i++ {
			ev := events[i]
			if ev.Filter != syscall.EVFILT_VNODE {
				continue
			}
			fd := int(ev.Ident)
			d, ok := b.byFD[fd]
			if !ok {
				continue
			}
			changed = append(changed, d)
			resync = append(resync, d) // so the poll doesn't report it again
			if ev.Fflags&kqGoneFlags != 0 {
				if pd := parentDir(d); pd != "" {
					changed = append(changed, pd)
				}
				b.dropLocked(d, fd)
			}
		}
		b.mu.Unlock()
		for _, d := range resync {
			b.poll.resync(d)
		}
		for _, d := range changed {
			b.emit(d)
		}
	}
}

func (b *kqueueBackend) close() {
	close(b.stop)
	<-b.done
	b.poll.close()
	b.mu.Lock()
	for d, fd := range b.fds {
		b.dropLocked(d, fd)
	}
	b.mu.Unlock()
	syscall.Close(b.kq)
}
