package fsapi

import (
	"context"
	"encoding/binary"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"
)

// utf16File is how OneDrive writes its ini files: UTF-16LE with a byte order mark.
func utf16File(s string, bom bool) []byte {
	var out []byte
	if bom {
		out = append(out, 0xFF, 0xFE)
	}
	for _, u := range utf16.Encode([]rune(s)) {
		out = binary.LittleEndian.AppendUint16(out, u)
	}
	return out
}

// iniLine writes a <cid>.ini line with the given fields at their parts
// index (2 = the first value), quoted like OneDrive does.
func iniLine(tag string, n int, f map[int]string) string {
	var b strings.Builder
	b.WriteString(tag + " =")
	for i := 2; i <= n; i++ {
		v, ok := f[i]
		if !ok {
			v = "0"
		}
		if strings.ContainsAny(v, " /{") || v == "" {
			v = `"` + v + `"`
		}
		b.WriteString(" " + v)
	}
	return b.String()
}

type spHome struct {
	t     *testing.T
	home  string
	cs    string // ~/Library/CloudStorage
	main  string // OneDrive-ExampleOrg
	share string // OneDrive-SharedLibraries-ExampleOrg
	set   string // settings/Business1
}

func newSPHome(t *testing.T) *spHome {
	h := &spHome{t: t, home: t.TempDir()}
	h.cs = cloudStorageDir(h.home)
	h.main = filepath.Join(h.cs, "OneDrive-ExampleOrg")
	h.share = filepath.Join(h.cs, "OneDrive-SharedLibraries-ExampleOrg")
	h.set = filepath.Join(h.home, "Library/Application Support/OneDrive/settings/Business1")
	return h
}

func (h *spHome) file(p string, data []byte) string {
	h.t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		h.t.Fatal(err)
	}
	if err := os.WriteFile(p, data, 0o644); err != nil {
		h.t.Fatal(err)
	}
	return p
}

func (h *spHome) dir(p string) string {
	h.t.Helper()
	if err := os.MkdirAll(p, 0o755); err != nil {
		h.t.Fatal(err)
	}
	return p
}

// folders: libraries and shortcuts as OneDrive puts them in CloudStorage.
func (h *spHome) folders() {
	h.file(filepath.Join(h.share, "Project Alpha - Documents/Plans/Q3 Report.docx"), []byte("x"))
	h.dir(filepath.Join(h.share, "Project Alpha - Contracts"))
	h.dir(filepath.Join(h.share, "Project Gamma - Contracts/Signed"))
	h.dir(filepath.Join(h.share, "Project Alpha - Documents - Archive")) // one synced folder of a library
	h.dir(filepath.Join(h.main, "Notes"))
	h.dir(filepath.Join(h.main, "Project Beta - Documents/Specs")) // shortcut to a whole library
	h.dir(filepath.Join(h.main, "General/Minutes"))                // shortcut to a folder
}

// settings: OneDrive's sync settings for the folders above.
func (h *spHome) settings() {
	h.file(filepath.Join(h.set, "global.ini"), utf16File("cid = c0ffee12\r\nother = 1\r\n", true))
	alphaSite, alphaWeb, alphaLib := "a1a1a1a1", "b2b2b2b2", "c3c3c3c3"
	lines := []string{
		iniLine("libraryScope", 20, map[int]string{2: "0", 14: h.main}),
		iniLine("libraryScope", 20, map[int]string{2: "1", 10: alphaSite, 11: alphaWeb, 12: alphaLib, 14: filepath.Join(h.share, "Project Alpha - Documents")}),
		iniLine("libraryScope", 20, map[int]string{2: "2", 10: "{d4d4-d4d4}", 11: "{e5e5-e5e5}", 12: "{f6f6-f6f6}", 14: filepath.Join(h.share, "Project Alpha - Contracts")}),
		iniLine("libraryScope", 20, map[int]string{2: "3", 10: "9", 11: "9", 12: "9", 14: filepath.Join(h.share, "Project Omega - Wiki")}),
		iniLine("libraryScope", 20, map[int]string{2: "4", 10: alphaSite, 11: alphaWeb, 12: alphaLib, 14: ""}),
		iniLine("libraryFolder", 12, map[int]string{2: "0", 3: "4", 4: "folderid+1", 6: filepath.Join(h.share, "Project Alpha - Documents - Archive")}),
		iniLine("AddedScope", 14, map[int]string{2: "0", 3: "fid1", 7: "s7s7", 8: "w8w8", 9: "l9l9", 10: "x10", 11: "General"}),
		iniLine("AddedScope", 14, map[int]string{2: "1", 3: "fid2", 7: "s1s1", 8: "w1w1", 9: "l1l1", 10: "x1", 11: " "}),
		"unrelated = 1 2 3",
	}
	h.file(filepath.Join(h.set, "c0ffee12.ini"), utf16File(strings.Join(lines, "\r\n")+"\r\n", true))
	pol := func(name, kv string) { h.file(filepath.Join(h.set, name), utf16File(kv, true)) }
	pol("ClientPolicy.ini", "DavUrlNamespace = https://exampleorg-my.sharepoint.com/personal/alice_example_com/Documents\r\n")
	pol("ClientPolicy_"+alphaLib+alphaSite+".ini", "DavUrlNamespace = https://exampleorg.sharepoint.com/sites/ProjectAlpha/Shared Documents\r\nSiteTitle = Project Alpha\r\n")
	// found by its ids (the file name is another form)
	pol("ClientPolicy_zzzz.ini", "DavUrlNamespace = https://exampleorg.sharepoint.com/sites/ProjectAlpha/Contracts\r\nSiteTitle = Project Alpha\r\nIrmLibraryId = f6f6f6f6\r\nSiteID = {D4D4D4D4}\r\nWebID = e5e5-e5e5\r\n")
	pol("ClientPolicy_l9l9s7s7x10.ini", "DavUrlNamespace = https://exampleorg.sharepoint.com/sites/ProjectAlpha/Shared Documents\r\nSiteTitle = Project Alpha\r\n")
	// UTF-8 also works
	h.file(filepath.Join(h.set, "ClientPolicy_l1l1_s1s1_x1.ini"), []byte("\xEF\xBB\xBFDavUrlNamespace = https://exampleorg.sharepoint.com/sites/ProjectBeta/Shared Documents\nSiteTitle = Project Beta\n"))
}

func libByPath(libs []spLibrary, p string) *spLibrary {
	for i := range libs {
		if libs[i].Path == p {
			return &libs[i]
		}
	}
	return nil
}

func TestDecodeIniText(t *testing.T) {
	for _, b := range [][]byte{utf16File("cid = 1\r\n", true), utf16File("cid = 1\r\n", false), []byte("\xEF\xBB\xBFcid = 1\n"), []byte("cid = 1\n"),
		{0xFE, 0xFF, 0, 'c', 0, 'i', 0, 'd', 0, ' ', 0, '=', 0, ' ', 0, '1'}} {
		if got := iniKV(decodeIniText(b))["cid"]; got != "1" {
			t.Errorf("%x → %q", b, got)
		}
	}
	p := splitIniLine(`libraryScope = 1 5 "a b" "" x "/Users/alice/Library/CloudStorage/OneDrive-SharedLibraries-ExampleOrg/Project Alpha - Documents"`)
	if len(p) != 8 || p[0] != "libraryScope" || p[1] != "=" || p[4] != "a b" || p[5] != "" || !strings.HasSuffix(p[7], "Alpha - Documents") {
		t.Errorf("%q", p)
	}
}

func TestReadOneDriveSettings(t *testing.T) {
	h := newSPHome(t)
	h.folders()
	h.settings()
	libs, read := readOneDriveSettings(oneDriveSettingsDirs(h.home, false))
	if !read {
		t.Fatal("settings not read")
	}
	check := func(path, url, site, lib, kind string, certain bool) {
		t.Helper()
		l := libByPath(libs, path)
		if l == nil {
			t.Fatalf("no library at %s: %+v", path, libs)
		}
		if l.URL != url || l.Site != site || l.Library != lib || l.Kind != kind || l.Certain != certain || l.Source != "settings" {
			t.Errorf("%s: %+v", path, *l)
		}
		if l.Tenant != "ExampleOrg" {
			t.Errorf("tenant %q", l.Tenant)
		}
	}
	check(h.main, "https://exampleorg-my.sharepoint.com/personal/alice_example_com/Documents", "OneDrive", "", "onedrive", true)
	check(filepath.Join(h.share, "Project Alpha - Documents"), "https://exampleorg.sharepoint.com/sites/ProjectAlpha/Shared%20Documents", "Project Alpha", "Documents", "library", true)
	check(filepath.Join(h.share, "Project Alpha - Contracts"), "https://exampleorg.sharepoint.com/sites/ProjectAlpha/Contracts", "Project Alpha", "Contracts", "library", true)
	check(filepath.Join(h.share, "Project Omega - Wiki"), "", "", "Project Omega - Wiki", "library", false)
	check(filepath.Join(h.share, "Project Alpha - Documents - Archive"), "", "Project Alpha", "Project Alpha - Documents - Archive", "folder", false)
	// shortcuts: address from the settings, folder not checked until a scan
	check(filepath.Join(h.main, "General"), "https://exampleorg.sharepoint.com/sites/ProjectAlpha/Shared%20Documents/General", "Project Alpha", "General", "shortcut", false)
	check(filepath.Join(h.main, "Project Beta - Documents"), "https://exampleorg.sharepoint.com/sites/ProjectBeta/Shared%20Documents", "Project Beta", "Documents", "shortcut", false)
	if len(libs) != 7 {
		t.Errorf("%d libraries: %+v", len(libs), libs)
	}
	// the App Store build's container is read only when asked
	h2 := newSPHome(t)
	h2.set = filepath.Join(h2.home, "Library/Containers/com.microsoft.OneDrive-mac/Data/Library/Application Support/OneDrive/settings/Business1")
	h2.settings()
	if _, read := readOneDriveSettings(oneDriveSettingsDirs(h2.home, false)); read {
		t.Error("container read without being asked")
	}
	if _, read := readOneDriveSettings(oneDriveSettingsDirs(h2.home, true)); !read {
		t.Error("container not read when asked")
	}
}

func TestReadOneDriveSettingsBounds(t *testing.T) {
	h := newSPHome(t)
	h.settings()
	// an oversized <cid>.ini is not read; a cid that tries to leave the folder neither
	h.file(filepath.Join(h.set, "c0ffee12.ini"), make([]byte, spMaxIniBytes+10))
	if libs, read := readOneDriveSettings(oneDriveSettingsDirs(h.home, false)); read || len(libs) != 0 {
		t.Errorf("oversized ini read: %v %+v", read, libs)
	}
	h.file(filepath.Join(h.set, "global.ini"), []byte("cid = ../../x\n"))
	if _, read := readOneDriveSettings(oneDriveSettingsDirs(h.home, false)); read {
		t.Error("cid with a path read")
	}
	// absence is fine
	if libs, read := readOneDriveSettings([]string{filepath.Join(h.home, "nope")}); read || libs != nil {
		t.Error("missing settings")
	}
	// a symlinked ini is not followed
	h3 := newSPHome(t)
	h3.settings()
	os.Remove(filepath.Join(h3.set, "c0ffee12.ini"))
	os.Symlink(filepath.Join(h.set, "global.ini"), filepath.Join(h3.set, "c0ffee12.ini"))
	if _, read := readOneDriveSettings(oneDriveSettingsDirs(h3.home, false)); read {
		t.Error("symlinked ini read")
	}
}

func TestSharePointStateAndScan(t *testing.T) {
	h := newSPHome(t)
	h.folders()
	h.settings()
	h.dir(filepath.Join(h.cs, "OneDrive-Personal"))
	h.dir(filepath.Join(h.cs, "GoogleDrive-alice@example.com"))
	a := New(Options{Home: h.home, ConfigDir: t.TempDir()})
	t.Cleanup(a.Close)
	st := a.sharePointState(context.Background(), false, false)
	if st.Settings != "read" || st.Scanned || len(st.Roots) != 3 {
		t.Fatalf("%+v", st)
	}
	kinds := map[string]string{}
	for _, r := range st.Roots {
		kinds[filepath.Base(r.Path)] = r.Kind
	}
	if kinds["OneDrive-ExampleOrg"] != "onedrive" || kinds["OneDrive-SharedLibraries-ExampleOrg"] != "shared" || kinds["OneDrive-Personal"] != "personal" {
		t.Errorf("%v", kinds)
	}
	if l := libByPath(st.Libraries, filepath.Join(h.share, "Project Gamma - Contracts")); l != nil {
		t.Error("provider root listed without a scan")
	}
	st = a.sharePointState(context.Background(), true, false)
	if !st.Scanned {
		t.Fatal("not scanned")
	}
	if l := libByPath(st.Libraries, filepath.Join(h.main, "General")); l == nil || !l.Certain || l.Note != "" {
		t.Errorf("shortcut not confirmed: %+v", l)
	}
	g := libByPath(st.Libraries, filepath.Join(h.share, "Project Gamma - Contracts"))
	if g == nil || g.Certain || g.Source != "name" || g.Site != "Project Gamma" || g.Library != "Contracts" || g.URL != "" {
		t.Errorf("name-only library: %+v", g)
	}
	// settings readable: folders in the OneDrive root are not taken for shortcuts by name
	if l := libByPath(st.Libraries, filepath.Join(h.main, "Notes")); l != nil {
		t.Errorf("%+v", l)
	}
	// a plain GET reuses the scan
	if st2 := a.sharePointState(context.Background(), false, false); !st2.Scanned {
		t.Error("scan not reused")
	}
}

func TestResolveSharePointLink(t *testing.T) {
	h := newSPHome(t)
	h.folders()
	h.settings()
	a := New(Options{Home: h.home, ConfigDir: t.TempDir()})
	t.Cleanup(a.Close)
	ctx := context.Background()
	res := func(link string) spResolveResp {
		t.Helper()
		r, err := a.resolveSharePoint(ctx, link)
		if err != nil {
			t.Fatalf("%s: %v", link, err)
		}
		return r
	}
	alpha := filepath.Join(h.share, "Project Alpha - Documents")
	// a file: open its folder and select it
	r := res("https://exampleorg.sharepoint.com/:w:/r/sites/ProjectAlpha/Shared%20Documents/Plans/Q3%20Report.docx?d=w1&csf=1&web=1")
	if r.Status != "found" || !r.Certain || r.Open != filepath.Join(alpha, "Plans") || r.Select != filepath.Join(alpha, "Plans/Q3 Report.docx") || r.Library.Path != alpha {
		t.Errorf("file: %+v", r)
	}
	// a folder, case-insensitive, from a list view
	r = res("https://ExampleOrg.sharepoint.com/sites/projectalpha/Shared%20Documents/Forms/AllItems.aspx?id=%2Fsites%2Fprojectalpha%2Fshared%20documents%2FPlans")
	if r.Status != "found" || r.Open != filepath.Join(alpha, "Plans") || r.Select != "" || !r.IsDir {
		t.Errorf("folder: %+v", r)
	}
	// part of the path is not there
	r = res("https://exampleorg.sharepoint.com/sites/ProjectAlpha/Shared%20Documents/Plans/2027/Budget.xlsx")
	if r.Status != "partial" || r.Open != filepath.Join(alpha, "Plans") || strings.Join(r.Missing, "/") != "2027/Budget.xlsx" {
		t.Errorf("partial: %+v", r)
	}
	// a shortcut to a folder (Teams file link) and to a whole library
	r = res("https://teams.microsoft.com/l/file/1?objectUrl=https%3A%2F%2Fexampleorg.sharepoint.com%2Fsites%2FProjectAlpha%2FShared%20Documents%2FGeneral%2FMinutes&baseUrl=x")
	if r.Status != "found" || !r.Certain || r.Open != filepath.Join(h.main, "General/Minutes") {
		t.Errorf("shortcut: %+v", r)
	}
	r = res("https://exampleorg.sharepoint.com/sites/ProjectBeta/Shared%20Documents/Specs")
	if r.Status != "found" || !r.Certain || r.Open != filepath.Join(h.main, "Project Beta - Documents/Specs") {
		t.Errorf("library shortcut: %+v", r)
	}
	// personal OneDrive
	r = res("https://exampleorg-my.sharepoint.com/personal/alice_example_com/Documents/Notes")
	if r.Status != "found" || !r.Certain || r.Open != filepath.Join(h.main, "Notes") {
		t.Errorf("onedrive: %+v", r)
	}
	// matched by folder name only: uncertain, and said so
	r = res("https://exampleorg.sharepoint.com/sites/ProjectGamma/Contracts/Signed")
	if r.Status != "found" || r.Certain || r.Open != filepath.Join(h.share, "Project Gamma - Contracts/Signed") || r.Library.Source != "name" {
		t.Errorf("by name: %+v", r)
	}
	// not synced
	r = res("https://exampleorg.sharepoint.com/sites/ProjectDelta/Shared%20Documents/x.docx")
	if r.Status != "not-synced" || r.Open != "" || !strings.HasPrefix(r.WebURL, "https://exampleorg.sharepoint.com/sites/ProjectDelta/") {
		t.Errorf("not synced: %+v", r)
	}
	// no location in the link: the site's libraries are offered
	r = res("https://exampleorg.sharepoint.com/:f:/s/ProjectAlpha/EkXyZ?e=1")
	if r.Status != "no-location" || len(r.Candidates) < 2 || r.WebURL != "https://exampleorg.sharepoint.com/:f:/s/ProjectAlpha/EkXyZ?e=1" {
		t.Errorf("no location: %+v", r)
	}
	// another tenant's link does not match by address
	r = res("https://otherorg.sharepoint.com/sites/ProjectAlpha/Shared%20Documents/Plans")
	if r.Certain {
		t.Errorf("other tenant matched as certain: %+v", r)
	}
	if _, err := a.resolveSharePoint(ctx, "https://example.com/x"); err == nil {
		t.Error("not a SharePoint address accepted")
	}
}

func TestResolveSharePointWithoutSettings(t *testing.T) {
	h := newSPHome(t)
	h.folders()
	h.dir(filepath.Join(h.share, "Project Kappa - Documents"))
	h.dir(filepath.Join(filepath.Join(h.cs, "OneDrive-SharedLibraries-OtherOrg"), "Project Kappa - Documents"))
	a := New(Options{Home: h.home, ConfigDir: t.TempDir()})
	t.Cleanup(a.Close)
	ctx := context.Background()
	r, err := a.resolveSharePoint(ctx, "https://exampleorg.sharepoint.com/sites/ProjectAlpha/Shared%20Documents/Plans/Q3%20Report.docx")
	if err != nil || r.Status != "found" || r.Certain || r.Settings != "none" || r.Select != filepath.Join(h.share, "Project Alpha - Documents/Plans/Q3 Report.docx") {
		t.Errorf("by name: %+v %v", r, err)
	}
	// two tenants have a folder with that name: both are offered, none is opened
	r, _ = a.resolveSharePoint(ctx, "https://exampleorg.sharepoint.com/sites/ProjectKappa/Shared%20Documents")
	if r.Status != "ambiguous" || len(r.Candidates) != 2 || r.Open != "" {
		t.Errorf("ambiguous: %+v", r)
	}
	// without settings a "<Site> - <Library>" folder in the OneDrive root may be a shortcut
	r, _ = a.resolveSharePoint(ctx, "https://exampleorg.sharepoint.com/sites/ProjectBeta/Shared%20Documents/Specs")
	if r.Status != "found" || r.Certain || r.Library.Kind != "shortcut" {
		t.Errorf("shortcut by name: %+v", r)
	}
	// nothing at all
	empty := New(Options{Home: t.TempDir(), ConfigDir: t.TempDir()})
	t.Cleanup(empty.Close)
	r, _ = empty.resolveSharePoint(ctx, "https://exampleorg.sharepoint.com/sites/ProjectAlpha/Shared%20Documents")
	if r.Status != "no-onedrive" {
		t.Errorf("no onedrive: %+v", r)
	}
}

func TestSharePointRoutes(t *testing.T) {
	f := newFixture(t)
	h := &spHome{t: t, home: f.root}
	h.cs = cloudStorageDir(h.home)
	h.main = filepath.Join(h.cs, "OneDrive-ExampleOrg")
	h.share = filepath.Join(h.cs, "OneDrive-SharedLibraries-ExampleOrg")
	h.set = filepath.Join(h.home, "Library/Application Support/OneDrive/settings/Business1")
	h.folders()
	h.settings()
	var st spState
	if code := f.get("/api/sharepoint", url.Values{}, &st); code != 200 || st.Settings != "read" || len(st.Libraries) == 0 {
		t.Fatalf("%d %+v", code, st)
	}
	var r spResolveResp
	if code := f.post("/api/sharepoint/resolve", map[string]string{"url": "https://exampleorg.sharepoint.com/sites/ProjectAlpha/Shared%20Documents/Plans"}, &r); code != 200 || r.Status != "found" {
		t.Errorf("%d %+v", code, r)
	}
	var e map[string]any
	if code := f.post("/api/sharepoint/resolve", map[string]string{"url": "not a link"}, &e); code != 400 {
		t.Errorf("bad link: %d %v", code, e)
	}
	if code := f.post("/api/sharepoint/resolve", map[string]string{"url": ""}, &e); code != 400 {
		t.Errorf("empty: %d", code)
	}
	// agents never reach them
	for _, p := range []string{"/api/sharepoint", "/api/sharepoint/resolve"} {
		if p1IsAgentRoute(p) {
			t.Errorf("%s open to agents", p)
		}
	}
}
