package ai

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOnlyThisComputer(t *testing.T) {
	for _, a := range []string{"http://localhost:11434", "127.0.0.1", "http://[::1]:11434", "127.0.0.1:9999"} {
		if _, err := New(a); err != nil {
			t.Errorf("%s: %v", a, err)
		}
	}
	for _, a := range []string{"https://ollama.com", "http://192.168.0.20:11434", "http://localhost.evil.example", "http://127.0.0.1.evil.example", "http://localhost@evil.example", "ftp://localhost", "0.0.0.0"} {
		if _, err := New(a); err == nil {
			t.Errorf("%s was accepted", a)
		}
	}
}

func fake(t *testing.T, chat http.HandlerFunc) *Client {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/tags" {
			_, _ = io.WriteString(w, `{"models":[{"name":"m:3b","size":1},{"name":"big:cloud","size":1},{"name":"mine:latest","size":1,"remote_host":"https://ollama.com:443","remote_model":"big"}]}`)
			return
		}
		chat(w, r)
	}))
	t.Cleanup(srv.Close)
	c, err := New(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func say(w io.Writer, s string) {
	_ = json.NewEncoder(w).Encode(map[string]any{"message": map[string]string{"content": s}, "done_reason": "stop"})
}

func TestCloudModelsAreRefused(t *testing.T) {
	c := fake(t, func(http.ResponseWriter, *http.Request) { t.Error("text was sent to a cloud model") })
	for _, name := range []string{"big:cloud", "mine:latest", "mine", "gpt-oss:120b-cloud"} {
		m := &Model{Client: c, Name: name}
		if _, err := m.Ask(context.Background(), Request{Schema: "{}", Check: func([]byte) error { return nil }}); !errors.Is(err, ErrCloud) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestRedirectIsNotFollowed(t *testing.T) {
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("followed the redirect") }))
	defer other.Close()
	c := fake(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL, http.StatusTemporaryRedirect)
	})
	if _, err := (&Model{Client: c, Name: "m:3b"}).Ask(context.Background(), Request{Schema: "{}", Check: func([]byte) error { return nil }}); err == nil {
		t.Error("no error")
	}
}

func TestSecondTryHearsWhatWasWrong(t *testing.T) {
	n, second := 0, ""
	c := fake(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if n++; n == 1 {
			say(w, "no idea")
			return
		}
		second = string(b)
		say(w, "```json\n{\"a\":1}\n```")
	})
	got := ""
	if _, err := (&Model{Client: c, Name: "m:3b"}).Ask(context.Background(), Request{Schema: "{}", Check: func(b []byte) error { got = string(b); return nil }}); err != nil {
		t.Fatal(err)
	}
	if n != 2 || got != `{"a":1}` || !strings.Contains(second, "wasn't exactly one JSON object") {
		t.Errorf("%d tries, %q", n, got)
	}
	n = 0
	c = fake(t, func(w http.ResponseWriter, _ *http.Request) { n++; say(w, "{}") })
	if _, err := (&Model{Client: c, Name: "m:3b"}).Ask(context.Background(), Request{Schema: "{}", Check: func([]byte) error { return errors.New("no") }}); !errors.Is(err, ErrUnreadable) || n != 2 {
		t.Errorf("%v after %d tries", err, n)
	}
}
