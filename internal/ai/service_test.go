package ai

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestTierSelection(t *testing.T) {
	cases := []struct {
		h    Hardware
		want string
	}{
		{Hardware{MemBytes: 8 * gib, AppleSilicon: true, OS: "darwin"}, Tier8},
		{Hardware{MemBytes: 16 * gib, AppleSilicon: true, OS: "darwin"}, Tier16},
		{Hardware{MemBytes: 16*gib - 200<<20, AppleSilicon: true, OS: "darwin"}, Tier16},
		{Hardware{MemBytes: 24 * gib, AppleSilicon: true, OS: "darwin"}, Tier16},
		{Hardware{MemBytes: 32 * gib, AppleSilicon: true, OS: "darwin"}, Tier32},
		{Hardware{MemBytes: 128 * gib, AppleSilicon: true, OS: "darwin"}, Tier32},
		{Hardware{MemBytes: 64 * gib, AppleSilicon: false, OS: "darwin"}, TierIntel},
		{Hardware{MemBytes: 64 * gib, AppleSilicon: true, OS: "linux"}, Tier32},
		{Hardware{MemBytes: 0, OS: "linux", AppleSilicon: true}, Tier8},
	}
	for _, c := range cases {
		if got := TierFor(c.h); got != c.want {
			t.Errorf("%+v → %s, want %s", c.h, got, c.want)
		}
	}
	s := newTestService(t)
	ti := s.Tier()
	if ti.ID != Tier16 || ti.Models.Smart != "gemma4:12b" || ti.Models.Embed != "qwen3-embedding:0.6b" || !ti.Auto {
		t.Errorf("tier %+v", ti)
	}
	mustSettings(t, s, `{"tier":"32gb","models":{"embed":"nomic-embed-text"}}`)
	ti = s.Tier()
	if ti.ID != Tier32 || ti.Models.Smart != "qwen3.8:27b" || ti.Models.Embed != "nomic-embed-text" || ti.Detected != Tier16 {
		t.Errorf("override %+v", ti)
	}
	if !DefaultTierModels[Tier8].GardenOnDemand || !DefaultTierModels[TierIntel].PowerOnly {
		t.Error("tier flags")
	}
	// /proc/meminfo parsing
	p := filepath.Join(t.TempDir(), "meminfo")
	os.WriteFile(p, []byte("MemTotal:       16303428 kB\nMemFree: 1 kB\n"), 0o600)
	if procMemTotal(p) != 16303428*1024 {
		t.Error("meminfo")
	}
}

func TestSettingsMergeValidate(t *testing.T) {
	s := newTestService(t)
	mustSettings(t, s, `{"providers":{"anthropic":{"enabled":true}},"routing":{"ask":{"provider":"anthropic","fallback":["ollama","ollama","lexical"]}}}`)
	st := s.Settings()
	if !st.Providers[ProvAnthropic].Enabled || st.Providers[ProvAnthropic].BaseURL != DefaultAnthropicURL || st.Providers[ProvAnthropic].ChatModel == "" {
		t.Errorf("deep merge lost fields: %+v", st.Providers[ProvAnthropic])
	}
	if r := st.Routing[TaskAsk]; r.Provider != ProvAnthropic || strings.Join(r.Fallback, ",") != "ollama,lexical" {
		t.Errorf("route %+v", r)
	}
	// null resets to default
	mustSettings(t, s, `{"routing":{"ask":null}}`)
	if s.Settings().Routing[TaskAsk].Provider != ProvOllama {
		t.Error("null did not reset")
	}
	bad := []string{
		`{"tier":"64gb"}`, `{"providers":{"x":{}}}`, `{"routing":{"foo":{}}}`,
		`{"routing":{"ask":{"provider":"nope"}}}`, `{"loadPolicy":{"mode":"sometimes"}}`,
		`{"maxWorkers":99}`, `{"providers":{"ollama":{"baseURL":"file:///etc"}}}`, `{"unknown":1}`,
		`{"gardener":{"schedule":"hourly"}}`, `[1]`,
	}
	for _, b := range bad {
		if _, err := s.UpdateSettings(json.RawMessage(b)); err == nil {
			t.Errorf("accepted %s", b)
		}
	}
	// persisted
	s2 := New(Options{Dir: s.Dir(), Keys: NewFileKeys(filepath.Join(s.Dir(), "keys.json"))})
	defer s2.Close()
	if !s2.Settings().Providers[ProvAnthropic].Enabled {
		t.Error("settings not persisted")
	}
	if err := s.ResetSettings(); err != nil || s.Settings().Providers[ProvAnthropic].Enabled {
		t.Error("reset")
	}
}

func TestKeysNeverExposed(t *testing.T) {
	s := newTestService(t)
	secret := "sk-ant-SECRET-1234567890"
	if err := s.SetKey(ProvAnthropic, secret); err != nil {
		t.Fatal(err)
	}
	if err := s.SetKey(ProvOllama, "x"); err == nil {
		t.Error("ollama key accepted")
	}
	if err := s.SetKey(ProvOpenAI, "has space"); err == nil {
		t.Error("bad key accepted")
	}
	pub := s.PublicSettings()
	if !pub.Providers[ProvAnthropic].HasKey || pub.Providers[ProvOpenAI].HasKey {
		t.Errorf("hasKey %+v", pub.Providers)
	}
	b, _ := json.Marshal(pub)
	if strings.Contains(string(b), secret) {
		t.Fatal("key in public settings")
	}
	fi, err := os.Stat(filepath.Join(s.Dir(), "keys.json"))
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("keys.json mode %v %v", fi, err)
	}
	// a cloud request: the key goes in the header but never in the log
	f := newFake(t, func(w http.ResponseWriter, r *http.Request, _ map[string]any, _ int) {
		writeJ(w, map[string]any{"content": []map[string]any{{"type": "tool_use", "input": map[string]any{"summary": "x"}}}})
	})
	mustSettings(t, s, `{"providers":{"anthropic":{"enabled":true,"baseURL":"`+f.URL+`"}},"routing":{"extract":{"provider":"anthropic","fallback":[]}}}`)
	dir := t.TempDir()
	s.Privacy.Set(dir, LevelCloud)
	if _, _, err := s.ChatJSON(context.Background(), ChatRequestSpec{Task: TaskExtract, Paths: []string{dir + "/a.txt"}, User: "u", Schema: objSchema}); err != nil {
		t.Fatal(err)
	}
	if f.requests()[0].Header.Get("x-api-key") != secret {
		t.Error("key not sent")
	}
	for _, name := range []string{"ai-log.jsonl", "ai-settings.json", "privacy.json", "ai-usage.json"} {
		data, _ := os.ReadFile(filepath.Join(s.Dir(), name))
		if strings.Contains(string(data), secret) {
			t.Errorf("key leaked into %s", name)
		}
	}
	if err := s.SetKey(ProvAnthropic, ""); err != nil || s.PublicSettings().Providers[ProvAnthropic].HasKey {
		t.Error("delete key")
	}
}

func TestKeychainCommands(t *testing.T) {
	var calls [][]string
	var inputs []string
	var mu sync.Mutex
	store := map[string]string{}
	// splitSecurity splits a `security -i` line (double quotes, backslash
	// escapes) like the tool does.
	splitSecurity := func(line string) []string {
		var out []string
		var cur strings.Builder
		in, esc, have := false, false, false
		for _, r := range strings.TrimRight(line, "\n") {
			switch {
			case esc:
				cur.WriteRune(r)
				esc = false
			case r == '\\' && in:
				esc = true
			case r == '"':
				in, have = !in, true
			case r == ' ' && !in:
				if have || cur.Len() > 0 {
					out = append(out, cur.String())
				}
				cur.Reset()
				have = false
			default:
				cur.WriteRune(r)
			}
		}
		if have || cur.Len() > 0 {
			out = append(out, cur.String())
		}
		return out
	}
	k := NewKeychain(func(ctx context.Context, stdin []byte, name string, args ...string) ([]byte, error) {
		mu.Lock()
		defer mu.Unlock()
		calls = append(calls, append([]string{name}, args...))
		if len(args) == 1 && args[0] == "-i" {
			inputs = append(inputs, string(stdin))
			args = splitSecurity(string(stdin))
		}
		acct := ""
		for i, a := range args {
			if a == "-a" {
				acct = args[i+1]
			}
		}
		switch args[0] {
		case "add-generic-password":
			store[acct] = args[len(args)-1]
		case "find-generic-password":
			if v, ok := store[acct]; ok {
				return []byte(v + "\n"), nil
			}
			return nil, &exitErr{code: 44}
		case "delete-generic-password":
			delete(store, acct)
		}
		return nil, nil
	})
	if v, err := k.Get("openai"); err != nil || v != "" {
		t.Fatalf("missing key %q %v", v, err)
	}
	const secret = `sk-1"x\\y`
	if err := k.Set("openai", secret); err != nil {
		t.Fatal(err)
	}
	k2 := NewKeychain(k.Run)
	if v, _ := k2.Get("openai"); v != secret {
		t.Errorf("get %q", v)
	}
	// The key goes to `security -i` on stdin, never into argv (G1-07, G2-03).
	for _, c := range calls {
		if strings.Contains(strings.Join(c, " "), "sk-1") {
			t.Errorf("key in argv: %v", c)
		}
	}
	if strings.Join(calls[1], " ") != "/usr/bin/security -i" || len(inputs) != 1 ||
		!strings.HasPrefix(inputs[0], `add-generic-password -U -s "cz.strom.ai" -a "openai" -l "Strom AI (openai)" -w `) {
		t.Errorf("add %v %q", calls[1], inputs)
	}
	k2.Delete("openai")
	if v, _ := k2.Get("openai"); v != "" {
		t.Error("deleted key still cached")
	}
	// A save the Keychain did not store exactly is an error and leaves no key.
	bad := NewKeychain(func(ctx context.Context, stdin []byte, name string, args ...string) ([]byte, error) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case len(args) == 1 && args[0] == "-i":
			store["openai"] = "mangled"
		case args[0] == "find-generic-password":
			return []byte(store["openai"] + "\n"), nil
		case args[0] == "delete-generic-password":
			delete(store, "openai")
		}
		return nil, nil
	})
	if err := bad.Set("openai", "sk-2"); err == nil {
		t.Error("mismatching save accepted")
	}
	if _, ok := store["openai"]; ok {
		t.Error("wrong key left behind")
	}
}

func TestRoutingFallbackChain(t *testing.T) {
	s := newTestService(t)
	down := newFake(t, func(w http.ResponseWriter, r *http.Request, _ map[string]any, _ int) { w.WriteHeader(500) })
	compat := newFake(t, func(w http.ResponseWriter, r *http.Request, _ map[string]any, _ int) {
		writeJ(w, map[string]any{"choices": []map[string]any{{"message": map[string]any{"content": `{"summary":"compat"}`}}}})
	})
	mustSettings(t, s, `{"providers":{"ollama":{"baseURL":"`+down.URL+`"},"openai-compatible":{"enabled":true,"baseURL":"`+compat.URL+`","chatModel":"local-llm"}},
		"routing":{"extract":{"provider":"ollama","fallback":["apple","openai-compatible","lexical"]}}}`)
	out, meta, err := s.ChatJSON(context.Background(), ChatRequestSpec{Task: TaskExtract, Paths: []string{"/x/a.txt"}, User: "u", Schema: objSchema})
	if err != nil || meta.Provider != ProvOpenAICompat || meta.Model != "local-llm" || !strings.Contains(string(out), "compat") {
		t.Fatalf("fallback: %s %+v %v", out, meta, err)
	}
	if n := len(down.modelRequests()); n != 2 { // one retry on 500
		t.Errorf("ollama requests %d", n)
	}
	// default model of the primary comes from the tier
	if b := down.modelRequests()[0].Body; b["model"] != "qwen3.5:4b" {
		t.Errorf("tier model not used: %v", b["model"])
	}
	// whole chain fails → ErrNoModel
	mustSettings(t, s, `{"routing":{"extract":{"provider":"ollama","fallback":["lexical"]}}}`)
	_, _, err = s.ChatJSON(context.Background(), ChatRequestSpec{Task: TaskExtract, User: "u"})
	if !errors.Is(err, ErrNoModel) {
		t.Errorf("err %v", err)
	}
	// embed: chain reaches lexical → ErrBuiltin
	_, meta, err = s.Embed(context.Background(), []string{"/x/a"}, []string{"t"})
	if !errors.Is(err, ErrBuiltin) || meta.Provider != ProvLexical {
		t.Errorf("embed → %v %+v", err, meta)
	}
	// embed: anthropic unsupported → falls to ollama
	ol := ollamaFake(t)
	s.SetKey(ProvAnthropic, "k")
	mustSettings(t, s, `{"providers":{"ollama":{"baseURL":"`+ol.URL+`"},"anthropic":{"enabled":true}},"routing":{"embed":{"provider":"anthropic","fallback":["ollama"]}}}`)
	dir := t.TempDir()
	s.Privacy.Set(dir, LevelCloud)
	vecs, meta, err := s.Embed(context.Background(), []string{dir + "/a"}, []string{"t"})
	if err != nil || meta.Provider != ProvOllama || meta.Model != "qwen3-embedding:0.6b" || len(vecs) != 1 {
		t.Errorf("embed fallback %v %+v", err, meta)
	}
}

func TestMalformedJSONRetry(t *testing.T) {
	s := newTestService(t)
	f := ollamaFake(t, `this is not json`, `{"summary":"fixed"}`)
	mustSettings(t, s, `{"providers":{"ollama":{"baseURL":"`+f.URL+`"}}}`)
	out, _, err := s.ChatJSON(context.Background(), ChatRequestSpec{Task: TaskExtract, User: "u", Schema: objSchema})
	if err != nil || !strings.Contains(string(out), "fixed") {
		t.Fatalf("%s %v", out, err)
	}
	var chats []recorded
	for _, r := range f.requests() {
		if r.Path == "/api/chat" {
			chats = append(chats, r)
		}
	}
	if len(chats) != 2 || !strings.Contains(chats[1].Raw, "previous answer was rejected") {
		t.Fatalf("retry hint missing: %d", len(chats))
	}
	// schema-invalid twice → error, exactly 2 attempts
	f2 := ollamaFake(t, `{"summary":5}`)
	mustSettings(t, s, `{"providers":{"ollama":{"baseURL":"`+f2.URL+`"}},"routing":{"extract":{"fallback":[]}}}`)
	_, _, err = s.ChatJSON(context.Background(), ChatRequestSpec{Task: TaskExtract, User: "u", Schema: objSchema})
	if err == nil || !strings.Contains(err.Error(), "invalid answer") {
		t.Fatalf("err %v", err)
	}
	if n := len(f2.paths()); n != 2 {
		t.Errorf("attempts %d", n)
	}
	// log records both failures
	if es := s.Log.Read(LogFilter{Provider: ProvOllama}); len(es) < 3 || es[0].OK {
		t.Errorf("log %+v", es)
	}
}

func TestPrivacyEnforcement(t *testing.T) {
	s := newTestService(t)
	cloud := newFake(t, func(w http.ResponseWriter, r *http.Request, _ map[string]any, _ int) {
		writeJ(w, map[string]any{"content": []map[string]any{{"type": "tool_use", "input": map[string]any{"summary": "cloud"}}}})
	})
	local := ollamaFake(t, `{"summary":"local"}`)
	s.SetKey(ProvAnthropic, "k")
	mustSettings(t, s, `{"providers":{"anthropic":{"enabled":true,"baseURL":"`+cloud.URL+`"},"ollama":{"baseURL":"`+local.URL+`"}},
		"routing":{"extract":{"provider":"anthropic","fallback":["ollama"]},"embed":{"provider":"anthropic","fallback":["ollama"]}}}`)
	root := t.TempDir()
	pub, priv, off := filepath.Join(root, "pub"), filepath.Join(root, "priv"), filepath.Join(root, "pub", "secret")
	s.Privacy.Set(pub, LevelCloud)
	s.Privacy.Set(off, LevelOff)
	// inheritance
	if e := s.Privacy.Effective(filepath.Join(off, "deep", "x.txt")); e.Level != LevelOff || e.Source != off {
		t.Errorf("inherit %+v", e)
	}
	if e := s.Privacy.Effective(filepath.Join(priv, "x")); e.Level != LevelLocal || e.Source != "default" {
		t.Errorf("default %+v", e)
	}
	ask := func(paths ...string) (Meta, error) {
		_, m, err := s.ChatJSON(context.Background(), ChatRequestSpec{Task: TaskExtract, Paths: paths, User: "u", Schema: objSchema})
		return m, err
	}
	// local folder: never reaches the cloud fake
	m, err := ask(filepath.Join(priv, "a.txt"))
	if err != nil || m.Provider != ProvOllama {
		t.Fatalf("local → %+v %v", m, err)
	}
	// mixed: one local path makes the whole request local
	m, _ = ask(filepath.Join(pub, "a.txt"), filepath.Join(priv, "b.txt"))
	if m.Provider != ProvOllama {
		t.Errorf("mixed → %s", m.Provider)
	}
	s.Embed(context.Background(), []string{filepath.Join(priv, "a.txt")}, []string{"x"})
	if n := cloud.count.Load(); n != 0 {
		t.Fatalf("cloud fake got %d requests for local folders", n)
	}
	// cloud folder → cloud provider
	if m, err := ask(filepath.Join(pub, "a.txt")); err != nil || m.Provider != ProvAnthropic {
		t.Fatalf("cloud → %+v %v", m, err)
	}
	// off → nothing at all
	before := local.count.Load() + cloud.count.Load()
	if _, err := ask(filepath.Join(off, "a.txt")); !errors.Is(err, ErrNoModel) {
		t.Errorf("off → %v", err)
	}
	if _, _, err := s.Embed(context.Background(), []string{filepath.Join(off, "a.txt")}, []string{"x"}); !errors.Is(err, ErrPrivacy) {
		t.Errorf("off embed → %v", err)
	}
	if local.count.Load()+cloud.count.Load() != before {
		t.Error("request sent for an off folder")
	}
	// requests without paths use the level of "/"
	if m, _ := ask(); m.Provider != ProvOllama {
		t.Errorf("no paths → %s", m.Provider)
	}
	// openai-compatible on a remote host counts as cloud
	remote := newFake(t, func(w http.ResponseWriter, r *http.Request, _ map[string]any, _ int) {
		writeJ(w, map[string]any{"choices": []map[string]any{{"message": map[string]any{"content": `{"summary":"r"}`}}}})
	})
	remoteURL := strings.Replace(remote.URL, "127.0.0.1", "127.0.0.1.nip.io", 1) // not a loopback literal
	mustSettings(t, s, `{"providers":{"openai-compatible":{"enabled":true,"baseURL":"`+remoteURL+`","chatModel":"m"}},"routing":{"extract":{"provider":"openai-compatible","fallback":["ollama"]}}}`)
	if m, _ := ask(filepath.Join(priv, "a.txt")); m.Provider != ProvOllama || remote.count.Load() != 0 {
		t.Errorf("remote compat used for local folder: %s", m.Provider)
	}
	// persisted + inherit removes
	p2 := NewPrivacy(filepath.Join(s.Dir(), "privacy.json"))
	if p2.Level(filepath.Join(pub, "x")) != LevelCloud {
		t.Error("privacy not persisted")
	}
	s.Privacy.Set(pub, "inherit")
	if s.Privacy.Level(filepath.Join(pub, "x")) != LevelLocal {
		t.Error("inherit")
	}
	if err := s.Privacy.Set("rel/path", LevelOff); err == nil {
		t.Error("relative path accepted")
	}
	if err := s.Privacy.Set(pub, "public"); err == nil {
		t.Error("bad level accepted")
	}
}

func TestCloudBudget(t *testing.T) {
	s := newTestService(t)
	cloud := newFake(t, func(w http.ResponseWriter, r *http.Request, _ map[string]any, _ int) {
		writeJ(w, map[string]any{"content": []map[string]any{{"type": "tool_use", "input": map[string]any{"summary": "c"}}},
			"usage": map[string]any{"input_tokens": 60, "output_tokens": 50}})
	})
	s.SetKey(ProvAnthropic, "k")
	mustSettings(t, s, `{"cloudTokenBudget":100,"providers":{"anthropic":{"enabled":true,"baseURL":"`+cloud.URL+`"}},"routing":{"label":{"provider":"anthropic","fallback":[]}}}`)
	s.Privacy.Set("/", LevelCloud)
	if _, _, err := s.ChatJSON(context.Background(), ChatRequestSpec{Task: TaskLabel, User: "u", Schema: objSchema}); err != nil {
		t.Fatal(err)
	}
	if s.CloudUsage() != 110 {
		t.Errorf("usage %d", s.CloudUsage())
	}
	_, _, err := s.ChatJSON(context.Background(), ChatRequestSpec{Task: TaskLabel, User: "u", Schema: objSchema})
	if err == nil || !strings.Contains(err.Error(), "budget") || cloud.count.Load() != 1 {
		t.Errorf("budget not enforced: %v", err)
	}
}

func TestTransparencyLog(t *testing.T) {
	s := newTestService(t)
	f := ollamaFake(t, `{"summary":"x"}`)
	mustSettings(t, s, `{"providers":{"ollama":{"baseURL":"`+f.URL+`"}}}`)
	s.ChatJSON(context.Background(), ChatRequestSpec{Task: TaskExtract, Paths: []string{"/d/a.txt"}, System: "sys", User: "hello world", Schema: objSchema})
	s.Embed(context.Background(), []string{"/e/b.txt"}, []string{"abc"})
	es := s.Log.Read(LogFilter{})
	if len(es) != 2 || es[0].Task != TaskEmbed || es[1].Task != TaskExtract {
		t.Fatalf("entries %+v", es)
	}
	e := es[1]
	if e.Provider != ProvOllama || e.Model != "qwen3.5:4b" || e.Paths[0] != "/d/a.txt" || e.Bytes != len("sys")+len("hello world") ||
		e.TokensIn != 10 || e.TokensOut != 5 || !e.OK || e.Cloud {
		t.Errorf("entry %+v", e)
	}
	if got := s.Log.Read(LogFilter{Task: TaskEmbed}); len(got) != 1 {
		t.Error("task filter")
	}
	if got := s.Log.Read(LogFilter{Path: "/d"}); len(got) != 1 || got[0].Task != TaskExtract {
		t.Error("path filter")
	}
	data, _ := os.ReadFile(filepath.Join(s.Dir(), "ai-log.jsonl"))
	if strings.Contains(string(data), "hello world") {
		t.Error("prompt text logged")
	}
}

func TestLoadPolicy(t *testing.T) {
	s := newTestService(t)
	lp := &LoadPolicy{S: s}
	set := func(p PowerState) { s.power = staticPower(p) }
	set(PowerState{IdleSeconds: 120, BatteryPercent: -1})
	if !lp.MayRun(PriorityBacklog) {
		t.Error("power+idle")
	}
	set(PowerState{IdleSeconds: 5, BatteryPercent: -1})
	if lp.MayRun(PriorityBacklog) || !lp.MayRun(PriorityNew) {
		t.Error("power+busy")
	}
	set(PowerState{OnBattery: true, BatteryPercent: 80, IdleSeconds: 500})
	if lp.MayRun(PriorityBacklog) {
		t.Error("battery backlog")
	}
	if !lp.MayRun(PriorityNew) {
		t.Error("battery new #1")
	}
	if lp.MayRun(PriorityNew) {
		t.Error("battery rate limit")
	}
	time.Sleep(60 * time.Millisecond)
	if !lp.MayRun(PriorityNew) {
		t.Error("battery new after interval")
	}
	set(PowerState{OnBattery: true, BatteryPercent: 10})
	time.Sleep(60 * time.Millisecond)
	if lp.MayRun(PriorityNew) {
		t.Error("below threshold")
	}
	mustSettings(t, s, `{"loadPolicy":{"mode":"paused"}}`)
	set(PowerState{IdleSeconds: 999})
	if lp.MayRun(PriorityNew) {
		t.Error("paused")
	}
	mustSettings(t, s, `{"loadPolicy":{"mode":"always"}}`)
	set(PowerState{OnBattery: true, BatteryPercent: 1})
	if !lp.MayRun(PriorityMaintenance) {
		t.Error("always")
	}
	// Intel: nothing on battery
	mustSettings(t, s, `{"loadPolicy":{"mode":"power-idle"},"tier":"intel"}`)
	set(PowerState{OnBattery: true, BatteryPercent: 90})
	time.Sleep(60 * time.Millisecond)
	if lp.MayRun(PriorityNew) {
		t.Error("intel on battery")
	}
	st := ParsePower("Now drawing from 'Battery Power'\n -InternalBattery-0 (id=1)\t85%; discharging; 4:00 remaining present: true",
		`    |   "HIDIdleTime" = 75000000000`)
	if !st.OnBattery || st.BatteryPercent != 85 || st.IdleSeconds != 75 {
		t.Errorf("parse %+v", st)
	}
	st = ParsePower("Now drawing from 'AC Power'\n", "")
	if st.OnBattery || st.IdleSeconds != -1 {
		t.Errorf("parse ac %+v", st)
	}
}

func TestPullRegistry(t *testing.T) {
	s := newTestService(t)
	f := ollamaFake(t)
	mustSettings(t, s, `{"providers":{"ollama":{"baseURL":"`+f.URL+`"}}}`)
	var mu sync.Mutex
	var events []PullView
	s.SetEventSink(func(v any) {
		m := v.(map[string]any)
		if m["what"] == "pull" {
			mu.Lock()
			events = append(events, m["pull"].(PullView))
			mu.Unlock()
		}
	})
	pullEmitInterval = 0
	v, err := s.Pulls.Start("qwen3.5:4b")
	if err != nil || v.State != StateRunning {
		t.Fatal(v, err)
	}
	if _, err := s.Pulls.Start("bad name!"); err == nil {
		t.Error("bad name accepted")
	}
	done, ok := s.Pulls.Wait(v.ID, 5*time.Second)
	if !ok || done.State != StateDone || done.Percent != 100 || done.Total != 1000 {
		t.Fatalf("pull %+v", done)
	}
	mu.Lock()
	sawQuarter := false
	for _, e := range events {
		if e.Percent == 25 {
			sawQuarter = true
		}
	}
	last := events[len(events)-1]
	mu.Unlock()
	if !sawQuarter || last.State != StateDone {
		t.Errorf("events %+v", events)
	}
	if len(s.Pulls.List()) != 1 {
		t.Error("list")
	}
	// Ollama down → failed with a helpful message
	mustSettings(t, s, `{"providers":{"ollama":{"baseURL":"http://127.0.0.1:1"}}}`)
	v, _ = s.Pulls.Start("x:1b")
	done, _ = s.Pulls.Wait(v.ID, 5*time.Second)
	if done.State != StateFailed || !strings.Contains(done.Error, "Ollama") {
		t.Errorf("down %+v", done)
	}
	// cancel
	block := make(chan struct{})
	slow := newFake(t, func(w http.ResponseWriter, r *http.Request, _ map[string]any, _ int) {
		w.Write([]byte(`{"status":"pulling manifest"}` + "\n"))
		w.(http.Flusher).Flush()
		select {
		case <-block:
		case <-r.Context().Done():
		}
	})
	defer close(block)
	mustSettings(t, s, `{"providers":{"ollama":{"baseURL":"`+slow.URL+`"}}}`)
	v, _ = s.Pulls.Start("big:70b")
	if _, err := s.Pulls.Start("big:70b"); !errors.Is(err, ErrPullRunning) {
		t.Errorf("duplicate pull: %v", err)
	}
	time.Sleep(30 * time.Millisecond)
	c, _ := s.Pulls.Cancel(v.ID)
	if c.State != StateCancelled {
		t.Errorf("cancel %+v", c)
	}
}

func TestOverview(t *testing.T) {
	s := newTestService(t)
	f := ollamaFake(t)
	mustSettings(t, s, `{"providers":{"ollama":{"baseURL":"`+f.URL+`"}}}`)
	o := s.Overview(context.Background(), nil, true)
	if o.Ollama.State != "running" || o.Tier.ID != Tier16 {
		t.Fatalf("overview %+v", o)
	}
	if strings.Join(o.Missing, ",") != "gemma4:12b,qwen3-embedding:0.6b" {
		t.Errorf("missing %v", o.Missing)
	}
	if !o.Recommended[0].Installed || o.Recommended[0].ApproxBytes == 0 {
		t.Errorf("recommended %+v", o.Recommended)
	}
	if len(o.Providers) != len(AllProviders) || o.Providers[0].Provider != ProvOllama {
		t.Errorf("providers %+v", o.Providers)
	}
	if ch := o.Routing[TaskGarden]; ch[0].Model != "gemma4:12b" || ch[len(ch)-1].Provider != ProvLexical {
		t.Errorf("garden chain %+v", ch)
	}
	mustSettings(t, s, `{"providers":{"ollama":{"baseURL":"http://127.0.0.1:1"}}}`)
	if o := s.Overview(context.Background(), nil, true); o.Ollama.State != "missing" {
		t.Errorf("down → %+v", o.Ollama)
	}
	// cloud providers are not polled unless asked
	cloud := newFake(t, func(w http.ResponseWriter, r *http.Request, _ map[string]any, _ int) {
		writeJ(w, map[string]any{"data": []map[string]any{{"id": "claude-x"}}})
	})
	s.SetKey(ProvAnthropic, "k")
	mustSettings(t, s, `{"providers":{"anthropic":{"enabled":true,"baseURL":"`+cloud.URL+`"}}}`)
	s.Overview(context.Background(), nil, true)
	if cloud.count.Load() != 0 {
		t.Error("cloud polled")
	}
	o = s.Overview(context.Background(), []string{ProvAnthropic}, true)
	for _, p := range o.Providers {
		if p.Provider == ProvAnthropic && (len(p.Models) != 1 || !p.Configured) {
			t.Errorf("anthropic %+v", p)
		}
	}
}
