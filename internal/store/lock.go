package store

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
)

// LockName is the lock file in the config folder (PLAN AD-2). It is never
// deleted: removing it while another engine waits would let two engines in.
const LockName = "strom.lock"

// ErrLocked means another engine holds the lock of the config folder.
var ErrLocked = errors.New("another Strom engine is using this data folder")

// Lock is the engine's exclusive hold on a config folder: flock(LOCK_EX|
// LOCK_NB) on <config>/strom.lock for the engine's lifetime. The kernel
// releases it when the process ends, however it ends.
type Lock struct {
	mu sync.Mutex
	f  *os.File
}

// held keeps every lock reachable so a forgotten *Lock is never closed by
// the garbage collector (which would release it).
var held sync.Map

// AcquireLock takes the lock of dir without waiting; ErrLocked when another
// engine (or another open file in this process) holds it.
func AcquireLock(dir string) (*Lock, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(dir, LockName), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN) {
			return nil, ErrLocked
		}
		return nil, err
	}
	// informational: who holds it (read by LockOwner for messages)
	if err := f.Truncate(0); err == nil {
		_, _ = f.WriteAt([]byte(strconv.Itoa(os.Getpid())+"\n"), 0)
	}
	l := &Lock{f: f}
	held.Store(l, struct{}{})
	return l, nil
}

// Release gives the lock up (idempotent). The file stays.
func (l *Lock) Release() {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f == nil {
		return
	}
	_ = syscall.Flock(int(l.f.Fd()), syscall.LOCK_UN)
	l.f.Close()
	l.f = nil
	held.Delete(l)
}

// LockHeld reports whether another engine holds the lock of dir right now.
// It takes and releases the lock when it is free, so an engine that starts
// at that instant may have to try again (AcquireLock callers retry).
func LockHeld(dir string) bool {
	f, err := os.OpenFile(filepath.Join(dir, LockName), os.O_RDWR, 0)
	if err != nil {
		return false // no lock file: nobody ever held it
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN)
	}
	_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	return false
}

// LockOwner returns the process id written by the engine that took the lock
// last (0 when unknown). Only meaningful while LockHeld is true.
func LockOwner(dir string) int {
	b, err := os.ReadFile(filepath.Join(dir, LockName))
	if err != nil {
		return 0
	}
	pid, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	return pid
}
