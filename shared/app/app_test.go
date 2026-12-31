package app

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/MoniruzzamanMoni/private-ai-tools/shared/ai"
)

func tool(i int) Tool {
	return Tool{ID: fmt.Sprintf("tool%d", i), Name: fmt.Sprintf("Tool %d", i), Phrase: "Does a thing", Protects: "it", Group: "Group",
		Web: fstest.MapFS{"page.html": {Data: []byte("<main>hello</main>")}, "card.html": {Data: []byte("<p>card</p>")}, "card.css": {}, "tool.css": {}, "tool.js": {}},
		Mount: func(h *Host) error {
			h.Handle("GET /model", func(w http.ResponseWriter, _ *http.Request) { Reply(w, h.Model().Name) })
			return nil
		}}
}

func setup(t *testing.T, n int) *Server {
	o := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"models":[{"name":"a:1b"},{"name":"b:1b"},{"name":"c:cloud"},{"name":"translategemma:4b"}]}`)
	}))
	t.Cleanup(o.Close)
	c, err := ai.New(o.URL)
	if err != nil {
		t.Fatal(err)
	}
	var list []Tool
	for i := range n {
		list = append(list, tool(i))
	}
	s, err := New(c, list, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func do(s *Server, method, path, body string, head ...string) (int, string) {
	r := httptest.NewRequest(method, "http://localhost:8090"+path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	for i := 0; i < len(head); i += 2 {
		if head[i] == "Host" {
			r.Host = head[i+1]
		} else {
			r.Header.Set(head[i], head[i+1])
		}
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w.Code, w.Body.String()
}

func TestOtherSitesAreRefused(t *testing.T) {
	s := setup(t, 1)
	for _, head := range [][]string{
		{"Host", "evil.example"}, {"Host", "localhost.evil.example:8090"}, {"Origin", "https://evil.example"},
		{"Origin", "http://localhost:3000"}, {"Origin", "null"}, {"Sec-Fetch-Site", "cross-site"},
	} {
		if c, _ := do(s, "GET", "/api/status", "", head...); c != http.StatusForbidden {
			t.Errorf("%v: %d", head, c)
		}
	}
	if c, _ := do(s, "GET", "/api/status", "", "Origin", "http://localhost:8090", "Sec-Fetch-Site", "same-origin"); c != 200 {
		t.Error("own page refused", c)
	}
}

func TestModelForAllOrOneTool(t *testing.T) {
	s := setup(t, 2)
	set := func(body string, want int) {
		t.Helper()
		if c, b := do(s, "POST", "/api/model", body); c != want {
			t.Errorf("%s: %d %s", body, c, b)
		}
	}
	is := func(tool, want string) {
		t.Helper()
		if _, b := do(s, "GET", "/"+tool+"/api/model", ""); !strings.Contains(b, want) {
			t.Errorf("%s uses %s, want %s", tool, b, want)
		}
	}
	set(`{"model":"a:1b"}`, 200)
	set(`{"model":"b:1b","tool":"tool1"}`, 200)
	is("tool0", "a:1b")
	is("tool1", "b:1b")
	set(`{"model":"","tool":"tool1"}`, 200)
	is("tool1", "a:1b")
	set(`{"model":"c:cloud"}`, 409)
	set(`{"model":"nope"}`, 409)
	if _, b := do(s, "GET", "/api/status", ""); strings.Contains(b, "c:cloud") || !strings.Contains(b, `"cloud_hidden":1`) {
		t.Error(b)
	}
}

// A model that can only translate is for the translator alone.
func TestTranslateOnlyModel(t *testing.T) {
	s := setup(t, 2)
	s.tools[1].Translates = true
	for tool, want := range map[string]bool{"": false, "tool0": false, "tool1": true} {
		if _, b := do(s, "GET", "/api/status?tool="+tool, ""); strings.Contains(b, "translategemma") != want {
			t.Errorf("%q sees it: %v", tool, !want)
		}
		code, _ := do(s, "POST", "/api/model", `{"model":"translategemma:4b","tool":"`+tool+`"}`)
		if (code == 200) != want {
			t.Errorf("%q can choose it: %d", tool, code)
		}
	}
}

func TestSearchAppearsWithManyTools(t *testing.T) {
	for n, want := range map[int]bool{ManyTools - 1: false, ManyTools: true} {
		c, b := do(setup(t, n), "GET", "/", "")
		if c != 200 || strings.Contains(b, `id="find"`) != want || strings.Count(b, `class="tile"`) != n {
			t.Errorf("%d tools: %d, search %v", n, c, !want)
		}
	}
}
