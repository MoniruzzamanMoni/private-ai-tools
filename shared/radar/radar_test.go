package radar

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestOnlyThisComputer(t *testing.T) {
	for _, a := range []string{"http://localhost:7860", "http://127.0.0.1:7860/", "http://[::1]:7860"} {
		if _, err := New(a); err != nil {
			t.Error(a, err)
		}
	}
	for _, a := range []string{"http://192.168.1.4:7860", "https://localhost:7860", "http://localhost.evil.example", "http://localhost@evil.example", "http://localhost:7860/x", "7860"} {
		if _, err := New(a); err == nil {
			t.Error("accepted", a)
		}
	}
}

func TestRank(t *testing.T) {
	list := []Score{{Model: "bad", Passed: 4, Scored: 20}, {Model: "slow", Passed: 19, Scored: 20, Seconds: 9}, {Model: "fast", Passed: 17, Scored: 20, Seconds: 2},
		{Model: "mid", Passed: 14, Scored: 20}, {Model: "none"}}
	got := Rank(list)
	want := []struct {
		model string
		place int
		equal bool
	}{{"slow", 1, true}, {"fast", 1, true}, {"mid", 3, false}, {"bad", 4, false}}
	if len(got) != len(want) {
		t.Fatalf("%+v", got)
	}
	for i, w := range want {
		if g := got[i]; g.Model != w.model || g.Place != w.place || g.Equal != w.equal {
			t.Errorf("%d: %+v, want %+v", i, g, w)
		}
	}
	if got[1].Percent != 85 {
		t.Error(got[0].Percent)
	}
}

func TestMerge(t *testing.T) {
	d := func(n int) time.Time { return time.Date(2026, 12, n, 0, 0, 0, 0, time.UTC) }
	old := &Result{Version: "v1", Models: []Score{{Model: "a", Passed: 1, Tested: d(5)}, {Model: "b", Passed: 1, Tested: d(5)}}}
	got := Merge(old, &Result{Version: "v1", Models: []Score{{Model: "a", Passed: 2, Tested: d(6)}, {Model: "b", Passed: 9, Tested: d(1)}, {Model: "c"}}}, "v1")
	if len(got.Models) != 3 || got.Models[0].Passed != 2 || got.Models[1].Passed != 1 || old.Models[0].Passed != 1 {
		t.Errorf("%+v", got)
	}
	if got = Merge(old, &Result{Version: "v2", Models: []Score{{Model: "x"}}}, "v2"); got.Version != "v2" {
		t.Error("newer questions don't win")
	}
	if got = Merge(old, &Result{Version: "v0", Models: []Score{{Model: "x"}}}, "v1"); got != old {
		t.Error("older questions win")
	}
	if got = Merge(old, &Result{Version: "v2"}, "v2"); got != old {
		t.Error("an empty answer deletes the ranking")
	}
}

func TestReadFile(t *testing.T) {
	good := `{"tool":"private-redact","version":"v","models":[{"model":"a","passed":3,"scored":4,"seconds":1,"tested":"2026-12-30T10:00:00Z"}]}`
	if r, err := ReadFile([]byte(good), "redact", "Redact"); err != nil || len(r.Models) != 1 {
		t.Error(r, err)
	}
	for _, s := range []string{``, `[]`, `{}`, `{"tool":"private-inbox","version":"v","models":[{"model":"a","scored":1}]}`,
		`{"tool":"private-redact","version":"v","models":[{"model":"a","passed":5,"scored":4}]}`} {
		if _, err := ReadFile([]byte(s), "redact", "Redact"); err == nil {
			t.Error("accepted", s)
		}
	}
}

func TestRankingStates(t *testing.T) {
	old := httptest.NewServer(http.NotFoundHandler())
	defer old.Close()
	c, _ := New(old.URL)
	if _, err := c.Ranking(context.Background(), "redact"); err != ErrOld {
		t.Error(err)
	}
	old.Close()
	if _, err := c.Ranking(context.Background(), "redact"); err != ErrOff {
		t.Error(err)
	}
}
