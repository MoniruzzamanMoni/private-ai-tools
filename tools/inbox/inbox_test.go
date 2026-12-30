package inbox

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/MoniruzzamanMoni/private-ai-tools/shared/ai"
	"github.com/MoniruzzamanMoni/private-ai-tools/shared/app"
)

func setup(t *testing.T, h http.HandlerFunc) *httptest.Server {
	ollama := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/tags" {
			_, _ = io.WriteString(w, `{"models":[{"name":"m","size":1}]}`)
			return
		}
		h(w, r)
	}))
	t.Cleanup(ollama.Close)
	c, err := ai.New(ollama.URL)
	if err != nil {
		t.Fatal(err)
	}
	a, err := app.New(c, []app.Tool{Tool()}, t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(a)
	t.Cleanup(srv.Close)
	if c := post(t, srv.URL+"/api/model", `{"model":"m"}`); c != 200 {
		t.Fatal("model not accepted", c)
	}
	return srv
}

func post(t *testing.T, url, body string) int {
	r, err := http.Post(url, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	return r.StatusCode
}

type view struct {
	Running bool
	Problem string
	Run     []string
	Emails  []struct{ Result *struct{ Category string } }
}

func state(t *testing.T, url string) (v view, sorted int) {
	r, err := http.Get(url + "/inbox/api/demo/state")
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	_ = json.NewDecoder(r.Body).Decode(&v)
	for _, e := range v.Emails {
		if e.Result != nil {
			sorted++
		}
	}
	return
}

func wait(t *testing.T, url string) (view, int) {
	for i := 0; i < 500; i++ {
		if v, n := state(t, url); !v.Running {
			return v, n
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("never finished")
	return view{}, 0
}

func good(w http.ResponseWriter, _ *http.Request) {
	_, _ = io.WriteString(w, `{"message":{"content":"{\"category\":\"fyi\",\"action\":null,\"scam\":\"safe\",\"reason\":\"x\"}"},"done_reason":"stop"}`)
}

func TestSortSaveAndReset(t *testing.T) {
	u := setup(t, good).URL
	if c := post(t, u+"/inbox/api/demo/restore", `{"live":6}`); c != http.StatusConflict {
		t.Errorf("restored a run that doesn't exist: %d", c)
	}
	if c := post(t, u+"/inbox/api/demo/sort", `{}`); c != 200 {
		t.Fatal(c)
	}
	if v, n := wait(t, u); n != 26 || v.Problem != "" || len(v.Run) != 26 {
		t.Fatalf("%d sorted, problem %q", n, v.Problem)
	}
	if c := post(t, u+"/inbox/api/demo/sort", `{}`); c != http.StatusConflict {
		t.Errorf("sorted again: %d", c)
	}
	post(t, u+"/inbox/api/demo/save", `{}`)
	post(t, u+"/inbox/api/demo/restore", `{"live":6}`)
	if v, n := state(t, u); n != 20 || v.Emails[0].Result != nil || v.Emails[25].Result == nil {
		t.Errorf("%d sorted after reset", n)
	}
	post(t, u+"/inbox/api/demo/reset", `{}`)
	if v, n := state(t, u); n != 0 || len(v.Emails) != 26 || len(v.Run) != 0 {
		t.Errorf("%d sorted, %d emails after a full reset", n, len(v.Emails))
	}
	post(t, u+"/inbox/api/demo/sort", `{}`)
	if _, n := wait(t, u); n != 26 {
		t.Errorf("%d sorted the second time", n)
	}
}

func TestMissingModelStopsWithReason(t *testing.T) {
	u := setup(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(404)
		_, _ = io.WriteString(w, `{"error":"model 'm' not found"}`)
	}).URL
	post(t, u+"/inbox/api/demo/sort", `{}`)
	if v, n := wait(t, u); n != 0 || !strings.Contains(v.Problem, "not found") {
		t.Errorf("%d sorted, problem %q", n, v.Problem)
	}
}

func TestStopWhileSorting(t *testing.T) {
	u := setup(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.ReadAll(r.Body)
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	}).URL
	post(t, u+"/inbox/api/demo/sort", `{}`)
	start := time.Now()
	post(t, u+"/inbox/api/demo/stop", `{}`)
	if v, n := state(t, u); v.Running || n != 0 || time.Since(start) > 2*time.Second {
		t.Errorf("still running: %v, %d sorted", v.Running, n)
	}
}

func TestOwnMailIsApartAndCanBeDeleted(t *testing.T) {
	u := setup(t, good).URL
	eml, _ := os.ReadFile("demo/mail/24-invoice.eml")
	var b bytes.Buffer
	mw := multipart.NewWriter(&b)
	p, _ := mw.CreateFormFile("files", "a.eml")
	p.Write(eml)
	mw.Close()
	r, err := http.Post(u+"/inbox/api/mine/import", mw.FormDataContentType(), &b)
	if err != nil {
		t.Fatal(err)
	}
	if r.Body.Close(); r.StatusCode != 200 {
		t.Fatal(r.Status)
	}
	count := func(box string) int {
		r, err := http.Get(u + "/inbox/api/" + box + "/state")
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		var v view
		_ = json.NewDecoder(r.Body).Decode(&v)
		return len(v.Emails)
	}
	if count("mine") != 1 || count("demo") != 26 {
		t.Errorf("mine %d, demo %d", count("mine"), count("demo"))
	}
	post(t, u+"/inbox/api/mine/delete", `{}`)
	if count("mine") != 0 || count("demo") != 26 {
		t.Errorf("after deleting: mine %d, demo %d", count("mine"), count("demo"))
	}
}
