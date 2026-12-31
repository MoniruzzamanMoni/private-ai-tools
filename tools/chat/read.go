package chat

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Message is one message of a chat.
type Message struct {
	N     int       `json:"n"`
	At    time.Time `json:"-"`
	Time  string    `json:"at"` // 2026-12-08T10:31, or empty
	Who   string    `json:"who"`
	Text  string    `json:"text"`
	Media bool      `json:"media"` // a photo, a voice message or a file: only its name is known
}

// Chat is an opened chat. It is only kept in memory.
type Chat struct {
	Name     string
	Messages []Message
	People   []string // most messages first
}

const maxFile = 100 << 20

var errNoChat = errors.New("I can't read this as a chat. Open an export from WhatsApp or Telegram, or paste lines such as “Priya: See you at 5”")

// Open reads a WhatsApp export (.txt or .zip), a Telegram export (.json) or
// pasted text.
func Open(name string, data []byte) (*Chat, error) {
	if bytes.HasPrefix(data, []byte("PK")) {
		z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return nil, errNoChat
		}
		data = nil
		for _, f := range z.File {
			if strings.HasSuffix(strings.ToLower(f.Name), ".txt") {
				r, err := f.Open()
				if err != nil {
					return nil, errNoChat
				}
				data, err = io.ReadAll(io.LimitReader(r, maxFile))
				r.Close()
				if err != nil {
					return nil, errNoChat
				}
				break
			}
		}
	}
	c := &Chat{Name: title(name)}
	var err error
	if s := bytes.TrimSpace(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))); len(s) > 0 && s[0] == '{' {
		err = c.telegram(s)
	} else {
		c.text(string(data))
	}
	if err != nil {
		return nil, err
	}
	count := map[string]int{}
	for i := range c.Messages {
		m := &c.Messages[i]
		m.N = i
		if !m.At.IsZero() {
			m.Time = m.At.Format("2006-01-02T15:04")
		}
		if count[m.Who]++; count[m.Who] == 1 {
			c.People = append(c.People, m.Who)
		}
	}
	if len(c.Messages) < 2 {
		return nil, errNoChat
	}
	sort.SliceStable(c.People, func(a, b int) bool { return count[c.People[a]] > count[c.People[b]] })
	return c, nil
}

// title makes “Trip to the lake” of “WhatsApp Chat with Trip to the lake.txt”.
func title(name string) string {
	if i := strings.LastIndex(name, "."); i > 0 {
		name = name[:i]
	}
	name = regexp.MustCompile(`(?i)^whatsapp chat( with| -)? `).ReplaceAllString(name, "")
	if name = strings.TrimSpace(name); name == "" || name == "_chat" || name == "result" {
		return "Chat"
	}
	return name
}

func (c *Chat) telegram(data []byte) error {
	var in struct {
		Name     string
		Chats    json.RawMessage
		Messages []struct {
			Type, Date, From, Photo, File string
			MediaType                     string `json:"media_type"`
			Text                          json.RawMessage
		}
	}
	if err := json.Unmarshal(data, &in); err != nil {
		return errNoChat
	}
	if len(in.Chats) > 0 {
		return errors.New("this file holds all your Telegram chats. Open one chat in Telegram Desktop and choose “Export chat history” there")
	}
	if in.Name != "" {
		c.Name = in.Name
	}
	for _, m := range in.Messages {
		if m.Type != "message" {
			continue
		}
		var parts []json.RawMessage
		text := ""
		if json.Unmarshal(m.Text, &text) != nil && json.Unmarshal(m.Text, &parts) == nil {
			for _, p := range parts { // links and bold words stand apart
				var s string
				var o struct{ Text string }
				if json.Unmarshal(p, &s) != nil && json.Unmarshal(p, &o) == nil {
					s = o.Text
				}
				text += s
			}
		}
		at, _ := time.Parse("2006-01-02T15:04:05", m.Date)
		x := Message{At: at, Who: person(m.From), Text: tidy(text)}
		if x.Text == "" {
			if x.Media = m.Photo != "" || m.File != "" || m.MediaType != ""; !x.Media {
				continue
			}
			x.Text = "Photo or file"
			if m.MediaType != "" {
				x.Text = strings.ReplaceAll(strings.ToUpper(m.MediaType[:1])+m.MediaType[1:], "_", " ")
			}
		}
		c.Messages = append(c.Messages, x)
	}
	return nil
}

const (
	reDay  = `(\d{1,4})[./-](\d{1,2})[./-](\d{1,4})`
	reHour = `(\d{1,2})[:.](\d{2})(?:[:.]\d{2})?(?:\s?([AaPp])\.?\s?[Mm]\.?)?`
)

var (
	dayFirst  = regexp.MustCompile(`^\[?` + reDay + `,?\s+(?:at\s+)?` + reHour + `\]?(?:\s*[-–]\s+|\s+|:\s+)(.*)$`)
	hourFirst = regexp.MustCompile(`^\[` + reHour + `,\s+` + reDay + `\]\s+(.*)$`) // copied from WhatsApp Web
	nameLine  = regexp.MustCompile(`^([\p{L}+~@][^:\n]{0,39}):\s+(\S.*)$`)
	omitted   = regexp.MustCompile(`(?i)^<?(media|image|photo|video|video note|audio|voice message|sticker|gif|document|contact card)\b[^\n]{0,20}\bomitted>?$|\(file attached\)|^<attached: [^>]+>`)
	deleted   = regexp.MustCompile(`(?i)^(this message was deleted|you deleted this message|null)\.?$|^waiting for this message`)
	edited    = regexp.MustCompile(`(?i)\s*<this message was edited>`)
	encrypted = regexp.MustCompile(`(?i)end-to-end encrypted`)
)

const leftMark = "\u200e" // iPhones put it before texts that WhatsApp itself wrote

// tidy drops the invisible signs that chat apps add, and takes one kind of space.
func tidy(s string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		switch {
		case r >= 0x200e && r <= 0x200f, r >= 0x202a && r <= 0x202e, r >= 0x2066 && r <= 0x2069, r == 0xfeff, r == 0:
			return -1
		case r == 0x202f, r == 0xa0:
			return ' '
		}
		return r
	}, strings.ToValidUTF8(s, "\uFFFD")))
}

func person(s string) string {
	if s = strings.TrimSpace(strings.TrimPrefix(tidy(s), "~")); s == "" {
		return "Unknown"
	}
	return s
}

// plainDigits reads ৮/১২/২৬ too.
func plainDigits(s string) string {
	return strings.Map(func(r rune) rune {
		for _, z := range []rune{'০', '०', '٠', '۰'} {
			if r >= z && r < z+10 {
				return '0' + r - z
			}
		}
		return r
	}, s)
}

type stamp struct{ a, b, c, hour, minute int } // a/b/c is the date in the order of the file

func (s stamp) date(order string) (time.Time, bool) {
	y, m, d := s.c, s.b, s.a
	switch {
	case s.a > 31 || order == "ymd":
		y, m, d = s.a, s.b, s.c
	case order == "mdy":
		m, d = s.a, s.b
	}
	if y < 100 {
		y += 2000
	}
	t := time.Date(y, time.Month(m), d, s.hour, s.minute, 0, 0, time.UTC)
	return t, m >= 1 && m <= 12 && t.Day() == d && s.hour < 24 && s.minute < 60
}

// head splits a line into its time and the rest.
func head(line string) (stamp, string, bool) {
	plain := plainDigits(line)
	num := func(s string) int { n, _ := strconv.Atoi(s); return n }
	var s stamp
	g, half := dayFirst.FindStringSubmatch(plain), ""
	if g != nil {
		s, half = stamp{num(g[1]), num(g[2]), num(g[3]), num(g[4]), num(g[5])}, g[6]
	} else if g = hourFirst.FindStringSubmatch(plain); g != nil {
		s, half = stamp{num(g[4]), num(g[5]), num(g[6]), num(g[1]), num(g[2])}, g[3]
	} else {
		return s, "", false
	}
	switch strings.ToLower(half) {
	case "p":
		s.hour = s.hour%12 + 12
	case "a":
		s.hour %= 12
	}
	rest, all := []rune(g[7]), []rune(line)
	return s, string(all[len(all)-len(rest):]), true // with its own digits
}

func (c *Chat) text(data string) {
	var stamps []stamp
	skip := false
	for _, raw := range strings.Split(strings.ReplaceAll(data, "\r\n", "\n"), "\n") {
		line := tidy(raw)
		s, rest, ok := head(line)
		if !ok {
			if n := len(c.Messages); n > 0 && !skip {
				c.Messages[n-1].Text = strings.TrimSpace(c.Messages[n-1].Text + "\n" + line)
			}
			continue
		}
		who, text, said := strings.Cut(rest, ": ")
		if !said {
			who, text, said = strings.Cut(rest, ":")
			said = said && text == "" // the text starts on the next line
		}
		text = edited.ReplaceAllString(strings.TrimSpace(text), "")
		media := omitted.MatchString(text)
		// Who joined, new subjects and the like aren't messages.
		own := strings.Contains(raw, ": "+leftMark) && !media
		if skip = !said || len([]rune(who)) > 60 || own || deleted.MatchString(text) || encrypted.MatchString(text); skip {
			continue
		}
		c.Messages = append(c.Messages, Message{Who: person(who), Text: text, Media: media})
		stamps = append(stamps, s)
	}
	if len(c.Messages) == 0 {
		c.names(data)
		return
	}
	order := order(stamps)
	keep := c.Messages[:0]
	for i, m := range c.Messages {
		if m.At, _ = stamps[i].date(order); m.Text == "" {
			continue
		}
		if m.Media {
			m.Text = "Photo or file"
		}
		keep = append(keep, m)
	}
	c.Messages = keep
}

// order finds out whether 3/12 is 3 December: every date must exist, and a
// chat never goes back in time.
func order(list []stamp) string {
	best, fewest := "dmy", 1<<30
	for _, o := range []string{"dmy", "mdy", "ymd"} {
		bad := 0
		var last time.Time
		for _, s := range list {
			t, ok := s.date(o)
			if !ok {
				bad += 1000
			} else if t.Before(last) {
				bad++
			}
			last = t
		}
		if bad < fewest {
			best, fewest = o, bad
		}
	}
	return best
}

// names reads pasted lines such as “Priya: See you at 5”, without a time.
func (c *Chat) names(data string) {
	for _, raw := range strings.Split(data, "\n") {
		line := tidy(raw)
		if g := nameLine.FindStringSubmatch(line); g != nil && !strings.HasPrefix(g[2], "//") {
			c.Messages = append(c.Messages, Message{Who: person(g[1]), Text: g[2]})
		} else if n := len(c.Messages); n > 0 && line != "" {
			c.Messages[n-1].Text += "\n" + line
		}
	}
	// A letter with a colon here and there isn't a chat: in a chat, people come back.
	who := map[string]int{}
	for _, m := range c.Messages {
		who[m.Who]++
	}
	if len(c.Messages) < 3 || len(who)*2 > len(c.Messages)+1 {
		c.Messages = nil
	}
}

// Since returns the messages of the last days before the last message. 0 is all.
func (c *Chat) Since(days int) []Message {
	last := c.Messages[len(c.Messages)-1].At
	if days <= 0 || last.IsZero() {
		return c.Messages
	}
	from := time.Date(last.Year(), last.Month(), last.Day()-days+1, 0, 0, 0, 0, time.UTC)
	for i, m := range c.Messages {
		if !m.At.Before(from) {
			return c.Messages[i:]
		}
	}
	return c.Messages
}

// Facts are light things to know, counted by code.
func Facts(list []Message) [][2]string {
	out := [][2]string{}
	who, days, smile := map[string]int{}, map[string]int{}, map[string]int{}
	night := 0
	for _, m := range list {
		who[m.Who]++
		if !m.At.IsZero() {
			days[m.At.Format("Monday 2 January")]++
			if m.At.Hour() < 5 {
				night++
			}
		}
		for _, r := range m.Text {
			if r >= 0x1F300 && r <= 0x1FAFF && !(r >= 0x1F3FB && r <= 0x1F3FF) || r == '❤' {
				smile[string(r)]++
			}
		}
	}
	most := func(m map[string]int) (best string, n int) {
		for k, v := range m {
			if v > n || v == n && k < best {
				best, n = k, v
			}
		}
		return
	}
	if p, n := most(who); len(who) > 2 && n > 2 {
		out = append(out, [2]string{p + " wrote the most", fmt.Sprintf("%d of %d messages.", n, len(list))})
	}
	if d, n := most(days); len(days) > 1 && n > 3 {
		out = append(out, [2]string{d + " was the busiest day", fmt.Sprintf("%d messages.", n)})
	}
	if e, n := most(smile); n > 2 {
		out = append(out, [2]string{"The favourite of this chat is " + e, fmt.Sprintf("It was sent %d times.", n)})
	} else if night > 2 {
		out = append(out, [2]string{"Somebody should sleep more", fmt.Sprintf("%d messages came between midnight and 5 in the morning.", night)})
	}
	return out
}

func isWord(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) }
