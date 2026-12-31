// Package documents answers questions about a payslip, a contract or another
// document. Every answer shows the line it comes from.
package documents

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/MoniruzzamanMoni/private-ai-tools/shared/app"
)

//go:embed web
var files embed.FS

//go:embed samples
var samples embed.FS

const (
	maxDocs  = 20
	maxFiles = 30
	maxChars = 3_000_000
)

// Tool is the entry in the gallery.
func Tool() app.Tool {
	web, _ := fs.Sub(files, "web")
	return app.Tool{ID: "documents", Name: "Ask My Documents", Phrase: "Ask a contract, get the exact line",
		Protects: "money, legal and health papers", Group: "Papers and money", Web: web, Mount: mount, Groups: groups, Cases: cases, Prompts: system + schema + factSystem + factSchema, Files: true}
}

type shelf struct {
	mu   sync.Mutex
	docs map[string]*Document
	ids  []string // oldest first
}

func (s *shelf) add(d *Document) (string, error) {
	size := 0
	for i, p := range d.Pages {
		p = strings.ReplaceAll(strings.ToValidUTF8(p, "\uFFFD"), "\r\n", "\n")
		d.Pages[i] = strings.ReplaceAll(p, "\x00", "")
		size += len(p)
	}
	if len(d.passages()) == 0 {
		return "", errors.New("no text found in this file")
	}
	if size > maxChars {
		return "", errors.New("this document is too long")
	}
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	id := hex.EncodeToString(b)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.docs[id] = d
	if s.ids = append(s.ids, id); len(s.ids) > maxDocs {
		delete(s.docs, s.ids[0])
		s.ids = s.ids[1:]
	}
	return id, nil
}

func (s *shelf) get(id string) *Document {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.docs[id]
}

func sample(name string) *Document {
	b, err := samples.ReadFile("samples/" + name + ".txt")
	if err != nil {
		return nil
	}
	pages := strings.Split(string(b), "[PAGE]\n")
	return &Document{Name: "Sample " + name, Pages: pages, Files: []File{{"Sample " + name, len(pages)}}}
}

func mount(h *app.Host) error {
	s := &shelf{docs: map[string]*Document{}}
	opened := func(w http.ResponseWriter, d *Document) {
		id, err := s.add(d)
		if err != nil {
			app.Fail(w, http.StatusBadRequest, err)
			return
		}
		app.Reply(w, map[string]any{"id": id, "name": d.Name, "pages": d.Pages, "files": d.Files})
	}
	// open takes the text that the page has read from a file. With the id of an
	// open document, the file joins it.
	h.Handle("POST /open", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			ID, Name string
			Pages    []string
		}
		if !app.Read(w, r, &in) {
			return
		}
		one := &Document{Name: in.Name, Pages: in.Pages, Files: []File{{in.Name, len(in.Pages)}}}
		if len(one.passages()) == 0 {
			app.Fail(w, http.StatusBadRequest, errors.New("no text found in this file"))
			return
		}
		if old := s.get(in.ID); old != nil {
			if len(old.Files) >= maxFiles {
				app.Fail(w, http.StatusBadRequest, fmt.Errorf("you can open up to %d files at once", maxFiles))
				return
			}
			one = &Document{Pages: append(append([]string{}, old.Pages...), one.Pages...), Files: append(append([]File{}, old.Files...), one.Files...)}
			one.Name = fmt.Sprintf("%d files", len(one.Files))
		}
		opened(w, one)
	})
	h.Handle("POST /sample", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Name string }
		if !app.Read(w, r, &in) {
			return
		}
		if in.Name != "contract" && in.Name != "payslip" {
			app.Fail(w, http.StatusNotFound, errors.New("there is no such sample"))
			return
		}
		opened(w, sample(in.Name))
	})
	h.Handle("POST /close", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ ID string }
		if !app.Read(w, r, &in) {
			return
		}
		s.mu.Lock()
		delete(s.docs, in.ID)
		for i, id := range s.ids {
			if id == in.ID {
				s.ids = append(s.ids[:i:i], s.ids[i+1:]...)
				break
			}
		}
		s.mu.Unlock()
		app.Reply(w, map[string]bool{"ok": true})
	})
	h.Handle("POST /facts", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ ID string }
		if !app.Read(w, r, &in) {
			return
		}
		out := app.NewStream(w)
		d := s.get(in.ID)
		if d == nil {
			out.Fail(errors.New("this document is closed. Open it again."))
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Minute)
		defer cancel()
		facts, part, err := d.Facts(ctx, h.Model(), out.Progress)
		if err != nil {
			out.Fail(err)
			return
		}
		out.Send(map[string]any{"facts": facts, "part": part})
	})
	h.Handle("POST /ask", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ ID, Question string }
		if !app.Read(w, r, &in) {
			return
		}
		in.Question = strings.TrimSpace(in.Question)
		if in.Question == "" || len(in.Question) > 1000 {
			app.Fail(w, http.StatusBadRequest, errors.New("ask a question of up to 1,000 characters"))
			return
		}
		d := s.get(in.ID)
		if d == nil {
			app.Fail(w, http.StatusGone, errors.New("this document is closed. Open it again."))
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
		defer cancel()
		a, err := d.Ask(ctx, h.Model(), in.Question)
		if err != nil {
			app.FailAsk(w, err)
			return
		}
		app.Reply(w, a)
	})
	return nil
}
