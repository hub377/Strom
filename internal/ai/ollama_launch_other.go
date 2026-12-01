//go:build !unix

package ai

import (
	"os"
	"syscall"
)

func detachedAttr() *syscall.SysProcAttr { return nil }

func signalGroup(p *os.Process, kill bool) error { return p.Kill() }
