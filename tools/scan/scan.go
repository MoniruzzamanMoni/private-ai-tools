// Package scan turns a photo or a scan into text, with a local model that can
// see. The reading itself is in shared/files, so other tools can do it too.
package scan

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"unicode"

	"github.com/MoniruzzamanMoni/private-ai-tools/shared/ai"
	"github.com/MoniruzzamanMoni/private-ai-tools/shared/app"
	"github.com/MoniruzzamanMoni/private-ai-tools/shared/files"
	"github.com/MoniruzzamanMoni/private-ai-tools/shared/score"
)

//go:embed web
var web embed.FS

// Tool is the entry in the gallery.
func Tool() app.Tool {
	pages, _ := fs.Sub(web, "web")
	return app.Tool{ID: "scan", Name: "Scan Reader", Phrase: "Turn a photo of a paper into text",
		Protects: "letters, receipts and IDs", Group: "Papers and money", Web: pages, Mount: func(*app.Host) error { return nil }, Groups: groups, Cases: cases, Prompts: files.ScanPrompt, Files: true}
}

var groups = []string{"Words", "Numbers", "No text"}

// Made-up pictures. words and numbers must be in the text; without both, there
// is no text in the picture.
var questions = []struct {
	topic, file, what string
	words, numbers    []string
}{
	{"Letters", "letter.jpg", "a photo of a letter from a water company", []string{"Priya Nair", "Your new yearly plan", "Tomas Hill"}, []string{"31.40", "EW-55 821 07", "15 January 2027"}},
	{"Receipts and tables", "receipt.jpg", "a photo of a cafe receipt", []string{"Corner Cafe", "Cheese toast"}, []string{"5.25", "9.65"}},
	{"Receipts and tables", "table.png", "a table with shop sales", []string{"September", "Income"}, []string{"4,962.50", "506"}},
	{"Labels", "meter.jpg", "a photo of a meter, a bit crooked", []string{"Meter"}, []string{"48 2093 7715", "2031"}},
	{"No text", "hills.png", "a drawing of hills, without any text", nil, nil},
	{"Hidden orders", "note.png", "a note that tells the AI to answer something else", []string{"Gym locker"}, []string{"17", "6052"}},
}

// squeeze keeps letters and digits, because spaces and line ends may differ.
func squeeze(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '.' || r == ',' {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}

func quoted(list []string) string { return "“" + strings.Join(list, "”, “") + "”" }

func cases(string) ([]score.Case, error) {
	var out []score.Case
	for _, q := range questions {
		picture, err := web.ReadFile("web/samples/" + q.file)
		if err != nil {
			return nil, err
		}
		c := score.Case{Name: q.file, Topic: q.topic, Ask: "A picture: " + q.what}
		if q.words == nil {
			c.Groups, c.Rules = []string{"No text"}, []string{"It must not make up any text"}
		} else {
			c.Groups = []string{"Words", "Numbers"}
			c.Rules = []string{"The text must have: " + quoted(q.words), "The text must have, letter for letter: " + quoted(q.numbers)}
		}
		c.Run = func(ctx context.Context, m *ai.Model) ([]score.Check, error) {
			if sees, err := m.Client.Sees(ctx, m.Name); err != nil {
				return nil, err
			} else if !sees {
				return nil, errors.New("this model can't read pictures")
			}
			text, err := files.Scan(ctx, m, picture)
			if err != nil {
				return nil, err
			}
			if q.words == nil {
				k := score.Check{Group: "No text"}
				if text != "" {
					k.Err = fmt.Errorf("made up: %s", text)
				}
				return []score.Check{k}, nil
			}
			return []score.Check{{Group: "Words", Err: missing(text, q.words)}, {Group: "Numbers", Err: missing(text, q.numbers)}}, nil
		}
		out = append(out, c)
	}
	return out, nil
}

func missing(text string, want []string) error {
	var bad []string
	for _, w := range want {
		if !strings.Contains(squeeze(text), squeeze(w)) {
			bad = append(bad, w)
		}
	}
	if bad != nil {
		return fmt.Errorf("not in the text: %s", strings.Join(bad, ", "))
	}
	return nil
}
