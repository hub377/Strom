package mind

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// ------------------------------------------------------------- B2-03: links

func TestOnDemandLinksDecidedOnRealFile(t *testing.T) {
	f := newFix(t)
	f.m.Close()
	shared := filepath.Join(f.docs, "Shared")
	off := filepath.Join(f.docs, "Off")
	priv := filepath.Join(f.docs, "Priv")
	tm := &testModels{off: []string{off}, cloud: []string{shared}}
	f.open()
	f.m.SetModels(tm)
	f.m.SetOSText(nil)
	for _, d := range []string{shared, off, priv} {
		os.MkdirAll(d, 0o755)
	}
	secret := filepath.Join(off, "offsecret.txt")
	os.WriteFile(secret, []byte("OFFSECRET salary list"), 0o644)
	os.WriteFile(filepath.Join(priv, "loc.txt"), []byte("LOCALNOTE budget draft"), 0o644)
	os.WriteFile(filepath.Join(shared, "ok.txt"), []byte("Plain shared text about harbours."), 0o644)
	linkDir := filepath.Join(shared, "linkoff")
	linkFile := filepath.Join(shared, "linkfile.txt")
	linkLocal := filepath.Join(shared, "linkloc.txt")
	if err := os.Symlink(off, linkDir); err != nil {
		t.Skip(err)
	}
	os.Symlink(secret, linkFile)
	os.Symlink(filepath.Join(priv, "loc.txt"), linkLocal)
	ctx := context.Background()

	for _, sel := range [][]string{{filepath.Join(linkDir, "offsecret.txt")}, {linkFile}, {linkDir}} {
		d, err := f.m.Chat(ctx, ChatRequest{Question: "OFFSECRET salary", Scope: ChatScope{Kind: "selection", Paths: sel}, OnDemand: true, Extractive: true}, ChatEvents{})
		if err != nil {
			t.Fatal(err)
		}
		if len(d.Sources) != 0 || d.Skipped.Off == 0 || d.Skipped.Reasons[sel[0]] != "private folder" {
			t.Errorf("selection %v: sources=%d skipped=%+v", sel, len(d.Sources), d.Skipped)
		}
		if strings.Contains(d.Answer, "OFFSECRET") {
			t.Errorf("Off text in the answer: %q", d.Answer)
		}
	}
	for _, p := range []string{linkFile, filepath.Join(linkDir, "offsecret.txt"), secret} {
		if _, err := f.m.PassageAt(p, 0, "", ""); err == nil {
			t.Errorf("passages stored for %s", p)
		}
	}
	// the folder walk does not follow links out of the requested folder
	d, err := f.m.Chat(ctx, ChatRequest{Question: "OFFSECRET salary", Scope: ChatScope{Kind: "folder", Value: shared}, OnDemand: true, Extractive: true}, ChatEvents{})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range d.Sources {
		if strings.Contains(s.Text, "OFFSECRET") {
			t.Errorf("source from an Off folder through a link: %+v", s)
		}
	}
	if plan := f.m.planOnDemand("x", ChatScope{Kind: "folder", Value: shared}, ""); containsStr(plan.files, linkFile) || containsStr(plan.files, filepath.Join(linkDir, "offsecret.txt")) {
		t.Errorf("walker followed a link: %v", plan.files)
	}
	// stale passages stored under a link path (older versions): retrieval skips them
	tm.off = nil
	f.m.indexPassageFileOpt(ctx, linkFile, false)
	if _, err := f.m.PassageAt(linkFile, 0, "", ""); err != nil {
		t.Fatalf("setup: %v", err)
	}
	tm.off = []string{off}
	res, err := f.m.Retrieve(ctx, "OFFSECRET salary", ChatScope{Kind: "folder", Value: shared}, 8, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Sources) != 0 || res.Skipped.Off == 0 || res.Skipped.Reasons[linkFile] != "private folder" {
		t.Errorf("retrieve: %+v", res)
	}
	// a link into a Local folder is labelled with its target's level, not the Cloud folder's
	res, err = f.m.Retrieve(ctx, "LOCALNOTE budget", ChatScope{Kind: "selection", Paths: []string{linkLocal}}, 8, nil)
	if err == nil && len(res.Sources) != 0 {
		t.Errorf("not indexed yet: %+v", res.Sources)
	}
	d, err = f.m.Chat(ctx, ChatRequest{Question: "LOCALNOTE budget", Scope: ChatScope{Kind: "selection", Paths: []string{linkLocal}}, OnDemand: true, Extractive: true}, ChatEvents{})
	if err != nil || len(d.Sources) != 1 || d.Sources[0].Level != "local" {
		t.Errorf("link to a Local folder: %+v %v", d.Sources, err)
	}
	// a cloud model step gets nothing of it
	cm := chatModelsWith(tm, func(ChatStep, string) (string, error) { return "x [1]", nil })
	tm.chat.steps = []ChatStep{{Provider: "cloud", Model: "m", Cloud: true}}
	f.m.SetModels(cm)
	d, err = f.m.Chat(ctx, ChatRequest{Question: "LOCALNOTE budget", Scope: ChatScope{Kind: "selection", Paths: []string{linkLocal}}, OnDemand: true}, ChatEvents{})
	if err != nil || d.Provider != "extractive" || len(tm.chat.calls) != 0 {
		t.Errorf("link to a Local folder reached a cloud step: %+v calls=%v err=%v", d.Provider, tm.chat.calls, err)
	}
}

// ------------------------------------------------------------- B2-05: history

type histModels struct {
	*testModels
	steps []ChatStep
	mu    sync.Mutex
	msgs  map[string][]ChatMessage // provider → messages of its last step
}

func (h *histModels) ChatSteps() ([]ChatStep, string) { return h.steps, "" }
func (h *histModels) ChatStream(_ context.Context, st ChatStep, _ []string, _ string, msgs []ChatMessage, on func(string)) error {
	h.mu.Lock()
	h.msgs[st.Provider] = append([]ChatMessage(nil), msgs...)
	h.mu.Unlock()
	on("Answer " + st.Provider + " [1].")
	return nil
}

func TestHistoryOnlyReachesProvidersThatMayHaveIt(t *testing.T) {
	f := newFix(t)
	f.m.Close()
	shared := filepath.Join(f.docs, "Shared")
	priv := filepath.Join(f.docs, "Priv")
	tm := &testModels{cloud: []string{shared}}
	f.open()
	hm := &histModels{testModels: tm, msgs: map[string][]ChatMessage{}}
	f.m.SetModels(hm)
	f.m.SetOSText(nil)
	f.write("Documents/Priv/budget.txt", "LOCALSECRET Beta project budget 5000 EUR", 0)
	f.write("Documents/Shared/news.txt", "Public harbour news: the harbour opens in May.", 0)
	f.index()
	f.m.IndexPassagesNow(context.Background())
	ctx := context.Background()
	local := []ChatStep{{Provider: "ollama", Model: "m"}}
	cloud := []ChatStep{{Provider: "openai", Model: "m", Cloud: true}}

	hm.steps = local
	d1, err := f.m.Chat(ctx, ChatRequest{Question: "What is the Beta project budget?", Scope: ChatScope{Kind: "folder", Value: priv}}, ChatEvents{})
	if err != nil || d1.Level != "local" {
		t.Fatalf("turn 1: %+v %v", d1, err)
	}
	// a second turn on a Cloud folder
	hm.steps = local
	d2, err := f.m.Chat(ctx, ChatRequest{Question: "What does the harbour news say?", ConversationID: d1.ConversationID, Scope: ChatScope{Kind: "folder", Value: shared}}, ChatEvents{})
	if err != nil || d2.Level != "cloud" {
		t.Fatalf("turn 2: %+v %v", d2, err)
	}
	// local step: the whole history
	hm.steps = local
	if _, err := f.m.Chat(ctx, ChatRequest{Question: "And once more about the harbour?", ConversationID: d1.ConversationID, Scope: ChatScope{Kind: "folder", Value: shared}}, ChatEvents{}); err != nil {
		t.Fatal(err)
	}
	if got := joinMsgs(hm.msgs["ollama"]); !strings.Contains(got, "Beta project budget") || !strings.Contains(got, "harbour news") {
		t.Errorf("local step lost history: %s", got)
	}
	// cloud step: the pair from the Local folder is dropped, the Cloud pair stays, the note says so
	hm.steps = cloud
	d4, err := f.m.Chat(ctx, ChatRequest{Question: "Anything else about the harbour?", ConversationID: d1.ConversationID, Scope: ChatScope{Kind: "folder", Value: shared}}, ChatEvents{})
	if err != nil {
		t.Fatal(err)
	}
	got := joinMsgs(hm.msgs["openai"])
	if strings.Contains(got, "Beta project budget") || strings.Contains(got, "LOCALSECRET") || strings.Contains(got, "Answer ollama") && strings.Contains(got, "5000") {
		t.Errorf("Local history reached the cloud provider: %s", got)
	}
	if !strings.Contains(got, "harbour news") {
		t.Errorf("Cloud pair missing: %s", got)
	}
	if !strings.Contains(d4.Note, "Earlier answers from private folders were not sent.") {
		t.Errorf("note = %q", d4.Note)
	}
	// stored with the turn; an old conversation without the field counts as Local
	cv, _ := f.m.ChatGet(d1.ConversationID)
	if cv.Turns[1].Level != "local" || cv.Turns[3].Level != "cloud" {
		t.Errorf("levels: %q %q", cv.Turns[1].Level, cv.Turns[3].Level)
	}
	for i := range cv.Turns {
		cv.Turns[i].Level = ""
	}
	h, dropped := f.m.chatHist.historyFor(cv, 6, levelRank("cloud"), nil)
	if len(h) != 0 || dropped != 3 {
		t.Errorf("old turns without level: %d messages, %d dropped", len(h), dropped)
	}
}

func joinMsgs(ms []ChatMessage) string {
	var b strings.Builder
	for _, m := range ms {
		b.WriteString(m.Content + "\n")
	}
	return b.String()
}

// ------------------------------------------------------------- B2-11: file names

func TestBareFileNameDoesNotHijackQuestion(t *testing.T) {
	f := newFix(t)
	f.m.Close()
	tm := &testModels{}
	f.open()
	f.m.SetModels(tm)
	f.m.SetOSText(nil)
	dir := filepath.Join(f.docs, "Shared")
	f.write("Documents/Shared/Budget.txt", "Office coffee budget: 40 EUR", 0)
	f.write("Documents/Shared/Report.txt", "Quarterly numbers for the lighthouse.", 0)
	f.write("Documents/Shared/Zpráva.txt", "Krátká zpráva o počasí.", 0)
	f.write("Documents/Shared/notes.txt", "The payroll budget reserve is 12000 EUR, held for retro payments.", 0)
	f.index()
	f.m.IndexPassagesNow(context.Background())
	ctx := context.Background()
	for _, q := range []string{"What is the payroll budget reserve?", "Give me a report on the payroll reserve", "Jaká zpráva přišla o payroll reserve?"} {
		d, err := f.m.Chat(ctx, ChatRequest{Question: q, Scope: ChatScope{Kind: "folder", Value: dir}, OnDemand: true, Extractive: true}, ChatEvents{})
		if err != nil {
			t.Fatal(err)
		}
		if len(d.Targets) != 0 {
			t.Errorf("%q: bare word made targets %v", q, d.Targets)
		}
		if len(d.Sources) == 0 || d.Sources[0].Name != "notes.txt" {
			t.Errorf("%q: first source = %+v", q, d.Sources)
		}
	}
	// the same through Retrieve (agents): no exclusive target either
	res, _ := f.m.Retrieve(ctx, "What is the payroll budget reserve?", ChatScope{Kind: "folder", Value: dir}, 8, nil)
	if len(res.Targets) != 0 || len(res.Sources) == 0 || res.Sources[0].Name != "notes.txt" {
		t.Errorf("retrieve: targets=%v first=%+v", res.Targets, res.Sources)
	}
	// strong signals still target: a file name with its extension, a quoted name, an attachment
	for q, want := range map[string]string{"what is in Budget.txt": "Budget.txt", `summarize "Report"`: "Report.txt"} {
		d, err := f.m.Chat(ctx, ChatRequest{Question: q, Scope: ChatScope{Kind: "folder", Value: dir}, OnDemand: true, Extractive: true}, ChatEvents{})
		if err != nil || len(d.Targets) == 0 || filepath.Base(d.Targets[0]) != want {
			t.Errorf("%q: targets=%v err=%v", q, d.Targets, err)
		}
	}
	att := filepath.Join(dir, "Budget.txt")
	d, _ := f.m.Chat(ctx, ChatRequest{Question: "What is this?", Scope: ChatScope{Kind: "selection", Paths: []string{att}}, OnDemand: true, Extractive: true}, ChatEvents{})
	if len(d.Targets) != 1 || d.Targets[0] != att {
		t.Errorf("attachment: %v", d.Targets)
	}
}

// ------------------------------------------------------------- B2-19: question embedding

func TestQuestionEmbeddingGatedByScope(t *testing.T) {
	f := newFix(t)
	f.m.Close()
	cloudDir := filepath.Join(f.docs, "Open")
	privDir := filepath.Join(f.docs, "Mine")
	offDir := filepath.Join(f.docs, "Hidden")
	tm := &testModels{cloud: []string{cloudDir}, off: []string{offDir}, vectors: true}
	f.open()
	f.m.SetModels(tm)
	f.m.SetOSText(nil)
	f.write("Documents/Open/a.txt", "Our automobile fleet has twelve vehicles.", 0)
	f.write("Documents/Mine/b.txt", "Private payroll salary notes.", 0)
	f.write("Documents/Hidden/c.txt", "Hidden wage list.", 0)
	f.index()
	f.m.IndexPassagesNow(context.Background())
	last := func() string {
		tm.mu.Lock()
		defer tm.mu.Unlock()
		return tm.embeds[len(tm.embeds)-1]
	}
	ctx := context.Background()
	f.m.Retrieve(ctx, "car", ChatScope{Kind: "folder", Value: cloudDir}, 4, nil)
	if p := last(); p != cloudDir {
		t.Errorf("Cloud folder scope: question embedded as %q", p)
	}
	f.m.Retrieve(ctx, "salary", ChatScope{Kind: "folder", Value: privDir}, 4, nil)
	if p := last(); p != privDir {
		t.Errorf("Local folder scope: question embedded as %q", p)
	}
	f.m.Retrieve(ctx, "salary", ChatScope{Kind: "selection", Paths: []string{filepath.Join(cloudDir, "a.txt"), filepath.Join(privDir, "b.txt")}}, 4, nil)
	if p := last(); p != filepath.Join(privDir, "b.txt") {
		t.Errorf("selection: lowest level member expected, got %q", p)
	}
	n := len(tm.embeds)
	f.m.Retrieve(ctx, "wage", ChatScope{Kind: "folder", Value: offDir}, 4, nil)
	if len(tm.embeds) != n {
		t.Errorf("a question about an Off scope was embedded: %v", tm.embeds[n:])
	}
	for _, p := range tm.embeds {
		if p == "" || p == "/" {
			t.Errorf("question embedded for %q instead of the scope", p)
		}
	}
}
