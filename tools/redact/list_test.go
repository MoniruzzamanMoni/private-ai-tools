package redact

import (
	"bytes"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func open(t *testing.T, entries ...Entry) *List {
	t.Helper()
	l := &List{path: filepath.Join(t.TempDir(), "redact", "list.json")}
	if err := l.Create("correct horse"); err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if err := l.Add(e.Text, e.Type); err != nil {
			t.Fatal(err)
		}
	}
	return l
}

// share does what the page does: hide, then check the result.
func share(l *List, text string, items ...Item) (string, map[string]string, []string) {
	var found []choice
	for _, it := range items {
		found = append(found, choice{it, true})
	}
	hide, all := l.merge(text, found)
	for _, c := range all {
		hide = append(hide, c.Item)
	}
	pieces, real := Hide(text, hide)
	return clean(pieces), real, l.Left(pieces)
}

func TestListFindsEveryNotation(t *testing.T) {
	l := open(t, Entry{"Priya Nair", ""}, Entry{"Nair Design Ltd", ""}, Entry{"+880 1712-345678", ""}, Entry{"NL91 ABNA 0417 1643 00", ""}, Entry{"p.nair@mail.example", ""},
		Entry{"14 Elm Street, Bristol, BS1 4DJ", ""}, Entry{"Zoë Müller", ""}, Entry{"88-41207", ""}, Entry{"IBFD", "company"}, Entry{"4821", "id"}, Entry{"রহিম উদ্দিন", "person"}, Entry{"020 7946 0958", ""})
	for _, e := range l.Entries() {
		want := map[string]string{"Priya Nair": "person", "Nair Design Ltd": "company", "+880 1712-345678": "phone", "NL91 ABNA 0417 1643 00": "id", "p.nair@mail.example": "email",
			"14 Elm Street, Bristol, BS1 4DJ": "address", "Zoë Müller": "person", "88-41207": "id", "020 7946 0958": "phone"}[e.Text]
		if want != "" && e.Type != want {
			t.Errorf("%s was taken for %s", e.Text, e.Type)
		}
	}
	for _, text := range []string{
		"Priya Nair", "PRIYA NAIR", "priya  nair", "Priya\nNair", "Priya\u00a0Nair", "Priya-Nair", "priya_nair", "x_priya_nair_2", "PriyaNair", "Nair, Priya Nair", "Pri\u00adya Nair", "Priya Nair's", "(Priya Nair)", "Ｐｒｉｙａ Nair",
		"NAIR DESIGN LTD.", "Nair\tDesign Ltd",
		"+8801712345678", "01712345678", "01712-345678", "008801712345678", "+880 (0)1712 345 678", "tel:+880-1712-345-678", "০১৭১২৩৪৫৬৭৮",
		"+44 20 7946 0958", "0044 2079460958", "+44 (0)20 7946 0958", "(020) 7946-0958",
		"NL91ABNA0417164300", "nl91 abna 0417 1643 00", "IBAN:NL91-ABNA-0417-1643-00", "NL91 ABNA 0417\n1643 00",
		"P.Nair@Mail.Example", "mailto:p.nair@mail.example",
		"14 elm street, bristol, bs1 4dj", "14 Elm Street\nBristol\nBS1 4DJ", "14 Elm Street", "BS14DJ",
		"Zoe Muller", "ZOË MÜLLER", "Zoe\u0308 Mu\u0308ller", "order 8841207", "88 41207", "at IBFD.", "ibfd", "pin 4821", "রহিম উদ্দিন", "রহিম  উদ্দিন।",
	} {
		got, _, left := share(l, "Start "+text+" end")
		if len(left) > 0 || !strings.Contains(got, "_1]") || !strings.HasPrefix(got, "Start ") || !strings.HasSuffix(got, " end") {
			t.Errorf("%q became %q, left %q", text, got, left)
		}
	}
	for _, text := range []string{"Design is good", "48:21 hours", "48 21", "14 Elm", "Bristol", "the IBFDX plan", "8841 and 207", "in 2026", "14821", "call 01712-345679"} {
		if got, _, _ := share(l, text); got != text {
			t.Errorf("%q became %q", text, got)
		}
	}
	if got, _, _ := share(l, "in 2026 01712345678"); got != "in 2026 [PHONE_1]" {
		t.Error(got)
	}
}

func TestListKeepsOnePlaceholderForOneValue(t *testing.T) {
	l := open(t, Entry{"Priya Nair", ""}, Entry{"Grace Hill", ""})
	got, real, _ := share(l, "Dear Priya, PRIYA NAIR met Priya Nair. By the grace of Tom Hill, Hill won.", Item{Text: "Tom Hill", Type: "person", By: "model"})
	if got != "Dear [PERSON_1], [PERSON_1] met [PERSON_1]. By the grace of [PERSON_2], [PERSON_3] won." || len(real) != 3 {
		t.Error(got, real)
	}
	back, _ := Restore("Hi [PERSON_1]", real)
	if s := clean(back); s != "Hi PRIYA NAIR" {
		t.Error(s)
	}
}

// A longer detail next to a listed one must not leave a part of it behind.
func TestOverlap(t *testing.T) {
	l := open(t, Entry{"Priya Nair", ""}, Entry{"BS1 4DJ", "address"})
	got, _, left := share(l, "Ask Priya Nair Design Studio, 14 Elm Street, Bristol BS1 4DJ.", Item{Text: "Nair Design Studio", Type: "company"}, Item{Text: "14 Elm Street, Bristol BS1 4DJ", Type: "address"})
	if got != "Ask [PERSON_2] [COMPANY_1], [ADDRESS_2]." || len(left) > 0 {
		t.Error(got, left)
	}
}

func TestLeftSeesWhatHideMissed(t *testing.T) {
	l := open(t, Entry{"Priya Nair", ""})
	if left := l.Left([]Piece{{Text: "Hi PRIYA nair"}, {Text: "[PERSON_1]", Item: "x"}}); len(left) != 1 || left[0] != "Priya Nair" {
		t.Error(left)
	}
}

func TestListIsEncrypted(t *testing.T) {
	if k := hex.EncodeToString(keyFrom("correct horse", []byte("0123456789abcdef"), 5000)); k != "12802912b0555a34cfb2d63fb33a033adbeb9af90c43b306f46a8811696057e2" {
		t.Error("not PBKDF2", k)
	}
	l := open(t, Entry{"Priya Nair", "person"})
	b, err := os.ReadFile(l.path)
	if err != nil || bytes.Contains(b, []byte("Priya")) || bytes.Contains(b, []byte("horse")) {
		t.Fatal(err, string(b))
	}
	if i, _ := os.Stat(l.path); i.Mode().Perm() != 0o600 {
		t.Error(i.Mode())
	}
	next := &List{path: l.path} // the app was started again
	if next.State() != "locked" || len(next.Entries()) != 0 || next.Add("Tom Hill", "") == nil || next.Create("another word") == nil {
		t.Error("a locked list gives something away")
	}
	if err := next.Unlock("wrong horse"); err == nil || next.State() != "locked" {
		t.Error("opened with a wrong password")
	}
	if err := next.Unlock("correct horse"); err != nil || len(next.Entries()) != 1 {
		t.Error(err, next.Entries())
	}
	if next.Lock(); next.State() != "locked" || len(next.Entries()) != 0 {
		t.Error("still open")
	}
	if err := next.Delete(); err != nil || next.State() != "none" {
		t.Error(err, next.State())
	}
	if err := next.Create("short"); err == nil {
		t.Error("a short password")
	}
}

func TestAddAndRemove(t *testing.T) {
	l := open(t, Entry{"Priya Nair", ""}, Entry{"PRIYA  NAIR", "company"})
	if e := l.Entries(); len(e) != 1 || e[0] != (Entry{"PRIYA NAIR", "company"}) {
		t.Error(e)
	}
	for _, bad := range []string{"", "-", "Jo", "12", strings.Repeat("long ", 50)} {
		if l.Add(bad, "") == nil {
			t.Errorf("%q was added", bad)
		}
	}
	if l.Add("hunter2222", "secret") == nil {
		t.Error("a password was added")
	}
	if err := l.Remove("priya nair"); err != nil || len(l.Entries()) != 0 {
		t.Error(err, l.Entries())
	}
}
