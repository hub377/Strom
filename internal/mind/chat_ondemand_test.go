package mind

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// 1.1.1 (DESIGN §20.11): suggestions, on-demand indexing, file-name
// targeting, explanations, history trimming.

func chatModelsWith(tm *testModels, answer func(ChatStep, string) (string, error)) chatModels {
	tm.chat = &fakeChat{steps: []ChatStep{{Provider: "ollama", Model: "m"}}, answer: answer}
	return chatModels{tm}
}

// ------------------------------------------------------------- suggestions

func TestChatSuggestionsGenericThenLearned(t *testing.T) {
	f := newFix(t)
	f.m.SetModels(&testModels{off: []string{filepath.Join(f.dl, "Secret")}})
	// nothing known yet: generic only, no file or entity names
	ss := f.m.ChatSuggestions("", nil, nil)
	if len(ss) == 0 || len(ss) > 4 {
		t.Fatalf("suggestions = %+v", ss)
	}
	for _, s := range ss {
		if s.Kind != "generic" {
			t.Errorf("fresh store has a learned suggestion: %+v", s)
		}
	}
	if !ss[len(ss)-1].Fill || !strings.Contains(ss[len(ss)-1].Text, "…") {
		t.Errorf("template missing: %+v", ss)
	}
	// data: a customer folder used recently, and an off folder with its own names
	a := f.write("Documents/Zephyrion/ZEPH-7 offer.txt", "Offer for Zephyrion.", time.Hour)
	f.write("Documents/Zephyrion/ZEPH-7 invoice.txt", "Invoice for Zephyrion.", 2*time.Hour)
	f.write("Documents/Zephyrion/ZEPH-7 minutes.txt", "Minutes with Zephyrion.", 3*time.Hour)
	sec := f.write("Downloads/Secret/Canaryexample/QUIL-9 salary.txt", "Canaryexample salary.", time.Hour)
	f.write("Downloads/Secret/Canaryexample/QUIL-9 bonus.txt", "Canaryexample bonus.", time.Hour)
	f.write("Downloads/Secret/Canaryexample/QUIL-9 review.txt", "Canaryexample review.", time.Hour)
	f.index()
	f.m.ObserveOp("open", []string{sec}) // most recent use is in the off folder
	f.clock.t = f.clock.t.Add(-time.Minute)
	f.m.ObserveOp("open", []string{a})
	f.clock.t = f.clock.t.Add(2 * time.Minute)
	f.m.ObserveOp("open", []string{sec})

	if len(f.m.Entities("quil", "", 0)) != 0 { // Off forgets names too: the graph must not know them
		t.Fatal("the off folder's project code became an entity")
	}
	all := f.m.ChatSuggestions("", nil, nil)
	folder := filepath.Join(f.docs, "Zephyrion")
	in := f.m.ChatSuggestions(folder, nil, nil)
	offFolder := f.m.ChatSuggestions(filepath.Join(f.dl, "Secret", "Canaryexample"), []string{sec}, nil)
	for _, list := range [][]ChatSuggestion{all, in, offFolder} {
		if len(list) > 4 {
			t.Errorf("more than 4: %+v", list)
		}
		gen := true
		for _, s := range list {
			if strings.Contains(s.Text, "Canaryexample") || strings.Contains(s.Text, "QUIL") || strings.Contains(s.Text, "Secret") {
				t.Errorf("off folder leaked into a suggestion: %+v", s)
			}
			for _, fixture := range []string{"Examplecorp", "Samplecorp", "payroll"} {
				if strings.Contains(s.Text, fixture) {
					t.Errorf("hardcoded fixture name %q: %+v", fixture, s)
				}
			}
			if s.Kind == "learned" {
				gen = false
			} else if !gen {
				t.Errorf("generic after learned: %+v", list)
			}
		}
	}
	has := func(list []ChatSuggestion, text string) *ChatSuggestion {
		for i := range list {
			if list[i].Text == text {
				return &list[i]
			}
		}
		return nil
	}
	if s := has(all, "Summarize ZEPH-7 offer.txt"); s == nil || s.Scope.Kind != "selection" || len(s.Scope.Paths) != 1 || s.Scope.Paths[0] != a {
		t.Errorf("recent file not suggested: %+v", all)
	}
	if has(all, "What do my files say about ZEPH-7?") == nil {
		t.Errorf("top entity not suggested: %+v", all)
	}
	if s := has(in, "What's in Zephyrion?"); s == nil || s.Scope.Kind != "folder" || s.Scope.Value != folder {
		t.Errorf("folder suggestion: %+v", in)
	}
	if has(in, "What is this folder about?") == nil {
		t.Errorf("generic folder suggestion missing: %+v", in)
	}
	if has(offFolder, "What is this folder about?") != nil || has(offFolder, "Summarize this file") != nil {
		t.Errorf("an off folder / file got a suggestion: %+v", offFolder)
	}
	// deterministic
	if again := f.m.ChatSuggestions("", nil, nil); fmt.Sprint(again) != fmt.Sprint(all) {
		t.Errorf("not deterministic:\n%v\n%v", all, again)
	}
	// one selected file
	sel := f.m.ChatSuggestions(folder, []string{a}, nil)
	if sel[0].Text != "Summarize this file" || sel[0].Scope.Paths[0] != a {
		t.Errorf("selection: %+v", sel)
	}
	if has(sel, "Summarize ZEPH-7 offer.txt") != nil {
		t.Errorf("the selected file suggested twice: %+v", sel)
	}
	// MCP visibility
	if vs := f.m.ChatSuggestions("", nil, func(p string) bool { return false }); len(vs) != 1 || vs[0].Kind != "generic" {
		t.Errorf("invisible data suggested: %+v", vs)
	}
}

// ------------------------------------------------------------- on-demand indexing

func TestOnDemandIndexOutsideWatchedFolders(t *testing.T) {
	f := newFix(t)
	tm := &testModels{}
	f.m.SetModels(chatModelsWith(tm, func(_ ChatStep, p string) (string, error) { return "The harbour opens at dawn [1].", nil }))
	f.m.SetOSText(nil)
	out := filepath.Join(f.home, "Projects", "Harbour")
	os.MkdirAll(filepath.Join(out, "sub"), 0o755)
	os.WriteFile(filepath.Join(out, "plan.txt"), []byte("The harbour opens at dawn. Boats leave at nine."), 0o644)
	os.WriteFile(filepath.Join(out, "sub", "crew.md"), []byte("# Crew\nThe crew list has seven sailors."), 0o644)
	os.WriteFile(filepath.Join(out, ".hidden.txt"), []byte("hidden harbour secret"), 0o644)
	os.WriteFile(filepath.Join(out, "photo.png"), []byte("\x89PNG"), 0o644)
	if f.m.InScope(out) {
		t.Fatal("fixture folder must be outside the watched folders")
	}
	var prog []IndexProgress
	d, err := f.m.Chat(context.Background(), ChatRequest{Question: "When does the harbour open?", Scope: ChatScope{Kind: "folder", Value: out}, OnDemand: true},
		ChatEvents{Indexing: func(p IndexProgress) { prog = append(prog, p) }})
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Sources) == 0 || d.Sources[0].Name != "plan.txt" || d.Extractive {
		t.Fatalf("answer = %+v", d)
	}
	if d.Indexed == nil || d.Indexed.Total != 2 || d.Indexed.Done != 2 || d.Indexed.Background != 0 {
		t.Errorf("indexed = %+v", d.Indexed)
	}
	if len(prog) != 3 || prog[0].Total != 2 || prog[0].Current == "" || prog[2].Done != 2 || prog[2].Current != "" {
		t.Errorf("progress = %+v", prog)
	}
	// hidden files are not read; vectors are left to the background worker
	if _, err := f.m.PassageAt(filepath.Join(out, ".hidden.txt"), 0, "", ""); err == nil {
		t.Error("hidden file indexed")
	}
	if f.m.ps.q.len() != 2 {
		t.Errorf("background queue = %d (vectors later)", f.m.ps.q.len())
	}
	// a reconcile keeps passages outside the watched folders; a second question reads nothing again
	f.m.ReconcilePassages()
	if _, err := f.m.PassageAt(filepath.Join(out, "plan.txt"), 0, "", ""); err != nil {
		t.Error("reconcile dropped an on-demand file")
	}
	f.m.IndexPassagesNow(context.Background()) // the background worker: vectors, NoVec cleared
	f.m.ps.mu.RLock()
	nv := f.m.ps.files[filepath.Join(out, "plan.txt")].NoVec
	f.m.ps.mu.RUnlock()
	if nv {
		t.Error("NoVec not cleared by the background worker")
	}
	d, _ = f.m.Chat(context.Background(), ChatRequest{Question: "How many sailors?", Scope: ChatScope{Kind: "folder", Value: out}, OnDemand: true}, ChatEvents{})
	if d.Indexed != nil || len(d.Sources) == 0 || d.Sources[0].Name != "crew.md" {
		t.Errorf("second question: indexed=%+v sources=%+v", d.Indexed, d.Sources)
	}
	// persisted: the root survives a reopen
	f.reopen()
	f.m.SetModels(tm)
	f.m.ReconcilePassages()
	if _, err := f.m.PassageAt(filepath.Join(out, "sub", "crew.md"), 0, "", ""); err != nil {
		t.Error("on-demand passages lost after reopen")
	}
	// agents never trigger on-demand indexing
	other := filepath.Join(f.home, "Projects", "Other")
	os.MkdirAll(other, 0o755)
	os.WriteFile(filepath.Join(other, "x.txt"), []byte("harbour"), 0o644)
	f.m.Chat(context.Background(), ChatRequest{Question: "harbour", Scope: ChatScope{Kind: "folder", Value: other}, Vis: func(string) bool { return true }, Ephemeral: true}, ChatEvents{})
	if _, err := f.m.PassageAt(filepath.Join(other, "x.txt"), 0, "", ""); err == nil {
		t.Error("an agent request indexed files")
	}
}

func TestOnDemandBoundedAndPrivacy(t *testing.T) {
	f := newFix(t)
	out := filepath.Join(f.home, "Big")
	offDir := filepath.Join(f.home, "Vault")
	tm := &testModels{off: []string{offDir}}
	f.m.SetModels(chatModelsWith(tm, func(_ ChatStep, p string) (string, error) { return "Found [1].", nil }))
	f.m.SetOSText(nil)
	os.MkdirAll(out, 0o755)
	for i := 0; i < 5; i++ {
		os.WriteFile(filepath.Join(out, fmt.Sprintf("note%d.txt", i)), []byte(fmt.Sprintf("Lighthouse note number %d.", i)), 0o644)
	}
	old := OnDemandMaxFiles
	OnDemandMaxFiles = 2
	defer func() { OnDemandMaxFiles = old }()
	d, err := f.m.Chat(context.Background(), ChatRequest{Question: "lighthouse note", Scope: ChatScope{Kind: "folder", Value: out}, OnDemand: true}, ChatEvents{})
	if err != nil {
		t.Fatal(err)
	}
	if d.Indexed == nil || d.Indexed.Done != 2 || d.Indexed.Background != 3 || d.Indexed.Total != 5 {
		t.Fatalf("indexed = %+v", d.Indexed)
	}
	if len(d.Sources) != 2 || !strings.Contains(d.Note, "still reading 3 more files") {
		t.Errorf("sources=%d note=%q", len(d.Sources), d.Note)
	}
	f.m.IndexPassagesNow(context.Background()) // the rest in the background (outside the watched folders)
	for i := 0; i < 5; i++ {
		if _, err := f.m.PassageAt(filepath.Join(out, fmt.Sprintf("note%d.txt", i)), 0, "", ""); err != nil {
			t.Errorf("note%d not indexed by the background worker", i)
		}
	}
	// budget: nothing synchronously when the budget is spent
	oldB := OnDemandBudget
	OnDemandBudget = -1
	out2 := filepath.Join(f.home, "Big2")
	os.MkdirAll(out2, 0o755)
	os.WriteFile(filepath.Join(out2, "a.txt"), []byte("Lighthouse keeper."), 0o644)
	d, _ = f.m.Chat(context.Background(), ChatRequest{Question: "lighthouse keeper", Scope: ChatScope{Kind: "folder", Value: out2}, OnDemand: true}, ChatEvents{})
	OnDemandBudget = oldB
	if d.Indexed == nil || d.Indexed.Done != 0 || d.Indexed.Background != 1 || d.Explain != "pending" || !strings.Contains(d.Answer, "still reading") {
		t.Errorf("budget: %+v %q", d.Indexed, d.Answer)
	}
	// off: never read, explained
	os.MkdirAll(offDir, 0o755)
	os.WriteFile(filepath.Join(offDir, "diary.txt"), []byte("Lighthouse diary, private."), 0o644)
	d, _ = f.m.Chat(context.Background(), ChatRequest{Question: "lighthouse diary", Scope: ChatScope{Kind: "folder", Value: offDir}, OnDemand: true}, ChatEvents{})
	if len(d.Sources) != 0 || d.Explain != "off" || !strings.Contains(d.Answer, "set to Off") || d.Indexed != nil || d.Skipped.Off != 1 {
		t.Errorf("off folder: %+v", d)
	}
	if _, err := f.m.PassageAt(filepath.Join(offDir, "diary.txt"), 0, "", ""); err == nil {
		t.Error("off file indexed")
	}
	if n, err := f.m.IndexFolder(offDir); err != ErrOff || n != 0 {
		t.Errorf("IndexFolder(off) = %d %v", n, err)
	}
	for _, p := range tm.embeds {
		if strings.HasPrefix(p, offDir) {
			t.Errorf("off path embedded: %s", p)
		}
	}
	for _, ps := range tm.chat.paths {
		for _, p := range ps {
			if strings.HasPrefix(p, offDir) {
				t.Errorf("off path sent to the model: %s", p)
			}
		}
	}
}

// ------------------------------------------------------------- file names

func TestFileNameTargeting(t *testing.T) {
	f := newFix(t)
	tm := &testModels{}
	f.m.SetModels(chatModelsWith(tm, func(_ ChatStep, p string) (string, error) { return "It is about tides [1].", nil }))
	f.m.SetOSText(nil)
	dir := filepath.Join(f.home, "Notes")
	os.MkdirAll(dir, 0o755)
	// the named file shares no word with the question except its name
	os.WriteFile(filepath.Join(dir, "Zephyr Harbour Notes.txt"), []byte("Tides rise twice a day. The moon pulls the sea."), 0o644)
	os.WriteFile(filepath.Join(dir, "summary of everything.txt"), []byte("A summary: summarize all notes about the harbour and zephyr winds here."), 0o644)
	os.WriteFile(filepath.Join(dir, "other.txt"), []byte("Notes on harbour fees."), 0o644)
	for _, q := range []string{`Summarize "zephyr harbor notes"`, "shrň ZEPHYR HARBOUR NOTES.TXT", `Was steht in „zephyr harbour notes“?`} {
		d, err := f.m.Chat(context.Background(), ChatRequest{Question: q, Scope: ChatScope{Kind: "folder", Value: dir}, OnDemand: true}, ChatEvents{})
		if err != nil {
			t.Fatal(err)
		}
		if len(d.Targets) == 0 || filepath.Base(d.Targets[0]) != "Zephyr Harbour Notes.txt" {
			t.Errorf("%q: targets = %v", q, d.Targets)
			continue
		}
		if len(d.Sources) == 0 || d.Sources[0].Name != "Zephyr Harbour Notes.txt" || d.Sources[0].Index != 0 {
			t.Errorf("%q: first source = %+v", q, d.Sources)
		}
	}
	// the prompt names the file
	if pr := tm.chat.prompts[len(tm.chat.prompts)-1]; !strings.Contains(pr, "asking about the file Zephyr Harbour Notes.txt") || !strings.HasSuffix(strings.TrimSpace(pr), "cite them like [1].") {
		t.Errorf("prompt = %s", pr)
	}
	// scope all + the folder in view: the named file outside the watched folders is read on demand
	dir2 := filepath.Join(f.home, "Elsewhere")
	os.MkdirAll(dir2, 0o755)
	os.WriteFile(filepath.Join(dir2, "Quarterly Lighthouse Report.txt"), []byte("Revenue grew by four percent."), 0o644)
	d, _ := f.m.Chat(context.Background(), ChatRequest{Question: "what does Quarterly Lighthouse Report.txt say", Folder: dir2, OnDemand: true}, ChatEvents{})
	if len(d.Sources) == 0 || d.Sources[0].Name != "Quarterly Lighthouse Report.txt" || d.Indexed == nil || d.Indexed.Done != 1 {
		t.Errorf("scope all + folder hint: %+v indexed=%+v", d.Sources, d.Indexed)
	}
	// the only attachment is the target
	d, _ = f.m.Chat(context.Background(), ChatRequest{Question: "What is this about?", Scope: ChatScope{Kind: "selection", Paths: []string{filepath.Join(dir, "other.txt")}}, OnDemand: true}, ChatEvents{})
	if len(d.Sources) == 0 || d.Sources[0].Name != "other.txt" {
		t.Errorf("single attachment: %+v", d.Sources)
	}
	for _, s := range d.Sources {
		if s.Name != "other.txt" {
			t.Errorf("source outside the attachment: %s", s.Path)
		}
	}
	// name scoring (B2-11): only quotes or a file name with its extension target a file
	for _, c := range []struct {
		q, name string
		want    bool
	}{
		{"summarize Budget 2027.xlsx", "Budget 2027.xlsx", true},
		{"summarize budget 2027", "Budget 2027.xlsx", false}, // bare words: a rank boost, not a target
		{"what is the budget", "Budget 2027.xlsx", false},
		{"open the contract", "a.txt", false},
		{"notes about cats", "notes.txt", false},
		{"what is in notes.txt", "notes.txt", true},
		{`what is in "notes"`, "notes.txt", true},
		{"contrat samplecorp", "Samplecorp Contract.pdf", false},
		{`the "contrat samplecorp"`, "Samplecorp Contract.pdf", true}, // quoted, one typo
		{"tell me about it", "it.txt", false},
		{"When is the payroll go-live with Examplecorp?", "Examplecorp Go-Live Minutes.docx", false},
		{"what are the go-live minutes from examplecorp", "Examplecorp Go-Live Minutes.docx", false},
		{"what are the «go-live minutes» from examplecorp", "Examplecorp Go-Live Minutes.docx", true},
		{"what does Zpráva.txt say", "Zpráva.txt", true},
		{"Jaká zpráva přišla od Samplecorp?", "Zpráva.txt", false},
	} {
		got := len(namedFiles(c.q, []string{"/x/" + c.name})) == 1
		if got != c.want {
			t.Errorf("namedFiles(%q, %q) = %v", c.q, c.name, got)
		}
	}
}

// ------------------------------------------------------------- explanations

func TestEmptyResultExplanations(t *testing.T) {
	f := newFix(t)
	tm := &testModels{}
	f.m.SetModels(chatModelsWith(tm, func(_ ChatStep, p string) (string, error) { return NotFoundAnswer, nil }))
	f.m.SetOSText(nil)
	dir := filepath.Join(f.home, "Mixed")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "broken.docx"), []byte("PK\x03\x04garbage"), 0o644)
	os.WriteFile(filepath.Join(dir, "scan.pdf"), []byte("%PDF-1.4\n1 0 obj<</Type/Catalog>>endobj\ntrailer<</Root 1 0 R>>\n%%EOF"), 0o644)
	os.WriteFile(filepath.Join(dir, "diagram.png"), []byte("\x89PNG\r\n"), 0o644)
	ask := func(q string, sc ChatScope) ChatDone {
		t.Helper()
		d, err := f.m.Chat(context.Background(), ChatRequest{Question: q, Scope: sc, OnDemand: true}, ChatEvents{})
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	d := ask("what is in broken.docx", ChatScope{Kind: "folder", Value: dir})
	if d.Explain != "unreadable" || !strings.HasPrefix(d.Answer, "Strom couldn't read broken.docx (") {
		t.Errorf("broken: %q %q", d.Explain, d.Answer)
	}
	d = ask("summarize scan.pdf", ChatScope{Kind: "folder", Value: dir})
	if d.Explain != "notext" || !strings.Contains(d.Answer, "No text found in scan.pdf") {
		t.Errorf("scan: %q %q", d.Explain, d.Answer)
	}
	d = ask("what does this show?", ChatScope{Kind: "selection", Paths: []string{filepath.Join(dir, "diagram.png")}})
	if d.Explain != "unsupported" || !strings.Contains(d.Answer, "can't read the contents of diagram.png (.png files aren't supported)") {
		t.Errorf("png: %q %q", d.Explain, d.Answer)
	}
	// a readable folder without an answer → not found + "Index this folder"
	ok := filepath.Join(f.home, "Fine")
	os.MkdirAll(ok, 0o755)
	os.WriteFile(filepath.Join(ok, "a.txt"), []byte("Apples and pears."), 0o644)
	d = ask("quantum chromodynamics", ChatScope{Kind: "folder", Value: ok})
	if d.Answer != NotFoundAnswer || d.Explain != "notfound" || len(d.Actions) != 1 || d.Actions[0].Action != "index-folder" || d.Actions[0].Path != ok {
		t.Errorf("not found: %+v", d)
	}
	// a folder with nothing readable
	empty := filepath.Join(f.home, "Pics")
	os.MkdirAll(empty, 0o755)
	os.WriteFile(filepath.Join(empty, "x.png"), []byte("png"), 0o644)
	d = ask("anything?", ChatScope{Kind: "folder", Value: empty})
	if d.Explain != "empty" || !strings.Contains(d.Answer, "no documents here that Strom can read") {
		t.Errorf("empty: %+v", d)
	}
	// a named unreadable file next to found sources → a note
	os.WriteFile(filepath.Join(dir, "apples.txt"), []byte("Apples are red."), 0o644)
	tm.chat.answer = func(ChatStep, string) (string, error) { return "Apples are red [1].", nil }
	d = ask("apples in broken.docx", ChatScope{Kind: "folder", Value: dir})
	if len(d.Sources) == 0 || !strings.Contains(d.Note, "couldn't read broken.docx") {
		t.Errorf("note: %+v", d)
	}
}

// ------------------------------------------------------------- history / prompt

func TestChatHistoryTrimming(t *testing.T) {
	c := newChatStore(t.TempDir())
	cv := &Conversation{ID: "c-20261125-abcdef"}
	add := func(q, a string, ex bool) {
		cv.Turns = append(cv.Turns, Turn{Role: "user", Text: q}, Turn{Role: "assistant", Text: a, Extractive: ex})
	}
	add("first?", "Old answer [1][2].", false)
	add("passages?", ExtractiveHeader+"\n\n**a.txt**\n> text [1]", true)
	add("long?", strings.Repeat("x", 5000), false)
	add("last?", "<think>hmm</think>Recent answer [3].", false)
	h := c.history(cv, 6)
	var all []string
	for _, m := range h {
		all = append(all, m.Role+":"+m.Content)
	}
	got := strings.Join(all, "|")
	if strings.Contains(got, "passages?") || strings.Contains(got, ExtractiveHeader) {
		t.Errorf("extractive turn in the history: %s", got)
	}
	if strings.Contains(got, "[3]") || strings.Contains(got, "<think>") || !strings.Contains(got, "assistant:Recent answer.") {
		t.Errorf("citations/thinking not stripped: %s", got)
	}
	if len(h) == 0 || h[len(h)-1].Content != "Recent answer." || h[0].Role != "user" {
		t.Errorf("order: %v", all)
	}
	size := 0
	for _, m := range h {
		size += len(m.Content)
		if len(m.Content) > historyTurnBytes {
			t.Errorf("turn not truncated: %d", len(m.Content))
		}
	}
	if size > historyBytes {
		t.Errorf("history %d bytes > %d", size, historyBytes)
	}
	// budget: only the newest pairs fit
	old := historyBytes
	historyBytes = 40
	defer func() { historyBytes = old }()
	if h := c.history(cv, 6); len(h) != 2 || h[0].Content != "last?" {
		t.Errorf("budget: %+v", h)
	}
	if StripThinking("<think>a\nb</think> Answer") != "Answer" || StripThinking("<think>unterminated") != "" {
		t.Error("StripThinking")
	}
	if !saysNotFound("Tuto informaci jsem v souborech nenašel.") || !saysNotFound("Das habe ich nicht gefunden.") || saysNotFound("It is on page 4 [1].") {
		t.Error("saysNotFound")
	}
	pr := chatPromptFor("Kdy?", []Source{{N: 1, Name: "a.pdf", Path: "/x/Docs/a.pdf", LocLabel: "p. 4", Text: " text "}}, "")
	if !strings.HasPrefix(pr, "Passages from the user's files:\n\n[1] a.pdf · p. 4 · in Docs\ntext\n\n---\nQuestion: Kdy?") {
		t.Errorf("prompt = %q", pr)
	}
	if !strings.Contains(chatSystem, "language of the question") || !strings.Contains(chatSystem, "[2]") || !strings.Contains(chatSystem, NotFoundAnswer) {
		t.Error("system prompt")
	}
}
