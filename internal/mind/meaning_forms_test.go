package mind

import (
	"context"
	"strings"
	"testing"
)

// filler is text that pushes a word out of a file's candidate tokens, so
// that only the passage index (BM25) can find it.
func filler(n int) string {
	var words []string
	for _, a := range "bcdfghjk" {
		for _, c := range "lmnpr" {
			words = append(words, "harb"+string(a)+"o"+string(c)+"ur")
		}
	}
	var b strings.Builder
	for i := 0; i < n; i++ {
		b.WriteString(words[i%len(words)])
		b.WriteString(" ")
	}
	return b.String()
}

func resultFor(rs []Result, path string) (Result, bool) {
	for _, r := range rs {
		if r.Path == path {
			return r, true
		}
	}
	return Result{}, false
}

// Search by meaning finds the text of a document in other forms of the
// query's words (E4), like Ask and chat do, and says which word its text
// mentions.
func TestMeaningContentWordForms(t *testing.T) {
	f := newFix(t)
	notes := f.write("Documents/Work/Notes 7.txt", filler(400)+" smluvní pokuty za zpoždění dodávky "+filler(400), 0)
	f.write("Documents/Other/Recipes.txt", "bread and soup", 0)
	f.index()
	f.m.IndexPassagesNow(context.Background())
	res, err := f.m.SearchMeaning("pokuta", MeaningOptions{})
	if err != nil {
		t.Fatal(err)
	}
	r, ok := resultFor(res.Results, notes)
	if !ok {
		t.Fatalf("a text with another form of the word is not found: %+v", res.Results)
	}
	if !strings.Contains(r.Why, "“pokuta”") {
		t.Errorf("why %q does not name the word", r.Why)
	}
}

// A document-type word in a search with other words does not drop the files
// of other types: "smlouvy pokuta" finds notes that mention both words. On
// its own (or with a date) it still lists the files of that type.
func TestMeaningDoctypeWordWithOtherWords(t *testing.T) {
	f := newFix(t)
	notes := f.write("Documents/Work/Notes 7.txt", "poznámky z jednání: smlouvy obsahují pokuta za zpoždění", 0)
	contract := f.write("Documents/Work/Smlouva o dílo.txt", "smluvní strany se dohodly na pokuta a termínu", 0)
	other := f.write("Documents/Work/Smlouva nájemní.txt", "nájem bytu", 0)
	f.write("Documents/Other/Recipes.txt", "bread and soup", 0)
	f.index()
	f.m.IndexPassagesNow(context.Background())

	res, err := f.m.SearchMeaning("smlouvy pokuta", MeaningOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := resultFor(res.Results, notes); !ok {
		t.Fatalf("notes with both words not found: %+v", res.Results)
	}
	if _, ok := resultFor(res.Results, contract); !ok {
		t.Fatalf("the contract is not found: %+v", res.Results)
	}
	if len(res.Results) > 0 && res.Results[0].Path != contract && res.Results[0].Path != notes {
		t.Errorf("first result %s", res.Results[0].Path)
	}
	for _, r := range res.Results {
		if strings.Contains(r.Name, "Recipes") {
			t.Errorf("unrelated result %+v", r)
		}
	}

	// the doctype word alone: the files of that type
	res, err = f.m.SearchMeaning("smlouvy", MeaningOptions{})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, r := range res.Results {
		got[r.Path] = true
	}
	if !got[contract] || !got[other] || got[notes] {
		t.Errorf("doctype alone: %+v", res.Results)
	}
}
