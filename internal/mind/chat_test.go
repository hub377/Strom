package mind

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
)

// ------------------------------------------------------------- chunking

func TestChunkSegments(t *testing.T) {
	var sb strings.Builder
	for i := 0; i < 40; i++ {
		sb.WriteString("Sentence number ")
		sb.WriteString(strings.Repeat("x", i%7))
		sb.WriteString(" ends here. ")
		if i%10 == 9 {
			sb.WriteString("\n\n")
		}
	}
	long := normalizeText(sb.String())
	segs := []Segment{{Loc: "page:1", Text: long}, {Loc: "page:2", Text: "Short second page."}}
	ps := ChunkSegments(segs)
	if len(ps) < 3 {
		t.Fatalf("only %d passages", len(ps))
	}
	joined := long + "\n\n" + "Short second page."
	for i, p := range ps {
		if len(p.Text) > ChunkSize+10 {
			t.Errorf("passage %d too long: %d", i, len(p.Text))
		}
		if joined[p.Offset:p.Offset+len(p.Text)] != p.Text {
			t.Errorf("passage %d offset %d does not match the text", i, p.Offset)
		}
		if p.Loc == "page:1" && i < len(ps)-2 && !strings.HasSuffix(p.Text, ".") {
			t.Errorf("passage %d does not end at a sentence: %q", i, p.Text[max(0, len(p.Text)-20):])
		}
		if i > 0 && ps[i-1].Loc == p.Loc && p.Offset >= ps[i-1].Offset+len(ps[i-1].Text) {
			t.Errorf("passage %d does not overlap the previous one", i)
		}
	}
	last := ps[len(ps)-1]
	if last.Loc != "page:2" || last.Text != "Short second page." {
		t.Errorf("a passage must not cross segments: %+v", last)
	}
	// text without any break still advances (rune-safe)
	ps = ChunkSegments([]Segment{{Text: strings.Repeat("ž", 2000)}})
	for _, p := range ps {
		if !strings.HasPrefix(p.Text, "ž") || strings.ContainsRune(p.Text, '�') {
			t.Fatal("chunk split a rune")
		}
	}
	if len(ps) < 4 {
		t.Errorf("no-break text: %d passages", len(ps))
	}
	if LocLabel("page:4") != "p. 4" || LocLabel("sheet:Budget") != "Sheet Budget" || LocLabel("slide:3") != "Slide 3" || LocLabel("") != "" {
		t.Error("LocLabel")
	}
}

// ------------------------------------------------------------- BM25

func TestBM25(t *testing.T) {
	x := NewBM25()
	x.Add("/a", []string{"examplecorp payroll go-live in march", "unrelated text about cats"})
	x.Add("/b", []string{"payroll payroll payroll schedule", "examplecorp contract signed"})
	x.Add("/c", []string{"the weather is nice"})
	hits := x.Search([]string{"examplecorp", "payroll"}, 10, nil)
	if len(hits) != 3 || hits[0].File != "/a" || hits[0].Idx != 0 {
		t.Fatalf("hits = %+v", hits)
	}
	// rare terms weigh more than frequent ones
	if h := x.Search([]string{"march"}, 10, nil); len(h) != 1 || h[0].File != "/a" {
		t.Errorf("march = %+v", h)
	}
	// filter
	if h := x.Search([]string{"examplecorp"}, 10, func(f string) bool { return f == "/b" }); len(h) != 1 || h[0].File != "/b" {
		t.Errorf("filtered = %+v", h)
	}
	// replace + remove
	x.Add("/a", []string{"nothing relevant"})
	if h := x.Search([]string{"march"}, 10, nil); len(h) != 0 {
		t.Errorf("replaced file still found: %+v", h)
	}
	x.Remove("/b")
	if x.LiveN != 2 || len(x.Search([]string{"payroll"}, 10, nil)) != 0 {
		t.Errorf("remove: live=%d", x.LiveN)
	}
	// compaction keeps results identical
	for i := 0; i < 1200; i++ {
		x.Add("/tmp", []string{"filler words"})
		x.Remove("/tmp")
	}
	if len(x.Docs) > 1100 {
		t.Errorf("no compaction: %d docs", len(x.Docs))
	}
	if h := x.Search([]string{"weather"}, 10, nil); len(h) != 1 || h[0].File != "/c" {
		t.Errorf("after compaction: %+v", h)
	}
	// exact score of a single-term query
	y := NewBM25()
	y.Add("/1", []string{"alpha beta"})
	y.Add("/2", []string{"gamma delta"})
	h := y.Search([]string{"alpha"}, 1, nil)
	want := 0.6931471805599453 * 1 * 2.2 / (1 + 1.2) // idf = ln(1+(2-1+0.5)/(1+0.5)) = ln 2, len = avg
	if len(h) != 1 || h[0].Score-want > 1e-9 || want-h[0].Score > 1e-9 {
		t.Errorf("score = %+v, want %v", h, want)
	}
}

// ------------------------------------------------------------- models

// testModels: privacy by folder, optional deterministic "concept" vectors,
// optional chat.
type testModels struct {
	mu      sync.Mutex
	off     []string // folders with level off
	cloud   []string // folders with level cloud
	vectors bool
	embeds  []string // paths given to Embed
	chat    *fakeChat
}

// OffFolders implements OffLister.
func (x *testModels) OffFolders() []string {
	return append([]string(nil), x.off...)
}

func (x *testModels) level(p string) string {
	for _, d := range x.off {
		if within(p, d) {
			return "off"
		}
	}
	for _, d := range x.cloud {
		if within(p, d) {
			return "cloud"
		}
	}
	return "local"
}

var concepts = map[string]int{"car": 0, "automobile": 0, "vehicle": 0, "money": 1, "salary": 1, "payroll": 1, "wage": 1}

func (x *testModels) Embed(_ context.Context, path string, texts []string) ([][]float32, string, error) {
	x.mu.Lock()
	x.embeds = append(x.embeds, path)
	x.mu.Unlock()
	if path != "" && x.level(path) == "off" {
		return nil, "", ErrNoModel
	}
	if !x.vectors {
		return Lexical{}.Embed(context.Background(), path, texts)
	}
	out := make([][]float32, len(texts))
	for i, t := range texts {
		v := make([]float32, 4)
		v[3] = 0.05
		for _, tok := range Tokens(t) {
			if c, ok := concepts[tok]; ok {
				v[c]++
			}
		}
		out[i] = v
	}
	return out, "fake:concepts", nil
}

func (x *testModels) ExtractJSON(context.Context, string, string, string, string, map[string]any, any) error {
	return ErrNoModel
}

func (x *testModels) Allowed(p string) (bool, bool) {
	switch x.level(p) {
	case "off":
		return false, false
	case "cloud":
		return true, true
	}
	return true, false
}

// chatModels wraps testModels with a fake chat implementation.
type chatModels struct {
	*testModels
}

type fakeChat struct {
	mu      sync.Mutex
	steps   []ChatStep
	why     string
	answer  func(step ChatStep, prompt string) (string, error)
	calls   []ChatStep
	paths   [][]string
	prompts []string
	failMid bool
}

func (c chatModels) ChatSteps() ([]ChatStep, string) { return c.chat.steps, c.chat.why }
func (c chatModels) ChatStream(ctx context.Context, st ChatStep, paths []string, system string, msgs []ChatMessage, on func(string)) error {
	f := c.chat
	f.mu.Lock()
	f.calls = append(f.calls, st)
	f.paths = append(f.paths, paths)
	prompt := msgs[len(msgs)-1].Content
	f.prompts = append(f.prompts, prompt)
	f.mu.Unlock()
	a, err := f.answer(st, prompt)
	if err != nil && !f.failMid {
		return err
	}
	for _, w := range strings.SplitAfter(a, " ") {
		on(w)
	}
	return err
}

// ------------------------------------------------------------- index + retrieval

func TestPassageIndexRetrieveAndPrivacy(t *testing.T) {
	f := newFix(t)
	f.m.Close()
	tm := &testModels{off: []string{filepath.Join(f.dl, "Secret")}}
	f2 := chatFixAt(t, f, tm)
	m := f2.m
	st := m.IndexStatus()
	if st.Files != 5 || st.Passages < 5 || st.FailedCount != 1 || st.Failed[0].Name != "broken.docx" || st.Failed[0].Reason == "" {
		t.Fatalf("status = %+v", st)
	}
	if st.Methods["go"] != 5 || st.Embedded != 0 {
		t.Errorf("methods/embedded = %+v %d (lexical models store no vectors)", st.Methods, st.Embedded)
	}
	// off folder never indexed, never embedded
	if _, err := m.PassageAt(filepath.Join(f2.dl, "Secret", "salary.txt"), 0, "", ""); err == nil {
		t.Error("off file has passages")
	}
	for _, p := range tm.embeds {
		if strings.Contains(p, "Secret") {
			t.Errorf("off path embedded: %s", p)
		}
	}
	res, err := m.Retrieve(context.Background(), "Examplecorp meeting minutes: payroll go-live?", ChatScope{}, 8, nil)
	if err != nil || len(res.Sources) == 0 {
		t.Fatalf("retrieve: %v %+v", err, res)
	}
	if res.Sources[0].Name != "minutes.txt" || res.Sources[0].N != 1 || res.Sources[0].Level != "local" {
		t.Errorf("top source = %+v", res.Sources[0])
	}
	for _, s := range res.Sources {
		if strings.Contains(s.Path, "Secret") {
			t.Error("off file retrieved")
		}
	}
	// PDF page loc + docx heading loc
	res, _ = m.Retrieve(context.Background(), "second page text", ChatScope{}, 8, nil)
	if len(res.Sources) == 0 || res.Sources[0].Name != "contract.pdf" || res.Sources[0].Loc != "page:2" || res.Sources[0].LocLabel != "p. 2" {
		t.Errorf("pdf loc = %+v", res.Sources)
	}
	pv, err := m.PassageAt(res.Sources[0].Path, -1, "page:2", "second page")
	if err != nil || !strings.Contains(pv.Text, "Second page text") || !reflect.DeepEqual(pv.Terms, []string{"second", "page"}) {
		t.Errorf("passage lookup = %+v %v", pv, err)
	}
	res, _ = m.Retrieve(context.Background(), "parallel run february", ChatScope{Kind: "folder", Value: filepath.Join(f2.docs, "Samplecorp")}, 8, nil)
	for _, s := range res.Sources {
		if !strings.Contains(s.Path, "Samplecorp") {
			t.Errorf("folder scope leaked %s", s.Path)
		}
	}
	if len(res.Sources) == 0 || res.Sources[0].Loc != "heading:Risiken" {
		t.Errorf("docx heading loc: %+v", res.Sources)
	}
	// selection of an off file counts as skipped.off
	res, _ = m.Retrieve(context.Background(), "salary", ChatScope{Kind: "selection", Paths: []string{filepath.Join(f2.dl, "Secret", "salary.txt")}}, 8, nil)
	if res.Skipped.Off != 1 || len(res.Sources) != 0 {
		t.Errorf("off selection = %+v", res)
	}
	// MCP visibility filter
	res, _ = m.Retrieve(context.Background(), "Examplecorp payroll", ChatScope{}, 8, func(p string) bool { return strings.Contains(p, "Samplecorp") })
	for _, s := range res.Sources {
		if !strings.Contains(s.Path, "Samplecorp") {
			t.Errorf("invisible file retrieved: %s", s.Path)
		}
	}
	// persisted: a reopened Mind has the index and re-extracts nothing
	f2.reopen()
	f2.m.SetModels(tm)
	f2.m.SetOSText(nil)
	if n := f2.m.IndexPassagesNow(context.Background()); n != 0 {
		t.Errorf("reopen re-extracted %d files", n)
	}
	if st2 := f2.m.IndexStatus(); st2.Passages != st.Passages || st2.FailedCount != 1 {
		t.Errorf("reopen status %+v", st2)
	}
	res2, _ := f2.m.Retrieve(context.Background(), "Examplecorp meeting minutes: payroll go-live?", ChatScope{}, 8, nil)
	if len(res2.Sources) == 0 || res2.Sources[0].Name != "minutes.txt" {
		t.Errorf("after reopen: %+v", res2.Sources)
	}
	// a change re-extracts; privacy → off purges
	f2.write("Documents/Examplecorp/minutes.txt", "Completely new minutes about lunch.", 1)
	f2.index()
	if n := f2.m.IndexPassagesNow(context.Background()); n != 1 {
		t.Errorf("changed file: %d re-extracted", n)
	}
	tm.off = append(tm.off, filepath.Join(f2.docs, "Examplecorp"))
	f2.m.IndexPassagesNow(context.Background())
	if _, err := f2.m.PassageAt(filepath.Join(f2.docs, "Examplecorp", "notes.md"), 0, "", ""); err == nil {
		t.Error("folder switched to off still has passages")
	}
	// rebuild
	if n := f2.m.RebuildPassages(""); n == 0 {
		t.Error("rebuild queued nothing")
	}
	f2.m.IndexPassagesNow(context.Background())
	if st3 := f2.m.IndexStatus(); st3.Files != 3 {
		t.Errorf("after rebuild: %+v", st3)
	}
}

func chatFixAt(t *testing.T, f *fix, models Models) *fix {
	f.open()
	f.m.SetModels(models)
	f.m.SetOSText(nil)
	f.write("Documents/Examplecorp/minutes.txt", "Meeting minutes. We agreed with Examplecorp that the payroll go-live moves to 1 March 2027. A parallel run happens in February.", 0)
	f.write("Documents/Examplecorp/notes.md", "# Budget\nThe budget for licenses is 12500 EUR.\n# Risks\nData migration quality is the main risk.", 0)
	os.MkdirAll(filepath.Join(f.docs, "Samplecorp"), 0o755)
	docxFixture(t, filepath.Join(f.docs, "Samplecorp", "plan.docx"))
	pdfFixture(t, filepath.Join(f.docs, "Samplecorp", "contract.pdf"))
	f.write("Documents/Cars/fleet.txt", "Our automobile fleet has twelve vehicles.", 0)
	f.write("Downloads/Secret/salary.txt", "Salary of the CEO is confidential payroll data for Examplecorp.", 0)
	os.WriteFile(filepath.Join(f.docs, "broken.docx"), []byte("PK\x03\x04garbage"), 0o644)
	f.index()
	f.m.IndexPassagesNow(context.Background())
	return f
}

func TestRetrieveVectorsAndDeterminism(t *testing.T) {
	run := func() []Source {
		f := newFix(t)
		f.m.Close()
		ff := chatFixAt(t, f, &testModels{vectors: true})
		st := ff.m.IndexStatus()
		if st.Embedded == 0 || st.EmbedModels["fake:concepts"] != st.Embedded {
			t.Fatalf("no passage vectors: %+v", st)
		}
		// "car" appears nowhere: only the vector side can find the fleet file
		res, err := ff.m.Retrieve(context.Background(), "car", ChatScope{}, 8, nil)
		if err != nil || len(res.Sources) == 0 || res.Sources[0].Name != "fleet.txt" {
			t.Fatalf("vector retrieval = %+v %v", res.Sources, err)
		}
		res, _ = ff.m.Retrieve(context.Background(), "Examplecorp payroll budget risks february", ChatScope{}, 20, nil)
		per := map[string]int{}
		for i := range res.Sources {
			per[res.Sources[i].Path]++
			res.Sources[i].Path = strings.TrimPrefix(res.Sources[i].Path, ff.home)
		}
		for p, n := range per {
			if n > maxPerFile {
				t.Errorf("%s has %d passages", p, n)
			}
		}
		return res.Sources
	}
	a, b := run(), run()
	if !reflect.DeepEqual(a, b) || len(a) == 0 {
		t.Errorf("fusion not deterministic:\n%+v\n%+v", a, b)
	}
}

// ------------------------------------------------------------- answering

func TestValidateCitations(t *testing.T) {
	cases := []struct {
		in, out string
		cites   []int
	}{
		{"Go-live is March [1]. Parallel run [2][9].", "Go-live is March [1]. Parallel run [2].", []int{1, 2}},
		{"Both [3, 1] and [7] and [2-3].", "Both [3, 1] and and [2, 3].", []int{3, 1, 2}},
		{"Nothing cited.", "Nothing cited.", []int{}},
		{"Bad [0] [12] only.", "Bad only.", []int{}},
		{"Year [2027] stays out.", "Year stays out.", []int{}},
	}
	for _, c := range cases {
		out, cites := ValidateCitations(c.in, 3)
		if out != c.out || !reflect.DeepEqual(cites, c.cites) {
			t.Errorf("%q → %q %v, want %q %v", c.in, out, cites, c.out, c.cites)
		}
	}
}

func TestChatModelCloudGatingAndHistory(t *testing.T) {
	f := newFix(t)
	f.m.Close()
	tm := &testModels{}
	fc := &fakeChat{
		steps: []ChatStep{{Provider: "anthropic", Model: "claude", Cloud: true}, {Provider: "ollama", Model: "gemma", Cloud: false}},
		answer: func(st ChatStep, prompt string) (string, error) {
			return "The go-live is 1 March 2027 [1], see also [7].", nil
		},
	}
	tm.chat = fc
	tm.cloud = []string{filepath.Join(f.docs, "Samplecorp")}
	ff := chatFixAt(t, f, chatModels{tm})
	m := ff.m
	var srcEvents []SourcesEvent
	var tokens strings.Builder
	done, err := m.Chat(context.Background(), ChatRequest{Question: "When is the Examplecorp payroll go-live?"}, ChatEvents{
		Sources: func(e SourcesEvent) { srcEvents = append(srcEvents, e) },
		Token:   func(s string) { tokens.WriteString(s) },
	})
	if err != nil {
		t.Fatal(err)
	}
	// the Examplecorp passages are local-only: the cloud step got only Samplecorp passages (or was skipped)
	for i, st := range fc.calls {
		if st.Cloud {
			for _, p := range fc.paths[i] {
				if !strings.Contains(p, "Samplecorp") {
					t.Errorf("local passage sent to the cloud: %s", p)
				}
			}
			if strings.Contains(fc.prompts[i], "Meeting minutes") {
				t.Error("local text in the cloud prompt")
			}
		}
	}
	if done.Provider != "anthropic" || done.Skipped.Local == 0 || !strings.Contains(done.Note, "skipped — local-only") {
		t.Errorf("done = %+v", done)
	}
	if done.Answer != "The go-live is 1 March 2027 [1], see also." || !reflect.DeepEqual(done.Citations, []int{1}) || !done.Sources[0].Cited {
		t.Errorf("citations: %q %v", done.Answer, done.Citations)
	}
	if tokens.String() == "" || len(srcEvents) != 1 || srcEvents[0].Provider != "anthropic" || srcEvents[0].ConversationID == "" {
		t.Errorf("events: %q %+v", tokens.String(), srcEvents)
	}
	// only local sources in scope → the cloud step is skipped, ollama answers with everything
	done2, err := m.Chat(context.Background(), ChatRequest{Question: "Examplecorp payroll go-live", ConversationID: done.ConversationID,
		Scope: ChatScope{Kind: "folder", Value: filepath.Join(ff.docs, "Examplecorp")}}, ChatEvents{})
	if err != nil || done2.Provider != "ollama" || done2.Skipped.Local != 0 || done2.ConversationID != done.ConversationID || done2.Turn != 3 {
		t.Errorf("local-only: %+v %v", done2, err)
	}
	// conversation context reaches the model (previous turns)
	// history CRUD
	list := m.ChatList()
	if len(list) != 1 || list[0].Turns != 4 || list[0].Title != "When is the Examplecorp payroll go-live?" {
		t.Fatalf("list = %+v", list)
	}
	cv, err := m.ChatGet(done.ConversationID)
	if err != nil || len(cv.Turns) != 4 || cv.Turns[1].Provider != "anthropic" || cv.Turns[1].Sources[0].Text != "" || cv.Turns[0].Scope == nil {
		t.Errorf("get = %+v %v", cv, err)
	}
	if _, err := os.Stat(filepath.Join(ff.dir, "chats", done.ConversationID+".json")); err != nil {
		t.Errorf("history file: %v", err)
	}
	// keepHistory off: nothing written, conversation still in memory
	m.SetKeepChatHistory(func() bool { return false })
	d3, _ := m.Chat(context.Background(), ChatRequest{Question: "Budget for licenses?"}, ChatEvents{})
	if _, err := os.Stat(filepath.Join(ff.dir, "chats", d3.ConversationID+".json")); err == nil {
		t.Error("history written although keepHistory is off")
	}
	if _, err := m.ChatGet(d3.ConversationID); err != nil {
		t.Error("in-memory conversation missing")
	}
	// agents: ephemeral
	d4, _ := m.Chat(context.Background(), ChatRequest{Question: "Budget?", Ephemeral: true}, ChatEvents{})
	if d4.ConversationID != "" {
		t.Error("ephemeral chat got a conversation")
	}
	if err := m.ChatDelete(done.ConversationID); err != nil {
		t.Error(err)
	}
	if err := m.ChatDelete("c-20260101-abcdef"); !errors.Is(err, ErrNotFound) {
		t.Errorf("delete unknown: %v", err)
	}
	if n := m.ChatClear(); n < 1 || len(m.ChatList()) != 0 {
		t.Errorf("clear %d %+v", n, m.ChatList())
	}
}

func TestChatExtractiveAndFallbacks(t *testing.T) {
	f := newFix(t)
	f.m.Close()
	ff := chatFixAt(t, f, &testModels{})
	m := ff.m
	// no ChatModels at all → extractive
	done, err := m.Chat(context.Background(), ChatRequest{Question: "Examplecorp payroll go-live"}, ChatEvents{})
	if err != nil || !done.Extractive || done.Provider != "extractive" || !strings.HasPrefix(done.Answer, ExtractiveHeader) ||
		!strings.Contains(done.Answer, "**minutes.txt**") || !strings.Contains(done.Answer, "**Examplecorp**") || len(done.Citations) == 0 || !done.Sources[0].Cited {
		t.Errorf("extractive = %+v %v", done, err)
	}
	// nothing found
	done, _ = m.Chat(context.Background(), ChatRequest{Question: "zebra quantum"}, ChatEvents{})
	if done.Answer != NotFoundAnswer || len(done.Sources) != 0 {
		t.Errorf("not found = %+v", done)
	}
	// models off (no steps) → extractive with the reason
	tm := &testModels{chat: &fakeChat{why: "AI models are turned off"}}
	m.SetModels(chatModels{tm})
	done, _ = m.Chat(context.Background(), ChatRequest{Question: "Examplecorp payroll"}, ChatEvents{})
	if !done.Extractive || done.Fallback != "AI models are turned off" {
		t.Errorf("models off = %+v", done)
	}
	// model fails before tokens → next step; all fail → extractive
	tm.chat = &fakeChat{steps: []ChatStep{{Provider: "ollama", Model: "a"}, {Provider: "apple", Model: "b"}},
		answer: func(st ChatStep, _ string) (string, error) {
			if st.Provider == "ollama" {
				return "", errors.New("connection refused")
			}
			return "Answer from apple [1].", nil
		}}
	done, _ = m.Chat(context.Background(), ChatRequest{Question: "Examplecorp payroll"}, ChatEvents{})
	if done.Provider != "apple" || done.Extractive {
		t.Errorf("fallback step = %+v", done)
	}
	// failure mid-stream → extractive (answers are not mixed)
	tm.chat = &fakeChat{steps: []ChatStep{{Provider: "ollama", Model: "a"}}, failMid: true,
		answer: func(ChatStep, string) (string, error) { return "partial answer", errors.New("stream broke") }}
	var toks int
	done, _ = m.Chat(context.Background(), ChatRequest{Question: "Examplecorp payroll"}, ChatEvents{Token: func(string) { toks++ }})
	if !done.Extractive || !strings.Contains(done.Fallback, "stream broke") || toks == 0 {
		t.Errorf("mid-stream = %+v (tokens %d)", done, toks)
	}
	// extractive forced
	tm.chat = &fakeChat{steps: []ChatStep{{Provider: "ollama", Model: "a"}}, answer: func(ChatStep, string) (string, error) { return "x [1]", nil }}
	done, _ = m.Chat(context.Background(), ChatRequest{Question: "Examplecorp payroll", Extractive: true}, ChatEvents{})
	if !done.Extractive || len(tm.chat.calls) != 0 {
		t.Errorf("forced extractive called the model: %+v", done)
	}
	// validation
	if _, err := m.Chat(context.Background(), ChatRequest{Question: "  "}, ChatEvents{}); !IsBadRequest(err) {
		t.Errorf("empty question: %v", err)
	}
	if _, err := m.Chat(context.Background(), ChatRequest{Question: "x", Scope: ChatScope{Kind: "entity", Value: "Nobody"}}, ChatEvents{}); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown entity: %v", err)
	}
}

func TestPassagesNativeTruncated(t *testing.T) {
	f := newFix(t)
	f.m.SetOSText(nil)
	pdfFixture(t, filepath.Join(f.docs, "big.pdf"))
	f.m.SetNativePDF(&fakeNative{avail: true, trunc: true, segs: []Segment{{Loc: "page:1", Text: "Native text of page one"}}})
	f.index()
	f.m.IndexPassagesNow(context.Background())
	st := f.m.IndexStatus()
	if st.Methods["native"] != 1 || len(st.Truncated) != 1 {
		t.Errorf("status = %+v", st)
	}
	res, _ := f.m.Retrieve(context.Background(), "native text", ChatScope{}, 8, nil)
	if len(res.Sources) != 1 || res.Sources[0].Loc != "page:1" {
		t.Errorf("native passages = %+v", res.Sources)
	}
}
