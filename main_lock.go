package main

// One engine owns the data folder (PLAN AD-2, DESIGN §12.1): the engine
// holds flock(LOCK_EX|LOCK_NB) on <config>/strom.lock for its lifetime.
// A second engine on the same folder never runs beside the first:
//
//   - the owner is headless (started for an agent by --mcp) and we are not:
//     POST /api/handover; the headless engine saves, removes instance.json
//     and exits; we take the lock (waiting at most handoverWait);
//   - the owner has a window and we are a window launch (the app, or a
//     browser start): the owner opens a new tab at our start folder (and
//     shows its window), we print STROM_ACTIVATED and exit;
//   - otherwise (we are headless, or a --no-browser server): refused.

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"time"

	"strom/internal/cli"
	"strom/internal/store"
)

// Tunables (tests shorten them).
var (
	// lockWait bounds how long a starting engine waits for the data folder
	// (an owner that is starting up or handing over).
	lockWait = 10 * time.Second
	// handoverWait bounds the wait for a headless owner to exit after it
	// accepted the handover.
	handoverWait = 5 * time.Second
	lockPoll     = 50 * time.Millisecond
)

// engineRole is what kind of engine is starting.
type engineRole struct {
	headless bool // --headless: no window, started for an agent
	window   bool // the app (--shell) or a browser start
}

// errActivated means the running engine was asked to show the start folder
// and this one should exit quietly.
var errActivated = errors.New("the running Strom opened the folder")

// claimDataFolder takes the lock of configDir or resolves the conflict with
// its owner (see the file comment). A nil lock with a nil error means the
// file system can't lock (logged; the engine runs without the guarantee).
func claimDataFolder(configDir string, me engineRole, startDir string, logger *log.Logger) (*store.Lock, error) {
	deadline := time.Now().Add(lockWait)
	askedPID := 0
	var askedAt time.Time
	for {
		l, err := store.AcquireLock(configDir)
		if err == nil {
			if askedPID != 0 {
				logger.Printf("data folder taken over from the headless engine (pid %d)", askedPID)
			}
			return l, nil
		}
		if !errors.Is(err, store.ErrLocked) {
			logger.Printf("data folder lock: %v (running without it)", err)
			return nil, nil
		}
		inst, ierr := cli.Read(configDir)
		var c *cli.Client
		if ierr == nil {
			c = &cli.Client{Inst: inst, HTTP: &http.Client{Timeout: 2 * time.Second}}
			if c.Ping() != nil {
				c = nil // starting up, handing over, or stale: wait for the lock
			}
		}
		if c != nil {
			switch {
			case inst.Headless && !me.headless:
				if askedPID != inst.PID {
					logger.Printf("a headless Strom engine (pid %d) owns the data folder: asking it to hand over", inst.PID)
					if err := c.Handover(); err != nil {
						logger.Printf("handover: %v", err)
					}
					askedPID, askedAt = inst.PID, time.Now()
					if d := askedAt.Add(handoverWait); d.Before(deadline) {
						deadline = d
					}
				}
			case me.window:
				if err := c.Remote("open", startDir); err != nil {
					return nil, fmt.Errorf("another Strom (pid %d) is using this data folder and could not open the folder: %v", inst.PID, err)
				}
				return nil, errActivated
			default:
				return nil, fmt.Errorf("another Strom engine (pid %d) is using the data folder %s", inst.PID, configDir)
			}
		}
		if time.Now().After(deadline) {
			pid := store.LockOwner(configDir)
			if askedPID != 0 {
				return nil, fmt.Errorf("the headless Strom engine (pid %d) did not give up the data folder within %v", pid, handoverWait)
			}
			return nil, fmt.Errorf("another Strom engine (pid %d) is using the data folder %s", pid, configDir)
		}
		time.Sleep(lockPoll)
	}
}
