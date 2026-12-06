// Package cli implements Strom's single-instance remote control (DESIGN
// 9.5): the running server advertises itself in <config>/instance.json and
// `strom [--reveal] [path]` forwards the request to it via /api/remote.
package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"strom/internal/store"
)

// FileName is the instance file inside the config directory.
const FileName = "instance.json"

// InstanceVersion is the format of instance.json ("v"; PLAN AD-2).
const InstanceVersion = 1

// Instance describes a running Strom server.
type Instance struct {
	// V is the format version (InstanceVersion; 0 in files of older
	// versions).
	V    int `json:"v"`
	Port int `json:"port"`
	// Token is the clientToken (AD-1): it reaches /api/ping, /api/remote,
	// /api/handover and the agent routes (through the agent filter), nothing
	// else. The page token is never written to disk.
	Token string `json:"token"`
	PID   int    `json:"pid"`
	// Headless is true for an engine without a window (started for an
	// agent): the Strom app takes the data folder over from it (POST
	// /api/handover).
	Headless bool `json:"headless"`
}

// Path returns <configDir>/instance.json.
func Path(configDir string) string { return filepath.Join(configDir, FileName) }

// Write atomically stores inst as <configDir>/instance.json with mode 0600
// (store.WriteAtomic: temp file, fsync, rename, folder fsync).
func Write(configDir string, inst Instance) (string, error) {
	if inst.V == 0 {
		inst.V = InstanceVersion
	}
	data, err := json.Marshal(inst)
	if err != nil {
		return "", err
	}
	dst := Path(configDir)
	if err := store.WriteAtomic(dst, data, 0o600); err != nil {
		return "", err
	}
	return dst, nil
}

// Read loads <configDir>/instance.json.
func Read(configDir string) (Instance, error) {
	var inst Instance
	data, err := os.ReadFile(Path(configDir))
	if err != nil {
		return inst, err
	}
	if err := json.Unmarshal(data, &inst); err != nil {
		return inst, err
	}
	if inst.Port <= 0 || inst.Port > 65535 || inst.Token == "" {
		return inst, errors.New("instance.json: invalid content")
	}
	return inst, nil
}

// ErrLiveInstance is returned by WriteIfFree when instance.json belongs to
// another process that is alive and answers /api/ping.
var ErrLiveInstance = errors.New("instance.json belongs to another running Strom")

// WriteIfFree writes instance.json unless it is owned by another live
// instance (QA2-08: a second server must never clobber the first one's file).
func WriteIfFree(configDir string, inst Instance, timeout time.Duration) (string, error) {
	if old, err := Read(configDir); err == nil && old.PID != inst.PID && pidAlive(old.PID) {
		c := &Client{Inst: old, HTTP: &http.Client{Timeout: timeout}}
		if c.Ping() == nil {
			return "", ErrLiveInstance
		}
	}
	return Write(configDir, inst)
}

// pidAlive reports whether a process with pid exists.
func pidAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}

// RejectedError means the instance answered but refused the request (4xx/5xx),
// e.g. a path that does not exist. The CLI must report it instead of
// starting a second instance.
type RejectedError struct {
	Status int
	Msg    string
}

func (e *RejectedError) Error() string { return e.Msg }

// Remove deletes instance.json if it still belongs to pid (another instance
// may have replaced it in the meantime).
func Remove(configDir string, pid int) {
	if inst, err := Read(configDir); err == nil && inst.PID != pid {
		return
	}
	os.Remove(Path(configDir))
}

// Client talks to a running instance.
type Client struct {
	Inst Instance
	HTTP *http.Client
	// Host overrides the address (tests); default 127.0.0.1.
	Host string
}

// NewClient returns a client for the instance recorded in configDir.
func NewClient(configDir string, timeout time.Duration) (*Client, error) {
	inst, err := Read(configDir)
	if err != nil {
		return nil, err
	}
	return &Client{Inst: inst, HTTP: &http.Client{Timeout: timeout}}, nil
}

func (c *Client) do(method, path string, body any) error {
	host := c.Host
	if host == "" {
		host = "127.0.0.1"
	}
	addr := host + ":" + strconv.Itoa(c.Inst.Port)
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, "http://"+addr+path, rd)
	if err != nil {
		return err
	}
	req.Host = "127.0.0.1:" + strconv.Itoa(c.Inst.Port)
	req.Header.Set("X-Strom-Token", c.Inst.Token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode != http.StatusOK {
		var e struct {
			Error string `json:"error"`
		}
		json.Unmarshal(data, &e)
		if e.Error == "" {
			e.Error = resp.Status
		}
		return &RejectedError{Status: resp.StatusCode, Msg: e.Error}
	}
	return nil
}

// Ping checks that the instance answers /api/ping.
func (c *Client) Ping() error { return c.do(http.MethodGet, "/api/ping", nil) }

// Remote sends {"cmd","path"} to /api/remote.
func (c *Client) Remote(cmd, path string) error {
	return c.do(http.MethodPost, "/api/remote", map[string]string{"cmd": cmd, "path": path})
}

// Handover asks a headless instance to save, give up the data folder and
// exit (POST /api/handover, PLAN AD-2). A *RejectedError with status 409
// means the instance has a window and keeps the folder.
func (c *Client) Handover() error {
	return c.do(http.MethodPost, "/api/handover", map[string]any{})
}

// Forward sends cmd ("open" | "reveal") for path to the instance recorded
// in configDir. A nil error means the running instance took over; a
// *RejectedError means it is running but refused the request.
//
// A headless engine (an agent's, PLAN AD-2) has no window to show the path
// in, so it is not asked: the error sends the caller on to start Strom with
// a window, which takes the data folder over (POST /api/handover).
func Forward(configDir, cmd, path string, timeout time.Duration) error {
	c, err := NewClient(configDir, timeout)
	if err != nil {
		return err
	}
	if c.Inst.Headless {
		return fmt.Errorf("no running instance with a window: the Strom engine (pid %d) is headless", c.Inst.PID)
	}
	if err := c.Ping(); err != nil {
		// not answering (or not ours): treat as "no instance" (%v drops
		// a *RejectedError on purpose)
		return fmt.Errorf("no running instance: %v", err)
	}
	return c.Remote(cmd, path)
}
