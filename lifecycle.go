package main

// Ordered engine lifecycle (DESIGN §12.4, AD-4).
//
// Every way the engine ends — Quit Strom in the window (/api/quit), SIGTERM,
// SIGINT or SIGHUP, the native app closing our stdin, the idle timer, a
// failing server — sends a stop request; the main goroutine then runs one
// ordered shutdown and exits with the request's code:
//
//  1. stop accepting: http.Server.Shutdown; open event streams end at once
//     (fsapi.API.Drain), other open requests get acceptBudget, then their
//     connections are closed;
//  2. cancel jobs, leaving each consistent (fsapi.API.Shutdown);
//  3. save (Strom Mind's snapshot, rules, watchers, temp folders);
//  4. cancel the root context and join the background goroutines;
//  5. release: instance.json (and the single-engine lock, AD-2).
//
// Steps 1–4 share shutdownBudget; the shell sends SIGTERM and waits longer
// than that before SIGKILL. A second signal during the shutdown exits at
// once (exit code 1).

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"runtime/debug"
	"strings"
	"time"

	"strom/internal/fsapi"
	"strom/internal/safego"
)

var (
	// shutdownBudget bounds steps 1–4 of the shutdown.
	shutdownBudget = 3 * time.Second
	// acceptBudget is the part of it open requests get to finish once the
	// server stopped accepting new ones.
	acceptBudget = time.Second

	// Server timeouts. Deliberately no ReadTimeout and no WriteTimeout:
	// uploads, downloads (/api/raw of a large file) and the /api/events
	// stream last as long as they need. ReadHeaderTimeout ends connections
	// that never send a request; IdleTimeout ends idle keep-alive ones.
	serverReadHeaderTimeout = 10 * time.Second
	serverIdleTimeout       = 2 * time.Minute
)

// newHTTPServer returns the engine's HTTP server with its timeouts; its
// own errors (a handler's panic, TLS-less noise) go to the log.
func newHTTPServer(h http.Handler, logger *log.Logger) *http.Server {
	return &http.Server{
		Handler:           h,
		ReadHeaderTimeout: serverReadHeaderTimeout,
		IdleTimeout:       serverIdleTimeout,
		MaxHeaderBytes:    1 << 20,
		ErrorLog:          logger,
	}
}

type stopRequest struct {
	reason string
	code   int
}

// engine owns the shutdown of one running server.
type engine struct {
	logger  *log.Logger
	srv     *http.Server
	api     *fsapi.API
	cancel  context.CancelFunc // the root context
	release []func()           // step 5, in order
	stopCh  chan stopRequest
}

func newEngine(logger *log.Logger, srv *http.Server, api *fsapi.API, cancel context.CancelFunc) *engine {
	srv.RegisterOnShutdown(api.Drain)
	return &engine{logger: logger, srv: srv, api: api, cancel: cancel, stopCh: make(chan stopRequest, 1)}
}

// requestStop asks the main goroutine to shut down; only the first request
// counts. It never blocks.
func (e *engine) requestStop(reason string, code int) {
	select {
	case e.stopCh <- stopRequest{reason, code}:
	default:
	}
}

// run serves until a stop request arrives or the server fails, then shuts
// down in order and returns the exit code.
func (e *engine) run(serve func() error) int {
	served := make(chan error, 1)
	safego.Detached("http.serve", func() { served <- serve() })
	var req stopRequest
	select {
	case req = <-e.stopCh:
	case err := <-served:
		if err == nil || errors.Is(err, http.ErrServerClosed) {
			req = stopRequest{"server closed", 0}
		} else {
			req = stopRequest{"serve: " + err.Error(), 1}
		}
	}
	e.shutdown(req.reason)
	return req.code
}

// shutdown runs steps 1–5 (see the top of this file).
func (e *engine) shutdown(reason string) {
	start := time.Now()
	e.logger.Printf("shutting down (%s)", reason)
	ctx, cancel := context.WithTimeout(context.Background(), shutdownBudget)
	defer cancel()

	// 1. stop accepting
	actx, acancel := context.WithTimeout(ctx, acceptBudget)
	if err := e.srv.Shutdown(actx); err != nil {
		e.logger.Printf("shutdown: requests still open after %v, closing their connections", acceptBudget)
		e.srv.Close()
	}
	acancel()

	// 2.–4. jobs, save, root context of the API, its goroutines
	if err := e.api.Shutdown(ctx); err != nil {
		e.logger.Printf("shutdown: %v", err)
	}
	e.cancel()
	// 4. the process-wide background goroutines (Strom Mind, models, watchers)
	if left := safego.Default.Wait(ctx); len(left) > 0 {
		e.logger.Printf("shutdown: still running after %v, left behind: %s", shutdownBudget, strings.Join(left, ", "))
	}

	// 5. release
	for _, f := range e.release {
		f()
	}
	e.logger.Printf("stopped in %v", time.Since(start).Round(time.Millisecond))
}

// handleSignals turns SIGTERM, SIGINT and SIGHUP into a stop request; a
// second one during the shutdown exits at once.
func (e *engine) handleSignals(sigs <-chan os.Signal) {
	safego.Detached("signals", func() {
		s := <-sigs
		e.logger.Printf("received %v, exiting", s)
		e.requestStop("signal "+s.String(), 0)
		s = <-sigs
		e.logger.Printf("received %v again during the shutdown, exiting now", s)
		os.Exit(1)
	})
}

// crashToLog makes the Go runtime write fatal errors (an unrecovered panic,
// a concurrent map write, out of memory) to the log file too: in the app
// the engine's stderr goes nowhere. Called again after each rotation.
func crashToLog(path string, logger *log.Logger) {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		logger.Printf("crash output: %v", err)
		return
	}
	defer f.Close() // SetCrashOutput keeps its own duplicate
	if err := debug.SetCrashOutput(f, debug.CrashOptions{}); err != nil {
		logger.Printf("crash output: %v", err)
	}
}
