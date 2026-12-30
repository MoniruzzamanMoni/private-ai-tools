// Package redact hides private details in a text before it goes to a cloud AI,
// and puts them back into the answer. The app itself never sends the text on.
package redact

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"net/http"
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
		Protects: "names, phone numbers and IDs", Group: "Before you share", Web: web, Mount: mount, Groups: groups, Cases: cases, Prompts: system + schema + example}
}

func mount(h *app.Host) error {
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
	// hide builds the cleaned text from the items the person left on.
	h.Handle("POST /hide", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Text  string
			Items []Item
		}
		if !app.Read(w, r, &in) {
			return
		}
		pieces, real := Hide(in.Text, in.Items)
		app.Reply(w, map[string]any{"pieces": pieces, "real": real})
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
