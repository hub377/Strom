package fsapi

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"strom/internal/mind"
)

// Where a folder's files live, as Strom Mind is told (mind_locality.go).
func TestMindLocalityOfFolders(t *testing.T) {
	f := newFixture(t)
	vr := withStorageVolumes(t, f, map[string]string{"Example Share": storageNetwork, "Example USB": storageExternal})
	od := f.mkdir("Library/CloudStorage/OneDrive-ExampleOrg")
	f.mkdir("Library/CloudStorage/OneDrive-ExampleOrg/Project Alpha/Notes")
	f.mkdir("Library/CloudStorage/GoogleDrive-alice@example.com/Team")
	icloud := f.mkdir("Library/Mobile Documents")
	f.mkdir("Library/Mobile Documents/com~apple~CloudDocs/Budget")
	f.mkdir("Documents/Project Alpha")
	f.mkdir("Volumes/Example Share/Team")
	f.mkdir("Volumes/Example USB/Photos")
	if err := os.Symlink(od, filepath.Join(f.root, "OneDrive")); err != nil { // the alias OneDrive puts in the home folder
		t.Fatal(err)
	}
	for _, tc := range []struct {
		dir  string
		want mind.Location
	}{
		{"Documents/Project Alpha", mind.Location{}},
		{"Library/CloudStorage/OneDrive-ExampleOrg/Project Alpha/Notes", mind.Location{Kind: mind.LocCloud, Label: "OneDrive – ExampleOrg", Root: od}},
		{"Library/CloudStorage/OneDrive-ExampleOrg", mind.Location{Kind: mind.LocCloud, Label: "OneDrive – ExampleOrg", Root: od}},
		{"OneDrive/Project Alpha", mind.Location{Kind: mind.LocCloud, Label: "OneDrive – ExampleOrg", Root: od}},
		{"Library/CloudStorage/GoogleDrive-alice@example.com/Team", mind.Location{Kind: mind.LocCloud, Label: "Google Drive – alice@example.com",
			Root: filepath.Join(f.root, "Library/CloudStorage/GoogleDrive-alice@example.com")}},
		{"Library/Mobile Documents/com~apple~CloudDocs/Budget", mind.Location{Kind: mind.LocCloud, Label: "iCloud Drive", Root: icloud}},
		{"Volumes/Example Share/Team", mind.Location{Kind: mind.LocNetwork, Label: "Example Share", Root: filepath.Join(vr, "Example Share")}},
		{"Volumes/Example USB/Photos", mind.Location{}}, // another disk of this Mac: not online
		{"Documents/Gone", mind.Location{}},             // a folder that is no longer there
	} {
		if got := f.api.mindLocality(filepath.Join(f.root, tc.dir)); got != tc.want {
			t.Errorf("%s: %+v, want %+v", tc.dir, got, tc.want)
		}
	}
}

// The API: every cluster carries its location, no cluster lists files of
// two locations, and an agent is told a provider's label only when the
// provider's folder is in its scope.
func TestMindClustersCarryLocation(t *testing.T) {
	f := newMindFix(t)
	gd := filepath.Join(f.root, "Library/CloudStorage/GoogleDrive-alice@example.com")
	for _, n := range []string{"Kickoff", "Budget", "Plan", "Minutes", "Scope"} { // one project, here and in the cloud
		f.write("Documents/Alpha/ALFA-7 "+n+".txt", "alpha "+n)
		f.write("Library/CloudStorage/GoogleDrive-alice@example.com/Alpha/Team/ALFA-7 "+n+" shared.txt", "alpha "+n)
	}
	st := f.m.GetSettings()
	if code := f.do("POST", "/api/mind/roots", map[string]any{"roots": append(st.Roots, gd)}, nil); code != 200 {
		t.Fatalf("roots %d", code)
	}
	// the new root is also scanned in the background: recluster until the
	// worker has linked the new files to their folder and to each other
	deadline := time.Now().Add(10 * time.Second)
	for {
		f.m.Scan()
		f.m.ProcessAll()
		f.m.Recluster()
		n := 0
		for _, c := range f.m.Clusters(false) {
			if c.Location.Kind == mind.LocCloud {
				n++
			}
		}
		if n > 0 || time.Now().After(deadline) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}

	type listing struct {
		Location *mind.LocInfo `json:"location"`
		Entries  []Entry       `json:"entries"`
	}
	var cl struct {
		Clusters []mind.ClusterInfo `json:"clusters"`
	}
	f.do("GET", "/api/mind/clusters", nil, &cl)
	cloud, local := 0, 0
	for i, c := range cl.Clusters {
		var l listing
		if code := f.do("GET", "/api/mind/list?id="+c.ID, nil, &l); code != 200 || l.Location == nil || *l.Location != c.Location {
			t.Fatalf("list %s: %d %+v", c.ID, code, l.Location)
		}
		for _, e := range l.Entries {
			if (e.Storage != "") != (c.Location.Kind == mind.LocCloud) {
				t.Errorf("cluster %s (%+v) lists %s stored %q", c.ID, c.Location, e.Path, e.Storage)
			}
		}
		switch c.Location {
		case mind.LocInfo{Kind: mind.LocLocal}:
			local++
			if cloud > 0 {
				t.Errorf("cluster %d on this Mac comes after a cloud group", i)
			}
		case mind.LocInfo{Kind: mind.LocCloud, Label: "Google Drive – alice@example.com"}:
			cloud++
		default:
			t.Errorf("cluster %+v", c)
		}
	}
	if cloud == 0 || local == 0 {
		t.Fatalf("clusters: %d on this Mac, %d in the cloud: %+v", local, cloud, cl.Clusters)
	}

	scope := func(roots ...string) {
		SetMCPPolicyFunc(func(a *API) MCPPolicy {
			return MCPPolicy{Roots: roots, Level: func(string) string { return PrivacyCloud }}
		})
	}
	defer SetMCPPolicyFunc(nil)
	agentCloud := func() []mind.ClusterInfo {
		var out []mind.ClusterInfo
		var cl struct {
			Clusters []mind.ClusterInfo `json:"clusters"`
		}
		f.mcp("GET", "/api/mind/clusters", nil, &cl)
		for _, c := range cl.Clusters {
			if c.Location.Kind != mind.LocLocal {
				out = append(out, c)
			}
		}
		return out
	}
	scope(filepath.Join(f.root, "Documents"), filepath.Join(gd, "Alpha", "Team")) // a folder inside the provider's
	if cs := agentCloud(); len(cs) == 0 || cs[0].Location != (mind.LocInfo{Kind: mind.LocCloud}) {
		t.Errorf("agent with a sub-folder in scope: %+v", cs)
	}
	scope(filepath.Join(f.root, "Documents"), gd) // the provider's folder itself
	if cs := agentCloud(); len(cs) == 0 || cs[0].Location != (mind.LocInfo{Kind: mind.LocCloud, Label: "Google Drive – alice@example.com"}) {
		t.Errorf("agent with the provider's folder in scope: %+v", cs)
	}
}

// Tree and Net: a branch is a folder of one location. The folder that exists
// on this Mac and in a cloud is two branches; the cloud one names its cloud.
func TestTreeBranchesNeverMixLocations(t *testing.T) {
	f := bxNew(t)
	od := filepath.Join(f.root, "Library/CloudStorage/OneDrive-ExampleOrg")
	for _, n := range []string{"a", "b", "c"} {
		f.write("Documents/Project Alpha/plan "+n+".txt", n)
		f.write("Library/CloudStorage/OneDrive-ExampleOrg/Project Alpha/shared "+n+".txt", n)
	}
	f.write("Library/CloudStorage/OneDrive-ExampleOrg/loose.txt", "x")
	f.write("Documents/loose.txt", "x")
	m := f.api.Mind()
	if code := f.do("POST", "/api/mind/roots", map[string]any{"roots": append(m.GetSettings().Roots, od)}, nil); code != 200 {
		t.Fatalf("roots %d", code)
	}
	var d struct {
		Topics []struct {
			Name     string
			Location *mind.LocInfo
		}
		Files []treeFile
	}
	if code := f.do("GET", "/api/tree/data", nil, &d); code != 200 {
		t.Fatal(code)
	}
	want := map[string]string{ // branch → where
		"Project Alpha": "",
		"Project Alpha (OneDrive – ExampleOrg)": "cloud/OneDrive – ExampleOrg",
		"Loose files":                         "",
		"Loose files (OneDrive – ExampleOrg)": "cloud/OneDrive – ExampleOrg",
	}
	if len(d.Topics) != len(want) {
		t.Fatalf("branches %+v", d.Topics)
	}
	for _, tp := range d.Topics {
		where := ""
		if tp.Location != nil {
			where = tp.Location.Kind + "/" + tp.Location.Label
		}
		if w, ok := want[tp.Name]; !ok || w != where {
			t.Errorf("branch %q is %q", tp.Name, where)
		}
	}
	if len(d.Files) != 8 {
		t.Fatalf("files %d", len(d.Files))
	}
	for _, x := range d.Files {
		tp := d.Topics[x.Topic]
		if (tp.Location != nil) != (x.Storage == storageSynced) {
			t.Errorf("%s (stored %q) hangs on the branch %q", x.Full, x.Storage, tp.Name)
		}
	}
}
