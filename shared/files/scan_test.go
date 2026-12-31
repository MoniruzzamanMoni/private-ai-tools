package files

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MoniruzzamanMoni/private-ai-tools/shared/ai"
)

func TestScan(t *testing.T) {
	sent := 0
	lines := []string{"Net pay  1,200", "  ", "Bye"}
	for range 40 {
		lines = append(lines, "again")
	}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Model    string
			Messages []struct{ Images [][]byte }
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		switch {
		case strings.HasSuffix(r.URL.Path, "/tags"):
			_, _ = w.Write([]byte(`{"models":[{"name":"blind:1b","size":9},{"name":"see:4b","size":5},{"name":"see:8b","size":8},{"name":"see:70b","size":40000000000},{"name":"x:cloud","size":0}]}`))
		case strings.HasSuffix(r.URL.Path, "/show"):
			caps := `["completion"]`
			if strings.HasPrefix(in.Model, "see") {
				caps = `["completion","vision"]`
			}
			_, _ = w.Write([]byte(`{"capabilities":` + caps + `}`))
		default:
			if len(in.Messages) > 1 && len(in.Messages[1].Images) == 1 {
				sent = len(in.Messages[1].Images[0])
			}
			b, _ := json.Marshal(map[string]any{"lines": lines})
			_ = json.NewEncoder(w).Encode(map[string]any{"message": map[string]string{"content": string(b)}, "done_reason": "stop"})
		}
	}))
	defer s.Close()
	c, err := ai.New(s.URL)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for prefer, want := range map[string]string{"blind:1b": "see:8b", "see:4b": "see:4b", "": "see:8b", "x:cloud": "see:8b"} {
		if got, err := c.Reader(ctx, prefer); err != nil || got != want {
			t.Errorf("for %q: %s %v", prefer, got, err)
		}
	}
	text, err := Scan(ctx, &ai.Model{Client: c, Name: "see:4b"}, []byte("a picture"))
	if err != nil || sent != 9 || !strings.HasPrefix(text, "Net pay  1,200\n\nBye\nagain") || strings.Count(text, "again") != 5 {
		t.Errorf("%q %v %d", text, err, sent)
	}
}
