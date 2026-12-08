package mind

import (
	"fmt"
	"strings"
	"testing"
)

// key returns the key of a word written as a person types it.
func keyOf(w string, l Lang) string {
	toks := Tokens(w)
	if len(toks) != 1 {
		panic(w)
	}
	return stemWord(toks[0], l)
}

func TestWordFormsSameKey(t *testing.T) {
	cases := []struct {
		l     Lang
		forms string // forms that must share one key
	}{
		{LangEN, "contract contracts"},
		{LangEN, "invoice invoices invoiced invoicing"},
		{LangEN, "company companies"},
		{LangEN, "meeting meetings"},
		{LangEN, "make making"},
		{LangEN, "run running"},
		{LangEN, "box boxes"},
		{LangEN, "class classes"},
		{LangEN, "agree agreed"},
		{LangEN, "report reports reported reporting"},
		{LangEN, "plan planned planning plans"},
		{LangDE, "Rechnung Rechnungen"},
		{LangDE, "Vertrag Verträge Verträgen Vertrags Vertrages"},
		{LangDE, "Kunde Kunden"},
		{LangDE, "Haus Hauses Häuser Häusern"},
		{LangDE, "Mitarbeiter Mitarbeitern Mitarbeiters"},
		{LangDE, "Kundin Kundinnen"},
		{LangDE, "Straße Strasse Straßen"},
		{LangDE, "Prüfung Pruefung Prüfungen"},
		{LangDE, "Angebot Angebote Angeboten Angebots"},
		{LangDE, "Nummer Nummern"},
		{LangCS, "smlouva smlouvy smlouvě smlouvu smlouvou smlouvami smlouvách"},
		{LangCS, "faktura faktury faktuře fakturu fakturou fakturami fakturách"},
		{LangCS, "Vzorák Vzoráka Vzorákovi Vzorákem"},
		{LangCS, "účet účtu účty účtem"},
		{LangCS, "Praha Praze Prahy"},
		{LangCS, "projekt projektu projekty projektem projektech"},
		{LangCS, "zákazník zákazníka zákazníkovi zákazníci zákazníků"},
		{LangCS, "smlouva smlouve smlouvach"}, // typed without diacritics
		{LangCS, "dokument dokumentu dokumenty dokumentem dokumentech"},
	}
	for _, c := range cases {
		forms := strings.Fields(c.forms)
		want := keyOf(forms[0], c.l)
		for _, f := range forms[1:] {
			if got := keyOf(f, c.l); got != want {
				t.Errorf("%s: %q → %q, %q → %q: want one key", c.l, forms[0], want, f, got)
			}
		}
	}
}

func TestWordFormsMustNotMatch(t *testing.T) {
	cases := []struct {
		l    Lang
		a, b string
	}{
		{LangEN, "news", "new"}, // "new" is a stop word anyway; the key must not be "new"
		{LangEN, "business", "busy"},
		{LangEN, "status", "state"},
		{LangEN, "analysis", "analyst"},
		{LangEN, "series", "serious"},
		{LangEN, "bus", "business"},
		{LangDE, "Rechnung", "Rechner"},
		{LangDE, "Daten", "Datum"},
		{LangDE, "Bestellung", "Bestand"},
		{LangDE, "Kunde", "Kunst"},
		{LangCS, "faktura", "fakt"},
		{LangCS, "smlouva", "slovo"},
		{LangCS, "les", "lesk"},
		{LangCS, "kniha", "knihovna"},
		{LangCS, "ucet", "ucel"},
	}
	for _, c := range cases {
		ka, kb := keyOf(c.a, c.l), keyOf(c.b, c.l)
		if ka == kb {
			t.Errorf("%s: %q and %q share the key %q", c.l, c.a, c.b, ka)
		}
	}
	if k := keyOf("news", LangEN); k == "new" {
		t.Errorf("news → %q", k)
	}
	// digits, short words and other scripts are kept as they are
	for _, w := range []string{"2024", "v2", "abc", "Москва", "東京"} {
		toks := Tokens(w)
		for _, l := range stemLangs {
			if k := stemWord(toks[0], l); k != toks[0] {
				t.Errorf("%s: %q → %q, want it kept", l, w, k)
			}
		}
	}
}

func TestDetectLang(t *testing.T) {
	cases := []struct {
		text string
		want Lang
	}{
		{"The contract for Example Ltd is attached and it will be signed this week.", LangEN},
		{"Die Rechnung für Example GmbH ist beigefügt und wird nächste Woche bezahlt.", LangDE},
		{"Smlouva pro Example s.r.o. je v příloze a bude podepsána příští týden.", LangCS},
		{"Smlouva pro Example je v priloze a bude podepsana pristi tyden.", LangCS},
		{"Größe Überweisung Änderung", LangDE},
		{"Řešení úkolů", LangCS},
		{"Example Ltd 2024 Q3", LangUnknown},
		{"", LangUnknown},
		{"smlouva", LangUnknown},
	}
	for _, c := range cases {
		if got := DetectLang(c.text); got != c.want {
			t.Errorf("DetectLang(%q) = %v, want %v", c.text, got, c.want)
		}
	}
}

func TestSameWordForm(t *testing.T) {
	yes := [][2]string{{"invoice", "invoices"}, {"rechnung", "rechnungen"}, {"smlouva", "smlouvy"}, {"vzorak", "vzorakovi"}, {"report", "report"}}
	no := [][2]string{{"data", "datum"}, {"fakt", "faktura"}, {"art", "arts"}, {"plan", "planet"}, {"note", "notebook"}}
	for _, p := range yes {
		if !sameWordForm(p[0], p[1]) {
			t.Errorf("sameWordForm(%q, %q) = false", p[0], p[1])
		}
	}
	for _, p := range no {
		if sameWordForm(p[0], p[1]) {
			t.Errorf("sameWordForm(%q, %q) = true", p[0], p[1])
		}
	}
}

func TestTermMatcherKeepsOriginalWords(t *testing.T) {
	tm := newTermMatcher("Kde je smlouva?", nil)
	got := tm.found("Podle smlouvy a ve smlouvě s firmou Example je lhůta 30 dní.", 10)
	if fmt.Sprint(got) != "[smlouvy smlouvě]" {
		t.Errorf("found = %v", got)
	}
	if fmt.Sprint(tm.words) != "[kde smlouva]" {
		t.Errorf("words = %v", tm.words)
	}
}
