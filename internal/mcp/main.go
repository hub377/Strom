package mcp

import (
	"context"
	"io"
	"log"
	"os"
)

// Config configures `strom-server --mcp`.
type Config struct {
	Version string
	// ConfigDir holds instance.json of the running Strom ("" in --test mode
	// without $STROM_CONFIG: a private one is created for the headless
	// Strom).
	ConfigDir string
	// TestMode starts the headless Strom with --test (and $STROM_CONFIG).
	TestMode bool
	// NoStart disables starting a headless Strom when none runs.
	NoStart bool
	Stdin   io.Reader
	Stdout  io.Writer
	Stderr  io.Writer
}

// Main runs the MCP server on stdio until stdin closes. It returns the
// process exit code. Nothing but MCP messages is written to Stdout.
func Main(cfg Config) int {
	if cfg.Stdin == nil {
		cfg.Stdin = os.Stdin
	}
	if cfg.Stdout == nil {
		cfg.Stdout = os.Stdout
	}
	if cfg.Stderr == nil {
		cfg.Stderr = os.Stderr
	}
	logger := log.New(cfg.Stderr, "strom-mcp: ", log.LstdFlags)
	env := os.Environ()
	if cfg.ConfigDir == "" && cfg.TestMode {
		d, err := os.MkdirTemp("", "strom-mcp-config-")
		if err != nil {
			logger.Printf("config dir: %v", err)
			return 1
		}
		defer os.RemoveAll(d)
		cfg.ConfigDir = d
	}
	if cfg.TestMode {
		env = append(env, "STROM_CONFIG="+cfg.ConfigDir)
	}
	if os.Getenv("STROM_CONFIG") != "" && !cfg.TestMode {
		// A non-test server ignores $STROM_CONFIG, so one started by us
		// would never be found there: only connect.
		cfg.NoStart = true
	}
	ib := &instanceBackend{configDir: cfg.ConfigDir, logger: logger}
	if !cfg.NoStart {
		if exe, err := os.Executable(); err == nil {
			ib.start = headlessStarter(exe, cfg.TestMode, env)
		}
	}
	defer ib.Close()
	srv := NewServer(cfg.Version, ib, logger)
	logger.Printf("Strom MCP server %s ready (config %s)", cfg.Version, cfg.ConfigDir)
	if err := srv.Serve(context.Background(), cfg.Stdin, cfg.Stdout); err != nil {
		logger.Printf("stdin: %v", err)
		return 1
	}
	logger.Printf("stdin closed, exiting")
	return 0
}
