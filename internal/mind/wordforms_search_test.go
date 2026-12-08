package mind

import (
	"context"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// formsCorpus is a small mixed-language corpus (dummy names only).
var formsCorpus = map[string]string{
	"/cs/smlouva.txt":    "Podle smlouvy s firmou Example s.r.o. je výpovědní lhůta tři měsíce. Ve smlouvě je také uvedena pokuta.",
	"/cs/faktury.txt":    "Všechny faktury za rok 2026 jsou zaplaceny. U faktur od Example je splatnost 30 dní.",
	"/cs/ucet.txt":       "Platby přicházejí na účet u banky. Z účtu se strhávají poplatky.",
	"/cs/fakt.txt":       "To je fakt zajímavé, ale nemá to s ničím souvislost.",
	"/de/rechnung.txt":   "Die Rechnung für Example GmbH ist beigefügt. Bitte geben Sie bei der Zahlung die Nummer der Rechnung an.",
	"/de/vertrag.txt":    "Die Verträge mit unseren Kunden werden jedes Jahr geprüft und bei Bedarf angepasst.",
	"/de/strom.txt":      "Die Stromrechnung für das Büro ist höher als im letzten Jahr, weil der Strom teurer geworden ist.",
	"/de/nummer.txt":     "Die Rechnungsnummer steht oben rechts auf jedem Beleg und wird für die Buchung benötigt.",
	"/de/strasse.txt":    "Das Büro liegt in der Hauptstraße und ist mit der Bahn gut zu erreichen.",
	"/de/rechner.txt":    "Der neue Rechner im Büro ist schneller als der alte und hat mehr Speicher.",
	"/en/invoices.txt":   "All invoices for Example Ltd were sent on Monday and the payments are expected this month.",
	"/en/meeting.txt":    "The meetings with Alice are planned for the spring and they will cover the budget.",
	"/en/notebook.txt":   "The notebook on the desk has the plans for the kickoff with Project Alpha.",
	"/en/book.txt":       "This book about gardening was a present from Alice and it has many pictures.",
	"/en/companies.txt":  "Several companies have applied for the tender and their offers are being reviewed.",
	"/mixed/untitled.md": "Example Ltd Q3 2026",
}

func formsIndex() *BM25 {
	x := NewBM25()
	for _, f := range sortedKeys(formsCorpus) {
		x.Add(f, []string{formsCorpus[f]})
	}
	return x
}

func searchForms(x *BM25, q string) []string {
	g, _ := x.queryGroups(q)
	var out []string
	for _, h := range x.SearchGroups(g, 10, nil) {
		out = append(out, h.File)
	}
	return out
}

func TestWordFormsRecall(t *testing.T) {
	x := formsIndex()
	cases := []struct {
		q, want string
		top     bool // must be the best hit
	}{
		// Czech: case endings and missing diacritics
		{"smlouva", "/cs/smlouva.txt", true},
		{"smlouvami", "/cs/smlouva.txt", true},
		{"smlouve", "/cs/smlouva.txt", true},
		{"faktura", "/cs/faktury.txt", true},
		{"fakturách", "/cs/faktury.txt", true},
		{"účty", "/cs/ucet.txt", true},
		{"ucet", "/cs/ucet.txt", true},
		// German: plural and case endings, umlauts, ß
		{"Rechnungen", "/de/rechnung.txt", false},
		{"Vertrag", "/de/vertrag.txt", true},
		{"Kunde", "/de/vertrag.txt", true},
		{"Hauptstrasse", "/de/strasse.txt", true},
		// German compounds, both ways
		{"Rechnungsnummer", "/de/nummer.txt", true}, // the compound as written comes first
		{"Rechnungsnummer", "/de/rechnung.txt", false},
		{"Rechnung", "/de/nummer.txt", false},
		{"Rechnung", "/de/strom.txt", false},
		{"Nummern", "/de/nummer.txt", false},
		// English
		{"invoice", "/en/invoices.txt", true},
		{"invoicing", "/en/invoices.txt", true},
		{"meeting plan", "/en/meeting.txt", true},
		{"company", "/en/companies.txt", true},
		{"offer reviews", "/en/companies.txt", true},
	}
	for _, c := range cases {
		got := searchForms(x, c.q)
		found := false
		for _, f := range got {
			found = found || f == c.want
		}
		if !found || c.top && got[0] != c.want {
			t.Errorf("%q: got %v, want %s (top %v)", c.q, got, c.want, c.top)
		}
	}
}

func TestWordFormsMustNotRetrieve(t *testing.T) {
	x := formsIndex()
	cases := []struct{ q, not string }{
		{"faktura", "/cs/fakt.txt"},        // faktura is not fakt
		{"fakt", "/cs/faktury.txt"},        // and the other way round
		{"Rechnung", "/de/rechner.txt"},    // a bill is not a computer
		{"Rechner", "/de/rechnung.txt"},    // and the other way round
		{"book", "/en/notebook.txt"},       // English words are not split into compounds
		{"note", "/en/notebook.txt"},       // nor joined to them
		{"Strom", "/de/rechnung.txt"},      // a part only finds the compounds it is in
		{"news", "/en/meeting.txt"},        // news is not new
		{"Bahnhof", "/de/strasse.txt"},     // no split without both parts in the index
		{"Nummernschild", "/de/strom.txt"}, // a part that is not in the index does not split
	}
	for _, c := range cases {
		for _, f := range searchForms(x, c.q) {
			if f == c.not {
				t.Errorf("%q found %s", c.q, c.not)
			}
		}
	}
	if p := x.splitCompound("notebook"); p != nil {
		t.Errorf("English word split: %v", p)
	}
	if p := x.splitCompound("rechnungsnummer"); fmt.Sprint(p) != "[rechnung nummer]" {
		t.Errorf("split = %v", p)
	}
	if p := x.splitCompound("stromrechnung"); fmt.Sprint(p) != "[strom rechnung]" {
		t.Errorf("split = %v", p)
	}
}

// Words as written still rank first, and plain English queries behave as
// before (each word counts on its own, exact words win).
func TestWordFormsExactFirstAndEnglishUnchanged(t *testing.T) {
	x := NewBM25()
	x.Add("/exact", []string{"The contract was signed by both parties."})
	x.Add("/form", []string{"The contracts were signed by both parties."})
	got := searchForms(x, "contract")
	if len(got) != 2 || got[0] != "/exact" {
		t.Errorf("exact form not first: %v", got)
	}
	got = searchForms(x, "contracts")
	if len(got) != 2 || got[0] != "/form" {
		t.Errorf("exact form not first: %v", got)
	}
	// Search (terms as given) still matches words only as written
	if h := x.Search([]string{"contract"}, 10, nil); len(h) != 1 || h[0].File != "/exact" {
		t.Errorf("Search = %+v", h)
	}
}

func TestPassageLangStored(t *testing.T) {
	x := formsIndex()
	want := map[string]Lang{"/cs/smlouva.txt": LangCS, "/de/rechnung.txt": LangDE, "/en/invoices.txt": LangEN, "/mixed/untitled.md": LangUnknown}
	for f, l := range want {
		if d := x.Docs[x.ByFile[f][0]]; d.Lang != l {
			t.Errorf("%s: lang %v, want %v", f, d.Lang, l)
		}
	}
	// a passage of a known language gets only its own language's keys
	if _, ok := x.Post["~smlouv"]; !ok {
		t.Error("no Czech key term")
	}
	if _, ok := x.Post["~smlouvy"]; ok {
		t.Error("an English key of a Czech word was indexed")
	}
}

// End to end through the Mind: Czech, German and English questions find
// the forms; the highlighted words are the words as written in the source.
func TestRetrieveWordForms(t *testing.T) {
	f := newFix(t)
	f.m.SetModels(&testModels{})
	f.m.SetOSText(nil)
	f.write("Documents/Alpha/smlouva.txt", "Podle smlouvy s firmou Example je výpovědní lhůta tři měsíce. Ve smlouvě je také uvedena pokuta za prodlení.", 0)
	f.write("Documents/Alpha/rechnung.txt", "Die Rechnung für Example GmbH ist beigefügt. Bitte geben Sie bei der Zahlung die Nummer der Rechnung an.", 0)
	f.write("Documents/Alpha/invoices.txt", "All invoices for Example Ltd were sent on Monday and the payments are expected this month.", 0)
	f.write("Documents/Alpha/lunch.txt", "Lunch is at noon in the small room next to the kitchen.", 0)
	f.index()
	f.m.IndexPassagesNow(context.Background())
	cases := []struct {
		q, file string
		terms   []string // must be among the highlighted words
	}{
		{"Jaká je výpovědní lhůta ve smlouvách?", "smlouva.txt", []string{"smlouvy", "smlouvě"}},
		{"Wo steht die Rechnungsnummer?", "rechnung.txt", []string{"rechnung", "nummer"}},
		{"which invoice was sent?", "invoices.txt", []string{"invoice", "invoices"}},
	}
	for _, c := range cases {
		res, err := f.m.Retrieve(context.Background(), c.q, ChatScope{}, 4, nil)
		if err != nil || len(res.Sources) == 0 || res.Sources[0].Name != c.file {
			t.Errorf("%q: %v %+v", c.q, err, res.Sources)
			continue
		}
		have := map[string]bool{}
		for _, w := range res.Terms {
			have[w] = true
		}
		for _, w := range c.terms {
			if !have[w] {
				t.Errorf("%q: terms %v lack %q", c.q, res.Terms, w)
			}
		}
		if !strings.Contains(HighlightTerms(res.Sources[0].Snippet, res.Terms), "**") {
			t.Errorf("%q: nothing highlighted in %q", c.q, res.Sources[0].Snippet)
		}
	}
	pv, err := f.m.PassageAt(filepath.Join(f.docs, "Alpha", "smlouva.txt"), 0, "", "smlouva")
	if err != nil || !strings.Contains(strings.Join(pv.Terms, " "), "smlouvě") {
		t.Errorf("passage terms = %v %v", pv.Terms, err)
	}
}

// A format 1 index (no word keys) is converted: a copy is kept, the word
// index is built again from the stored passages (no file is read again) and
// finds the forms.
func TestPassageIndexFormat1Converted(t *testing.T) {
	f := newFix(t)
	f.m.SetModels(&testModels{})
	f.m.SetOSText(nil)
	f.write("Documents/Alpha/vertrag.txt", "Die Verträge mit unseren Kunden werden jedes Jahr geprüft.", 0)
	f.index()
	f.m.IndexPassagesNow(context.Background())
	ps := f.m.passages()
	if err := ps.save(true); err != nil {
		t.Fatal(err)
	}
	f.m.Close()
	// write the index back as format 1 would have: words only
	var d passageIndexDisk
	if err := readGobGz(ps.indexPath(), &d); err != nil {
		t.Fatal(err)
	}
	old := &BM25{Post: map[string][]BM25Post{}, ByFile: map[string][]int32{}}
	for p := range d.Files {
		var doc passageDoc
		if err := readGobGz(ps.docPath(d.Files[p].Key), &doc); err != nil {
			t.Fatal(err)
		}
		for i, pa := range doc.Passages {
			toks := ContentTokens(pa.Text)
			id := int32(len(old.Docs))
			old.Docs = append(old.Docs, BM25Doc{File: p, Idx: int32(i), Len: int32(len(toks)), Live: true})
			tf := map[string]int{}
			for _, tk := range toks {
				tf[tk]++
			}
			for tk, c := range tf {
				old.Post[tk] = append(old.Post[tk], BM25Post{Doc: id, TF: uint16(c)})
			}
			old.ByFile[p] = append(old.ByFile[p], id)
			old.LiveN++
			old.TotalLen += int64(len(toks))
		}
	}
	d.Version, d.BM = 1, old
	if err := writeGobGz(ps.indexPath(), &d); err != nil {
		t.Fatal(err)
	}
	f.reopen()
	f.m.SetModels(&testModels{})
	f.m.SetOSText(nil)
	res, err := f.m.Retrieve(context.Background(), "Vertrag", ChatScope{}, 4, nil)
	if err != nil || len(res.Sources) == 0 || res.Sources[0].Name != "vertrag.txt" {
		t.Fatalf("converted index does not find the form: %v %+v", err, res.Sources)
	}
	if c, _ := filepath.Glob(f.m.passages().indexPath() + ".v1"); len(c) != 1 {
		t.Errorf("no copy of the format 1 index kept: %v", c)
	}
	if n := f.m.IndexPassagesNow(context.Background()); n != 0 {
		t.Errorf("conversion read %d files again", n)
	}
	if err := f.m.passages().save(true); err != nil {
		t.Fatal(err)
	}
	var back passageIndexDisk
	if err := readGobGz(f.m.passages().indexPath(), &back); err != nil || back.Version != passageStoreVersion {
		t.Errorf("saved format %d %v", back.Version, err)
	}
	if c, _ := filepath.Glob(f.m.passages().indexPath() + ".v1"); len(c) != 0 {
		t.Errorf("copy kept after the new index was proven: %v", c)
	}
}

func TestEntityWordForms(t *testing.T) {
	g := newGraph()
	g.ensureEntity(TypeCustomer, "Vzorák", "rules", 1)
	g.ensureEntity(TypeProject, "Project Alpha", "rules", 1)
	g.ensureEntity(TypeDoctype, "Rechnung", "rules", 1)
	g.ensureEntity(TypeCustomer, "Art", "rules", 1)
	cases := []struct {
		phrase string
		want   string // entity id ("" = none)
	}{
		{"Vzoráka", "e:customer:vzorak"},
		{"Vzorákovi", "e:customer:vzorak"},
		{"vzorakem", "e:customer:vzorak"},
		{"Project Alphas", "e:project:project-alpha"},
		{"projects alpha", "e:project:project-alpha"},
		{"Rechnungen", "e:doctype:rechnung"},
		{"arts", ""},    // short names match only as written
		{"Novotný", ""}, // another name
		{"Nová", ""},    // a shorter word is no form of it
	}
	for _, c := range cases {
		id, _, ok := g.entityByForm(Tokens(c.phrase), false)
		if c.want == "" && ok || c.want != "" && id != c.want {
			t.Errorf("%q → %q %v, want %q", c.phrase, id, ok, c.want)
		}
	}
	// the cache follows renames and removals
	g.remove("e:customer:vzorak")
	if _, _, ok := g.entityByForm(Tokens("Vzoráka"), false); ok {
		t.Error("removed entity still found by a form")
	}
}

func TestKeywordQueryWordForms(t *testing.T) {
	f := newFix(t)
	f.m.mu.Lock()
	f.m.g.ensureEntity(TypeCustomer, "Vzorák", "rules", 1)
	f.m.mu.Unlock()
	sq := f.m.KeywordQuery("soubory od Vzoráka")
	if len(sq.Entities) != 1 || sq.Entities[0] != "e:customer:vzorak" {
		t.Errorf("keyword query = %+v", sq)
	}
}

func TestFileNameTargetingForms(t *testing.T) {
	if !tokenMatch("rechnungen", "rechnung") || !tokenMatch("smlouvy", "smlouva") {
		t.Error("forms of a word do not name a file")
	}
	if tokenMatch("rechner", "rechnung") {
		t.Error("rechner names rechnung")
	}
	tm := newTermMatcher("Wie hoch sind die Rechnungen?", nil)
	if b := fileNameBoost("Rechnung 2026.pdf", tm); b <= 1 {
		t.Errorf("file name boost = %v", b)
	}
	if b := fileNameBoost("Rechner.pdf", tm); b != 1 {
		t.Errorf("file name boost for another word = %v", b)
	}
}

func TestLexicalVectorForms(t *testing.T) {
	a := LexicalVector("The contracts were signed and the invoices were paid.")
	b := LexicalVector("The contract was signed and the invoice was paid.")
	if c := Cosine(a, b); c < 0.9 {
		t.Errorf("forms of the same words: cosine %.2f", c)
	}
	cs1 := LexicalVector("Smlouva s firmou Example je podepsána a faktura je zaplacena.")
	cs2 := LexicalVector("Podle smlouvy s firmou Example byla faktury zaplaceny.")
	if c := Cosine(cs1, cs2); c < 0.5 {
		t.Errorf("Czech forms: cosine %.2f", c)
	}
	other := LexicalVector("Lunch is at noon in the small room next to the kitchen.")
	if c := Cosine(a, other); c > 0.2 {
		t.Errorf("unrelated texts: cosine %.2f", c)
	}
}

func TestRequeueOldLexical(t *testing.T) {
	f := newFix(t)
	p := f.write("Documents/a.txt", "hello world", 0)
	f.index()
	f.m.mu.Lock()
	id := f.m.g.byPath[p]
	f.m.vecs[id] = Vec{Model: "lexical:v1", V: make([]float32, LexicalDims)}
	f.m.mu.Unlock()
	if n := f.m.requeueOldLexical(); n != 1 {
		t.Fatalf("queued %d", n)
	}
	f.m.ProcessAll()
	f.m.mu.RLock()
	got := f.m.vecs[id].Model
	f.m.mu.RUnlock()
	if got != LexicalModelID {
		t.Errorf("vector model after reading again = %q", got)
	}
}

// synthDocs makes n synthetic documents, a third each Czech, German and
// English: common words with their forms, plus a few thousand made-up
// words per language with that language's endings (a vocabulary of tens of
// thousands of terms, like a real index).
func synthDocs(n int) [][]string {
	cs := strings.Fields("smlouva smlouvy smlouvě smlouvou faktura faktury fakturu účet účtu účty projekt projektu projekty zákazník zákazníka zákazníkovi platba platby platbu termín termínu dodávka dodávky a je se na ze pro jsou jako ale podle")
	de := strings.Fields("Rechnung Rechnungen Rechnungsnummer Vertrag Verträge Vertrags Kunde Kunden Kundennummer Angebot Angebote Lieferung Lieferungen Zahlung Zahlungen Stromrechnung Mietvertrag der die das und ist nicht mit von für auf")
	en := strings.Fields("invoice invoices invoicing contract contracts customer customers payment payments delivery deliveries meeting meetings project projects planned planning report reports the and of is that for with are this")
	endings := [][]string{
		strings.Fields("a y ě u ou ami ách em ovi ů ích"),
		strings.Fields("e en er es n s ung ungen"),
		strings.Fields("s ed ing er ers ly"),
	}
	r := rand.New(rand.NewSource(7))
	syl := strings.Fields("ka lo mi ne ro sa tu ve bra dek fil gor hun jas kel mor pis rat sel tor vin zan")
	made := make([][]string, 3)
	for l := range made {
		for i := 0; i < 4000; i++ {
			var b strings.Builder
			for k := 0; k < 2+r.Intn(3); k++ {
				b.WriteString(syl[r.Intn(len(syl))])
			}
			made[l] = append(made[l], b.String())
		}
	}
	out := make([][]string, n)
	for i := range out {
		l := i % 3
		voc := [][]string{cs, de, en}[l]
		np := 1 + r.Intn(4)
		for p := 0; p < np; p++ {
			var b strings.Builder
			for w := 0; w < 120; w++ {
				if r.Intn(3) == 0 {
					b.WriteString(made[l][r.Intn(len(made[l]))] + endings[l][r.Intn(len(endings[l]))])
				} else {
					b.WriteString(voc[r.Intn(len(voc))])
				}
				if r.Intn(9) == 0 {
					fmt.Fprintf(&b, " Example%d", r.Intn(500))
				}
				b.WriteByte(' ')
			}
			out[i] = append(out[i], b.String())
		}
	}
	return out
}

// TestWordFormsIndexImpact measures the index with word forms on a few
// thousand synthetic documents (STROM_MEASURE=1 prints the numbers; the
// test itself only checks that the index stays modest).
func TestWordFormsIndexImpact(t *testing.T) {
	docs := synthDocs(3000)
	x := NewBM25()
	for i, d := range docs {
		x.Add(fmt.Sprintf("/d/%d.txt", i), d)
	}
	path := filepath.Join(t.TempDir(), "i.gob.gz")
	if err := writeGobGz(path, x); err != nil {
		t.Fatal(err)
	}
	st, _ := os.Stat(path)
	keys, terms, posts, keyPosts := 0, len(x.Post), 0, 0
	for k, ps := range x.Post {
		posts += len(ps)
		if strings.HasPrefix(k, stemPrefix) {
			keys++
			keyPosts += len(ps)
		}
	}
	if os.Getenv("STROM_MEASURE") != "" {
		t.Logf("docs %d passages %d: terms %d (keys %d), postings %d (keys %d, %.0f %%), index %d bytes",
			len(docs), len(x.Docs), terms, keys, posts, keyPosts, 100*float64(keyPosts)/float64(posts), st.Size())
	}
	if float64(keyPosts) > 0.8*float64(posts-keyPosts) {
		t.Errorf("word keys add %d postings to %d", keyPosts, posts-keyPosts)
	}
}

func BenchmarkBM25AddWordForms(b *testing.B) {
	docs := synthDocs(3000)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		x := NewBM25()
		for j, d := range docs {
			x.Add(fmt.Sprintf("/d/%d.txt", j), d)
		}
	}
}

func BenchmarkQueryWordForms(b *testing.B) {
	docs := synthDocs(3000)
	x := NewBM25()
	for j, d := range docs {
		x.Add(fmt.Sprintf("/d/%d.txt", j), d)
	}
	qs := []string{"Wo ist die Rechnungsnummer der Stromrechnung?", "Kde je smlouva se zákazníkem?", "which invoices were planned"}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		q := qs[i%len(qs)]
		g, _ := x.queryGroups(q)
		x.SearchGroups(g, 40, nil)
	}
}
