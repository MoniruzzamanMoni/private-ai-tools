// Package ai talks to a model on this computer, and only on this computer.
package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Errors the pages explain to the person.
var (
	ErrOff        = errors.New("Ollama isn't running. Start Ollama, then try again.")
	ErrNoModel    = errors.New("choose a model first, at the top of the page")
	ErrCloud      = errors.New("this is a cloud model: it would send your data to a server, so it can't be used here")
	ErrUnreadable = errors.New("the model gave no usable answer")
)

// Client talks to the Ollama server on this computer.
type Client struct {
	base string
	http *http.Client

	mu     sync.Mutex
	list   []Info
	listed time.Time
}

// New refuses any address that isn't this computer.
func New(addr string) (*Client, error) {
	if !strings.Contains(addr, "://") {
		addr = "http://" + addr
	}
	u, err := url.Parse(addr)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, fmt.Errorf("%q isn't an Ollama address", addr)
	}
	host := u.Hostname()
	if ip := net.ParseIP(host); host != "localhost" && (ip == nil || !ip.IsLoopback()) {
		return nil, fmt.Errorf("Ollama at %s is on another computer. Private AI Tools only uses a model on this one", host)
	}
	if u.Port() == "" {
		u.Host = net.JoinHostPort(host, "11434")
	}
	return &Client{base: u.Scheme + "://" + u.Host, http: &http.Client{
		Transport: &http.Transport{Proxy: nil, MaxIdleConns: 4}, // never through a proxy
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return errors.New("Ollama tried to send the request somewhere else")
		},
	}}, nil
}

// Info is an installed model.
type Info struct {
	Name  string `json:"name"`
	Size  int64  `json:"size"`
	Cloud bool   `json:"cloud"`
}

// Models lists the installed models. Cloud models are marked.
func (c *Client) Models(ctx context.Context) ([]Info, error) {
	data, err := c.do(ctx, http.MethodGet, "/api/tags", nil)
	if err != nil {
		return nil, err
	}
	var out struct {
		Models []struct {
			Name        string `json:"name"`
			Size        int64  `json:"size"`
			RemoteModel string `json:"remote_model"`
			RemoteHost  string `json:"remote_host"`
		} `json:"models"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("Ollama's model list can't be read: %w", err)
	}
	list := make([]Info, 0, len(out.Models))
	for _, m := range out.Models {
		cloud := m.RemoteModel != "" || m.RemoteHost != "" || cloudName(m.Name)
		list = append(list, Info{Name: m.Name, Size: m.Size, Cloud: cloud})
	}
	c.mu.Lock()
	c.list, c.listed = list, time.Now()
	c.mu.Unlock()
	return list, nil
}

func cloudName(name string) bool {
	_, tag, _ := strings.Cut(name, ":")
	return tag == "cloud" || strings.HasSuffix(tag, "-cloud")
}

// Allow says whether a model may be used: installed here, and not a cloud model.
func (c *Client) Allow(ctx context.Context, name string) error {
	if name == "" {
		return ErrNoModel
	}
	if cloudName(name) {
		return ErrCloud
	}
	c.mu.Lock()
	list, fresh := c.list, time.Since(c.listed) < 10*time.Second
	c.mu.Unlock()
	if !fresh {
		var err error
		if list, err = c.Models(ctx); err != nil {
			return err
		}
	}
	for _, m := range list {
		if m.Name == name || m.Name == name+":latest" {
			if m.Cloud {
				return ErrCloud
			}
			return nil
		}
	}
	return fmt.Errorf("%s isn't installed. Get it with: ollama pull %s", name, name)
}

func (c *Client) do(ctx context.Context, method, path string, body any) ([]byte, error) {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, rd)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, ErrOff
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, ErrOff
	}
	if resp.StatusCode != http.StatusOK {
		var e struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(data, &e) != nil || e.Error == "" {
			e.Error = resp.Status
		}
		return nil, fmt.Errorf("Ollama: %s", e.Error)
	}
	return data, nil
}

// Model is a model a tool can ask.
type Model struct {
	Client *Client
	Name   string
	Last   string // its latest reply, as it was written
}

// Load brings the model into memory, so that the first question isn't slower than the others.
func (m *Model) Load(ctx context.Context) error {
	if err := m.Client.Allow(ctx, m.Name); err != nil {
		return err
	}
	_, err := m.Client.do(ctx, http.MethodPost, "/api/generate", map[string]any{"model": m.Name, "keep_alive": "30m", "options": map[string]any{"num_ctx": contextSize}})
	return err
}

// contextSize is how much text a model reads at once, in tokens. Another size would load the model again.
const contextSize = 8192

// Request is one question whose answer must be JSON.
type Request struct {
	System, User string
	Schema       string // the reply must match this JSON schema
	MaxTokens    int    // 0 = 800
	// Check reads the reply and says what's wrong with it, or nil.
	Check func(reply []byte) error
}

// Ask sends a request. When the reply isn't usable, the model is told why and
// gets one more try. It returns the time the model took.
func (m *Model) Ask(ctx context.Context, r Request) (float64, error) {
	if err := m.Client.Allow(ctx, m.Name); err != nil {
		return 0, err
	}
	if r.MaxTokens == 0 {
		r.MaxTokens = 800
	}
	type msg struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	}
	msgs := []msg{{"system", r.System}, {"user", r.User}}
	body := map[string]any{
		"model": m.Name, "stream": false, "think": false, "keep_alive": "30m", "format": json.RawMessage(r.Schema),
		"options": map[string]any{"temperature": 0, "seed": 1, "num_ctx": contextSize, "num_predict": r.MaxTokens},
	}
	start := time.Now()
	var last error
	for try := 0; try < 2; try++ {
		body["messages"] = msgs
		data, err := m.Client.do(ctx, http.MethodPost, "/api/chat", body)
		if err != nil && strings.Contains(err.Error(), "does not support thinking") {
			delete(body, "think")
			data, err = m.Client.do(ctx, http.MethodPost, "/api/chat", body)
		}
		if err != nil {
			return 0, err
		}
		var out struct {
			Message    msg    `json:"message"`
			DoneReason string `json:"done_reason"`
			RemoteHost string `json:"remote_host"`
		}
		if err := json.Unmarshal(data, &out); err != nil {
			return 0, fmt.Errorf("Ollama's reply can't be read: %w", err)
		}
		if out.RemoteHost != "" {
			return 0, ErrCloud
		}
		m.Last = out.Message.Content
		reply := unfence(out.Message.Content)
		switch {
		case out.DoneReason == "length":
			last = errors.New("it was too long and got cut off")
		case !json.Valid(reply):
			last = errors.New("it wasn't exactly one JSON object")
		default:
			last = r.Check(reply)
		}
		if last == nil {
			return time.Since(start).Seconds(), nil
		}
		msgs = append(msgs, msg{"assistant", out.Message.Content},
			msg{"user", "That reply can't be used: " + last.Error() + ". Reply again, with only the corrected JSON object."})
	}
	return time.Since(start).Seconds(), fmt.Errorf("%w: %v", ErrUnreadable, last)
}

func unfence(s string) []byte {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "```") {
		s = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(s, "```"), "json"), "```"))
	}
	return []byte(s)
}
