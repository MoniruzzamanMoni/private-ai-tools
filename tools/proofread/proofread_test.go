package proofread

import (
	"strings"
	"testing"
)

func hard(old, new string) string {
	var out []string
	for _, f := range Compare(old, new) {
		if f.Hard {
			out = append(out, f.Text)
		}
	}
	return strings.Join(out, "; ")
}

func TestFactsThatChange(t *testing.T) {
	old := "Please pay 1,250 euros to Nadia by 14 January, see https://pay.example/a?b=1. Mail me at sam@shop.example, order 88-41207."
	if s := hard(old, "Could you pay Nadia 1250 euros by 14 January? See https://pay.example/a?b=1, or mail me at sam@shop.example about order 88-41207."); s != "" {
		t.Error("false alarm:", s)
	}
	for new, want := range map[string]string{
		strings.Replace(old, "1,250", "1,205", 1):           "1250 is missing; The number 1205 is new",
		strings.Replace(old, "14 January", "15 January", 1): "14 is missing",
		strings.Replace(old, "January", "February", 1):      "January is missing",
		strings.Replace(old, "a?b=1", "a", 1):               "https://pay.example/a?b=1 is missing",
		strings.Replace(old, "sam@shop", "sam@shopp", 1):    "sam@shop.example is missing",
		strings.Replace(old, "Nadia", "her", 1):             "Nadia is missing",
		old + " We will give you a discount of 10 percent.": "10 is new",
	} {
		if s := hard(old, new); !strings.Contains(s, want) {
			t.Errorf("want %q, got %q", want, s)
		}
	}
}

func TestSoftFindings(t *testing.T) {
	f := Compare("We meet on Firday with Rahim. I dont agree.", "We meet on Friday with Rahman. I agree.")
	if len(f) != 3 || f[0].Text != "Firday became Friday" || f[0].Hard || f[1].Text != "Rahim is missing" || !f[1].Hard || !strings.Contains(f[2].Text, "not") {
		t.Errorf("%+v", f)
	}
	if f = Compare("He dont reply", "He didn't reply"); len(f) != 0 {
		t.Errorf("%+v", f)
	}
}

func TestDiff(t *testing.T) {
	old, new := "I have went to the office yesterday, he dont reply me", "I went to the office yesterday, but he didn't reply to me."
	d := Diff(old, new)
	a, b, n := "", "", 0
	for _, c := range d {
		a += c.Old
		b += c.New
		if c.Old != c.New {
			n++
		}
	}
	if a != old || b != new || n != 5 {
		t.Errorf("%d changes: %q", n, d)
	}
	if d = Diff("same text", "same text"); len(d) != 1 {
		t.Errorf("%q", d)
	}
}

func TestPartsKeepTheText(t *testing.T) {
	for _, s := range []string{"", "a", "a\n\n\nb\n", strings.Repeat("One sentence here. ", 400), strings.Repeat("Para one.\n\n", 300) + "end", strings.Repeat("আমি ভাত খাই ", 300)} {
		if got := strings.Join(parts(s), ""); got != s {
			t.Errorf("changed %.40q", s)
		}
	}
}
