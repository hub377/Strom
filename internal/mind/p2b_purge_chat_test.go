package mind

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// chatFileHas reports whether the stored conversation id contains s.
func (f *fix) chatFileHas(id, s string) bool {
	b, err := os.ReadFile(filepath.Join(f.dir, "chats", id+".json"))
	return err == nil && strings.Contains(string(b), s)
}

// Setting a folder to Off removes from the chat history what was derived
// from its files: in each conversation the first exchange that drew on them
// and every exchange after it (later answers may repeat it through the
// history), and a conversation left empty. Nothing of it is sent to a model
// afterwards (privacy#6).
func TestOffPurgesChatHistory(t *testing.T) {
	f := newFix(t)
	f.m.Close()
	exampleLtd := filepath.Join(f.docs, "Example Ltd")
	shared := filepath.Join(f.docs, "Shared")
	tm := &testModels{cloud: []string{exampleLtd, shared}}
	f.open()
	hm := &histModels{testModels: tm, msgs: map[string][]ChatMessage{}}
	f.m.SetModels(hm)
	f.m.SetOSText(nil)
	f.write("Documents/Example Ltd/contract.txt", "EXAMPLESECRET merger price 9999 EUR for Project Alpha.", 0)
	f.write("Documents/Shared/news.txt", "Public harbour news: the harbour opens in May.", 0)
	f.index()
	f.m.IndexPassagesNow(context.Background())
	ctx := context.Background()
	cloud := []ChatStep{{Provider: "openai", Model: "m", Cloud: true}}
	local := []ChatStep{{Provider: "ollama", Model: "m"}}
	hm.steps = cloud
	ask := func(conv, q, folder string) ChatDone {
		t.Helper()
		d, err := f.m.Chat(ctx, ChatRequest{Question: q, ConversationID: conv, Scope: ChatScope{Kind: "folder", Value: folder}}, ChatEvents{})
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	// conversation 1: harbour, then the merger, then harbour again
	d1 := ask("", "What does the harbour news say?", shared)
	ask(d1.ConversationID, "What is the merger price?", exampleLtd)
	ask(d1.ConversationID, "And when does the harbour open?", shared)
	// conversation 2 starts with the merger
	d2 := ask("", "Summarise the merger contract.", exampleLtd)
	if !f.chatFileHas(d1.ConversationID, "contract.txt") || !f.chatFileHas(d2.ConversationID, "EXAMPLESECRET") {
		t.Fatal("setup: the conversations do not cite the Example Ltd file")
	}

	tm.off = []string{exampleLtd}
	f.m.PurgeDerived(exampleLtd)

	cv, err := f.m.ChatGet(d1.ConversationID)
	if err != nil {
		t.Fatalf("conversation 1 was deleted: %v", err)
	}
	if len(cv.Turns) != 2 || cv.Turns[0].Text != "What does the harbour news say?" {
		t.Errorf("conversation 1 after Off: %d turns, first %q", len(cv.Turns), cv.Turns[0].Text)
	}
	for _, s := range []string{"EXAMPLESECRET", "contract.txt", exampleLtd, "merger"} {
		if f.chatFileHas(d1.ConversationID, s) {
			t.Errorf("conversation 1 on disk still holds %q", s)
		}
	}
	if _, err := f.m.ChatGet(d2.ConversationID); err == nil {
		t.Error("a conversation that began with the Off folder still exists")
	}
	for _, s := range f.m.ChatList() {
		if s.ID == d2.ConversationID {
			t.Error("ChatList still lists the conversation of the Off folder")
		}
	}
	// a follow-up sends nothing of the Off folder to any model
	hm.steps = local
	ask(d1.ConversationID, "Anything else in the harbour news?", shared)
	if got := joinMsgs(hm.msgs["ollama"]); strings.Contains(got, "merger") || !strings.Contains(got, "harbour news say") {
		t.Errorf("local step history after Off: %s", got)
	}
}

// The history sent with a follow-up is checked against the levels of its
// sources now, not the level recorded when it was answered: a pair whose
// folder became Off goes to no model, a pair whose folder is no longer Cloud
// goes to no cloud provider (privacy#6, PLAN AD-5).
func TestHistoryRecheckedAgainstCurrentLevels(t *testing.T) {
	f := newFix(t)
	f.m.Close()
	exampleLtd := filepath.Join(f.docs, "Example Ltd")
	beta := filepath.Join(f.docs, "Beta")
	shared := filepath.Join(f.docs, "Shared")
	tm := &testModels{cloud: []string{exampleLtd, beta, shared}}
	f.open()
	hm := &histModels{testModels: tm, msgs: map[string][]ChatMessage{}}
	f.m.SetModels(hm)
	f.m.SetOSText(nil)
	f.write("Documents/Example Ltd/contract.txt", "EXAMPLESECRET merger price 9999 EUR.", 0)
	f.write("Documents/Beta/budget.txt", "BETASECRET project budget 5000 EUR.", 0)
	f.write("Documents/Shared/news.txt", "Public harbour news: the harbour opens in May.", 0)
	f.index()
	f.m.IndexPassagesNow(context.Background())
	ctx := context.Background()
	hm.steps = []ChatStep{{Provider: "openai", Model: "m", Cloud: true}}
	ask := func(conv, q, folder string) ChatDone {
		t.Helper()
		d, err := f.m.Chat(ctx, ChatRequest{Question: q, ConversationID: conv, Scope: ChatScope{Kind: "folder", Value: folder}}, ChatEvents{})
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	d := ask("", "What is the merger price?", exampleLtd)
	ask(d.ConversationID, "What is the project budget?", beta)
	ask(d.ConversationID, "What does the harbour news say?", shared)
	// Example Ltd becomes Off (the purge has not run yet), Beta becomes Local
	tm.off = []string{exampleLtd}
	tm.cloud = []string{shared}
	hm.steps = []ChatStep{{Provider: "ollama", Model: "m"}}
	ask(d.ConversationID, "Anything else about the harbour?", shared)
	got := joinMsgs(hm.msgs["ollama"])
	if strings.Contains(got, "merger price") {
		t.Errorf("a pair from a folder now Off reached the local model: %s", got)
	}
	if !strings.Contains(got, "project budget") || !strings.Contains(got, "harbour news say") {
		t.Errorf("local step lost allowed history: %s", got)
	}
	hm.steps = []ChatStep{{Provider: "openai", Model: "m", Cloud: true}}
	d5 := ask(d.ConversationID, "Once more about the harbour?", shared)
	got = joinMsgs(hm.msgs["openai"])
	if strings.Contains(got, "merger price") || strings.Contains(got, "project budget") {
		t.Errorf("a pair from a folder no longer Cloud reached the cloud provider: %s", got)
	}
	if !strings.Contains(got, "harbour news say") {
		t.Errorf("cloud step lost the Cloud pair: %s", got)
	}
	if !strings.Contains(d5.Note, HistoryDroppedNote) {
		t.Errorf("note = %q", d5.Note)
	}
}
