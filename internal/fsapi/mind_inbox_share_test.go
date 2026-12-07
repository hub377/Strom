package fsapi

import (
	"fmt"
	"strings"
	"testing"

	"strom/internal/mind"
)

// An agent calling strom_propose in a loop fills only the agents' share of
// the inbox and is then told that the inbox has no room (not that its
// proposal was a duplicate); the gardener's proposals still get in.
func TestAgentProposeKeepsToItsShareOfTheInbox(t *testing.T) {
	f := newCanaryFix(t)
	s := newP1Session(t, &p1Agent{t: t, f: f})
	added := 0
	var last string
	for i := 1; i <= mind.InboxMax; i++ {
		text, isErr := s.tool("strom_propose", map[string]any{"kind": "name", "targets": []string{f.visFile},
			"newName": fmt.Sprintf("Plan %02d.txt", i)})
		if !isErr && strings.HasPrefix(text, "Proposal ") {
			added++
			continue
		}
		last = text
	}
	agents := 0
	for _, p := range f.m.Proposals("open", 0) {
		if mind.IsAgentSource(p.CreatedBy) {
			agents++
		}
	}
	if added != mind.AgentInboxMax || agents != mind.AgentInboxMax {
		t.Fatalf("agent added %d, open agent proposals %d, want %d", added, agents, mind.AgentInboxMax)
	}
	if !strings.Contains(last, "open proposals from agents") || strings.Contains(last, "already in the inbox") {
		t.Errorf("agent told %q", last)
	}
	g, err := f.m.AddProposals([]mind.Proposal{{Kind: mind.PropEntity, Targets: []string{f.visFile},
		Entity: &mind.EntityRef{Name: "Gardener topic", Type: "topic"}, Confidence: 0.9}}, "gardener")
	if err != nil || len(g) != 1 {
		t.Errorf("gardener after the agent's loop: %v %v", g, err)
	}
}
