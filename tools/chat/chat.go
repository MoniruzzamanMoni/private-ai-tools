// Package chat sums up a long chat. Code reads the export and counts; the model
// finds what matters and must point to the message that says it.
package chat

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/MoniruzzamanMoni/private-ai-tools/shared/app"
)

//go:embed web
var web embed.FS

//go:embed samples/trip.txt
var sample []byte

const (
	maxChats = 5
	maxShown = 3000 // messages on the page
)

// Tool is the entry in the gallery.
func Tool() app.Tool {
	pages, _ := fs.Sub(web, "web")
	return app.Tool{ID: "chat", Name: "Chat Summary", Phrase: "Catch up on a long group chat",
		Protects: "your chats and the people in them", Group: "Email and writing", Web: pages, Mount: mount, Groups: groups, Cases: cases, Prompts: system + schema}
}

type shelf struct {
	mu    sync.Mutex
	chats map[string]*Chat
	ids   []string // oldest first
}

func (s *shelf) add(c *Chat) string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	id := hex.EncodeToString(b)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.chats[id] = c
	if s.ids = append(s.ids, id); len(s.ids) > maxChats {
		delete(s.chats, s.ids[0])
		s.ids = s.ids[1:]
	}
	return id
}

func (s *shelf) get(id string) *Chat {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.chats[id]
}

var errClosed = errors.New("this chat is closed. Open it again.")

func mount(h *app.Host) error {
	s := &shelf{chats: map[string]*Chat{}}
	opened := func(w http.ResponseWriter, name string, data []byte) {
		c, err := Open(name, data)
		if err != nil {
			app.Fail(w, http.StatusBadRequest, err)
			return
		}
		app.Reply(w, map[string]any{"id": s.add(c), "name": c.Name, "people": c.People, "count": len(c.Messages), "dated": !c.Messages[len(c.Messages)-1].At.IsZero()})
	}
	// open takes the bytes of a file, or pasted text.
	h.Handle("POST /open", func(w http.ResponseWriter, r *http.Request) {
		data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxFile))
		if err != nil {
			app.Fail(w, http.StatusRequestEntityTooLarge, errors.New("this file is too big. Export the chat without media"))
			return
		}
		opened(w, r.URL.Query().Get("name"), data)
	})
	h.Handle("POST /sample", func(w http.ResponseWriter, _ *http.Request) { opened(w, "Sample: Lake trip.txt", sample) })
	h.Handle("POST /messages", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			ID   string
			Days int
		}
		if !app.Read(w, r, &in) {
			return
		}
		c := s.get(in.ID)
		if c == nil {
			app.Fail(w, http.StatusGone, errClosed)
			return
		}
		list := c.Since(in.Days)
		shown := list[max(0, len(list)-maxShown):]
		app.Reply(w, map[string]any{"messages": shown, "total": len(list), "parts": Parts(list), "facts": Facts(list)})
	})
	h.Handle("POST /summary", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			ID, Me string
			Days   int
			Same   bool // in the language of the chat, else in English
		}
		if !app.Read(w, r, &in) {
			return
		}
		out := app.NewStream(w)
		c := s.get(in.ID)
		if c == nil {
			out.Fail(errClosed)
			return
		}
		me := ""
		for _, p := range c.People {
			if p == in.Me {
				me = p
			}
		}
		language := "English"
		if in.Same {
			language = "the language of the chat"
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Minute)
		defer cancel()
		sum, err := Summarise(ctx, h.Model(), c.Since(in.Days), c.People, me, language, out.Progress)
		if err != nil {
			out.Fail(err)
			return
		}
		out.Send(sum)
	})
	h.Handle("POST /close", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ ID string }
		if !app.Read(w, r, &in) {
			return
		}
		s.mu.Lock()
		delete(s.chats, in.ID)
		s.mu.Unlock()
		app.Reply(w, map[string]bool{"ok": true})
	})
	return nil
}

// lines makes a chat for the test questions: “Name: text”, one on each line.
func lines(text string, start time.Time) *Chat {
	c := &Chat{}
	seen := map[string]bool{}
	for i, l := range strings.Split(text, "\n") {
		name, said, _ := strings.Cut(l, ": ")
		at := start.Add(time.Duration(i) * time.Minute)
		c.Messages = append(c.Messages, Message{N: i, At: at, Time: at.Format("2006-01-02T15:04"), Who: name, Text: said})
		if !seen[name] {
			seen[name] = true
			c.People = append(c.People, name)
		}
	}
	return c
}
