package ai

import (
	"context"
	"strings"
	"testing"
)

// B-11: nothing is ever killed by name.
func TestStopExternalNeverKillsByNameB11(t *testing.T) {
	for _, goos := range []string{"darwin", "linux"} {
		var calls []string
		run := func(ctx context.Context, name string, args ...string) ([]byte, error) {
			calls = append(calls, name+" "+strings.Join(args, " "))
			return nil, nil
		}
		if err := (SystemLauncher{GOOS: goos, Run: run}).StopExternal(OllamaInstall{App: "/Applications/Ollama.app"}); err != nil {
			t.Fatal(err)
		}
		for _, c := range calls {
			if strings.Contains(c, "pkill") || strings.Contains(c, "killall") || strings.Contains(c, "kill ") {
				t.Errorf("%s: %q kills by name", goos, c)
			}
		}
		if goos == "linux" && len(calls) != 0 {
			t.Errorf("linux ran %v", calls)
		}
	}
}

// B-11: on quit only the Ollama Strom started goes down, and the status
// says what will happen.
func TestOllamaQuitOnlyStromsOwnB11(t *testing.T) {
	// Strom started `ollama serve` itself: its process group is signalled
	fl := &fakeLauncher{inst: cliInst}
	s, _ := launchService(t, fl, freeAddr(t))
	s.StartOllama()
	waitState(t, s, "running")
	if st := s.OllamaState(); st.OnQuit != "leave" || !st.OwnedByStrom {
		t.Errorf("setting off: %+v", st)
	}
	mustSettings(t, s, `{"stopOllamaOnQuit":true}`)
	if st := s.OllamaState(); st.OnQuit != "stop" || !strings.Contains(st.OnQuitNote, "started this Ollama") {
		t.Errorf("setting on: %+v", st)
	}
	s.Close()
	if fl.proc.sigs.Load() == 0 || fl.stops != 0 {
		t.Errorf("own process not stopped cleanly: sigs %d, StopExternal calls %d", fl.proc.sigs.Load(), fl.stops)
	}
	fl.proc.Signal(true)

	// an Ollama somebody else runs stays up, and the status says so
	addr := freeAddr(t)
	fl2 := &fakeLauncher{inst: cliInst}
	fl2.external = serveOllamaAt(t, addr)
	s2, _ := launchService(t, fl2, addr)
	mustSettings(t, s2, `{"stopOllamaOnQuit":true}`)
	st := s2.OllamaState()
	if st.OwnedByStrom || st.OnQuit != "leave" || !strings.Contains(st.OnQuitNote, "not started by Strom") {
		t.Errorf("foreign Ollama: %+v", st)
	}
	s2.Close()
	if fl2.stops != 0 {
		t.Error("a foreign Ollama was stopped on quit")
	}
	// not running: no promise either way
	s3, _ := launchService(t, &fakeLauncher{inst: cliInst}, freeAddr(t))
	if st := s3.OllamaState(); st.OnQuit != "" {
		t.Errorf("not running: %+v", st)
	}
}
