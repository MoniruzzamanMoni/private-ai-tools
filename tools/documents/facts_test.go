package documents

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MoniruzzamanMoni/private-ai-tools/shared/ai"
)

// pretend is an Ollama that always gives the same reply, and remembers what it was asked.
func pretend(t *testing.T, reply string) (*ai.Model, *[]string) {
	t.Helper()
	var asked []string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/tags") {
			_, _ = w.Write([]byte(`{"models":[{"name":"m:1b","size":1}]}`))
			return
		}
		var in struct{ Messages []struct{ Content string } }
		_ = json.NewDecoder(r.Body).Decode(&in)
		asked = append(asked, in.Messages[1].Content)
		_ = json.NewEncoder(w).Encode(map[string]any{"message": map[string]string{"content": reply}, "done_reason": "stop"})
	}))
	t.Cleanup(s.Close)
	c, err := ai.New(s.URL)
	if err != nil {
		t.Fatal(err)
	}
	return &ai.Model{Client: c, Name: "m:1b"}, &asked
}

func TestFactsNeedTheirLine(t *testing.T) {
	d := &Document{Name: "2 files", Pages: []string{"The rent is 900 euros a month.\nEither party may end this contract with two months' notice.", "Valid until 4 May 2031."}, Files: []File{{"rent.pdf", 1}, {"passport.pdf", 1}}}
	m, asked := pretend(t, `{"facts":[
		{"line":"The rent is 900 euros a month.","kind":"money","name":"Rent:","value":"900 euros a month"},
		{"line":"The rent is 900 euros a month.","kind":"money","name":"Rent again","value":"900"},
		{"line":"Either party may end this contract with two months’ notice.","kind":"ending","name":"Notice","value":"60 days"},
		{"line":"Valid until 4 May 2031.","kind":"date","name":"Passport","value":"4 May 2031"},
		{"line":"The deposit is 2,000 euros.","kind":"money","name":"Deposit","value":"2,000 euros"},
		{"line":"Valid until 4 May 2031.","kind":"gossip","name":"x","value":"y"}]}`)
	facts, part, err := d.Facts(context.Background(), m, func(int, int) {})
	if err != nil || part || len(facts) != 3 {
		t.Fatalf("%v %v %+v", err, part, facts)
	}
	if facts[0].Name != "Rent" || facts[0].Value != "900 euros a month" {
		t.Errorf("%+v", facts[0])
	}
	// "60 days" isn't in the line, so the line itself is shown.
	if !strings.HasPrefix(facts[1].Value, "Either party may end") || facts[2].Quote.Page != 1 {
		t.Errorf("%+v", facts[1:])
	}
	if !strings.Contains((*asked)[0], "(rent.pdf, page 1)") || !strings.Contains((*asked)[0], "(passport.pdf, page 1)") {
		t.Error((*asked)[0])
	}
}

func TestLongDocumentIsReadInParts(t *testing.T) {
	d := &Document{Pages: []string{strings.Repeat(strings.Repeat("some words here. ", 40)+"\n\n", 120)}}
	m, asked := pretend(t, `{"facts":[]}`)
	facts, part, err := d.Facts(context.Background(), m, func(int, int) {})
	if err != nil || !part || len(facts) != 0 || len(*asked) != factParts {
		t.Error(err, part, len(*asked))
	}
}

func TestFileNamesHelpToFindTheRightFile(t *testing.T) {
	d := &Document{}
	for _, n := range []string{"rent", "passport", "phone"} {
		d.Pages = append(d.Pages, strings.Repeat("Ordinary words about "+n[:1]+" and other things.\n", 200)+"Valid until 2031.")
		d.Files = append(d.Files, File{n + ".pdf", 1})
	}
	count := func(list []passage) (n int) {
		for _, p := range list {
			if p.page == 1 {
				n++
			}
		}
		return n
	}
	all := d.passages()
	if sent := choose(all, "When does my passport end?"); len(sent) == len(all) || count(sent) != count(all) {
		t.Errorf("only %d of %d pieces of the passport", count(sent), count(all))
	}
}
