package redact

import (
	"strings"
	"testing"
)

const mail = "From: Sam Carter <sam.carter@shop.example>\nOur customer Priya Nair (Nair Design Ltd) called about order 88-41207. Her number is +44 20 7946 0958.\nPriya saw an error at 14:05 from 10.20.3.44.\nThanks,\nSam"

func clean(p []Piece) string {
	s := ""
	for _, x := range p {
		s += x.Text
	}
	return s
}

func TestHideAndRestore(t *testing.T) {
	items := Collect(mail, []Item{{Text: "Sam Carter", Type: "person"}, {Text: "Priya Nair", Type: "person"}, {Text: "Nair Design Ltd", Type: "company"},
		{Text: "88-41207", Type: "id"}, {Text: "Invented Person", Type: "person"}})
	pieces, real := Hide(mail, items)
	got := clean(pieces)
	want := "From: [PERSON_1] <[EMAIL_1]>\nOur customer [PERSON_2] ([COMPANY_1]) called about order [ID_1]. Her number is [PHONE_1].\n[PERSON_2] saw an error at 14:05 from [IP_1].\nThanks,\n[PERSON_1]"
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	if len(real) != 7 {
		t.Errorf("%d placeholders: %v", len(real), real)
	}
	back, unknown := Restore("Hi [PERSON_2], sorry about ID_1. [PERSON_9] will call [PHONE_1].", real)
	if s := clean(back); s != "Hi Priya Nair, sorry about 88-41207. [PERSON_9] will call +44 20 7946 0958." || len(unknown) != 1 {
		t.Errorf("%s %v", s, unknown)
	}
}

func TestPatternsCatchWhatTheModelMissed(t *testing.T) {
	for text, want := range map[string]string{
		"mail a.b@c.example now": "email", "pay GB82 WEST 1234 5698 7654 32": "id", "card 4111 1111 1111 1111.": "id", "call 01712-345678": "phone",
		"call +880 1712-345678!": "phone", "from 10.0.0.7:": "ip", "key ghp_abcdefghijklmnopqrstuvwx1234": "secret", "Password: hunter22": "secret", "my pin is 4821": "secret",
	} {
		if got := Collect(text, nil); len(got) != 1 || got[0].Type != want {
			t.Errorf("%q: %+v", text, got)
		}
	}
	for _, text := range []string{"on 2026-12-14 at 14:05", "01-12-2026 14:05", "version 4.2.1", "it costs 1,200.50", "card 4111 1111 1111 1112", "300.1.1.1", "order 88-41207", "The pin fell off"} {
		if got := Collect(text, nil); len(got) != 0 {
			t.Errorf("%q: %+v", text, got)
		}
	}
}

func TestWordBoundaries(t *testing.T) {
	p, _ := Hide("Ann met Anna and Joanna. Ann left.", []Item{{Text: "Ann", Type: "person"}})
	if s := clean(p); s != "[PERSON_1] met Anna and Joanna. [PERSON_1] left." {
		t.Error(s)
	}
	p, _ = Hide("রহিম Émile Émilee", []Item{{Text: "Émile", Type: "person"}})
	if s := clean(p); s != "রহিম [PERSON_1] Émilee" {
		t.Error(s)
	}
}

func TestSharedFirstName(t *testing.T) {
	p, real := Hide("Sam Carter and Sam Hill met. Sam paid.", []Item{{Text: "Sam Carter", Type: "person"}, {Text: "Sam Hill", Type: "person"}})
	if s := clean(p); s != "[PERSON_1] and [PERSON_2] met. [PERSON_3] paid." || real["[PERSON_3]"] != "Sam" {
		t.Error(s, real)
	}
}

func TestPlaceholdersAlreadyInTheText(t *testing.T) {
	p, real := Hide("[PERSON_1] knows Lena", []Item{{Text: "Lena", Type: "person"}})
	if s := clean(p); s != "[PERSON_1] knows [PERSON_2]" || len(real) != 1 {
		t.Error(s, real)
	}
}

func TestParts(t *testing.T) {
	long := strings.Repeat("আমি line of text\n", 900)
	list := parts(long)
	if strings.Join(list, "") != long || len(list) < 5 {
		t.Error("text changed or not cut", len(list))
	}
	if s := strings.Repeat("আ", 3000); strings.Join(parts(s), "") != s || !strings.HasPrefix(parts(s)[1], "আ") {
		t.Error("cut inside a letter")
	}
}
