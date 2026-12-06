package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"strom/internal/execx"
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

// ExecRunner runs real commands (internal/execx: absolute tool path,
// minimal environment, process group killed with ctx).
func ExecRunner(ctx context.Context, name string, args ...string) ([]byte, error) {
	return execStdin(ctx, nil, name, args...)
}

// StdinRunner is Runner with standard input (secrets go there, never into
// argv).
type StdinRunner func(ctx context.Context, stdin []byte, name string, args ...string) ([]byte, error)

func execStdin(ctx context.Context, stdin []byte, name string, args ...string) ([]byte, error) {
	s := execx.Spec{Name: name, Args: args, Timeout: -1}
	if stdin != nil {
		s.Stdin = bytes.NewReader(stdin)
	}
	if _, ok := ctx.Deadline(); !ok {
		s.Timeout = 0 // execx.DefaultTimeout
	}
	res, err := execx.Run(ctx, s)
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return res.Stdout, &exitErr{code: ee.ExitCode(), msg: strings.TrimSpace(string(res.Stderr))}
		}
	}
	return res.Stdout, err
}

type exitErr struct {
	code int
	msg  string
}

func (e *exitErr) Error() string { return fmt.Sprintf("exit status %d", e.code) }

// Keychain stores keys as generic passwords (service cz.strom.ai, account =
// provider) via /usr/bin/security.
//
// The key never appears in argv (G1-07, G2-03, AD-9): it is saved with
// `security -i`, which reads the add-generic-password command from stdin,
// and read with find-generic-password, which prints it on stdout. A save
// is read back and compared, so a key the Keychain did not store exactly
// is reported as an error. Keys are cached in memory after the first read
// so the Keychain is asked once per launch.
type Keychain struct {
	Run   StdinRunner
	mu    sync.Mutex
	cache map[string]string
}

// NewKeychain returns the darwin key store.
func NewKeychain(run StdinRunner) *Keychain {
	if run == nil {
		run = execStdin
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
	v, err := k.read(ctx, p)
	if err != nil {
		var ee *exitErr
		if errors.As(err, &ee) && ee.code == 44 { // errSecItemNotFound
			k.cache[p] = ""
			return "", nil
		}
		return "", fmt.Errorf("keychain: %v", err)
	}
	k.cache[p] = v
	return v, nil
}

// read asks the Keychain for the key of provider p (printed on stdout).
func (k *Keychain) read(ctx context.Context, p string) (string, error) {
	out, err := k.Run(ctx, nil, securityBin, "find-generic-password", "-s", KeychainService, "-a", p, "-w")
	if err != nil {
		return "", err
	}
	return strings.TrimRight(string(out), "\r\n"), nil
}

// securityQuote quotes one word of a `security -i` command line: in double
// quotes, with backslash and double quote escaped.
func securityQuote(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

// addCommand is the `security -i` input that saves key for provider p.
func addCommand(p, key string) []byte {
	return []byte("add-generic-password -U -s " + securityQuote(KeychainService) + " -a " + securityQuote(p) +
		" -l " + securityQuote("Strom AI ("+p+")") + " -w " + securityQuote(key) + "\n")
}

func (k *Keychain) Set(p, key string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if strings.ContainsAny(key, "\r\n\x00") || strings.ContainsAny(p, "\r\n\x00\"\\") {
		return errors.New("keychain: the key contains characters that cannot be saved")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	delete(k.cache, p)
	if _, err := k.Run(ctx, addCommand(p, key), securityBin, "-i"); err != nil {
		return fmt.Errorf("keychain: could not save the key (%v)", err)
	}
	// `security -i` may not report a failed command in its exit status:
	// read the key back.
	if got, err := k.read(ctx, p); err != nil || got != key {
		if err == nil {
			// Never leave a wrong key behind.
			k.Run(ctx, nil, securityBin, "delete-generic-password", "-s", KeychainService, "-a", p)
			err = errors.New("the saved key does not match")
		}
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
	_, err := k.Run(ctx, nil, securityBin, "delete-generic-password", "-s", KeychainService, "-a", p)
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
