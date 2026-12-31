package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/MoniruzzamanMoni/private-ai-tools/shared/ai"
	"github.com/MoniruzzamanMoni/private-ai-tools/shared/score"
)

type state struct {
	Applied string
	Old     bool
	Ranking []placed
	Runs    []struct {
		ID, Status string
		Old        bool
		Models     []placed
		Failed     []testModel
	}
	Job *struct {
		Tool, Marks string
		Held        bool
	}
}

func look(t *testing.T, s *Server) (x state) {
	t.Helper()
	c, b := do(s, "GET", "/api/test?tool=tool0", "")
	if err := json.Unmarshal([]byte(b), &x); c != 200 || err != nil {
		t.Fatal(c, b, err)
	}
	return x
}

func wait(t *testing.T, s *Server) state {
	t.Helper()
	for range 300 {
		if x := look(t, s); x.Job == nil {
			return x
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the test doesn't end")
	return state{}
}

func withTests(t *testing.T, dir string, prompts string, hold chan bool) *Server {
	s := setup(t, 1)
	tl := tool(0)
	tl.ID, tl.Groups, tl.Prompts = "tool0", []string{"G"}, prompts
	tl.Cases = func(string) ([]score.Case, error) {
		var out []score.Case
		for i := range 10 {
			out = append(out, score.Case{Name: "q", Topic: "T", Ask: fmt.Sprint("ask ", i), Rules: []string{"rule"}, Groups: []string{"G"}, Run: func(ctx context.Context, m *ai.Model) ([]score.Check, error) {
				if hold != nil && i == 3 {
					select {
					case <-hold:
					case <-ctx.Done():
						return nil, ctx.Err()
					}
				}
				k := score.Check{Group: "G"}
				if m.Name == "b:1b" && i < 5 {
					k.Err = errors.New("wrong word")
				}
				return []score.Check{k}, nil
			}})
		}
		return out, nil
	}
	n, err := New(s.client, []Tool{tl}, dir)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestModelsAreTestedAndRanked(t *testing.T) {
	dir := t.TempDir()
	s := withTests(t, dir, "p1", nil)
	post := func(path, body string, want int) {
		t.Helper()
		if c, b := do(s, "POST", "/api/test/"+path, body); c != want {
			t.Fatalf("%s %s: %d %s", path, body, c, b)
		}
	}
	post("start", `{"tool":"tool0","models":["c:cloud"]}`, 409)
	post("start", `{"tool":"tool0","models":["nope"]}`, 409)
	post("start", `{"tool":"tool0","models":[]}`, 400)
	post("start", `{"tool":"x","models":["a:1b"]}`, 404)
	post("start", `{"tool":"tool0","models":["b:1b","b:1b"]}`, 200)
	x := wait(t, s)
	if len(x.Runs) != 1 || x.Runs[0].Status != "done" || len(x.Runs[0].Models) != 1 || x.Runs[0].Models[0].Percent != 50 || x.Runs[0].Models[0].Marks != "wwwwwrrrrr" || len(x.Ranking) != 0 {
		t.Fatalf("%+v", x)
	}
	first := x.Runs[0].ID
	if _, b := do(s, "GET", "/api/test/answer?tool=tool0&model=b:1b&question=2&run="+first, ""); !strings.Contains(b, "wrong word") {
		t.Error(b)
	}
	if c, _ := do(s, "GET", "/api/test/answer?tool=tool0&model=b:1b&question=10&run="+first, ""); c != 404 {
		t.Error(c)
	}
	time.Sleep(3 * time.Millisecond)
	post("start", `{"tool":"tool0","models":["a:1b"]}`, 200)
	wait(t, s)
	post("apply", `{"tool":"tool0","run":"`+first+`"}`, 200)
	if x = look(t, s); len(x.Ranking) != 1 || x.Ranking[0].Model != "b:1b" {
		t.Errorf("%+v", x.Ranking)
	}
	post("apply", `{"tool":"tool0","run":"gone"}`, 409)
	post("apply", `{"tool":"tool0","run":"latest"}`, 200)
	if x = look(t, s); len(x.Ranking) != 2 || x.Ranking[0].Model != "a:1b" || x.Ranking[1].Place.Place != 2 || x.Old {
		t.Errorf("%+v", x.Ranking)
	}
	if c, _ := do(s, "GET", "/api/test/answer?tool=tool0&model=b:1b&question=2&run=latest", ""); c != 200 {
		t.Error("an answer of the combined tests", c)
	}
	if _, b := do(s, "GET", "/api/test/questions?tool=tool0", ""); !strings.Contains(b, `"ask":"ask 9","rules":["rule"]`) {
		t.Error(b)
	}
	// After a restart everything is still there; with another prompt it is marked as old.
	s = withTests(t, dir, "p1", nil)
	if x = look(t, s); len(x.Ranking) != 2 || x.Old || x.Applied != "latest" {
		t.Errorf("%+v", x)
	}
	s = withTests(t, dir, "p2", nil)
	if x = look(t, s); len(x.Ranking) != 2 || !x.Old || !x.Runs[0].Old {
		t.Errorf("%+v", x)
	}
	post("start", `{"tool":"tool0","models":["a:1b"]}`, 200)
	if x = wait(t, s); len(x.Ranking) != 1 || x.Old {
		t.Errorf("old scores are mixed with new ones: %+v", x.Ranking)
	}
}

func TestStop(t *testing.T) {
	hold := make(chan bool, 1)
	hold <- true // the first model gets through
	s := withTests(t, t.TempDir(), "p", hold)
	do(s, "POST", "/api/test/start", `{"tool":"tool0","models":["a:1b","b:1b"]}`)
	if c, _ := do(s, "POST", "/api/test/start", `{"tool":"tool0","models":["a:1b"]}`); c != 409 {
		t.Error("two tests at once", c)
	}
	for range 200 {
		if x := look(t, s); len(x.Runs[0].Models) == 1 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	do(s, "POST", "/api/test/stop", `{}`)
	if x := wait(t, s); x.Runs[0].Status != "stopped" || len(x.Runs[0].Models) != 1 {
		t.Errorf("%+v", x.Runs)
	}
	// Stopped before anything was done: nothing to keep.
	do(s, "POST", "/api/test/start", `{"tool":"tool0","models":["a:1b"]}`)
	do(s, "POST", "/api/test/stop", `{}`)
	if x := wait(t, s); len(x.Runs) != 1 {
		t.Errorf("%+v", x.Runs)
	}
}

func TestResultsFromBeforeAnswersWereKept(t *testing.T) {
	var m testModel
	if err := json.Unmarshal([]byte(`{"model":"a:1b","right":2,"total":3,"wrong":[{"question":1,"why":["late"]},{"question":9,"why":["x"]}]}`), &m); err != nil {
		t.Fatal(err)
	}
	if m.upgrade(); marks(m.Answers) != "rwr" || m.Wrong != nil {
		t.Errorf("%+v", m)
	}
}

func TestPause(t *testing.T) {
	hold := make(chan bool)
	s := withTests(t, t.TempDir(), "p", hold)
	until := func(ok func(state) bool) {
		t.Helper()
		for range 300 {
			if ok(look(t, s)) {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatalf("%+v", look(t, s))
	}
	do(s, "POST", "/api/test/start", `{"tool":"tool0","models":["a:1b"]}`)
	until(func(x state) bool { return x.Job.Marks == "rrr" })
	do(s, "POST", "/api/test/pause", `{"pause":true}`)
	do(s, "POST", "/api/test/pause", `{"pause":true}`)
	if look(t, s).Job.Held {
		t.Error("held in the middle of a question")
	}
	hold <- true
	until(func(x state) bool { return x.Job.Held && x.Job.Marks == "rrrr" })
	if c, _ := do(s, "GET", "/api/test/answer?tool=tool0&model=a:1b&question=3&run="+look(t, s).Runs[0].ID, ""); c != 200 {
		t.Error("answers can't be seen during a test", c)
	}
	do(s, "POST", "/api/test/pause", `{"pause":false}`)
	if x := wait(t, s); x.Runs[0].Status != "done" || x.Runs[0].Models[0].Right != 10 {
		t.Errorf("%+v", x.Runs)
	}
	// Stop also works while it is paused.
	do(s, "POST", "/api/test/start", `{"tool":"tool0","models":["a:1b"]}`)
	do(s, "POST", "/api/test/pause", `{"pause":true}`)
	until(func(x state) bool { return x.Job.Held })
	do(s, "POST", "/api/test/stop", `{}`)
	if x := wait(t, s); len(x.Runs) != 1 {
		t.Errorf("%+v", x.Runs)
	}
}
