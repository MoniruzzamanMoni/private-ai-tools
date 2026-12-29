// Package mail reads .eml files and turns them into short plain text for a model.
package mail

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"
)

// MaxText is how many characters of an email are kept for the model.
const MaxText = 6000

const maxDepth = 8

// Email is one message, cleaned to plain text.
type Email struct {
	ID          string    `json:"id"`
	From        string    `json:"from"`
	FromName    string    `json:"from_name"`
	To          string    `json:"to"`
	Subject     string    `json:"subject"`
	Date        time.Time `json:"date"`
	Text        string    `json:"text"`
	Truncated   bool      `json:"truncated,omitempty"`
	Attachments []string  `json:"attachments,omitempty"`
	LinkSites   []string  `json:"link_sites,omitempty"`
}

var words = &mime.WordDecoder{CharsetReader: func(cs string, r io.Reader) (io.Reader, error) {
	b, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	return strings.NewReader(toUTF8(b, cs)), nil
}}

func header(h mail.Header, key string) string {
	v := h.Get(key)
	if d, err := words.DecodeHeader(v); err == nil {
		v = d
	}
	return strings.Join(strings.Fields(v), " ")
}

// Parse reads one .eml message.
func Parse(raw []byte) (*Email, error) {
	msg, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		return nil, errors.New("not an email file")
	}
	e := &Email{Subject: header(msg.Header, "Subject"), To: header(msg.Header, "To")}
	parser := mail.AddressParser{WordDecoder: words}
	if a, err := parser.Parse(msg.Header.Get("From")); err == nil {
		e.From, e.FromName = a.Address, a.Name
	} else {
		e.From = header(msg.Header, "From")
	}
	if e.From == "" {
		return nil, errors.New("not an email file: it has no From line")
	}
	// The sent date decides what "tomorrow" means, so it must be real.
	if e.Date, err = msg.Header.Date(); err != nil {
		return nil, errors.New("the email has no readable Date line")
	}
	var plain, html strings.Builder
	if err := walk(msg.Header.Get("Content-Type"), msg.Header.Get("Content-Transfer-Encoding"),
		msg.Header.Get("Content-Disposition"), msg.Body, e, &plain, &html, 0); err != nil {
		return nil, err
	}
	text := plain.String()
	if strings.TrimSpace(text) == "" {
		text = htmlToText(html.String())
	}
	e.LinkSites = linkSites(text + "\n" + htmlToText(html.String()))
	e.Text, e.Truncated = Clean(text)

	key := strings.TrimSpace(msg.Header.Get("Message-ID"))
	if key == "" {
		key = string(raw)
	}
	sum := sha256.Sum256([]byte(key))
	e.ID = hex.EncodeToString(sum[:8])
	return e, nil
}

func walk(ctype, enc, disp string, r io.Reader, e *Email, plain, html *strings.Builder, depth int) error {
	if depth > maxDepth {
		return errors.New("the email has too many nested parts")
	}
	mt, params, err := mime.ParseMediaType(ctype)
	if err != nil {
		mt, params = "text/plain", map[string]string{}
	}
	dt, dp, _ := mime.ParseMediaType(disp)
	name := dp["filename"]
	if name == "" {
		name = params["name"]
	}
	if dt == "attachment" || (name != "" && !strings.HasPrefix(mt, "multipart/")) {
		if d, err := words.DecodeHeader(name); err == nil {
			name = d
		}
		if name == "" {
			name = "attachment"
		}
		e.Attachments = append(e.Attachments, name)
		return nil
	}
	if strings.HasPrefix(mt, "multipart/") {
		mr := multipart.NewReader(r, params["boundary"])
		for {
			p, err := mr.NextRawPart()
			if err == io.EOF {
				return nil
			}
			if err != nil {
				if plain.Len()+html.Len() > 0 {
					return nil // a cut-off message: use what was readable
				}
				return fmt.Errorf("could not read the email body: %w", err)
			}
			if err := walk(p.Header.Get("Content-Type"), p.Header.Get("Content-Transfer-Encoding"),
				p.Header.Get("Content-Disposition"), p, e, plain, html, depth+1); err != nil {
				return err
			}
		}
	}
	if mt != "text/plain" && mt != "text/html" {
		return nil
	}
	switch strings.ToLower(strings.TrimSpace(enc)) {
	case "quoted-printable":
		r = quotedprintable.NewReader(r)
	case "base64":
		r = base64.NewDecoder(base64.StdEncoding, r)
	}
	b, err := io.ReadAll(r)
	if err != nil && len(b) == 0 {
		return fmt.Errorf("could not read the email body: %w", err)
	}
	s := toUTF8(b, params["charset"])
	if mt == "text/html" {
		html.WriteString(s)
	} else {
		plain.WriteString(s + "\n")
	}
	return nil
}

// cp1252 holds the characters Windows-1252 puts at 0x80-0x9f.
var cp1252 = []rune("€\u0081‚ƒ„…†‡ˆ‰Š‹Œ\u008dŽ\u008f\u0090‘’“”•–—˜™š›œ\u009džŸ")

func toUTF8(b []byte, charset string) string {
	switch strings.ToLower(charset) {
	case "iso-8859-1", "latin1", "windows-1252", "cp1252":
	default:
		if utf8.Valid(b) {
			return string(b)
		}
	}
	out := make([]rune, 0, len(b))
	for _, c := range b {
		if c >= 0x80 && c < 0xa0 {
			out = append(out, cp1252[c-0x80])
		} else {
			out = append(out, rune(c))
		}
	}
	return string(out)
}
