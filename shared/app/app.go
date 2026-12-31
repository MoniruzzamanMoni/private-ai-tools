// Package app is the main page and everything the tools share: the design, the
// model menu and the rules that keep data on this computer.
package app

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/MoniruzzamanMoni/private-ai-tools/shared/ai"
	"github.com/MoniruzzamanMoni/private-ai-tools/shared/files"
	"github.com/MoniruzzamanMoni/private-ai-tools/shared/score"
)

//go:embed web
var webFiles embed.FS

// Tool is one tool in the gallery. Its Web folder holds page.html (the page
// without the top bar), card.html (the small preview), and tool.css and tool.js.
type Tool struct {
	ID       string // the page address, such as "redact"
	Name     string
	Phrase   string // what it does, for the card
	Protects string // what stays private, for the card
	Group    string // a tab, once there are many tools
	Web      fs.FS

	// Mount adds the tool's own addresses.
	Mount func(*Host) error
	// Groups and Cases are its test questions. extra is the -bench option.
	Groups []string
	Cases  func(extra string) ([]score.Case, error)
	// Prompts are what the tool tells the model. When they change, old test
	// results are marked.
	Prompts string
	// Files gives the page readFile, for PDF, Word and text files.
	Files bool
	// Translates offers models that can only translate, such as TranslateGemma.
	// The other tools don't see them.
	Translates bool
}

// ManyTools is when the main page gets a search box and tabs.
const ManyTools = 7

// Host is what a tool may use.
type Host struct {
	s    *Server
	tool string
	Dir  string // the tool's own data folder; it may not exist yet
}

// Handle adds an address: Handle("POST /ask", f) answers POST /<tool>/api/ask.
func (h *Host) Handle(pattern string, f http.HandlerFunc) {
	method, path, _ := strings.Cut(pattern, " ")
	h.s.mux.HandleFunc(method+" /"+h.tool+"/api"+path, f)
}

// Model is the model chosen for this tool.
func (h *Host) Model() *ai.Model {
	return &ai.Model{Client: h.s.client, Name: h.s.modelFor(h.tool)}
}

// OnModelChange calls f before another model is used.
func (h *Host) OnModelChange(f func()) { h.s.onChange = append(h.s.onChange, f) }

type settings struct {
	Model string            `json:"model"`
	Tools map[string]string `json:"tools"` // tools that use another model
}

// Server is the whole app.
type Server struct {
	mux      *http.ServeMux
	client   *ai.Client
	tools    []Tool
	pages    *template.Template
	onChange []func()
	tests    tests

	mu   sync.Mutex
	set  settings
	file string
}

// New builds the app. dir is where settings and the tools' data are kept.
func New(client *ai.Client, tools []Tool, dir string) (*Server, error) {
	s := &Server{tests: newTests(filepath.Join(dir, "tests")), mux: http.NewServeMux(), client: client, tools: tools, file: filepath.Join(dir, "settings.json")}
	if b, err := os.ReadFile(s.file); err == nil {
		if err := json.Unmarshal(b, &s.set); err != nil {
			return nil, fmt.Errorf("%s is damaged: %w", s.file, err)
		}
	}
	if s.set.Tools == nil {
		s.set.Tools = map[string]string{}
	}
	web, _ := fs.Sub(webFiles, "web")
	var err error
	if s.pages, err = template.ParseFS(web, "*.html"); err != nil {
		return nil, err
	}
	s.mux.Handle("GET /shared/", http.StripPrefix("/shared/", http.FileServerFS(web)))
	s.mux.HandleFunc("GET /{$}", s.home)
	s.mux.HandleFunc("GET /api/status", s.status)
	s.mux.HandleFunc("POST /api/model", s.setModel)
	s.mux.HandleFunc("POST /api/word", word)
	s.mux.HandleFunc("POST /api/scan", s.scan)
	s.mux.HandleFunc("GET /api/test", s.testState)
	s.mux.HandleFunc("GET /api/test/answer", s.testAnswer)
	s.mux.HandleFunc("GET /api/test/questions", s.testQuestions)
	s.mux.HandleFunc("POST /api/test/start", s.testStart)
	s.mux.HandleFunc("POST /api/test/pause", s.testPause)
	s.mux.HandleFunc("POST /api/test/stop", s.testStop)
	s.mux.HandleFunc("POST /api/test/apply", s.testApply)
	for _, t := range tools {
		if err := s.add(t, dir); err != nil {
			return nil, fmt.Errorf("%s: %w", t.ID, err)
		}
	}
	return s, nil
}

func (s *Server) add(t Tool, dir string) error {
	body, err := fs.ReadFile(t.Web, "page.html")
	if err != nil {
		return err
	}
	if t.Cases != nil {
		if err := s.tests.add(t); err != nil {
			return err
		}
	}
	page := view{Tests: t.Cases != nil, Files: t.Files, Title: t.Name + " · Private AI Tools", Tool: t.ID, Name: t.Name, Body: template.HTML(body)} // our own file, not user data
	s.mux.HandleFunc("GET /"+t.ID+"/{$}", func(w http.ResponseWriter, _ *http.Request) { s.render(w, page) })
	s.mux.Handle("GET /"+t.ID+"/", http.StripPrefix("/"+t.ID+"/", http.FileServerFS(t.Web)))
	return t.Mount(&Host{s: s, tool: t.ID, Dir: filepath.Join(dir, t.ID)})
}

type card struct {
	Tool
	Preview template.HTML
	Search  string
}

type view struct {
	Title, Tool, Name string
	Body              template.HTML
	Cards             []card
	Many, Tests       bool
	Files             bool
	Groups            []string
}

func (s *Server) render(w http.ResponseWriter, v view) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = s.pages.ExecuteTemplate(w, "layout.html", v)
}

func (s *Server) home(w http.ResponseWriter, _ *http.Request) {
	v := view{Title: "Private AI Tools", Many: len(s.tools) >= ManyTools}
	seen := map[string]bool{}
	for _, t := range s.tools {
		b, err := fs.ReadFile(t.Web, "card.html")
		if err != nil {
			Fail(w, http.StatusInternalServerError, err)
			return
		}
		v.Cards = append(v.Cards, card{t, template.HTML(b), strings.ToLower(t.Name + " " + t.Phrase + " " + t.Protects)})
		if !seen[t.Group] {
			seen[t.Group] = true
			v.Groups = append(v.Groups, t.Group)
		}
	}
	s.render(w, v)
}

func (s *Server) modelFor(tool string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if m := s.set.Tools[tool]; m != "" {
		return m
	}
	return s.set.Model
}

// translates says whether a tool can use a model that only translates.
func (s *Server) translates(tool string) bool {
	for _, t := range s.tools {
		if t.ID == tool {
			return t.Translates
		}
	}
	return false
}

func (s *Server) status(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	list, err := s.client.Models(ctx)
	local := []ai.Info{}
	cloud := 0
	for _, m := range list {
		if m.Cloud {
			cloud++
		} else if !ai.Translator(m.Name) || s.translates(r.URL.Query().Get("tool")) {
			local = append(local, m)
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	Reply(w, map[string]any{"running": err == nil, "models": local, "cloud_hidden": cloud,
		"model": s.set.Model, "own": s.set.Tools[r.URL.Query().Get("tool")]})
}

func (s *Server) setModel(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Tool  string `json:"tool"` // empty = for all tools
		Model string `json:"model"`
	}
	if !Read(w, r, &in) {
		return
	}
	if in.Model != "" || in.Tool == "" {
		if err := s.client.Allow(r.Context(), in.Model); err != nil {
			Fail(w, http.StatusConflict, err)
			return
		}
	}
	if ai.Translator(in.Model) && !s.translates(in.Tool) {
		Fail(w, http.StatusConflict, errors.New("this model can only translate, so choose it in the translator"))
		return
	}
	for _, f := range s.onChange {
		f()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case in.Tool == "":
		s.set.Model = in.Model
	case in.Model == "":
		delete(s.set.Tools, in.Tool)
	default:
		s.set.Tools[in.Tool] = in.Model
	}
	if err := WriteFile(s.file, s.set); err != nil {
		Fail(w, http.StatusInternalServerError, err)
		return
	}
	Reply(w, map[string]bool{"ok": true})
}

// ServeHTTP lets only this computer's own pages in. Other websites can't read
// data or start work, even by pointing their name at 127.0.0.1. The content
// policy stops the pages themselves from contacting any other server.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !isLocal(r.Host) {
		http.Error(w, "open this app at http://localhost", http.StatusForbidden)
		return
	}
	if o := r.Header.Get("Origin"); o != "" {
		if u, err := url.Parse(o); err != nil || u.Host != r.Host {
			http.Error(w, "other websites can't use this app", http.StatusForbidden)
			return
		}
	}
	if site := r.Header.Get("Sec-Fetch-Site"); site == "cross-site" && strings.Contains(r.URL.Path, "/api/") {
		http.Error(w, "other websites can't use this app", http.StatusForbidden)
		return
	}
	h := w.Header()
	h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

func isLocal(host string) bool {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	return host == "localhost" || host == "127.0.0.1" || host == "::1"
}

// Reply sends JSON.
func Reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

// Fail sends an error the page can show.
func Fail(w http.ResponseWriter, code int, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}

// FailAsk sends an error from the model, explained.
func FailAsk(w http.ResponseWriter, err error) { Fail(w, http.StatusBadGateway, Explain(err)) }

// Explain turns an error from the model into words for the person.
func Explain(err error) error {
	switch {
	case errors.Is(err, ai.ErrUnreadable):
		return errors.New("the model couldn't do this. Try again, or choose another model at the top.")
	case errors.Is(err, context.DeadlineExceeded):
		return errors.New("the model took too long. Try a shorter text or a smaller model.")
	}
	return err
}

// scan reads the text in a picture, for any tool.
func (s *Server) scan(w http.ResponseWriter, r *http.Request) {
	picture, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 20<<20))
	if err != nil || len(picture) == 0 {
		Fail(w, http.StatusBadRequest, errors.New("this picture is too large"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Minute)
	defer cancel()
	name, err := s.client.Reader(ctx, s.modelFor(r.URL.Query().Get("tool")))
	if err != nil {
		FailAsk(w, err)
		return
	}
	text, err := files.Scan(ctx, &ai.Model{Client: s.client, Name: name}, picture)
	if err != nil {
		FailAsk(w, err)
		return
	}
	Reply(w, map[string]string{"text": text, "model": name})
}

// word answers with the text of a Word file.
func word(w http.ResponseWriter, r *http.Request) {
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 40<<20))
	if err != nil {
		Fail(w, http.StatusBadRequest, errors.New("this file is too large"))
		return
	}
	text, behind, err := files.Word(b)
	if err != nil {
		Fail(w, http.StatusBadRequest, err)
		return
	}
	Reply(w, map[string]any{"text": text, "behind": behind})
}

// Read reads a JSON request of up to 4 MB.
func Read(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20)).Decode(v); err != nil {
		Fail(w, http.StatusBadRequest, errors.New("the request can't be read, or it is too large"))
		return false
	}
	return true
}

// WriteFile saves v as JSON that only this person can read. It replaces the
// file in one step, so a crash can't leave half of it.
func WriteFile(path string, v any) error {
	b, err := json.MarshalIndent(v, "", " ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Stream sends progress lines while a slow job runs. Send is safe to call only
// from the handler. Finish with a line that holds the result or an "error".
type Stream struct {
	w http.ResponseWriter
	e *json.Encoder
}

// NewStream starts a stream of JSON lines.
func NewStream(w http.ResponseWriter) *Stream {
	w.Header().Set("Content-Type", "application/x-ndjson")
	return &Stream{w, json.NewEncoder(w)}
}

// Progress says which part of how many is being worked on, counted from 0.
func (s *Stream) Progress(part, total int) { s.Send(map[string]int{"part": part, "total": total}) }

// Send sends one line.
func (s *Stream) Send(v any) {
	_ = s.e.Encode(v)
	if f, ok := s.w.(http.Flusher); ok {
		f.Flush()
	}
}

// Fail ends the stream with an error the page can show.
func (s *Stream) Fail(err error) { s.Send(map[string]string{"error": Explain(err).Error()}) }
