package fsapi

// Leave guard canary (leaveguard.go, DESIGN §23): a fixture home with a fake
// synced root (~/Library/CloudStorage/OneDrive-ExampleOrg) and a Local
// folder. Every write feature is run with a Local source: nothing may be
// created under the synced root without the confirmation, an agent is
// refused whatever it sends, and nothing is asked when nothing leaves.

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"strom/internal/finder"
	"strom/internal/mind"
)

const leaveLabel = "OneDrive – ExampleOrg"

type leaveFix struct {
	*fixture
	cloud string // the synced root
	team  string // a folder in it
	local string // ~/Documents/Local
}

func newLeaveFix(t *testing.T) *leaveFix {
	t.Helper()
	f := &leaveFix{fixture: newFixture(t)}
	f.cloud = filepath.Join(f.root, "Library", "CloudStorage", "OneDrive-ExampleOrg")
	f.team = filepath.Join(f.cloud, "Team")
	f.local = filepath.Join(f.root, "Documents", "Local")
	f.write("Library/CloudStorage/OneDrive-ExampleOrg/Team/readme.txt", "shared")
	f.write("Documents/Local/notes.txt", "private notes")
	return f
}

// call sends one request; hdr are extra headers (the confirmation, the
// agent mark).
func leaveCall(a *API, method, path string, body any, hdr map[string]string) (int, map[string]any) {
	var rd *bytes.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	} else {
		rd = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, rd)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	a.ServeHTTP(rec, req)
	var out map[string]any
	json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

var (
	leaveOK    = map[string]string{LeaveOKHeader: "1"}
	leaveAgent = map[string]string{LeaveOKHeader: "1", MCPClientHeader: MCPClientValue}
)

// tree lists everything under dir (relative, sorted).
func leaveTree(t *testing.T, dir string) string {
	t.Helper()
	var out []string
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && p != dir {
			rel, _ := filepath.Rel(dir, p)
			out = append(out, rel)
		}
		return nil
	})
	sort.Strings(out)
	return strings.Join(out, "\n")
}

func leaveOf(out map[string]any) map[string]any {
	l, _ := out["leave"].(map[string]any)
	return l
}

// wantAsk checks a refusal: 409, code leaves_mac, the provider's label.
func wantAsk(t *testing.T, what string, code int, out map[string]any) {
	t.Helper()
	l := leaveOf(out)
	if code != http.StatusConflict || out["code"] != CodeLeavesMac || l == nil || l["label"] != leaveLabel || l["kind"] != storageSynced {
		t.Errorf("%s: want 409 leaves_mac for %s, got %d %v", what, leaveLabel, code, out)
	}
}

func (f *leaveFix) waitJobs() {
	f.t.Helper()
	leaveWaitJobs(f.t, f.api)
}

func leaveWaitJobs(t *testing.T, a *API) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for len(a.jobs().unfinished()) > 0 {
		if time.Now().After(deadline) {
			t.Fatal("jobs did not finish")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// TestLeaveCanaryEveryWriteFeature: with a Local source, no feature creates
// anything under the synced root unless the request carries the owner's
// confirmation; an agent is refused even when it sends that header.
func TestLeaveCanaryEveryWriteFeature(t *testing.T) {
	f := newLeaveFix(t)
	src := func(name string) string { return f.write("Documents/Local/"+name, "private "+name) }
	// a local archive to extract
	zipSrc := src("zipme.txt")
	if c, out := leaveCall(f.api, "POST", "/api/compress", map[string]any{"sources": []string{zipSrc}, "dest": f.local, "name": "pack.zip"}, nil); c != 200 {
		t.Fatalf("local compress asked or failed: %d %v", c, out)
	}
	arch := filepath.Join(f.local, "pack.zip")
	f.write("Documents/Local/SyncMe/a.txt", "sync a")
	syncRight := f.mkdir("Library/CloudStorage/OneDrive-ExampleOrg/Team/SyncMe")

	cases := []struct {
		name, path string
		body       any
	}{
		{"copy", "/api/copy", map[string]any{"sources": []string{src("copy.txt")}, "dest": f.team}},
		{"move", "/api/move", map[string]any{"sources": []string{src("move.txt")}, "dest": f.team}},
		{"job copy (paste, drag and drop)", "/api/jobs", map[string]any{"kind": "copy", "sources": []string{src("jcopy.txt")}, "dest": f.team}},
		{"job move (drag and drop)", "/api/jobs", map[string]any{"kind": "move", "sources": []string{src("jmove.txt")}, "dest": f.team}},
		{"job compress", "/api/jobs", map[string]any{"kind": "compress", "sources": []string{src("jzip.txt")}, "dest": f.team}},
		{"job extract", "/api/jobs", map[string]any{"kind": "extract", "archive": arch, "dest": f.team}},
		{"compress", "/api/compress", map[string]any{"sources": []string{src("zip.txt")}, "dest": f.team, "name": "local.zip"}},
		{"extract", "/api/extract", map[string]any{"archive": arch, "dest": f.team, "mode": "here"}},
		{"copy out of a local archive", "/api/copy", map[string]any{"sources": []string{arch + "!/zipme.txt"}, "dest": f.cloud}},
		{"collect copies", "/api/organize/collect", map[string]any{"paths": []string{src("col1.txt")}, "dest": f.team, "folder": "Collected", "mode": "copy"}},
		{"collect by moving", "/api/organize/collect", map[string]any{"paths": []string{src("col2.txt")}, "dest": f.team, "mode": "move"}},
		{"collect aliases", "/api/organize/collect", map[string]any{"paths": []string{src("col3.txt")}, "dest": f.team, "mode": "link"}},
		{"sync", "/api/sync/run", map[string]any{"left": filepath.Join(f.local, "SyncMe"), "right": syncRight, "items": []map[string]any{{"rel": "a.txt", "op": "copy-right"}}}},
	}
	for _, c := range cases {
		before := leaveTree(t, f.cloud)
		code, out := leaveCall(f.api, "POST", c.path, c.body, nil)
		wantAsk(t, c.name, code, out)
		if n, _ := leaveOf(out)["items"].(float64); n != 1 {
			t.Errorf("%s: items = %v, want 1", c.name, leaveOf(out)["items"])
		}
		// an agent can't confirm, whatever header it sends
		if code, out := leaveCall(f.api, "POST", c.path, c.body, leaveAgent); code != http.StatusForbidden {
			t.Errorf("%s: agent with the confirmation header got %d %v, want 403", c.name, code, out)
		}
		f.waitJobs()
		if after := leaveTree(t, f.cloud); after != before {
			t.Errorf("%s: something was created under the synced root without the confirmation:\n%s", c.name, after)
		}
		if strings.Contains(leaveTree(t, f.local), ".strom") {
			t.Errorf("%s: a staging file was left", c.name)
		}
	}
	// the dry run of Collect says so and creates nothing
	before := leaveTree(t, f.cloud)
	if code, out := leaveCall(f.api, "POST", "/api/organize/collect", map[string]any{"paths": []string{src("dry.txt")}, "dest": f.team, "dryRun": true}, nil); code != 200 || leaveOf(out) == nil || out["leaveAllowed"] != false {
		t.Errorf("collect preview does not say that the items leave: %d %v", code, out)
	}
	if leaveTree(t, f.cloud) != before {
		t.Error("a preview wrote into the synced root")
	}
	// with the owner's confirmation each one runs
	for _, c := range cases {
		before := leaveTree(t, f.cloud)
		code, out := leaveCall(f.api, "POST", c.path, c.body, leaveOK)
		if code != 200 && code != 202 {
			t.Errorf("%s: confirmed request failed: %d %v", c.name, code, out)
			continue
		}
		f.waitJobs()
		if leaveTree(t, f.cloud) == before {
			t.Errorf("%s: confirmed, but nothing arrived", c.name)
		}
	}
}

// Nothing is asked when nothing leaves this Mac (no false positives).
func TestLeaveNoFalsePositives(t *testing.T) {
	f := newLeaveFix(t)
	vols := withStorageVolumes(t, f.fixture, map[string]string{"Example USB": storageExternal})
	inCloud := f.write("Library/CloudStorage/OneDrive-ExampleOrg/Team/plan.txt", "x")
	other := f.mkdir("Library/CloudStorage/OneDrive-ExampleOrg/Archive")
	localDest := f.mkdir("Documents/Elsewhere")
	ok := func(what string, code int, out map[string]any) {
		t.Helper()
		if code != 200 && code != 202 {
			t.Errorf("%s: asked or failed: %d %v", what, code, out)
		}
		f.waitJobs()
	}
	post := func(path string, body any) (int, map[string]any) { return leaveCall(f.api, "POST", path, body, nil) }
	c, out := post("/api/jobs", map[string]any{"kind": "move", "sources": []string{inCloud}, "dest": other})
	ok("move within one synced root", c, out)
	c, out = post("/api/jobs", map[string]any{"kind": "copy", "sources": []string{filepath.Join(other, "plan.txt")}, "dest": f.team})
	ok("copy within one synced root", c, out)
	c, out = post("/api/jobs", map[string]any{"kind": "copy", "sources": []string{filepath.Join(f.local, "notes.txt")}, "dest": localDest})
	ok("local to local", c, out)
	c, out = post("/api/jobs", map[string]any{"kind": "copy", "sources": []string{filepath.Join(f.team, "readme.txt")}, "dest": localDest})
	ok("synced to local (a download, nothing leaves)", c, out)
	c, out = post("/api/copy", map[string]any{"sources": []string{filepath.Join(f.local, "notes.txt")}, "dest": filepath.Join(vols, "Example USB")})
	ok("onto another local disk", c, out)
	c, out = post("/api/organize/collect", map[string]any{"paths": []string{filepath.Join(f.local, "notes.txt")}, "dest": localDest, "folder": "Aliases", "mode": "link"})
	ok("aliases of local files in a local place", c, out)
	c, out = post("/api/mkdir", map[string]any{"path": f.team, "name": "New folder"})
	ok("a new empty folder in a synced folder", c, out)
	c, out = post("/api/rename", map[string]any{"path": filepath.Join(f.team, "readme.txt"), "newName": "read me.txt"})
	ok("rename in place", c, out)
	c, out = post("/api/pins", map[string]any{"pins": []map[string]any{{"name": "Team", "path": f.team}}})
	ok("pinning a synced folder", c, out)
	// the check the UI can ask without writing: same answers
	c, out = post("/api/leave/check", map[string]any{"sources": []string{filepath.Join(other, "plan.txt")}, "dest": f.team})
	if c != 200 || out["leave"] != nil {
		t.Errorf("check within one provider: %d %v", c, out)
	}
	c, out = post("/api/leave/check", map[string]any{"sources": []string{filepath.Join(f.local, "notes.txt")}, "dest": f.team})
	if c != 200 || leaveOf(out) == nil {
		t.Errorf("check local → synced: %d %v", c, out)
	}
}

// From another provider, and onto a network share, Strom asks too.
func TestLeaveOtherProviderAndShare(t *testing.T) {
	f := newLeaveFix(t)
	vols := withStorageVolumes(t, f.fixture, map[string]string{"Example Share": storageNetwork})
	gd := f.write("Library/CloudStorage/GoogleDrive-alice@example.com/sheet.txt", "x")
	code, out := leaveCall(f.api, "POST", "/api/copy", map[string]any{"sources": []string{gd}, "dest": f.team}, nil)
	wantAsk(t, "another provider → OneDrive", code, out)
	share := filepath.Join(vols, "Example Share")
	code, out = leaveCall(f.api, "POST", "/api/copy", map[string]any{"sources": []string{filepath.Join(f.local, "notes.txt")}, "dest": share}, nil)
	if l := leaveOf(out); code != 409 || l == nil || l["kind"] != storageNetwork || l["label"] != "Example Share" {
		t.Errorf("local → share: %d %v", code, out)
	}
	if des, _ := os.ReadDir(share); len(des) != 0 {
		t.Errorf("written onto the share without asking: %v", des)
	}
	// a link to a synced folder (~/OneDrive) is the synced folder
	link := filepath.Join(f.root, "OneDrive")
	if err := os.Symlink(f.cloud, link); err != nil {
		t.Skip(err)
	}
	code, out = leaveCall(f.api, "POST", "/api/copy", map[string]any{"sources": []string{filepath.Join(f.local, "notes.txt")}, "dest": filepath.Join(link, "Team")}, nil)
	wantAsk(t, "through an alias of the synced folder", code, out)
}

// "Don't ask again for this destination": stored per folder in the data
// folder, revocable, never part of a configuration export, and not something
// an agent can set.
func TestLeaveAllowList(t *testing.T) {
	f := newLeaveFix(t)
	body := func(n string) map[string]any {
		return map[string]any{"sources": []string{f.write("Documents/Local/"+n, n)}, "dest": f.team}
	}
	if c, out := leaveCall(f.api, "POST", "/api/leave", map[string]any{"allow": f.team}, map[string]string{MCPClientHeader: MCPClientValue}); c != 403 {
		t.Fatalf("an agent allowed a destination: %d %v", c, out)
	}
	if c, _ := leaveCall(f.api, "POST", "/api/copy", body("a.txt"), nil); c != 409 {
		t.Fatalf("not asked: %d", c)
	}
	if c, out := leaveCall(f.api, "POST", "/api/leave", map[string]any{"allow": f.local}, nil); c != 400 {
		t.Errorf("a local folder was put on the list: %d %v", c, out)
	}
	c, out := leaveCall(f.api, "POST", "/api/leave", map[string]any{"allow": f.team}, nil)
	if list, _ := out["allowed"].([]any); c != 200 || len(list) != 1 || list[0].(map[string]any)["label"] != leaveLabel {
		t.Fatalf("allow: %d %v", c, out)
	}
	if c, out := leaveCall(f.api, "POST", "/api/copy", body("b.txt"), nil); c != 200 {
		t.Errorf("allowed destination still asks: %d %v", c, out)
	}
	sub := f.mkdir("Library/CloudStorage/OneDrive-ExampleOrg/Team/Sub")
	if c, _ := leaveCall(f.api, "POST", "/api/copy", map[string]any{"sources": []string{filepath.Join(f.local, "a.txt")}, "dest": sub}, nil); c != 200 {
		t.Errorf("a folder inside an allowed one asks: %d", c)
	}
	if c, _ := leaveCall(f.api, "POST", "/api/copy", map[string]any{"sources": []string{filepath.Join(f.local, "a.txt")}, "dest": f.cloud}, nil); c != 409 {
		t.Errorf("the folder above an allowed one does not ask: %d", c)
	}
	// stored in the data folder, 0600, and not exported
	fi, err := os.Stat(f.api.leaveFile())
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("allow-list file: %v %v", fi, err)
	}
	rec := httptest.NewRecorder()
	f.api.ServeHTTP(rec, httptest.NewRequest("GET", "/api/config/export?privacy=1", nil))
	if rec.Code != 200 || strings.Contains(rec.Body.String(), "OneDrive-ExampleOrg") {
		t.Errorf("the allow-list is part of the configuration export: %d", rec.Code)
	}
	// a new engine on the same data folder reads it; revoking asks again
	if c, out := leaveCall(f.api, "POST", "/api/leave", map[string]any{"revoke": f.team}, nil); c != 200 || len(out["allowed"].([]any)) != 0 {
		t.Fatalf("revoke: %d %v", c, out)
	}
	if c, _ := leaveCall(f.api, "POST", "/api/copy", body("c.txt"), nil); c != 409 {
		t.Errorf("revoked destination does not ask: %d", c)
	}
}

// The confirmation counts only from the window or the shell: never from the
// client token (CLI, MCP) or an agent request.
func TestLeaveWhoCanConfirm(t *testing.T) {
	mk := func(cred Credential, agent bool) *http.Request {
		r := httptest.NewRequest("POST", "/api/copy", nil)
		r.Header.Set(LeaveOKHeader, "1")
		if agent {
			r.Header.Set(MCPClientHeader, MCPClientValue)
		}
		if cred != CredNone {
			r = withCredential(r, &Credentials{}, cred)
		}
		return r
	}
	for _, c := range []struct {
		cred  Credential
		agent bool
		want  bool
	}{{CredUI, false, true}, {CredShell, false, true}, {CredClient, false, false}, {CredUI, true, false}, {CredClient, true, false}} {
		if got := leaveConfirmed(mk(c.cred, c.agent)); got != c.want {
			t.Errorf("credential %v agent %v: confirmed = %v, want %v", c.cred, c.agent, got, c.want)
		}
	}
}

// Folder rules run unattended: saving an enabled rule whose destination is
// synced asks (and allowing is remembered); a rule whose destination is not
// allowed does nothing and says why, in the dry run and in the log.
func TestLeaveRules(t *testing.T) {
	f := newRulesFix(t)
	cloud := filepath.Join(f.root, "Library", "CloudStorage", "OneDrive-ExampleOrg")
	f.write("Library/CloudStorage/OneDrive-ExampleOrg/Scans/keep.txt", "x")
	f.write("Documents/Local/scan1.pdf", "private scan")
	rule := map[string]any{"id": "r1", "name": "Scans to OneDrive", "enabled": true, "folder": filepath.Join(f.root, "Documents", "Local"), "match": "all", "applyTo": "all",
		"conditions": []map[string]any{{"field": "ext", "op": "is", "value": "pdf"}},
		"actions":    []map[string]any{{"type": "copy", "to": filepath.Join(cloud, "Scans", "{YYYY}")}}}
	save := map[string]any{"rules": []any{rule}}
	code, out := leaveCall(f.api, "POST", "/api/rules", save, nil)
	wantAsk(t, "saving the rule", code, out)
	if l := leaveOf(out); l == nil || l["what"] != leaveRule || l["dest"] != filepath.Join(cloud, "Scans") {
		t.Errorf("rule refusal names %v", l)
	}
	if got := f.api.rulesEngine().snapshot(); len(got) != 0 {
		t.Fatalf("the rule was saved without the permission: %+v", got)
	}
	if c, _ := leaveCall(f.api, "POST", "/api/rules", save, leaveAgent); c != 403 {
		t.Errorf("agent saved the rule: %d", c)
	}
	// a disabled rule can be kept without asking
	off := map[string]any{}
	for k, v := range rule {
		off[k] = v
	}
	off["enabled"] = false
	if c, out := leaveCall(f.api, "POST", "/api/rules", map[string]any{"rules": []any{off}}, nil); c != 200 {
		t.Fatalf("disabled rule: %d %v", c, out)
	}
	// the dry run shows that nothing would be done, and why
	var test struct {
		Matches []RuleMatch `json:"matches"`
	}
	if c := f.do("POST", "/api/rules/test", map[string]any{"rule": rule}, &test); c != 200 || len(test.Matches) != 1 ||
		!strings.Contains(test.Matches[0].Actions[0].Error, "synced with "+leaveLabel) {
		t.Fatalf("dry run: %d %+v", c, test)
	}
	// a rule that got onto disk without the permission (an older version,
	// an import) does not run into the synced folder
	r := Rule{ID: "r1", Name: "Scans to OneDrive", Enabled: true, Folder: filepath.Join(f.root, "Documents", "Local"), Match: "all", ApplyTo: "all",
		Conditions: []RuleCondition{{Field: "ext", Op: "is", Value: "pdf"}}, Actions: []RuleAction{{Type: "copy", To: filepath.Join(cloud, "Scans")}}}
	res := f.api.rulesEngine().runRule(r, runManual)
	if len(res.results) != 1 || !strings.Contains(res.results[0].Error, "allow this destination") {
		t.Fatalf("unattended run: %+v", res.results)
	}
	if f.exists("Library/CloudStorage/OneDrive-ExampleOrg/Scans/scan1.pdf") {
		t.Fatal("the rule copied into the synced folder without the permission")
	}
	// the owner's confirmation saves the rule and allows the destination
	if c, out := leaveCall(f.api, "POST", "/api/rules", save, leaveOK); c != 200 {
		t.Fatalf("confirmed save: %d %v", c, out)
	}
	if !f.api.leaveAllowed(filepath.Join(cloud, "Scans", "2026")) {
		t.Fatal("the rule's destination was not put on the allow-list")
	}
	res = f.api.rulesEngine().runRule(r, runManual)
	if len(res.results) != 1 || res.results[0].Error != "" || !f.exists("Library/CloudStorage/OneDrive-ExampleOrg/Scans/scan1.pdf") {
		t.Fatalf("allowed rule did not run: %+v", res.results)
	}
}

// Tags written by Tidy onto files in a synced folder travel with them: the
// plan says so and applying asks.
func TestLeaveTidyTags(t *testing.T) {
	f := newLeaveFix(t)
	withTopics(t, nil)
	tidyInCloud(t, f.api, true) // off for cloud folders by default (TestTidyCloudOffByDefault)
	for _, n := range []string{"a.pdf", "b.pdf", "c.jpg", "d.png"} {
		f.write("Library/CloudStorage/OneDrive-ExampleOrg/Team/"+n, n)
		f.write("Documents/Loose/"+n, n)
	}
	plan := f.tagPlan(f.team, "auto", "tags")
	if plan.Leave == nil || plan.Leave.What != leaveTags || plan.Leave.Label != leaveLabel || plan.Leave.Items < 2 || plan.LeaveAllowed {
		t.Fatalf("the tag plan of a synced folder does not say that tags leave: %+v", plan.Leave)
	}
	if !strings.Contains(plan.LeaveText, "tags") {
		t.Errorf("text %q", plan.LeaveText)
	}
	if p := f.tagPlan(filepath.Join(f.root, "Documents", "Loose"), "auto", "tags"); p.Leave != nil {
		t.Fatalf("a local folder's tag plan warns: %+v", p.Leave)
	}
	tags := []map[string]any{{"source": filepath.Join(f.team, "a.pdf"), "tags": []map[string]any{{"name": "PDFs"}}}}
	code, out := leaveCall(f.api, "POST", "/api/organize/tidy/apply", map[string]any{"path": f.team, "tags": tags}, nil)
	wantAsk(t, "tidy tags", code, out)
	if leaveOf(out)["what"] != leaveTags {
		t.Errorf("what = %v", leaveOf(out)["what"])
	}
}

// Strom Mind: linking files to a topic (what a drop onto a semantic group
// would do) changes the graph only and never asks; a context pack written
// into a synced pack folder asks, agents are refused, and "keep packs on
// this Mac" moves the pack folder into Strom's own data folder.
func TestLeaveMindLinkAndPacks(t *testing.T) {
	f := newMindFix(t)
	cloud := filepath.Join(f.root, "Library", "CloudStorage", "OneDrive-ExampleOrg")
	f.write("Library/CloudStorage/OneDrive-ExampleOrg/keep.txt", "x")
	work := filepath.Join(f.root, "Documents", "Work")
	kick := filepath.Join(work, "PYCH-12 Kickoff.txt")

	// a link in the graph: nothing is written to disk, nothing is asked
	before := leaveTree(t, cloud)
	code, out := leaveCall(f.api, "POST", "/api/mind/link", map[string]any{"from": kick, "entity": map[string]any{"name": "Project Alpha", "type": "project"}}, nil)
	if code == http.StatusConflict && out["code"] == CodeLeavesMac {
		t.Fatalf("linking a file to a topic asked: %v", out)
	}
	if leaveTree(t, cloud) != before {
		t.Fatal("linking wrote into the synced root")
	}

	// the pack folder inside a synced folder
	packs := filepath.Join(cloud, "Strom Context Packs")
	if c, out := leaveCall(f.api, "POST", "/api/mind/roots", map[string]any{"packDir": packs}, nil); c != 200 {
		t.Fatalf("set packDir: %d %v", c, out)
	}
	body := map[string]any{"paths": []string{kick}, "name": "Canary pack", "mode": "copies"}
	code, out = leaveCall(f.api, "POST", "/api/mind/pack", body, nil)
	wantAsk(t, "pack", code, out)
	if out["localDir"] != f.api.LocalPacksDir() || leaveOf(out)["what"] != leavePack {
		t.Errorf("the refusal does not offer the local pack folder: %v", out)
	}
	if c, out := leaveCall(f.api, "POST", "/api/mind/pack", map[string]any{"paths": []string{kick}, "name": "Agent pack"}, leaveAgent); c != 403 {
		t.Errorf("agent pack into a synced pack folder: %d %v", c, out)
	}
	if leaveTree(t, cloud) != before {
		t.Fatalf("a pack was written into the synced folder without the confirmation:\n%s", leaveTree(t, cloud))
	}
	// "Copy as Context" writes nothing and never asks
	dry := map[string]any{"paths": []string{kick}, "dryRun": true}
	if c, out := leaveCall(f.api, "POST", "/api/mind/pack", dry, nil); c != 200 {
		t.Errorf("dry pack: %d %v", c, out)
	}
	// keep packs on this Mac
	code, out = leaveCall(f.api, "POST", "/api/mind/pack", body, map[string]string{LeaveLocalHeader: "1"})
	if p, _ := out["path"].(string); code != 200 || !strings.HasPrefix(p, f.api.LocalPacksDir()) {
		t.Fatalf("local pack: %d %v", code, out)
	}
	if f.m.PackDirNow() != f.api.LocalPacksDir() || leaveTree(t, cloud) != before {
		t.Fatalf("pack folder now %s", f.m.PackDirNow())
	}
	if c, out := leaveCall(f.api, "POST", "/api/mind/pack", body, nil); c != 200 {
		t.Errorf("a local pack folder asks: %d %v", c, out)
	}
}

// Filing proposals: accepting one that moves local files into a synced
// folder asks the owner; an agent can't get such a proposal into the inbox.
func TestLeavePlaceProposals(t *testing.T) {
	f := newMindFix(t)
	cloud := filepath.Join(f.root, "Library", "CloudStorage", "OneDrive-ExampleOrg")
	f.write("Library/CloudStorage/OneDrive-ExampleOrg/Clients/keep.txt", "x")
	dest := filepath.Join(cloud, "Clients")
	kick := filepath.Join(f.root, "Documents", "Work", "PYCH-12 Kickoff.txt")
	// the owner watches the synced folder too (proposals file only into watched roots)
	roots := append(append([]string(nil), f.m.Roots()...), cloud)
	if c, out := leaveCall(f.api, "POST", "/api/mind/roots", map[string]any{"roots": roots}, nil); c != 200 {
		t.Fatalf("roots: %d %v", c, out)
	}
	added, err := f.m.AddProposals([]mind.Proposal{{Kind: mind.PropPlace, Targets: []string{kick}, Dest: dest, Confidence: 0.9}}, "test")
	if err != nil || len(added) != 1 {
		t.Fatalf("add proposal: %v %+v", err, added)
	}
	before := leaveTree(t, cloud)
	code, out := leaveCall(f.api, "POST", "/api/mind/proposals/"+added[0].ID+"/accept", nil, nil)
	wantAsk(t, "accepting a place proposal", code, out)
	if leaveTree(t, cloud) != before || !f.exists("Documents/Work/PYCH-12 Kickoff.txt") {
		t.Fatal("the file was moved into the synced folder without the confirmation")
	}
	if p, _ := f.m.GetProposal(added[0].ID); p.Status != mind.StatusOpen {
		t.Fatalf("the proposal is no longer open: %s", p.Status)
	}
	// an agent: refused, nothing queued
	open := len(f.m.Proposals("open", 0))
	c, _ := leaveCall(f.api, "POST", "/api/mind/proposals", map[string]any{"proposals": []map[string]any{{"kind": "place", "targets": []string{kick}, "dest": dest}}}, leaveAgent)
	if c < 400 || len(f.m.Proposals("open", 0)) != open {
		t.Errorf("an agent queued a move into a synced folder: %d", c)
	}
	if code, out := leaveCall(f.api, "POST", "/api/mind/proposals/"+added[0].ID+"/accept", nil, leaveOK); code != 200 {
		t.Fatalf("confirmed accept: %d %v", code, out)
	}
	if !f.exists("Library/CloudStorage/OneDrive-ExampleOrg/Clients/PYCH-12 Kickoff.txt") {
		t.Fatal("confirmed, but not moved")
	}
}

// Exports (diagnostics, Health report, configuration) go to ~/Downloads.
// When that folder is synced Strom asks and offers a folder of its own.
func TestLeaveExports(t *testing.T) {
	base := t.TempDir()
	home, cfg := filepath.Join(base, "home"), filepath.Join(base, "cfg")
	cloud := filepath.Join(home, "Library", "CloudStorage", "OneDrive-ExampleOrg")
	if err := os.MkdirAll(filepath.Join(cloud, "Downloads"), 0o755); err != nil {
		t.Fatal(err)
	}
	// a provider's folder backup: ~/Downloads lives in the synced folder
	if err := os.Symlink(filepath.Join(cloud, "Downloads"), filepath.Join(home, "Downloads")); err != nil {
		t.Skip(err)
	}
	a := New(Options{Home: home, ConfigDir: cfg})
	t.Cleanup(a.Close)
	old := exportToDownloads
	exportToDownloads = func(*API) bool { return true }
	t.Cleanup(func() { exportToDownloads = old })
	for _, c := range []struct {
		name, path string
		body       any
	}{
		{"configuration with privacy levels", "/api/config/export", map[string]any{"privacy": true}},
		{"health report", "/api/health/report/save", map[string]any{}},
		{"diagnostics", "/api/diagnostics/export", map[string]any{}},
	} {
		code, out := leaveCall(a, "POST", c.path, c.body, nil)
		wantAsk(t, c.name, code, out)
		local, _ := out["localDir"].(string)
		if local == "" || leaveOf(out)["what"] != leaveExport {
			t.Errorf("%s: no local folder offered: %v", c.name, out)
		}
		if code, _ := leaveCall(a, "POST", c.path, c.body, leaveAgent); code != 403 {
			t.Errorf("%s: agent got %d", c.name, code)
		}
		if tree := leaveTree(t, cloud); tree != "Downloads" {
			t.Fatalf("%s: written into the synced Downloads without asking:\n%s", c.name, tree)
		}
		code, out = leaveCall(a, "POST", c.path, c.body, map[string]string{LeaveLocalHeader: "1"})
		p, _ := out["path"].(string)
		if code != 200 || !strings.HasPrefix(p, local) || leaveTree(t, cloud) != "Downloads" {
			t.Errorf("%s: save on this Mac: %d %v", c.name, code, out)
		}
	}
	// "save there anyway" does
	if code, out := leaveCall(a, "POST", "/api/health/report/save", map[string]any{}, leaveOK); code != 200 || leaveTree(t, cloud) == "Downloads" {
		t.Errorf("confirmed export: %d %v", code, out)
	}
}

// A destination that does not exist yet (a rule's dated folder) is judged by
// the nearest folder above it.
func TestLeaveStoredNotExisting(t *testing.T) {
	f := newLeaveFix(t)
	c := f.api.newStorageClassifier()
	if k, l := leaveStored(c, filepath.Join(f.team, "not", "yet", "there")); k != storageSynced || l != leaveLabel {
		t.Errorf("a folder to be created in a synced folder: %q %q", k, l)
	}
	if k, _ := leaveStored(c, filepath.Join(f.local, "not", "yet")); k != "" {
		t.Errorf("a local folder to be created: %q", k)
	}
	if got := f.api.ruleLeaveDest(filepath.Join(f.team, "{YYYY}-{MM}", "x")); got != f.team {
		t.Errorf("fixed part of a rule destination: %s", got)
	}
}

// leaveTagNames reads the tag names of p (sorted by Finder's order).
func leaveTagNames(t *testing.T, p string) string {
	t.Helper()
	tags, err := finder.ReadTags(p)
	if err != nil {
		t.Fatalf("read tags of %s: %v", p, err)
	}
	var out []string
	for _, tg := range tags {
		out = append(out, tg.Name+"/"+tg.Color)
	}
	return strings.Join(out, ",")
}

// Tags set by hand (the context menu's Tags submenu for one item or a
// selection, the Shortcuts action Add Tags: both POST /api/tags/set, the only
// route that writes tags by hand) on files that are synced: the tag name goes with the file, so adding or
// recolouring a tag asks. Removing a tag sends nothing new and never asks.
func TestLeaveTagsByHand(t *testing.T) {
	f := newLeaveFix(t)
	requireXattrs(t, f.root)
	f.api.finderState()
	a := f.write("Library/CloudStorage/OneDrive-ExampleOrg/Team/a.txt", "a")
	b := f.write("Library/CloudStorage/OneDrive-ExampleOrg/Team/b.txt", "b")
	local := filepath.Join(f.local, "notes.txt")
	alpha := []map[string]any{{"name": "Project Alpha", "color": "blue"}}
	set := func(paths []string, add any, remove []string, hdr map[string]string) (int, map[string]any) {
		body := map[string]any{"paths": paths}
		if add != nil {
			body["add"] = add
		}
		if remove != nil {
			body["remove"] = remove
		}
		return leaveCall(f.api, "POST", "/api/tags/set", body, hdr)
	}
	// local files never ask
	if c, out := set([]string{local}, []map[string]any{{"name": "Private", "color": "red"}}, nil, nil); c != 200 || out["errors"] != nil {
		t.Fatalf("tagging a local file asked or failed: %d %v", c, out)
	}
	// a mixed selection asks once, names the synced files only, writes nothing
	mixed := []string{local, a, b}
	code, out := set(mixed, alpha, nil, nil)
	wantAsk(t, "tags by hand", code, out)
	l := leaveOf(out)
	if l["what"] != leaveTags || l["items"] != float64(2) || l["of"] != float64(3) || l["dest"] != f.team {
		t.Errorf("refusal names %v", l)
	}
	if got := leaveTagNames(t, a) + leaveTagNames(t, b); got != "" {
		t.Fatalf("tags were written onto synced files without the confirmation: %s", got)
	}
	if got := leaveTagNames(t, local); got != "Private/red" {
		t.Fatalf("a refused request changed the local file: %s", got)
	}
	// an agent can't confirm
	if c, out := set(mixed, alpha, nil, leaveAgent); c != http.StatusForbidden {
		t.Errorf("agent: %d %v", c, out)
	}
	if got := leaveTagNames(t, a); got != "" {
		t.Fatalf("an agent tagged a synced file: %s", got)
	}
	// confirmed: done
	if c, out := set(mixed, alpha, nil, leaveOK); c != 200 || out["errors"] != nil {
		t.Fatalf("confirmed: %d %v", c, out)
	}
	if leaveTagNames(t, a) != "Project Alpha/blue" || leaveTagNames(t, b) != "Project Alpha/blue" {
		t.Fatalf("confirmed, but not tagged: %q %q", leaveTagNames(t, a), leaveTagNames(t, b))
	}
	// files that carry exactly that tag already don't count
	if c, out := set(mixed, alpha, nil, nil); c != 200 {
		t.Errorf("a tag the files have already asked: %d %v", c, out)
	}
	// one file is new: asks for that one only
	c2 := f.write("Library/CloudStorage/OneDrive-ExampleOrg/Team/c.txt", "c")
	code, out = set([]string{a, b, c2}, alpha, nil, nil)
	wantAsk(t, "one new file", code, out)
	if leaveOf(out)["items"] != float64(1) {
		t.Errorf("items = %v, want 1", leaveOf(out)["items"])
	}
	// another colour is a change: asks
	code, out = set([]string{a}, []map[string]any{{"name": "Project Alpha", "color": "green"}}, nil, nil)
	wantAsk(t, "recolour", code, out)
	// removing sends nothing new
	if c, out := set([]string{a}, nil, []string{"Project Alpha"}, nil); c != 200 || leaveTagNames(t, a) != "" {
		t.Errorf("removing a tag asked or failed: %d %v", c, out)
	}
	// "Don't ask again for this folder"
	if c, _ := leaveCall(f.api, "POST", "/api/leave", map[string]any{"allow": f.team}, nil); c != 200 {
		t.Fatal("allow failed")
	}
	if c, out := set([]string{a, c2}, alpha, nil, nil); c != 200 || leaveTagNames(t, c2) != "Project Alpha/blue" {
		t.Errorf("an allowed folder asked: %d %v", c, out)
	}
	// a file in another synced folder still asks, and only that one counts
	other := f.write("Library/CloudStorage/OneDrive-ExampleOrg/Other/d.txt", "d")
	code, out = set([]string{a, other}, []map[string]any{{"name": "Example Ltd"}}, nil, nil)
	wantAsk(t, "another synced folder", code, out)
	if l := leaveOf(out); l["items"] != float64(1) || l["dest"] != filepath.Dir(other) {
		t.Errorf("refusal names %v", l)
	}
}

// A folder rule that tags: it runs unattended, so it tags synced files only
// when their folder is allowed (asked when the rule is saved); the dry run
// and the log say why not. Untag never asks.
func TestLeaveRuleTags(t *testing.T) {
	f := newRulesFix(t)
	requireXattrs(t, f.root)
	f.api.finderState()
	scans := filepath.Join(f.root, "Library", "CloudStorage", "OneDrive-ExampleOrg", "Scans")
	one := f.write("Library/CloudStorage/OneDrive-ExampleOrg/Scans/scan1.pdf", "x")
	rule := func(typ string) map[string]any {
		return map[string]any{"id": "t1", "name": "Tag scans", "enabled": true, "folder": scans, "match": "all", "applyTo": "all",
			"conditions": []map[string]any{{"field": "ext", "op": "is", "value": "pdf"}},
			"actions":    []map[string]any{{"type": typ, "tags": []string{"Project Alpha"}}}}
	}
	// untag: saved without a question
	if c, out := leaveCall(f.api, "POST", "/api/rules", map[string]any{"rules": []any{rule("untag")}}, nil); c != 200 {
		t.Fatalf("an untag rule asked: %d %v", c, out)
	}
	save := map[string]any{"rules": []any{rule("tag")}}
	code, out := leaveCall(f.api, "POST", "/api/rules", save, nil)
	wantAsk(t, "saving a tag rule", code, out)
	if l := leaveOf(out); l["what"] != leaveRuleTags || l["dest"] != scans {
		t.Errorf("refusal names %v", l)
	}
	if c, _ := leaveCall(f.api, "POST", "/api/rules", save, leaveAgent); c != 403 {
		t.Errorf("agent saved the rule: %d", c)
	}
	// a tag rule for a local folder never asks
	loc := rule("tag")
	loc["folder"] = filepath.Dir(f.write("Documents/Local/scan2.pdf", "y"))
	if c, out := leaveCall(f.api, "POST", "/api/rules", map[string]any{"rules": []any{loc}}, nil); c != 200 {
		t.Fatalf("a tag rule for a local folder asked: %d %v", c, out)
	}
	// the dry run says why nothing would be done
	var test struct {
		Matches []RuleMatch `json:"matches"`
	}
	if c := f.do("POST", "/api/rules/test", map[string]any{"rule": rule("tag")}, &test); c != 200 || len(test.Matches) != 1 ||
		!strings.Contains(test.Matches[0].Actions[0].Error, "synced with "+leaveLabel) {
		t.Fatalf("dry run: %d %+v", c, test)
	}
	// a rule that got onto disk without the permission tags nothing
	r := Rule{ID: "t1", Name: "Tag scans", Enabled: true, Folder: scans, Match: "all", ApplyTo: "all",
		Conditions: []RuleCondition{{Field: "ext", Op: "is", Value: "pdf"}}, Actions: []RuleAction{{Type: "tag", Tags: []string{"Project Alpha"}}}}
	res := f.api.rulesEngine().runRule(r, runManual)
	if len(res.results) != 1 || !strings.Contains(res.results[0].Error, "allow this") {
		t.Fatalf("unattended run: %+v", res.results)
	}
	if got := leaveTagNames(t, one); got != "" {
		t.Fatalf("the rule tagged a synced file without the permission: %s", got)
	}
	// the owner's confirmation saves the rule and allows the folder
	if c, out := leaveCall(f.api, "POST", "/api/rules", save, leaveOK); c != 200 {
		t.Fatalf("confirmed save: %d %v", c, out)
	}
	if !f.api.leaveAllowed(scans) {
		t.Fatal("the rule's folder was not put on the allow-list")
	}
	res = f.api.rulesEngine().runRule(r, runManual)
	if len(res.results) != 1 || res.results[0].Error != "" || !strings.HasPrefix(leaveTagNames(t, one), "Project Alpha/") {
		t.Fatalf("allowed rule did not tag: %+v %q", res.results, leaveTagNames(t, one))
	}
}

func tidyInCloud(t *testing.T, a *API, on bool) {
	t.Helper()
	if c, out := leaveCall(a, "POST", "/api/settings", map[string]any{"settings": map[string]any{"tidyInCloud": on}}, nil); c != 200 {
		t.Fatalf("setting tidyInCloud: %d %v", c, out)
	}
}

// "Do not tidy cloud folders by default": Tidy Folder (every mode) is
// refused for a folder that is synced or on a network share unless the
// owner switched "Allow Tidy in cloud folders" on. Local folders are not
// affected; an agent can't switch it on.
func TestTidyCloudOffByDefault(t *testing.T) {
	f := newLeaveFix(t)
	withTopics(t, nil)
	vols := withStorageVolumes(t, f.fixture, map[string]string{"Example Share": storageNetwork})
	share := filepath.Join(vols, "Example Share", "Scans")
	loose := filepath.Join(f.root, "Documents", "Loose")
	for _, n := range []string{"a.pdf", "b.pdf", "c.jpg", "d.png"} {
		f.write("Library/CloudStorage/OneDrive-ExampleOrg/Team/"+n, n)
		f.write("Volumes/Example Share/Scans/"+n, n)
		f.write("Documents/Loose/"+n, n)
	}
	moves := func(dir string) map[string]any {
		return map[string]any{"path": dir, "moves": []map[string]any{{"source": filepath.Join(dir, "c.jpg"), "folder": "Images"}}}
	}
	for _, dir := range []string{f.team, share} {
		before := leaveTree(t, dir)
		for _, mode := range []string{"folders", "tags", "both"} {
			if c, out := leaveCall(f.api, "POST", "/api/organize/tidy/plan", map[string]any{"path": dir, "mode": mode}, nil); c != http.StatusForbidden || out["code"] != CodeTidyCloud {
				t.Errorf("plan (%s) of %s: %d %v, want 403 %s", mode, dir, c, out, CodeTidyCloud)
			}
		}
		// the confirmation of the leave guard does not open it either
		for _, hdr := range []map[string]string{nil, leaveOK, leaveAgent} {
			if c, out := leaveCall(f.api, "POST", "/api/organize/tidy/apply", moves(dir), hdr); c != http.StatusForbidden {
				t.Errorf("apply in %s: %d %v, want 403", dir, c, out)
			}
		}
		tags := map[string]any{"path": dir, "tags": []map[string]any{{"source": filepath.Join(dir, "a.pdf"), "tags": []map[string]any{{"name": "PDFs"}}}}}
		if c, out := leaveCall(f.api, "POST", "/api/organize/tidy/apply", tags, leaveOK); c != http.StatusForbidden || out["code"] != CodeTidyCloud {
			t.Errorf("tag apply in %s: %d %v", dir, c, out)
		}
		f.waitJobs()
		if leaveTree(t, dir) != before {
			t.Errorf("Tidy changed %s although it is off for cloud folders", dir)
		}
	}
	// a folder on this Mac is tidied as before
	if c, out := leaveCall(f.api, "POST", "/api/organize/tidy/plan", map[string]any{"path": loose}, nil); c != 200 || out["leave"] != nil {
		t.Fatalf("local plan: %d %v", c, out)
	}
	if c, out := leaveCall(f.api, "POST", "/api/organize/tidy/apply", moves(loose), nil); c != 202 {
		t.Fatalf("local apply: %d %v", c, out)
	}
	f.waitJobs()
	if !f.exists("Documents/Loose/Images/c.jpg") {
		t.Fatal("the local folder was not tidied")
	}
	// an agent can't switch the setting on
	if c, _ := leaveCall(f.api, "POST", "/api/settings", map[string]any{"settings": map[string]any{"tidyInCloud": true}}, leaveAgent); c != http.StatusForbidden {
		t.Errorf("an agent changed the setting: %d", c)
	}
	if f.api.settingBool("tidyInCloud") {
		t.Fatal("tidyInCloud is on")
	}
	// the setting is not part of a configuration export (an import can't switch it on)
	for _, k := range configSettingKeys {
		if k == "tidyInCloud" {
			t.Error("tidyInCloud is exported")
		}
	}

	// switched on: Tidy works there, and the leave guard asks for the new
	// folder names (they come from topics, people and projects)
	tidyInCloud(t, f.api, true)
	for _, dir := range []string{f.team, share} {
		var plan TidyPlan
		code, out := leaveCall(f.api, "POST", "/api/organize/tidy/plan", map[string]any{"path": dir, "by": "kind"}, nil)
		b, _ := json.Marshal(out)
		json.Unmarshal(b, &plan)
		if code != 200 || plan.Leave == nil || plan.Leave.What != leaveNames || plan.Leave.Items < 1 || plan.LeaveAllowed {
			t.Fatalf("plan of %s with the setting on: %d leave %+v", dir, code, plan.Leave)
		}
		before := leaveTree(t, dir)
		code, out = leaveCall(f.api, "POST", "/api/organize/tidy/apply", moves(dir), nil)
		if l := leaveOf(out); code != http.StatusConflict || out["code"] != CodeLeavesMac || l["what"] != leaveNames || l["items"] != float64(1) || l["dest"] != dir {
			t.Fatalf("apply in %s: %d %v", dir, code, out)
		}
		if c, _ := leaveCall(f.api, "POST", "/api/organize/tidy/apply", moves(dir), leaveAgent); c != http.StatusForbidden {
			t.Errorf("agent: %d", c)
		}
		f.waitJobs()
		if leaveTree(t, dir) != before {
			t.Fatalf("a folder was created in %s without the confirmation", dir)
		}
		if c, out := leaveCall(f.api, "POST", "/api/organize/tidy/apply", moves(dir), leaveOK); c != 202 {
			t.Fatalf("confirmed: %d %v", c, out)
		}
		f.waitJobs()
		if _, err := os.Stat(filepath.Join(dir, "Images", "c.jpg")); err != nil {
			t.Fatalf("confirmed, but not tidied: %v", err)
		}
		// a folder that is there already is no new name: no question
		again := map[string]any{"path": dir, "moves": []map[string]any{{"source": filepath.Join(dir, "d.png"), "folder": "Images"}}}
		if c, out := leaveCall(f.api, "POST", "/api/organize/tidy/apply", again, nil); c != 202 {
			t.Errorf("moving into an existing folder asked: %d %v", c, out)
		}
		f.waitJobs()
		// folders and tags together ask once, and say both
		both := map[string]any{"path": dir, "moves": []map[string]any{{"source": filepath.Join(dir, "a.pdf"), "folder": "Project Alpha"}},
			"tags": []map[string]any{{"source": filepath.Join(dir, "a.pdf"), "tags": []map[string]any{{"name": "Project Alpha"}}}}}
		code, out = leaveCall(f.api, "POST", "/api/organize/tidy/apply", both, nil)
		if l := leaveOf(out); code != http.StatusConflict || l["what"] != leaveTags || l["names"] != float64(1) || l["items"] != float64(1) {
			t.Errorf("folders and tags in %s: %d %v", dir, code, out)
		}
		// "Don't ask again for this folder" covers the names too
		if c, _ := leaveCall(f.api, "POST", "/api/leave", map[string]any{"allow": dir}, nil); c != 200 {
			t.Fatal("allow failed")
		}
		named := map[string]any{"path": dir, "moves": []map[string]any{{"source": filepath.Join(dir, "b.pdf"), "folder": "Example Ltd"}}}
		if c, out := leaveCall(f.api, "POST", "/api/organize/tidy/apply", named, nil); c != 202 {
			t.Errorf("an allowed folder asked: %d %v", c, out)
		}
		f.waitJobs()
	}
	// switched off again: refused again
	tidyInCloud(t, f.api, false)
	if c, _ := leaveCall(f.api, "POST", "/api/organize/tidy/plan", map[string]any{"path": f.team}, nil); c != http.StatusForbidden {
		t.Errorf("off again: %d", c)
	}
}

// Names Strom proposes from what Strom Mind knows, written into a synced
// folder: Collect's new folder named after a topic, and an accepted rename
// proposal. Names the owner typed stay unguarded.
func TestLeaveProposedNames(t *testing.T) {
	f := newMindFix(t)
	cloud := filepath.Join(f.root, "Library", "CloudStorage", "OneDrive-ExampleOrg")
	clients := filepath.Join(cloud, "Clients")
	var inCloud []string
	for _, n := range []string{"Kickoff", "Budget", "Plan"} {
		inCloud = append(inCloud, f.write("Library/CloudStorage/OneDrive-ExampleOrg/Clients/PYCH-13 "+n+".txt", "examplecorp payroll "+n))
	}
	roots := append(append([]string(nil), f.m.Roots()...), cloud)
	if c, out := leaveCall(f.api, "POST", "/api/mind/roots", map[string]any{"roots": roots}, nil); c != 200 {
		t.Fatalf("roots: %d %v", c, out)
	}
	f.m.Scan()
	f.m.ProcessAll()

	// Collect: the entity's files are in the provider already, so only the
	// new folder's name is new there
	body := map[string]any{"entity": "e:project:pych-13", "dest": clients, "mode": "move", "dryRun": true}
	code, pv := leaveCall(f.api, "POST", "/api/organize/collect", body, nil)
	name, _ := pv["name"].(string)
	if code != 200 || name == "" {
		t.Fatalf("collect preview: %d %v", code, pv)
	}
	body["folder"] = name
	code, pv = leaveCall(f.api, "POST", "/api/organize/collect", body, nil)
	if l := leaveOf(pv); code != 200 || l == nil || l["what"] != leaveNames || pv["leaveAllowed"] != false {
		t.Fatalf("the preview does not say that the name leaves: %d %v", code, pv)
	}
	delete(body, "dryRun")
	before := leaveTree(t, cloud)
	code, out := leaveCall(f.api, "POST", "/api/organize/collect", body, nil)
	wantAsk(t, "collect into a folder named after a topic", code, out)
	if l := leaveOf(out); l["what"] != leaveNames || l["dest"] != clients {
		t.Errorf("refusal names %v", l)
	}
	if c, _ := leaveCall(f.api, "POST", "/api/organize/collect", body, leaveAgent); c != http.StatusForbidden {
		t.Errorf("agent: %d", c)
	}
	leaveWaitJobs(t, f.api)
	if leaveTree(t, cloud) != before {
		t.Fatal("a folder was created in the synced folder without the confirmation")
	}
	// a name the owner typed: not asked
	typed := map[string]any{"entity": "e:project:pych-13", "dest": clients, "mode": "link", "folder": "My own name"}
	if c, out := leaveCall(f.api, "POST", "/api/organize/collect", typed, nil); c != 202 {
		t.Fatalf("a typed folder name asked: %d %v", c, out)
	}
	leaveWaitJobs(t, f.api)
	// confirmed: done
	if c, out := leaveCall(f.api, "POST", "/api/organize/collect", body, leaveOK); c != 202 {
		t.Fatalf("confirmed collect: %d %v", c, out)
	}
	leaveWaitJobs(t, f.api)
	if _, err := os.Stat(filepath.Join(clients, name)); err != nil {
		t.Fatalf("confirmed, but no folder: %v", err)
	}
	// the same on this Mac never asks
	localDest := filepath.Join(f.root, "Documents")
	if c, out := leaveCall(f.api, "POST", "/api/organize/collect", map[string]any{"entity": "e:project:pych-12", "dest": localDest, "mode": "link", "folder": "PYCH-12"}, nil); c != 202 {
		t.Errorf("collect on this Mac asked: %d %v", c, out)
	}
	leaveWaitJobs(t, f.api)

	// a rename proposal for a synced file
	target := f.write("Library/CloudStorage/OneDrive-ExampleOrg/Clients/notes.txt", "x")
	localFile := filepath.Join(f.root, "Documents", "Work", "Offer v2.txt")
	f.m.Scan()
	f.m.ProcessAll()
	added, err := f.m.AddProposals([]mind.Proposal{
		{Kind: mind.PropName, Targets: []string{target}, NewName: "Project Alpha notes.txt", Confidence: 0.9},
		{Kind: mind.PropName, Targets: []string{localFile}, NewName: "Project Alpha offer.txt", Confidence: 0.9}}, "test")
	if err != nil || len(added) != 2 {
		t.Fatalf("add proposals: %v %+v", err, added)
	}
	code, out = leaveCall(f.api, "POST", "/api/mind/proposals/"+added[0].ID+"/accept", nil, nil)
	wantAsk(t, "accepting a rename proposal", code, out)
	if l := leaveOf(out); l["what"] != leaveNames || l["dest"] != clients {
		t.Errorf("refusal names %v", l)
	}
	if _, err := os.Stat(target); err != nil {
		t.Fatal("renamed without the confirmation")
	}
	if c, out := leaveCall(f.api, "POST", "/api/mind/proposals/"+added[0].ID+"/accept", nil, leaveOK); c != 200 {
		t.Fatalf("confirmed rename: %d %v", c, out)
	}
	if _, err := os.Stat(filepath.Join(clients, "Project Alpha notes.txt")); err != nil {
		t.Fatal("confirmed, but not renamed")
	}
	if c, out := leaveCall(f.api, "POST", "/api/mind/proposals/"+added[1].ID+"/accept", nil, nil); c != 200 {
		t.Errorf("a rename on this Mac asked: %d %v", c, out)
	}
}
