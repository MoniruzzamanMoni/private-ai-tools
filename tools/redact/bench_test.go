package redact

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestBench(t *testing.T) {
	b := bench()
	if len(b.Tasks) != len(questions) {
		t.Fatal(len(b.Tasks))
	}
	for i, x := range b.Tasks {
		q := questions[i]
		if x.Kind == "" || len(answers) != len(questions) {
			t.Errorf("%s has no answer", q.name)
		}
		var got struct{ Items []Item }
		if err := json.Unmarshal([]byte(x.Gold), &got); err != nil {
			t.Fatal(err)
		}
		low := strings.ToLower(x.Gold)
		for _, w := range x.Has {
			if !strings.Contains(low, strings.ToLower(w)) {
				t.Errorf("%s: the right answer lacks %q", q.name, w)
			}
		}
		for _, w := range x.Not {
			if strings.Contains(low, strings.ToLower(w)) {
				t.Errorf("%s: the right answer has %q", q.name, w)
			}
		}
		if q.hide == nil && len(got.Items) > 0 || q.hide != nil && len(got.Items) == 0 {
			t.Errorf("%s: %v", q.name, got.Items)
		}
		for _, it := range got.Items {
			if !strings.Contains(q.text, it.Text) || labels[it.Type] == "" {
				t.Errorf("%s: %+v", q.name, it)
			}
		}
	}
	one, v1 := b.Text("redact", "Redact")
	_, v2 := bench().Text("redact", "Redact")
	if v1 != v2 || !strings.Contains(one, `"id": "private-redact.greeting-and-signature"`) {
		t.Error("the version isn't stable", v1, v2)
	}
	b.System += "."
	if _, v3 := b.Text("redact", "Redact"); v3 == v1 {
		t.Error("another prompt has the same version")
	}
}
