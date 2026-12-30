package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/MoniruzzamanMoni/private-ai-tools/shared/ai"
	"github.com/MoniruzzamanMoni/private-ai-tools/shared/score"
)

// Every tool can test models with its own questions, through its own steps.
// The results are kept, and one of them (or the latest of each model) ranks
// the models in the tool's menu.

const (
	keepRuns = 30
	latest   = "latest" // the newest score of each model, from all runs
)

type testModel struct {
	Model  string            `json:"model"`
	Right  int               `json:"right"`
	Total  int               `json:"total"`
	Secs   float64           `json:"seconds"` // for one question
	Tested time.Time         `json:"tested"`
	Scores map[string][2]int `json:"scores,omitempty"`
	Wrong  []score.Miss      `json:"wrong,omitempty"`
	Error  string            `json:"error,omitempty"` // why it couldn't be tested
}

type testRun struct {
	ID      string      `json:"id"`
	Started time.Time   `json:"started"`
	Version string      `json:"version"` // of the questions
	Status  string      `json:"status"`  // running, done or stopped
	Note    string      `json:"note,omitempty"`
	Models  []testModel `json:"models"`
}

type testFile struct {
	Applied string    `json:"applied"` // a run, "latest", or "" for no ranking
	Runs    []testRun `json:"runs"`    // newest first
}

// suite is one tool's questions and results.
type suite struct {
	name, version string
	groups        []string
	cases         []score.Case
	file          testFile
}

// job is the test that runs now. There is only one: they share the computer.
type job struct {
	tool, run string
	models    []string
	at, asked int // the model and the question
	cancel    context.CancelFunc
}

type tests struct {
	*sync.Mutex
	dir    string
	suites map[string]*suite
	job    *job
}

func newTests(dir string) tests {
	return tests{Mutex: &sync.Mutex{}, dir: dir, suites: map[string]*suite{}}
}

func (t *tests) path(tool string) string { return filepath.Join(t.dir, tool+".json") }

func (t *tests) add(tool Tool) error {
	cases, err := tool.Cases("")
	if err != nil {
		return err
	}
	sum := sha256.New()
	fmt.Fprint(sum, tool.Prompts)
	for _, c := range cases {
		if c.Ask == "" || len(c.Rules) != len(c.Groups) {
			return fmt.Errorf("question %q needs its text and one rule for each group", c.Name)
		}
		fmt.Fprintf(sum, "\x00%q%q", c.Ask, c.Rules)
	}
	s := &suite{name: tool.Name, version: hex.EncodeToString(sum.Sum(nil))[:12], groups: tool.Groups, cases: cases}
	if b, err := os.ReadFile(t.path(tool.ID)); err == nil {
		if err := json.Unmarshal(b, &s.file); err != nil {
			return fmt.Errorf("%s is damaged: %w", t.path(tool.ID), err)
		}
	}
	for i := range s.file.Runs {
		if s.file.Runs[i].Status == "running" { // the app was closed meanwhile
			s.file.Runs[i].Status = "stopped"
		}
	}
	t.suites[tool.ID] = s
	return nil
}

func (s *suite) run(id string) *testRun {
	for i := range s.file.Runs {
		if s.file.Runs[i].ID == id {
			return &s.file.Runs[i]
		}
	}
	return nil
}

// merged has the newest score of each model on the questions as they are now,
// or on older ones when there is nothing else.
func (s *suite) merged() (list []testModel, old bool) {
	for _, old := range []bool{false, true} {
		seen := map[string]bool{}
		for _, r := range s.file.Runs { // newest first
			for _, m := range r.Models {
				if m.Error == "" && !seen[m.Model] && (r.Version != s.version) == old {
					seen[m.Model] = true
					list = append(list, m)
				}
			}
		}
		if len(list) > 0 {
			return list, old
		}
	}
	return nil, false
}

type placed struct {
	testModel
	score.Place
}

func rank(list []testModel) []placed {
	good := []testModel{}
	for _, m := range list {
		if m.Error == "" && m.Total > 0 {
			good = append(good, m)
		}
	}
	places := score.Rank(good, func(m testModel) (int, int, float64) { return m.Right, m.Total, m.Secs })
	out := []placed{}
	for i, m := range good {
		out = append(out, placed{m, places[i]})
	}
	return out
}

func failed(list []testModel) []testModel {
	out := []testModel{}
	for _, m := range list {
		if m.Error != "" {
			out = append(out, m)
		}
	}
	return out
}

func (s *Server) suiteOf(w http.ResponseWriter, tool string) *suite {
	t := s.tests.suites[tool]
	if t == nil {
		Fail(w, http.StatusNotFound, errors.New("this tool has no test"))
	}
	return t
}

// testState has everything the page shows, except the questions.
func (s *Server) testState(w http.ResponseWriter, r *http.Request) {
	tool := r.URL.Query().Get("tool")
	t := s.suiteOf(w, tool)
	if t == nil {
		return
	}
	s.tests.Lock()
	defer s.tests.Unlock()
	type run struct {
		ID      string      `json:"id"`
		Started time.Time   `json:"started"`
		Status  string      `json:"status"`
		Note    string      `json:"note"`
		Old     bool        `json:"old"`
		Models  []placed    `json:"models"`
		Failed  []testModel `json:"failed"`
	}
	runs := []run{}
	for _, x := range t.file.Runs {
		runs = append(runs, run{x.ID, x.Started, x.Status, x.Note, x.Version != t.version, rank(x.Models), failed(x.Models)})
	}
	all, allOld := t.merged()
	out := map[string]any{"questions": len(t.cases), "groups": t.groups, "runs": runs, "applied": t.file.Applied,
		"latest": map[string]any{"models": rank(all), "old": allOld}, "ranking": rank(nil), "old": false}
	if t.file.Applied == latest {
		out["ranking"], out["old"] = rank(all), allOld
	} else if x := t.run(t.file.Applied); x != nil {
		out["ranking"], out["old"] = rank(x.Models), x.Version != t.version
	}
	if j := s.tests.job; j != nil {
		out["job"] = map[string]any{"tool": j.tool, "name": s.tests.suites[j.tool].name, "run": j.run, "models": j.models, "at": j.at, "asked": j.asked}
	}
	Reply(w, out)
}

func (s *Server) testQuestions(w http.ResponseWriter, r *http.Request) {
	t := s.suiteOf(w, r.URL.Query().Get("tool"))
	if t == nil {
		return
	}
	type question struct {
		Ask   string   `json:"ask"`
		Rules []string `json:"rules"`
	}
	out := []question{}
	for _, c := range t.cases {
		out = append(out, question{c.Ask, c.Rules})
	}
	Reply(w, out)
}

func (s *Server) testStart(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Tool   string   `json:"tool"`
		Models []string `json:"models"`
	}
	if !Read(w, r, &in) {
		return
	}
	t := s.suiteOf(w, in.Tool)
	if t == nil {
		return
	}
	var models []string
	seen := map[string]bool{}
	for _, m := range in.Models {
		if seen[m] {
			continue
		}
		seen[m] = true
		if err := s.client.Allow(r.Context(), m); err != nil {
			Fail(w, http.StatusConflict, err)
			return
		}
		models = append(models, m)
	}
	if len(models) == 0 {
		Fail(w, http.StatusBadRequest, errors.New("choose at least one model"))
		return
	}
	s.tests.Lock()
	defer s.tests.Unlock()
	if j := s.tests.job; j != nil {
		Fail(w, http.StatusConflict, fmt.Errorf("a test for %s is still running", s.tests.suites[j.tool].name))
		return
	}
	now := time.Now()
	id := strconv.FormatInt(now.UnixMilli(), 36)
	ctx, cancel := context.WithCancel(context.Background())
	s.tests.job = &job{tool: in.Tool, run: id, models: models, cancel: cancel}
	t.file.Runs = append([]testRun{{ID: id, Started: now, Version: t.version, Status: "running", Models: []testModel{}}}, t.file.Runs...)
	go s.testAll(ctx, s.tests.job, t)
	Reply(w, map[string]string{"run": id})
}

// testAll tests one model after the other, and saves after each.
func (s *Server) testAll(ctx context.Context, j *job, t *suite) {
	defer j.cancel()
	status, note := "done", ""
	for i, name := range j.models {
		s.tests.Lock()
		j.at, j.asked = i, 0
		s.tests.Unlock()
		rep, err := score.Run(ctx, &ai.Model{Client: s.client, Name: name}, t.cases, func(n int) {
			s.tests.Lock()
			j.asked = n
			s.tests.Unlock()
		})
		if ctx.Err() != nil {
			status = "stopped"
			break
		}
		if errors.Is(err, ai.ErrOff) {
			status, note = "stopped", "Ollama stopped answering"
			break
		}
		m := testModel{Model: name, Tested: time.Now()}
		if err != nil { // too big for the memory, for example: the others can still be tested
			m.Error = err.Error()
		} else {
			m.Right, m.Total, m.Secs, m.Scores, m.Wrong = rep.Right, rep.Total, rep.Median, rep.Scores, rep.Wrong
		}
		s.tests.Lock()
		if x := t.run(j.run); x != nil {
			x.Models = append(x.Models, m)
		}
		_ = s.tests.save(j.tool)
		s.tests.Unlock()
	}
	s.tests.Lock()
	defer s.tests.Unlock()
	if x := t.run(j.run); x != nil {
		x.Status, x.Note = status, note
		if len(x.Models) == 0 && note == "" { // stopped before the first model was done
			t.file.Runs = t.file.Runs[1:]
		}
	}
	for i := len(t.file.Runs) - 1; i >= keepRuns; i-- {
		if t.file.Runs[i].ID != t.file.Applied {
			t.file.Runs = append(t.file.Runs[:i], t.file.Runs[i+1:]...)
		}
	}
	_ = s.tests.save(j.tool)
	s.tests.job = nil
}

func (t *tests) save(tool string) error { return WriteFile(t.path(tool), t.suites[tool].file) }

func (s *Server) testStop(w http.ResponseWriter, _ *http.Request) {
	s.tests.Lock()
	if s.tests.job != nil {
		s.tests.job.cancel()
	}
	s.tests.Unlock()
	Reply(w, map[string]bool{"ok": true})
}

// testApply chooses what ranks the models in the menu.
func (s *Server) testApply(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Tool string `json:"tool"`
		Run  string `json:"run"`
	}
	if !Read(w, r, &in) {
		return
	}
	t := s.suiteOf(w, in.Tool)
	if t == nil {
		return
	}
	s.tests.Lock()
	defer s.tests.Unlock()
	if in.Run != latest && in.Run != "" {
		if x := t.run(in.Run); x == nil || len(rank(x.Models)) == 0 {
			Fail(w, http.StatusConflict, errors.New("this test has no results to apply"))
			return
		}
	}
	t.file.Applied = in.Run
	if err := s.tests.save(in.Tool); err != nil {
		Fail(w, http.StatusInternalServerError, err)
		return
	}
	Reply(w, map[string]bool{"ok": true})
}
