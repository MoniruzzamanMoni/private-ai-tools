// Package redact hides private details in a text before it goes to a cloud AI,
// and puts them back into the answer. The app itself never sends the text on.
package redact

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/MoniruzzamanMoni/private-ai-tools/shared/app"
)

//go:embed web
var files embed.FS

const maxText = 60000

// Tool is the entry in the gallery.
func Tool() app.Tool {
	web, _ := fs.Sub(files, "web")
	return app.Tool{ID: "redact", Name: "Redact", Phrase: "Hide private details before you use a cloud AI",
		Protects: "names, phone numbers and IDs", Group: "Before you share", Web: web, Mount: mount, Groups: groups, Cases: cases, Prompts: system + schema + example + clueSystem + clueSchema + clueExample, Files: true}
}

func mount(h *app.Host) error {
	list := &List{path: filepath.Join(h.Dir, "list.json")}
	mountList(h, list)
	// find asks the model for the private details.
	h.Handle("POST /find", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Text string }
		if !app.Read(w, r, &in) {
			return
		}
		out := app.NewStream(w)
		if strings.TrimSpace(in.Text) == "" || len(in.Text) > maxText {
			out.Fail(errors.New("put in a text of up to 60,000 characters"))
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Minute)
		defer cancel()
		items, err := Find(ctx, h.Model(), in.Text, out.Progress)
		if err != nil {
			out.Fail(err)
			return
		}
		out.Send(map[string]any{"items": items})
	})
	// hide builds the cleaned text from what the person left on and from the
	// private list, and then checks the result against that list again.
	h.Handle("POST /hide", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Text  string
			Items []choice
		}
		if !app.Read(w, r, &in) {
			return
		}
		if len(in.Text) > maxText {
			app.Fail(w, http.StatusBadRequest, errors.New("put in a text of up to 60,000 characters"))
			return
		}
		sure, all := list.merge(in.Text, in.Items)
		hide := append([]Item{}, sure...)
		for _, c := range all {
			if c.On {
				hide = append(hide, c.Item)
			}
		}
		pieces, real := Hide(in.Text, hide)
		app.Reply(w, map[string]any{"pieces": pieces, "real": real, "items": all, "left": list.Left(pieces), "list": list.State()})
	})
	// clues looks for words in the cleaned text that still show who it is about.
	h.Handle("POST /clues", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Pieces []Piece }
		if !app.Read(w, r, &in) {
			return
		}
		out := app.NewStream(w)
		size := 0
		for _, p := range in.Pieces {
			size += len(p.Text)
		}
		if size == 0 || size > 2*maxText {
			out.Fail(errors.New("hide the private details first"))
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Minute)
		defer cancel()
		clues, err := FindClues(ctx, h.Model(), in.Pieces, out.Progress)
		if err != nil {
			out.Fail(err)
			return
		}
		out.Send(map[string]any{"clues": clues})
	})
	h.Handle("POST /restore", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Text string
			Real map[string]string
		}
		if !app.Read(w, r, &in) {
			return
		}
		pieces, unknown := Restore(in.Text, in.Real)
		app.Reply(w, map[string]any{"pieces": pieces, "unknown": unknown})
	})
	return nil
}

// mountList adds what the window "My private list" needs. Each call answers
// with the list as it is now.
func mountList(h *app.Host, l *List) {
	reply := func(w http.ResponseWriter, err error) {
		if err != nil {
			app.Fail(w, http.StatusConflict, err)
			return
		}
		app.Reply(w, map[string]any{"state": l.State(), "entries": l.Entries()})
	}
	h.Handle("GET /list", func(w http.ResponseWriter, _ *http.Request) { reply(w, nil) })
	type request struct{ Password, Text, Type string }
	for name, do := range map[string]func(request) error{
		"create": func(r request) error { return l.Create(r.Password) },
		"unlock": func(r request) error { return l.Unlock(r.Password) },
		"lock":   func(request) error { l.Lock(); return nil },
		"delete": func(request) error { return l.Delete() },
		"add":    func(r request) error { return l.Add(r.Text, r.Type) },
		"remove": func(r request) error { return l.Remove(r.Text) },
	} {
		h.Handle("POST /list/"+name, func(w http.ResponseWriter, r *http.Request) {
			var in request
			if app.Read(w, r, &in) {
				reply(w, do(in))
			}
		})
	}
}
