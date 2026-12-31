// Package files reads the text of files, and what is hidden in them.
package files

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"
)

// Word takes the text out of a .docx file. behind names what the file also
// holds and what isn't in the text: the author, comments, deleted words.
func Word(data []byte) (text string, behind []string, err error) {
	bad := errors.New("this isn't a Word (.docx) file")
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", nil, bad
	}
	var b strings.Builder
	deleted, inText := 0, false
	err = walk(z, "word/document.xml", func(t xml.Token) {
		switch t := t.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "t":
				inText = true
			case "tab":
				b.WriteByte('\t')
			case "br":
				b.WriteByte('\n')
			case "delText":
				deleted++
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "t":
				inText = false
			case "p":
				b.WriteByte('\n')
			case "tc":
				b.WriteString(" \t")
			}
		case xml.CharData:
			if inText {
				b.Write(t)
			}
		}
	})
	if errors.Is(err, errNone) {
		return "", nil, bad
	}
	if err != nil {
		return "", nil, errors.New("this Word file is damaged")
	}
	return strings.TrimSpace(b.String()), left(z, deleted), nil
}

var errNone = errors.New("no such part")

func walk(z *zip.Reader, name string, f func(xml.Token)) error {
	r, err := z.Open(name)
	if err != nil {
		return errNone
	}
	defer r.Close()
	dec := xml.NewDecoder(io.LimitReader(r, 60<<20))
	for {
		t, err := dec.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		f(t)
	}
}

// left lists what stays behind in the file. A part that can't be read is
// skipped: the text itself is fine.
func left(z *zip.Reader, deleted int) []string {
	out := []string{}
	field := func(part string, names map[string]string) {
		at := ""
		_ = walk(z, part, func(t xml.Token) {
			switch t := t.(type) {
			case xml.StartElement:
				at = t.Name.Local
			case xml.EndElement:
				at = ""
			case xml.CharData:
				if v := strings.TrimSpace(string(t)); v != "" && names[at] != "" {
					out = append(out, fmt.Sprintf("%s “%s”", names[at], v))
				}
			}
		})
	}
	field("docProps/core.xml", map[string]string{"creator": "author", "lastModifiedBy": "last edited by"})
	field("docProps/app.xml", map[string]string{"Company": "company"})
	count := func(part, element, one, many string) {
		n := 0
		_ = walk(z, part, func(t xml.Token) {
			if s, ok := t.(xml.StartElement); ok && s.Name.Local == element {
				n++
			}
		})
		if n == 1 {
			out = append(out, "1 "+one)
		} else if n > 1 {
			out = append(out, fmt.Sprint(n, " ", many))
		}
	}
	count("word/comments.xml", "comment", "comment", "comments")
	if deleted > 0 {
		out = append(out, "deleted words")
	}
	// Notes, headers and footers are visible in Word, but not read here.
	words := func(prefix string) bool {
		found := false
		for _, f := range z.File {
			if strings.HasPrefix(f.Name, "word/"+prefix) {
				in := false
				_ = walk(z, f.Name, func(t xml.Token) {
					switch t := t.(type) {
					case xml.StartElement:
						in = t.Name.Local == "t"
					case xml.CharData:
						found = found || in && strings.TrimSpace(string(t)) != ""
					}
				})
			}
		}
		return found
	}
	if words("footnotes") || words("endnotes") {
		out = append(out, "the footnotes")
	}
	if words("header") || words("footer") {
		out = append(out, "the header or footer")
	}
	return out
}
