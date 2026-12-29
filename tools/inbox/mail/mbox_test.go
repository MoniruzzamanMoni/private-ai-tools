package mail

import (
	"fmt"
	"io"
	"runtime"
	"strings"
	"testing"
)

const sep = "From 123@xxx Mon Dec 14 09:46:00 +0000 2026\r\n"

func msg(n int, labels, body string) string {
	l := ""
	if labels != "" {
		l = "X-Gmail-Labels: " + labels + "\r\n"
	}
	return fmt.Sprintf("%s%sFrom: a@b.example\r\nSubject: mail %d\r\nMessage-ID: <%d@x>\r\nDate: Mon, %d Dec 2026 09:00:00 +0600\r\n\r\n%s\r\n\r\n", sep, l, n, n, n, body)
}

func subjects(imp *Import) string {
	m := map[string]bool{}
	for _, e := range imp.Emails {
		m[e.Subject] = true
	}
	var out []string
	for i := 0; i < 40; i++ {
		if m[fmt.Sprintf("mail %d", i)] {
			out = append(out, fmt.Sprint(i))
		}
	}
	return strings.Join(out, " ")
}

func TestMboxKeepsNewestInAnyOrder(t *testing.T) {
	imp, err := Read(strings.NewReader(msg(3, "", "x")+msg(9, "", "x")+msg(1, "", "x")+msg(5, "", "x")), Options{Newest: 2})
	if err != nil || subjects(imp) != "5 9" || imp.Seen != 4 || imp.Older != 2 {
		t.Errorf("%s %+v %v", subjects(imp), imp, err)
	}
}

func TestMboxLabels(t *testing.T) {
	box := msg(1, "Inbox,Unread", "x") + msg(2, "Sent", "x") + msg(3, "Inbox,Sent", "x") + msg(4, "Spam", "x") +
		msg(5, "Trash", "x") + msg(6, "Drafts", "x") + msg(7, "=?UTF-8?Q?Archived,Work?=", "x") + msg(8, "", "x")
	imp, _ := Read(strings.NewReader(box), Options{Newest: 50})
	if subjects(imp) != "1 3 7 8" || fmt.Sprint(imp.Skipped) != "map[drafts:1 sent:1 spam:1 trash:1]" {
		t.Errorf("%s, skipped %v", subjects(imp), imp.Skipped)
	}
	imp, _ = Read(strings.NewReader(box), Options{Newest: 50, Spam: true})
	if subjects(imp) != "1 3 4 7 8" {
		t.Error(subjects(imp))
	}
}

func TestMboxBodyWithFrom(t *testing.T) {
	body := "Hi\r\n\r\nFrom my side it is fine.\r\n\r\n>From here on, escaped\r\n>>From twice"
	imp, _ := Read(strings.NewReader(msg(1, "", body)+msg(2, "", "x")), Options{Newest: 9})
	if imp.Seen != 2 {
		t.Fatalf("split into %d", imp.Seen)
	}
	for _, e := range imp.Emails {
		if e.Subject == "mail 1" && !strings.Contains(e.Text, "\nFrom here on, escaped") {
			t.Errorf("not unescaped: %q", e.Text)
		}
	}
}

func TestMboxBrokenMessageIsCounted(t *testing.T) {
	imp, err := Read(strings.NewReader(sep+"nonsense\r\n\r\n"+msg(2, "", "x")), Options{Newest: 9})
	if err != nil || imp.Broken != 1 || len(imp.Emails) != 1 {
		t.Errorf("%+v %v", imp, err)
	}
}

func TestReadSingleEml(t *testing.T) {
	imp, err := Read(strings.NewReader(strings.TrimPrefix(msg(1, "", "x"), sep)), Options{Newest: 1})
	if err != nil || len(imp.Emails) != 1 {
		t.Error(imp, err)
	}
}

// repeat streams the same message n times without holding them in memory.
type repeat struct {
	one  string
	n    int
	rest string
}

func (r *repeat) Read(p []byte) (int, error) {
	if r.rest == "" {
		if r.n == 0 {
			return 0, io.EOF
		}
		r.n--
		r.rest = r.one
	}
	n := copy(p, r.rest)
	r.rest = r.rest[n:]
	return n, nil
}

func TestBigMboxStaysSmallInMemory(t *testing.T) {
	big := msg(1, "", strings.Repeat(strings.Repeat("A", 76)+"\r\n", 13000)) // about 1 MB
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	imp, err := Read(&repeat{one: big, n: 300}, Options{Newest: 10})
	runtime.ReadMemStats(&after)
	if err != nil || imp.Seen != 300 {
		t.Fatal(imp.Seen, err)
	}
	if grown := int64(after.HeapSys) - int64(before.HeapSys); grown > 100<<20 {
		t.Errorf("used %d MB for a 300 MB file", grown>>20)
	}
}
