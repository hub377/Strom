package fsapi

import (
	"reflect"
	"strings"
	"testing"
)

// Real-world shapes of SharePoint and Teams links, with a dummy tenant.
func TestParseSharePointLink(t *testing.T) {
	const h = "exampleorg.sharepoint.com"
	type want struct {
		host, web string
		segs      []string
		form      string
		kind      string
		noLoc     bool
		file      string
	}
	S := func(s ...string) []string { return s }
	cases := []struct {
		in string
		w  want
	}{
		// plain paths
		{"https://exampleorg.sharepoint.com/sites/ProjectAlpha/Shared%20Documents/Plans/Q3%20Report.docx",
			want{h, "/sites/ProjectAlpha", S("Shared Documents", "Plans", "Q3 Report.docx"), "path", "", false, ""}},
		{"https://exampleorg.sharepoint.com/sites/ProjectAlpha/Shared Documents/Plans",
			want{h, "/sites/ProjectAlpha", S("Shared Documents", "Plans"), "path", "", false, ""}},
		{"https://ExampleOrg.SharePoint.com/Sites/ProjectAlpha/Shared%20Documents/",
			want{h, "/sites/ProjectAlpha", S("Shared Documents"), "path", "", false, ""}},
		{"https://exampleorg.sharepoint.com/teams/ProjectAlpha-Team/Contracts/2026",
			want{h, "/teams/ProjectAlpha-Team", S("Contracts", "2026"), "path", "", false, ""}},
		{"https://exampleorg.sharepoint.com/Shared%20Documents/Policies/Travel.pdf", // root site
			want{h, "", S("Shared Documents", "Policies", "Travel.pdf"), "path", "", false, ""}},
		{"https://exampleorg-my.sharepoint.com/personal/alice_example_com/Documents/Notes/todo.txt",
			want{"exampleorg-my.sharepoint.com", "/personal/alice_example_com", S("Documents", "Notes", "todo.txt"), "path", "", false, ""}},
		{"https://exampleorg.sharepoint.com/sites/ProjectAlpha/Shared%20Documents/R%C3%A9sum%C3%A9%20%26%20Co%2B%23.docx",
			want{h, "/sites/ProjectAlpha", S("Shared Documents", "Résumé & Co+#.docx"), "path", "", false, ""}},
		{"https://exampleorg.sharepoint.com/sites/ProjectAlpha", want{h, "/sites/ProjectAlpha", nil, "path", "", false, ""}},
		// sharing links with the path
		{"https://exampleorg.sharepoint.com/:f:/r/sites/ProjectAlpha/Shared%20Documents/Plans?csf=1&web=1&e=AbC123",
			want{h, "/sites/ProjectAlpha", S("Shared Documents", "Plans"), "sharing", "folder", false, ""}},
		{"https://exampleorg.sharepoint.com/:w:/r/sites/ProjectAlpha/Shared%20Documents/Plans/Q3.docx?d=w0123abcd&csf=1&web=1",
			want{h, "/sites/ProjectAlpha", S("Shared Documents", "Plans", "Q3.docx"), "sharing", "word", false, ""}},
		{"https://exampleorg.sharepoint.com/:x:/r/sites/ProjectAlpha/_layouts/15/Doc.aspx?sourcedoc=%7B1234-ABCD%7D&file=Budget.xlsx&action=default&mobileredirect=true",
			want{h, "/sites/ProjectAlpha", nil, "layouts", "excel", true, "Budget.xlsx"}},
		{"https://exampleorg.sharepoint.com/:b:/r/sites/ProjectAlpha/Shared%20Documents/Spec.pdf",
			want{h, "/sites/ProjectAlpha", S("Shared Documents", "Spec.pdf"), "sharing", "pdf", false, ""}},
		{"https://exampleorg.sharepoint.com/:p:/r/teams/ProjectAlpha/Decks/Kickoff.pptx?web=1",
			want{h, "/teams/ProjectAlpha", S("Decks", "Kickoff.pptx"), "sharing", "powerpoint", false, ""}},
		// sharing links without it
		{"https://exampleorg.sharepoint.com/:f:/s/ProjectAlpha/EkXyZ0123456789AbCdEf?e=xyz",
			want{h, "/sites/ProjectAlpha", nil, "sharing", "folder", true, ""}},
		{"https://exampleorg.sharepoint.com/:w:/t/ProjectAlpha/EQabc",
			want{h, "/teams/ProjectAlpha", nil, "sharing", "word", true, ""}},
		{"https://exampleorg-my.sharepoint.com/:w:/g/personal/alice_example_com/EQabcdef?e=1",
			want{"exampleorg-my.sharepoint.com", "/personal/alice_example_com", nil, "sharing", "word", true, ""}},
		{"https://exampleorg.sharepoint.com/:u:/g/EQabcdef", want{h, "", nil, "sharing", "file", true, ""}},
		// list views
		{"https://exampleorg.sharepoint.com/sites/ProjectAlpha/Shared%20Documents/Forms/AllItems.aspx?id=%2Fsites%2FProjectAlpha%2FShared%20Documents%2FPlans%2F2026&viewid=0a1b2c3d",
			want{h, "/sites/ProjectAlpha", S("Shared Documents", "Plans", "2026"), "view", "", false, ""}},
		{"https://exampleorg.sharepoint.com/sites/ProjectAlpha/Shared%20Documents/Forms/AllItems.aspx",
			want{h, "/sites/ProjectAlpha", S("Shared Documents"), "view", "", false, ""}},
		{"https://exampleorg.sharepoint.com/sites/ProjectAlpha/Contracts/Forms/AllItems.aspx?RootFolder=%2Fsites%2FProjectAlpha%2FContracts%2FSigned&FolderCTID=0x0120",
			want{h, "/sites/ProjectAlpha", S("Contracts", "Signed"), "view", "", false, ""}},
		{"https://exampleorg.sharepoint.com/sites/ProjectAlpha/Shared%20Documents/Forms/AllItems.aspx?ID=/sites/ProjectAlpha/Shared%20Documents/Plans",
			want{h, "/sites/ProjectAlpha", S("Shared Documents", "Plans"), "view", "", false, ""}},
		// _layouts pages
		{"https://exampleorg-my.sharepoint.com/personal/alice_example_com/_layouts/15/onedrive.aspx?id=%2Fpersonal%2Falice_example_com%2FDocuments%2FNotes",
			want{"exampleorg-my.sharepoint.com", "/personal/alice_example_com", S("Documents", "Notes"), "view", "", false, ""}},
		{"https://exampleorg.sharepoint.com/sites/ProjectAlpha/_layouts/15/download.aspx?SourceUrl=%2Fsites%2FProjectAlpha%2FShared%20Documents%2FSpec.pdf",
			want{h, "/sites/ProjectAlpha", S("Shared Documents", "Spec.pdf"), "view", "", false, ""}},
		{"https://exampleorg.sharepoint.com/sites/ProjectAlpha/_layouts/15/WopiFrame.aspx?sourcedoc=/sites/ProjectAlpha/Shared%20Documents/Q3.docx&action=default",
			want{h, "/sites/ProjectAlpha", S("Shared Documents", "Q3.docx"), "layouts", "", false, ""}},
		{"https://exampleorg.sharepoint.com/sites/ProjectAlpha/_layouts/15/Doc.aspx?sourcedoc={5A1B2C3D-0000-1111-2222-333344445555}&file=Q3.docx&action=default",
			want{h, "/sites/ProjectAlpha", nil, "layouts", "", true, "Q3.docx"}},
		{"https://exampleorg.sharepoint.com/_layouts/15/AccessDenied.aspx?Source=https%3A%2F%2Fexampleorg.sharepoint.com%2Fsites%2FProjectAlpha%2FShared%20Documents%2FPlans",
			want{h, "/sites/ProjectAlpha", S("Shared Documents", "Plans"), "path", "", false, ""}},
		// Teams
		{"https://teams.microsoft.com/l/file/5A1B2C3D-0000-1111-2222-333344445555?tenantId=00000000-0000-0000-0000-000000000000&fileType=docx&objectUrl=https%3A%2F%2Fexampleorg.sharepoint.com%2Fsites%2FProjectAlpha%2FShared%20Documents%2FGeneral%2FPlan.docx&baseUrl=https%3A%2F%2Fexampleorg.sharepoint.com%2Fsites%2FProjectAlpha&serviceName=teams&threadId=19:abc@thread.tacv2&groupId=0000",
			want{h, "/sites/ProjectAlpha", S("Shared Documents", "General", "Plan.docx"), "teams", "", false, ""}},
		{"https://teams.microsoft.com/_#/files/General?threadId=19%3Aabc%40thread.tacv2&ctx=channel&context=General&rootfolder=%252Fsites%252FProjectAlpha%252FShared%2520Documents%252FGeneral",
			want{"", "/sites/ProjectAlpha", S("Shared Documents", "General"), "teams", "", false, ""}},
		// what a paste brings along
		{"  <https://exampleorg.sharepoint.com/sites/ProjectAlpha/Shared%20Documents/Plans>. ",
			want{h, "/sites/ProjectAlpha", S("Shared Documents", "Plans"), "path", "", false, ""}},
		{"\"exampleorg.sharepoint.com/sites/ProjectAlpha/Shared%20Documents\"",
			want{h, "/sites/ProjectAlpha", S("Shared Documents"), "path", "", false, ""}},
		{"https://exampleorg.sharepoint.com/sites/ProjectAlpha/Shared%20Doc\numents/Plans",
			want{h, "/sites/ProjectAlpha", S("Shared Documents", "Plans"), "path", "", false, ""}},
		{"https://sharepoint.example.com/sites/ProjectAlpha/Shared%20Documents", // on-premises farm
			want{"sharepoint.example.com", "/sites/ProjectAlpha", S("Shared Documents"), "path", "", false, ""}},
	}
	for _, c := range cases {
		l, err := parseSharePointLink(c.in)
		if err != nil {
			t.Errorf("%q: %v", c.in, err)
			continue
		}
		got := want{l.Host, l.Web, l.Segs, l.Form, l.Kind, l.NoLocation, l.File}
		if !reflect.DeepEqual(got, c.w) {
			t.Errorf("%q:\n got %+v\nwant %+v", c.in, got, c.w)
		}
	}
}

func TestParseSharePointLinkRefuses(t *testing.T) {
	for _, in := range []string{
		"", "   ", "hello", "https://example.com/sites/ProjectAlpha/Shared%20Documents",
		"ftp://exampleorg.sharepoint.com/sites/x", "file:///Users/alice/Documents",
		"https://teams.microsoft.com/l/channel/19%3Aabc%40thread.tacv2/General?groupId=1", // no file in it
		"https://exampleorg.sharepoint.com/sites/ProjectAlpha/Shared%20Documents/%2E%2E/%2E%2E/etc",
		"https://exampleorg.sharepoint.com/sites/ProjectAlpha/Shared%20Documents/a%2Fb",
		"https://exampleorg.sharepoint.com/sites/ProjectAlpha/Shared%20Documents/a%00b",
		"https://exampleorg.sharepoint.com/sites/ProjectAlpha/Forms/AllItems.aspx?id=/sites/ProjectAlpha/../../x",
		"https://evil.example.com/?objectUrl=https://exampleorg.sharepoint.com/sites/a",
		"javascript:alert(1)",
	} {
		if l, err := parseSharePointLink(in); err == nil {
			t.Errorf("%q parsed: %+v", in, l)
		}
	}
}

func TestSPLinkURL(t *testing.T) {
	got := spLinkURL("exampleorg.sharepoint.com", "/sites/ProjectAlpha", []string{"Shared Documents", "Q3 & Co #1.docx"})
	want := "https://exampleorg.sharepoint.com/sites/ProjectAlpha/Shared%20Documents/Q3%20&%20Co%20%231.docx"
	if got != want {
		t.Errorf("got %s", got)
	}
	// round trip
	l, err := parseSharePointLink(got)
	if err != nil || l.Segs[1] != "Q3 & Co #1.docx" {
		t.Errorf("%+v %v", l, err)
	}
	if s := (spLink{Web: "/sites/ProjectAlpha"}).Site(); s != "ProjectAlpha" {
		t.Error(s)
	}
	if !strings.HasPrefix(webLinkFor(" exampleorg.sharepoint.com/:f:/s/ProjectAlpha/Ek "), "https://exampleorg.sharepoint.com/") {
		t.Error("webLinkFor")
	}
}
