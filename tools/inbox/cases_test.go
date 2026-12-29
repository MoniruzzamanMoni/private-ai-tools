package inbox

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/MoniruzzamanMoni/private-ai-tools/tools/inbox/triage"
)

func TestDemoCases(t *testing.T) {
	cs, err := demoQuestions()
	if err != nil || len(cs) != 26 {
		t.Fatalf("%d cases, %v", len(cs), err)
	}
	n := map[string]int{}
	for _, c := range cs {
		for _, k := range c.Checks {
			n[k.Group]++
		}
	}
	if n["Injection"] != 2 || n["Triage"] < 20 || n["Actions"] < 15 || n["Scams"] != 24 {
		t.Errorf("%v", n)
	}
}

func TestBench(t *testing.T) {
	f := filepath.Join(t.TempDir(), "bench.json")
	os.WriteFile(f, []byte(`{"tasks":[
	 {"id":"a","category":"actions","prompt":"From: x\nhi","check":{"type":"json_schema","schema":{"type":"object","required":["action"],"properties":{"action":{"type":"object","required":["due"],"properties":{"due":{"const":"2026-12-15"},"task":{"type":"string","pattern":"(?i)send"}}}}}}},
	 {"id":"b","category":"scam","prompt":"From: x\nhi","check":{"type":"json_keys","keys":["scam"],"values":{"scam":"safe"}}}]}`), 0o600)
	cs, err := benchQuestions(f)
	if err != nil || len(cs) != 2 {
		t.Fatal(cs, err)
	}
	due, wrong := "2026-12-15", "2026-12-16"
	ok := &triage.Result{Answer: triage.Answer{Category: "action", Scam: "safe", Action: &triage.Action{Task: "Send NDA", Due: &due}}}
	for _, c := range cs {
		if err := c.Checks[0].Test(ok); err != nil {
			t.Error(err)
		}
	}
	bad := &triage.Result{Answer: triage.Answer{Scam: "phishing", Action: &triage.Action{Task: "Send NDA", Due: &wrong}}}
	for _, c := range cs {
		if c.Checks[0].Test(bad) == nil {
			t.Errorf("%s passed a wrong answer", c.Name)
		}
	}
	if cs[0].Checks[0].Test(&triage.Result{}) == nil {
		t.Error("a missing action passed")
	}
}
