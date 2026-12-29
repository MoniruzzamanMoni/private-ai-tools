package mail

import (
	"bufio"
	"bytes"
	"container/heap"
	"errors"
	"io"
	"net/mail"
	"regexp"
	"strings"
)

// maxMessage bounds one message in memory. Longer ones lose only their end,
// which is nearly always an attachment.
const maxMessage = 30 << 20

// Options says what to take from an .mbox file.
type Options struct {
	Newest int  // how many emails to keep, newest first
	Spam   bool // also take mail Gmail put in Spam
}

// Import is what was found in a file.
type Import struct {
	Emails  []*Email
	Seen    int            // messages in the file
	Skipped map[string]int // left out by kind: sent, drafts, spam, trash or chats
	Older   int            // left out because newer ones filled the limit
	Broken  int            // couldn't be read
}

// A separator looks like "From someone Mon Dec 14 09:46:00 +0000 2026". The
// time is required, so a sentence starting with "From " doesn't split a mail.
var (
	reFrom   = regexp.MustCompile(`^From \S+.*\d{1,2}:\d{2}.*\d{4}`)
	reEscape = regexp.MustCompile(`^>+From `)
)

// Read takes the emails from r: one .eml message, or an .mbox file with many.
// An .mbox file is read message by message, so its size doesn't matter.
func Read(r io.Reader, opt Options) (*Import, error) {
	br := bufio.NewReaderSize(r, 1<<16)
	if head, _ := br.Peek(5); string(head) != "From " {
		b, err := io.ReadAll(io.LimitReader(br, maxMessage))
		if err != nil {
			return nil, err
		}
		e, err := Parse(b)
		if err != nil {
			return nil, err
		}
		return &Import{Emails: []*Email{e}, Seen: 1}, nil
	}
	if opt.Newest <= 0 {
		return nil, errors.New("the number of emails to take must be above 0")
	}
	imp := &Import{Skipped: map[string]int{}}
	keep := &oldestFirst{}
	err := split(br, func(raw []byte) { imp.add(raw, opt, keep) })
	if err != nil {
		return nil, err
	}
	imp.Emails = *keep
	return imp, nil
}

func (imp *Import) add(raw []byte, opt Options, keep *oldestFirst) {
	imp.Seen++
	// Look at the headers first: most messages in a big file aren't needed.
	msg, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		imp.Broken++
		return
	}
	if kind := skip(header(msg.Header, "X-Gmail-Labels"), opt.Spam); kind != "" {
		imp.Skipped[kind]++
		return
	}
	date, err := msg.Header.Date()
	if err != nil {
		imp.Broken++
		return
	}
	full := keep.Len() >= opt.Newest
	if full && !date.After((*keep)[0].Date) {
		imp.Older++
		return
	}
	e, err := Parse(raw)
	if err != nil {
		imp.Broken++
		return
	}
	if full {
		heap.Pop(keep)
		imp.Older++
	}
	heap.Push(keep, e)
}

// skip says which kind of message to leave out, or "" to take it. It decides
// from the labels Google Takeout adds. Files without them are taken whole.
func skip(labels string, spam bool) string {
	has := map[string]bool{}
	for _, l := range strings.Split(labels, ",") {
		has[strings.ToLower(strings.Trim(strings.TrimSpace(l), `"`))] = true
	}
	switch {
	case has["trash"]:
		return "trash"
	case has["drafts"] || has["draft"]:
		return "drafts"
	case has["chat"]:
		return "chats"
	case has["spam"] && !spam:
		return "spam"
	case has["sent"] && !has["inbox"] && !has["spam"]: // mail to yourself has both
		return "sent"
	}
	return ""
}

// split calls f with each message. The slice is only valid during the call.
func split(br *bufio.Reader, f func([]byte)) error {
	var msg bytes.Buffer
	started, blank, lineStart := false, true, true
	for {
		// ReadSlice gives long lines in pieces, so no line can fill the memory.
		line, err := br.ReadSlice('\n')
		if err != nil && err != io.EOF && err != bufio.ErrBufferFull {
			return err
		}
		if lineStart && blank && bytes.HasPrefix(line, []byte("From ")) && reFrom.Match(line) {
			if started {
				f(msg.Bytes())
			}
			msg.Reset()
			started = true
		} else if len(line) > 0 {
			if lineStart && len(line) > 0 && line[0] == '>' && reEscape.Match(line) {
				line = line[1:] // the format adds one ">" to such lines
			}
			if msg.Len()+len(line) <= maxMessage {
				msg.Write(line)
			}
		}
		if lineStart {
			blank = len(bytes.TrimRight(line, "\r\n")) == 0
		} else {
			blank = false
		}
		lineStart = err != bufio.ErrBufferFull
		if err == io.EOF {
			if started {
				f(msg.Bytes())
			}
			return nil
		}
	}
}

// oldestFirst is a heap that makes dropping the oldest email cheap.
type oldestFirst []*Email

func (h oldestFirst) Len() int           { return len(h) }
func (h oldestFirst) Less(i, j int) bool { return h[i].Date.Before(h[j].Date) }
func (h oldestFirst) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *oldestFirst) Push(x any)        { *h = append(*h, x.(*Email)) }
func (h *oldestFirst) Pop() any {
	old := *h
	e := old[len(old)-1]
	old[len(old)-1] = nil
	*h = old[:len(old)-1]
	return e
}
