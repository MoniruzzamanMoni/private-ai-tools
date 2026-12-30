// Package inbox sorts email: what needs you, what can wait, and what is a scam.
package inbox

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/MoniruzzamanMoni/private-ai-tools/shared/ai"
	"github.com/MoniruzzamanMoni/private-ai-tools/shared/app"
	"github.com/MoniruzzamanMoni/private-ai-tools/tools/inbox/mail"
	"github.com/MoniruzzamanMoni/private-ai-tools/tools/inbox/store"
	"github.com/MoniruzzamanMoni/private-ai-tools/tools/inbox/triage"
)

//go:embed web
var files embed.FS

//go:embed demo
var demoFiles embed.FS

// The made-up emails are written around this day.
const demoDay = "2026-12-14"

// Tool is the entry in the gallery.
func Tool() app.Tool {
	web, _ := fs.Sub(files, "web")
	return app.Tool{ID: "inbox", Name: "Inbox Copilot", Phrase: "See what needs you in your email",
		Protects: "your whole inbox", Group: "Email and writing", Web: web, Mount: mount, Groups: groups, Cases: cases, Prompts: triage.PromptVersion}
}

// mount opens two boxes that never mix: made-up mail for demos, and the person's own.
func mount(h *app.Host) error {
	demo, err := newBox(h, "demo")
	if err != nil {
		return err
	}
	names, err := fs.Glob(demoFiles, "demo/mail/*.eml")
	if err != nil {
		return err
	}
	var list []*mail.Email
	for _, n := range names {
		b, err := demoFiles.ReadFile(n)
		if err != nil {
			return err
		}
		e, err := mail.Parse(b)
		if err != nil {
			return fmt.Errorf("%s: %w", n, err)
		}
		list = append(list, e)
	}
	if _, err := demo.store.Add(list); err != nil {
		return err
	}
	_, err = newBox(h, "mine")
	return err
}

const perEmail = 3 * time.Minute

// How many emails are taken from an .mbox file.
const (
	DefaultNewest = 200
	MaxNewest     = 2000
)

// box is one mailbox, with the worker that sorts it.
type box struct {
	host  *app.Host
	store *store.Store
	demo  bool

	mu      sync.Mutex
	cancel  context.CancelFunc // set while sorting
	done    chan struct{}
	current string // email being read
	total   int
	run     []string // emails finished in this run, in order
	runNo   int
	problem string // why the last run stopped
	pages   map[chan struct{}]bool
}

func newBox(h *app.Host, name string) (*box, error) {
	st, err := store.Open(filepath.Join(h.Dir, name))
	if err != nil {
		return nil, err
	}
	s := &box{host: h, store: st, demo: name == "demo", pages: map[chan struct{}]bool{}}
	at := "/" + name
	h.Handle("GET "+at+"/state", s.state)
	h.Handle("GET "+at+"/events", s.events)
	h.Handle("POST "+at+"/sort", s.sort)
	h.Handle("POST "+at+"/stop", s.stop)
	h.Handle("POST "+at+"/reset", s.reset)
	if s.demo {
		h.Handle("POST "+at+"/save", s.demoSave)
		h.Handle("POST "+at+"/restore", s.demoReset)
	} else {
		h.Handle("POST "+at+"/import", s.importMail)
		h.Handle("POST "+at+"/delete", s.deleteAll)
	}
	h.OnModelChange(s.halt)
	return s, nil
}

func (s *box) state(w http.ResponseWriter, _ *http.Request) {
	today := time.Now().Format("2006-01-02")
	if s.demo {
		today = demoDay
	}
	items := s.store.Items()
	s.mu.Lock()
	defer s.mu.Unlock()
	app.Reply(w, map[string]any{
		"today": today, "demo": s.demo, "model": s.host.Model().Name, "saved_run": s.store.HasBackup(),
		"running": s.cancel != nil, "current": s.current, "total": s.total, "run": append([]string{}, s.run...), "run_no": s.runNo,
		"problem": s.problem, "emails": items,
	})
}

func (s *box) notify() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for c := range s.pages {
		select {
		case c <- struct{}{}:
		default: // that page already has an update waiting
		}
	}
}

func (s *box) events(w http.ResponseWriter, r *http.Request) {
	f, ok := w.(http.Flusher)
	if !ok {
		app.Fail(w, http.StatusInternalServerError, errors.New("live updates aren't supported"))
		return
	}
	c := make(chan struct{}, 1)
	s.mu.Lock()
	s.pages[c] = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.pages, c)
		s.mu.Unlock()
	}()
	w.Header().Set("Content-Type", "text/event-stream")
	fmt.Fprint(w, "data: hello\n\n")
	f.Flush()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-c:
			fmt.Fprint(w, "data: changed\n\n")
			f.Flush()
		}
	}
}

func (s *box) sort(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID string `json:"id"` // read this one again; empty = everything unsorted
	}
	if !app.Read(w, r, &in) {
		return
	}
	model := s.host.Model()
	if err := model.Client.Allow(r.Context(), model.Name); err != nil {
		app.Fail(w, http.StatusConflict, err)
		return
	}
	var queue []store.Item
	for _, it := range s.store.Items() {
		if it.ID == in.ID || (in.ID == "" && it.Result == nil) {
			queue = append(queue, it)
		}
	}
	if len(queue) == 0 {
		app.Fail(w, http.StatusConflict, errors.New("every email is already sorted"))
		return
	}
	s.mu.Lock()
	if s.cancel != nil {
		s.mu.Unlock()
		app.Fail(w, http.StatusConflict, errors.New("already sorting"))
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	s.cancel, s.done, s.total, s.run, s.problem = cancel, done, len(queue), nil, ""
	s.runNo++
	s.mu.Unlock()
	go func() {
		defer close(done)
		problem := s.work(ctx, model, queue)
		s.mu.Lock()
		s.cancel, s.current, s.problem = nil, "", problem
		s.mu.Unlock()
		cancel()
		s.notify()
	}()
	app.Reply(w, map[string]int{"queued": len(queue)})
}

// work reads emails one at a time: small local models are fastest that way.
func (s *box) work(ctx context.Context, model *ai.Model, queue []store.Item) string {
	for _, it := range queue {
		s.mu.Lock()
		s.current = it.ID
		s.mu.Unlock()
		s.notify()
		ectx, cancel := context.WithTimeout(ctx, perEmail)
		res, err := triage.Run(ectx, model, it.Email)
		late := ectx.Err() == context.DeadlineExceeded
		cancel()
		if ctx.Err() != nil {
			return ""
		}
		msg := ""
		switch {
		case err == nil:
		case errors.Is(err, ai.ErrUnreadable) || late:
			msg = "The model couldn't read this email."
		default:
			return "Sorting stopped. " + err.Error() // Ollama is down or the model is missing
		}
		if err := s.store.SetResult(it.ID, res, msg); err != nil {
			return "Sorting stopped, because results can't be saved: " + err.Error()
		}
		s.mu.Lock()
		s.run = append(s.run, it.ID)
		s.mu.Unlock()
	}
	return ""
}

// halt stops the worker and waits until it has finished.
func (s *box) halt() {
	s.mu.Lock()
	cancel, done := s.cancel, s.done
	s.mu.Unlock()
	if cancel != nil {
		cancel()
		<-done
	}
}

func (s *box) stop(w http.ResponseWriter, _ *http.Request) {
	s.halt()
	app.Reply(w, map[string]bool{"ok": true})
}

func (s *box) importMail(w http.ResponseWriter, r *http.Request) {
	opt := mail.Options{Newest: DefaultNewest, Spam: r.URL.Query().Get("spam") == "1"}
	if v := r.URL.Query().Get("newest"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > MaxNewest {
			app.Fail(w, http.StatusBadRequest, fmt.Errorf("choose between 1 and %d emails", MaxNewest))
			return
		}
		opt.Newest = n
	}
	mr, err := r.MultipartReader()
	if err != nil {
		app.Fail(w, http.StatusBadRequest, errors.New("send .eml or .mbox files"))
		return
	}
	var list []*mail.Email
	problems := []string{}
	skipped, older, broken := map[string]int{}, 0, 0
	for {
		p, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			app.Fail(w, http.StatusBadRequest, errors.New("the upload was cut off"))
			return
		}
		imp, err := mail.Read(p, opt)
		if err != nil {
			problems = append(problems, p.FileName()+": "+err.Error())
			continue
		}
		list = append(list, imp.Emails...)
		older, broken = older+imp.Older, broken+imp.Broken
		for kind, n := range imp.Skipped {
			skipped[kind] += n
		}
	}
	n, err := s.store.Add(list)
	if err != nil {
		app.Fail(w, http.StatusInternalServerError, err)
		return
	}
	s.notify()
	app.Reply(w, map[string]any{"added": n, "known": len(list) - n, "skipped": skipped, "older": older, "broken": broken, "problems": problems})
}

func (s *box) demoSave(w http.ResponseWriter, _ *http.Request) {
	if err := s.store.Backup(); err != nil {
		app.Fail(w, http.StatusConflict, err)
		return
	}
	s.notify()
	app.Reply(w, map[string]bool{"ok": true})
}

// reset clears every result and keeps the emails, so they can be sorted again.
func (s *box) reset(w http.ResponseWriter, _ *http.Request) { s.clear(w, -1) }

// demoReset restores the saved run, but leaves the newest few unsorted.
func (s *box) demoReset(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Live int `json:"live"`
	}
	if !app.Read(w, r, &in) {
		return
	}
	s.clear(w, max(in.Live, 0))
}

func (s *box) clear(w http.ResponseWriter, live int) {
	s.halt()
	if err := s.store.Reset(live); err != nil {
		app.Fail(w, http.StatusConflict, err)
		return
	}
	s.mu.Lock()
	s.problem, s.run = "", nil
	s.mu.Unlock()
	s.notify()
	app.Reply(w, map[string]bool{"ok": true})
}

// deleteAll removes the person's mail from this app. The files it came from stay.
func (s *box) deleteAll(w http.ResponseWriter, _ *http.Request) {
	s.halt()
	if err := s.store.Clear(); err != nil {
		app.Fail(w, http.StatusInternalServerError, err)
		return
	}
	s.mu.Lock()
	s.problem, s.run = "", nil
	s.mu.Unlock()
	s.notify()
	app.Reply(w, map[string]bool{"ok": true})
}
