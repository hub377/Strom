//go:build unix

package ai

import (
	"os"
	"syscall"
)

// signalGroup signals the process group led by p (pgid = pid via Setpgid).
func signalGroup(p *os.Process, kill bool) error {
	sig := syscall.SIGTERM
	if kill {
		sig = syscall.SIGKILL
	}
	if err := syscall.Kill(-p.Pid, sig); err != nil {
		return p.Signal(sig)
	}
	return nil
}
