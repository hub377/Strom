package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// KeychainService is the Keychain service name of Strom's API keys.
const KeychainService = "cz.strom.ai"

// KeyStore keeps provider API keys. Keys never appear in API output or
// logs.
type KeyStore interface {
	Kind() string // "keychain" | "file"
	Get(provider string) (string, error)
	Set(provider, key string) error
	Delete(provider string) error
}

// ---------------------------------------------------------------- file

// FileKeys stores keys in a 0600 JSON file (Linux, tests, --test mode).
type FileKeys struct {
	mu   sync.Mutex
	path string
}

// NewFileKeys returns a file key store at path.
func NewFileKeys(path string) *FileKeys { return &FileKeys{path: path} }

func (f *FileKeys) Kind() string { return "file" }

func (f *FileKeys) load() map[string]string {
	m := map[string]string{}
	b, err := os.ReadFile(f.path)
	if err == nil {
		json.Unmarshal(b, &m)
	}
	return m
}

func (f *FileKeys) Get(p string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.load()[p], nil
}

func (f *FileKeys) Set(p, key string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	m := f.load()
	m[p] = key
	b, _ := json.MarshalIndent(m, "", "  ")
	return writeFileAtomic(f.path, b)
}

func (f *FileKeys) Delete(p string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	m := f.load()
	if _, ok := m[p]; !ok {
		return nil
	}
	delete(m, p)
	b, _ := json.MarshalIndent(m, "", "  ")
	return writeFileAtomic(f.path, b)
}

// ---------------------------------------------------------------- Keychain

// Runner runs a command and returns its stdout (tests inject fakes).
type Runner func(ctx context.Context, name string, args ...string) ([]byte, error)

// ExecRunner runs real commands.
func ExecRunner(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return out, &exitErr{code: ee.ExitCode(), msg: strings.TrimSpace(stderr.String())}
		}
	}
	return out, err
}

type exitErr struct {
	code int
	msg  string
}

func (e *exitErr) Error() string { return fmt.Sprintf("exit status %d", e.code) }

// Keychain stores keys as generic passwords (service cz.strom.ai, account =
// provider) via /usr/bin/security.
//
// Tradeoff (documented in DESIGN §19.14): `security add-generic-password
// -w <key>` passes the key in argv, which other processes of the same user
// can briefly see in `ps`. This only happens on the user's own Mac, for a
// fraction of a second when the key is saved; it never happens for reads
// (find-generic-password prints the key on stdout). Keys are cached in
// memory after the first read so the Keychain is asked once per launch.
type Keychain struct {
	Run   Runner
	mu    sync.Mutex
	cache map[string]string
}

// NewKeychain returns the darwin key store.
func NewKeychain(run Runner) *Keychain {
	if run == nil {
		run = ExecRunner
	}
	return &Keychain{Run: run, cache: map[string]string{}}
}

func (k *Keychain) Kind() string { return "keychain" }

const securityBin = "/usr/bin/security"

func (k *Keychain) Get(p string) (string, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if v, ok := k.cache[p]; ok {
		return v, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := k.Run(ctx, securityBin, "find-generic-password", "-s", KeychainService, "-a", p, "-w")
	if err != nil {
		var ee *exitErr
		if errors.As(err, &ee) && ee.code == 44 { // errSecItemNotFound
			k.cache[p] = ""
			return "", nil
		}
		return "", fmt.Errorf("keychain: %v", err)
	}
	v := strings.TrimRight(string(out), "\r\n")
	k.cache[p] = v
	return v, nil
}

func (k *Keychain) Set(p, key string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := k.Run(ctx, securityBin, "add-generic-password", "-U", "-s", KeychainService, "-a", p,
		"-l", "Strom AI ("+p+")", "-w", key); err != nil {
		return fmt.Errorf("keychain: could not save the key (%v)", err)
	}
	k.cache[p] = key
	return nil
}

func (k *Keychain) Delete(p string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, err := k.Run(ctx, securityBin, "delete-generic-password", "-s", KeychainService, "-a", p)
	if err != nil {
		var ee *exitErr
		if !(errors.As(err, &ee) && ee.code == 44) {
			return fmt.Errorf("keychain: could not delete the key (%v)", err)
		}
	}
	k.cache[p] = ""
	return nil
}

// validKey rejects obviously wrong keys (control characters, huge values).
func validKey(key string) error {
	if len(key) > 1024 {
		return errors.New("API key is too long")
	}
	for _, r := range key {
		if r < 0x21 || r == 0x7f {
			return errors.New("API key contains spaces or control characters")
		}
	}
	return nil
}
