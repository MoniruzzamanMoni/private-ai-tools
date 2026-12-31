// Package money shows where the money goes. Code reads the bank statement and
// does all the sums; the model only sorts the payees into groups.
package money

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"net/http"
	"time"

	"github.com/MoniruzzamanMoni/private-ai-tools/shared/app"
)

//go:embed web
var web embed.FS

const maxPayees = 600

// Tool is the entry in the gallery.
func Tool() app.Tool {
	pages, _ := fs.Sub(web, "web")
	return app.Tool{ID: "money", Name: "My Money", Phrase: "See where your money goes",
		Protects: "your bank statements", Group: "Papers and money", Web: pages, Mount: mount, Groups: []string{"Group"}, Cases: cases, Prompts: system + schema(), Files: true}
}

func mount(h *app.Host) error {
	// read takes the text of all open statements and keeps nothing.
	h.Handle("POST /read", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Files []File }
		if !app.Read(w, r, &in) {
			return
		}
		st, err := Read(in.Files)
		if err != nil {
			app.Fail(w, http.StatusBadRequest, err)
			return
		}
		app.Reply(w, st)
	})
	h.Handle("POST /sort", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Payees []string }
		if !app.Read(w, r, &in) {
			return
		}
		out := app.NewStream(w)
		if len(in.Payees) == 0 || len(in.Payees) > maxPayees {
			out.Fail(errors.New("there are too many different payees. Open fewer statements."))
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Minute)
		defer cancel()
		groups, err := Sort(ctx, h.Model(), in.Payees, out.Progress)
		if err != nil {
			out.Fail(err)
			return
		}
		out.Send(map[string]any{"groups": groups})
	})
	return nil
}
