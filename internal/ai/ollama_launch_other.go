//go:build !unix

package ai

import "os"

func signalGroup(p *os.Process, kill bool) error { return p.Kill() }
