package mind

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

// Agents share the inbox but cannot fill it: all agents together keep at
// most AgentInboxMax proposals open, and an agent is told plainly when its
// share is used up. The gardener still gets its proposals in, and a
// propose-place folder rule is not held back by the inbox cap (§19.11).
func TestAgentsKeepToTheirShareOfTheInbox(t *testing.T) {
	f := newFix(t)
	projects, _ := makeProjects(f)
	var files []string
	for i := 0; i < InboxMax; i++ {
		files = append(files, f.write(fmt.Sprintf("Documents/Shared/item %02d.txt", i), "x", 0))
	}
	f.index()
	rename := func(p, prefix string) Proposal {
		return Proposal{Kind: PropName, Targets: []string{p}, NewName: prefix + " " + filepath.Base(p)}
	}
	added := 0
	var lastErr error
	for i, p := range files {
		who := "agent:demo"
		if i%2 == 1 {
			who = "agent:other" // the share counts every agent together
		}
		out, err := f.m.AddProposals([]Proposal{rename(p, "Agent")}, who)
		added += len(out)
		if err != nil {
			lastErr = err
		}
	}
	if added != AgentInboxMax {
		t.Fatalf("agents added %d proposals, want %d", added, AgentInboxMax)
	}
	if lastErr == nil || !IsBadRequest(lastErr) || !strings.Contains(lastErr.Error(), "from agents") {
		t.Errorf("agent told: %v", lastErr)
	}
	// the same proposal again is still merged into the open one, not refused
	if _, err := f.m.AddProposals([]Proposal{rename(files[0], "Agent")}, "agent:demo"); err != nil {
		t.Errorf("duplicate of an open proposal: %v", err)
	}
	// the gardener fills the rest of the inbox
	for _, p := range files {
		if len(f.m.Proposals("open", 0)) >= InboxMax {
			break
		}
		if out, err := f.m.AddProposals([]Proposal{rename(p, "Gardener")}, "gardener"); err != nil || len(out) != 1 {
			t.Fatalf("gardener refused with %d open: %v %v", len(f.m.Proposals("open", 0)), out, err)
		}
	}
	// a full inbox tells the agent so
	if _, err := f.m.AddProposals([]Proposal{rename(files[1], "Late")}, "agent:new"); err == nil || !strings.Contains(err.Error(), "inbox is full") {
		t.Errorf("agent on a full inbox: %v", err)
	}
	// propose-place: threshold and inbox cap not applied
	if p, ok, err := f.m.ProposePlace(projects[5]); !ok || err != nil || p.Dest != filepath.Join(f.docs, "Work") {
		t.Errorf("ProposePlace on a full inbox: ok=%v err=%v %+v", ok, err, p)
	}
}
