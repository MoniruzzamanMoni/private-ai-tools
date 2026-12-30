// Package radar connects a tool to LLM Strength Radar on the same computer.
// The tool hands over its made-up test questions, and later asks which models
// did best. Nothing a person wrote is ever part of it.
package radar

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

// Bench is a tool's test questions, in the way the tool asks a model.
type Bench struct {
	About     string // what the tool does, one sentence
	System    string
	Schema    string // the JSON schema of the reply
	MaxTokens int
	Kinds     []Kind
	Tasks     []Task
}

// Kind is a group of questions.
type Kind struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Description string `json:"description"`
}

// Task is one question. A right answer holds every string of Has and none of Not.
type Task struct {
	ID, Kind, Message, Gold string
	Has, Not                []string
}

// ID is the bench's name in Radar.
func ID(tool string) string { return "private-" + tool }

// Text is what the Test models button copies, and the version of the questions.
func (b *Bench) Text(tool, name string) (text, version string) {
	type obj = map[string]any
	id := ID(tool)
	tasks := []obj{}
	for _, t := range b.Tasks {
		check := obj{"type": "contains"}
		if len(t.Has) > 0 {
			check["contains"] = t.Has
		}
		if len(t.Not) > 0 {
			check["excludes"] = t.Not
		}
		tasks = append(tasks, obj{"id": id + "." + t.ID, "level": 1, "category": t.Kind, "prompt": t.Message, "check": check, "gold": t.Gold})
	}
	info := obj{"app": "Private AI Tools", "max_tokens": b.MaxTokens}
	if b.Schema != "" {
		info["reply_schema"] = json.RawMessage(b.Schema)
	}
	all := obj{"format": "llm-bench-tasks", "version": 1, "tool": info, "categories": b.Kinds, "tasks": tasks,
		"levels":  []obj{{"level": 1, "name": "Test questions"}},
		"profile": obj{"id": id, "name": name, "description": b.About, "system_prompt": b.System}}
	raw, _ := json.Marshal(all)
	sum := sha256.Sum256(raw)
	version = hex.EncodeToString(sum[:])[:12]
	info["version"] = version
	raw, _ = json.MarshalIndent(all, "", " ")
	return string(raw), version
}

// Client asks Radar for results.
type Client struct {
	URL  string
	http *http.Client
}

// New accepts only an address on this computer.
func New(addr string) (*Client, error) {
	u, err := url.Parse(addr)
	if err != nil || u.Scheme != "http" || u.User != nil || (u.Path != "" && u.Path != "/") {
		return nil, fmt.Errorf("%q isn't an address like http://localhost:7860", addr)
	}
	if h := u.Hostname(); h != "localhost" {
		if ip := net.ParseIP(h); ip == nil || !ip.IsLoopback() {
			return nil, fmt.Errorf("Strength Radar at %s is on another computer. Private AI Tools only talks to this one", h)
		}
	}
	return &Client{URL: "http://" + u.Host, http: &http.Client{Timeout: 3 * time.Second,
		Transport:     &http.Transport{Proxy: nil},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

// Score is one model's result.
type Score struct {
	Model   string    `json:"model"`
	Passed  int       `json:"passed"`
	Scored  int       `json:"scored"`
	Seconds float64   `json:"seconds"`
	Tested  time.Time `json:"tested"`
}

// Result is what Radar knows about one tool.
type Result struct {
	Tool    string  `json:"tool"` // the bench's ID
	Found   bool    `json:"found"`
	Version string  `json:"version"`
	Models  []Score `json:"models"`
}

// Errors a person can act on.
var (
	ErrOff = errors.New("Strength Radar isn't running")
	ErrOld = errors.New("this Strength Radar is too old for the Test models button")
)

// Ranking asks for a tool's results.
func (c *Client) Ranking(ctx context.Context, tool string) (*Result, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/api/tools/"+ID(tool)+"/ranking", nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, ErrOff
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(resp.Header.Get("Content-Type"), "json") {
		return nil, ErrOld
	}
	var r Result
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&r); err != nil {
		return nil, ErrOld
	}
	return &r, nil
}

// ReadFile reads the results a person saved in Radar.
func ReadFile(data []byte, tool, name string) (*Result, error) {
	var r Result
	if err := json.Unmarshal(data, &r); err != nil || r.Tool == "" || r.Version == "" || len(r.Models) == 0 {
		return nil, errors.New("this isn't a results file. In Strength Radar, open the tool's test and press Save results or Copy results")
	}
	if r.Tool != ID(tool) {
		return nil, fmt.Errorf("these results are for another tool, not for %s", name)
	}
	if len(r.Models) > 500 {
		return nil, errors.New("this file holds too many models")
	}
	for _, m := range r.Models {
		if m.Model == "" || len(m.Model) > 200 || m.Scored < 1 || m.Passed < 0 || m.Passed > m.Scored || m.Seconds < 0 {
			return nil, errors.New("this results file is damaged")
		}
	}
	return &r, nil
}

// Merge adds newer results to older ones. current is the version of the tool's
// questions: results on those beat any others.
func Merge(old, add *Result, current string) *Result {
	if add == nil || len(add.Models) == 0 {
		return old
	}
	if old == nil || (old.Version != add.Version && (add.Version == current || old.Version != current)) {
		return add
	}
	if old.Version != add.Version {
		return old
	}
	out := *old
	out.Models = append([]Score{}, old.Models...)
next:
	for _, m := range add.Models {
		for i, o := range out.Models {
			if o.Model == m.Model {
				if m.Tested.After(o.Tested) {
					out.Models[i] = m
				}
				continue next
			}
		}
		out.Models = append(out.Models, m)
	}
	return &out
}

// Ranked is a model with its place.
type Ranked struct {
	Score
	Place   int  `json:"place"`
	Percent int  `json:"percent"`
	Equal   bool `json:"equal"` // shares its place
}

// near is how close two scores must be to count as equal. With about 20
// questions, one or two answers more or less say little.
const near = 0.1

// Rank puts the best first. Models that are close to the best of a group share
// its place. With the same score, the faster one comes first.
func Rank(list []Score) []Ranked {
	out := []Ranked{}
	for _, s := range list {
		if s.Scored > 0 {
			out = append(out, Ranked{Score: s, Percent: (100*s.Passed + s.Scored/2) / s.Scored})
		}
	}
	rate := func(r Ranked) float64 { return float64(r.Passed) / float64(r.Scored) }
	sort.Slice(out, func(i, j int) bool {
		if a, b := rate(out[i]), rate(out[j]); a != b {
			return a > b
		}
		return out[i].Seconds < out[j].Seconds
	})
	for from := 0; from < len(out); {
		to := from + 1
		for to < len(out) && rate(out[from])-rate(out[to]) <= near+1e-9 {
			to++
		}
		group := out[from:to]
		for i := range group {
			group[i].Place, group[i].Equal = from+1, len(group) > 1
		}
		from = to
	}
	return out
}
