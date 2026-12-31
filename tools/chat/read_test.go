package chat

import (
	"archive/zip"
	"bytes"
	"fmt"
	"os"
	"strings"
	"testing"
)

func show(c *Chat) string {
	var b strings.Builder
	for _, m := range c.Messages {
		x := ""
		if m.Media {
			x = " [file]"
		}
		fmt.Fprintf(&b, "%s %s: %s%s\n", m.Time, m.Who, strings.ReplaceAll(m.Text, "\n", " / "), x)
	}
	return b.String()
}

func TestOpen(t *testing.T) {
	for _, c := range []struct{ name, text, want string }{
		{"Android", "08/12/2026, 09:02 - Tanvir created group \"Lake\"\n08/12/2026, 09:04 - Tanvir: Hello\nsecond line\n\n18/12/2026, 21:05 - Priya: <Media omitted>\n18/12/2026, 21:06 - Priya: This message was deleted\n18/12/2026, 21:07 - Priya: See https://a.example/x: ok <This message was edited>",
			"2026-12-08T09:04 Tanvir: Hello / second line\n2026-12-18T21:05 Priya: Photo or file [file]\n2026-12-18T21:07 Priya: See https://a.example/x: ok\n"},
		{"Android in America", "12/8/26, 9:04\u202fPM - Tanvir: Hello\n12/13/26, 12:10\u202fAM - Priya: Hi",
			"2026-12-08T21:04 Tanvir: Hello\n2026-12-13T00:10 Priya: Hi\n"},
		{"iPhone", "[08.12.26, 09:02:11] Lake: \u200eMessages and calls are end-to-end encrypted.\n[08.12.26, 09:04:45] ~ Tanvir: Hello \u2068@Priya\u2069\n\u200e[09.12.26, 10:00:00] Priya: \u200eimage omitted\n[09.12.26, 10:01:00] Tanvir: \u200eTanvir added Rana\n[09.12.26, 10:02:00] Priya: ok",
			"2026-12-08T09:04 Tanvir: Hello @Priya\n2026-12-09T10:00 Priya: Photo or file [file]\n2026-12-09T10:02 Priya: ok\n"},
		{"month or day, told by the order", "1/2/2026, 10:00 - A: x\n1/3/2026, 10:00 - B: y\n2/1/2026, 10:00 - A: z",
			"2026-01-02T10:00 A: x\n2026-01-03T10:00 B: y\n2026-02-01T10:00 A: z\n"},
		{"Bangla digits", "৮/১২/২০২৬, ৯:০৪ - Tanvir: ৫টায় দেখা হবে\n৮/১২/২০২৬, ৯:০৫ - Priya: আচ্ছা",
			"2026-12-08T09:04 Tanvir: ৫টায় দেখা হবে\n2026-12-08T09:05 Priya: আচ্ছা\n"},
		{"copied from WhatsApp Web", "[9:04 PM, 12/18/2026] Tanvir: Hello\n[9:05 PM, 12/18/2026] Priya: Hi",
			"2026-12-18T21:04 Tanvir: Hello\n2026-12-18T21:05 Priya: Hi\n"},
		{"names only", "Tanvir: Hello\nPriya: Hi\nthere\nTanvir: See you at 5:30",
			" Tanvir: Hello\n Priya: Hi / there\n Tanvir: See you at 5:30\n"},
		{"Telegram", `{"name":"Lake","type":"private_group","id":1,"messages":[{"id":1,"type":"service","date":"2026-12-08T09:00:00","actor":"Tanvir"},{"id":2,"type":"message","date":"2026-12-08T09:04:10","from":"Tanvir","text":["See ",{"type":"link","text":"https://a.example"}," now"]},{"id":3,"type":"message","date":"2026-12-08T09:05:00","from":"Priya","media_type":"voice_message","text":""},{"id":4,"type":"message","date":"2026-12-08T09:06:00","from":null,"text":"ok"}]}`,
			"2026-12-08T09:04 Tanvir: See https://a.example now\n2026-12-08T09:05 Priya: Voice message [file]\n2026-12-08T09:06 Unknown: ok\n"},
	} {
		got, err := Open("x.txt", []byte(c.text))
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
		} else if s := show(got); s != c.want {
			t.Errorf("%s:\n%swant:\n%s", c.name, s, c.want)
		}
	}
	for _, bad := range []string{"", "Dear Ms Nair,\nSubject: your contract\nWe write to you about it: it ends soon.", `{"a":1}`, `{"chats":{"list":[]}}`, "PK\x03\x04 broken"} {
		if c, err := Open("x", []byte(bad)); err == nil {
			t.Errorf("%q is a chat: %s", bad, show(c))
		}
	}
}

func TestSample(t *testing.T) {
	data, err := os.ReadFile("samples/trip.txt")
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	w, _ := z.Create("_chat.txt")
	_, _ = w.Write(data)
	z.Close()
	c, err := Open("WhatsApp Chat with Lake trip.zip", b.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if c.Name != "Lake trip" || len(c.Messages) != 36 || len(c.People) != 4 {
		t.Errorf("%q, %d messages, %v", c.Name, len(c.Messages), c.People)
	}
	if n := len(c.Since(1)); n != 11 {
		t.Errorf("%d messages on the last day", n)
	}
	if n := len(c.Since(2)); n != 20 {
		t.Errorf("%d messages in the last two days", n)
	}
	t.Log(Facts(c.Messages))
}
