package money

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/MoniruzzamanMoni/private-ai-tools/shared/ai"
)

func TestSort(t *testing.T) {
	line := regexp.MustCompile(`(?m)^(\d+)\. (.*)$`)
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			fmt.Fprint(w, `{"models":[{"name":"m","size":1}]}`)
			return
		}
		var in struct{ Messages []struct{ Content string } }
		_ = json.NewDecoder(r.Body).Decode(&in)
		calls++
		var out []string
		for _, g := range line.FindAllStringSubmatch(in.Messages[len(in.Messages)-1].Content, -1) {
			group := "Travel"
			if strings.Contains(g[2], "odd") {
				group = "Holidays" // not in the list
			}
			out = append(out, fmt.Sprintf(`{"number":%s,"group":"%s"}`, g[1], group))
		}
		b, _ := json.Marshal(map[string]any{"message": map[string]string{"content": `{"payees":[` + strings.Join(out, ",") + `]}`}, "done_reason": "stop"})
		_, _ = w.Write(b)
	}))
	defer srv.Close()
	c, err := ai.New(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	payees := make([]string, batch+3)
	for i := range payees {
		payees[i] = fmt.Sprintf("Metro %c", 'A'+i)
	}
	payees[batch] = "odd one"
	got, err := Sort(context.Background(), &ai.Model{Client: c, Name: "m"}, payees, func(int, int) {})
	if err != nil {
		t.Fatal(err)
	}
	for i, g := range got {
		if want := map[bool]string{true: "Other", false: "Travel"}[i == batch]; g != want {
			t.Errorf("%s: %s, want %s", payees[i], g, want)
		}
	}
	if calls != 2 {
		t.Errorf("%d requests", calls)
	}
}
