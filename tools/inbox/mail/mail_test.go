package mail

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func demo(t *testing.T, name string) *Email {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("../demo/mail", name+".eml"))
	if err != nil {
		t.Fatal(err)
	}
	e, err := Parse(b)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return e
}

func TestAllDemoMailParses(t *testing.T) {
	files, _ := filepath.Glob("../demo/mail/*.eml")
	if len(files) != 26 {
		t.Fatalf("found %d demo emails", len(files))
	}
	seen := map[string]bool{}
	for _, f := range files {
		e := demo(t, strings.TrimSuffix(filepath.Base(f), ".eml"))
		if e.Text == "" || e.Subject == "" || seen[e.ID] {
			t.Errorf("%s: empty or duplicate: %+v", f, e)
		}
		seen[e.ID] = true
	}
}

func TestLinkShowsRealSite(t *testing.T) {
	e := demo(t, "17-verify-session")
	if !strings.Contains(e.Text, "link goes to https://login.cloudsuite.example.verify-session.example/auth") {
		t.Errorf("real address missing: %s", e.Text)
	}
	if len(e.LinkSites) != 2 { // the address shown, and the one it really opens
		t.Errorf("sites: %v", e.LinkSites)
	}
}

func TestQuotedTextIsKeptAndMarked(t *testing.T) {
	e := demo(t, "13-it-warning")
	i, j := strings.Index(e.Text, QuoteMark), strings.Index(e.Text, "shapla-salary")
	if i < 0 || j < i {
		t.Errorf("quote not marked before its text:\n%s", e.Text)
	}
}

func TestSignatureRemoved(t *testing.T) {
	if e := demo(t, "01-timesheet"); strings.Contains(e.Text, "People Operations") {
		t.Error("signature kept")
	}
}

func TestAttachments(t *testing.T) {
	if e := demo(t, "24-invoice"); len(e.Attachments) != 1 || e.Attachments[0] != "invoice-q4.pdf" {
		t.Errorf("attachments: %v", e.Attachments)
	}
}

func TestEncodings(t *testing.T) {
	raw := "From: =?UTF-8?Q?Ren=C3=A9?= <r@x.example>\r\nSubject: =?windows-1252?Q?Caf=E9_=80?=\r\nDate: Mon, 14 Dec 2026 10:00:00 +0600\r\n" +
		"Content-Type: text/plain; charset=windows-1252\r\nContent-Transfer-Encoding: base64\r\n\r\n" + "Y2Fm6SCA\r\n"
	e, err := Parse([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if e.FromName != "René" || e.Subject != "Café €" || e.Text != "café €" {
		t.Errorf("%+v", e)
	}
}

func TestLongMailIsCut(t *testing.T) {
	s, cut := Clean(strings.Repeat("a", MaxText+1))
	if !cut || len(s) != MaxText {
		t.Error("not cut")
	}
}

func TestBadFiles(t *testing.T) {
	for _, s := range []string{"", "hello", "Subject: x\r\n\r\nno sender", "From: a@b.example\r\n\r\nno date"} {
		if _, err := Parse([]byte(s)); err == nil {
			t.Errorf("accepted %q", s)
		}
	}
}

func TestSite(t *testing.T) {
	for in, want := range map[string]string{
		"login.bank.com.evil.co": "evil.co", "www.shop.com.bd": "shop.com.bd", "a.b.example": "b.example",
		"127.0.0.1": "127.0.0.1", "localhost": "localhost",
	} {
		if got := Site(in); got != want {
			t.Errorf("Site(%s) = %s, want %s", in, got, want)
		}
	}
}
