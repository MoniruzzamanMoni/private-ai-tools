package documents

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MoniruzzamanMoni/private-ai-tools/shared/ai"
)

func model(t *testing.T, replies ...string) (*ai.Model, *[]string) {
	var sent []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/tags" {
			fmt.Fprint(w, `{"models":[{"name":"m","size":1}]}`)
			return
		}
		var b struct{ Messages []struct{ Content string } }
		_ = json.NewDecoder(r.Body).Decode(&b)
		sent = append(sent, b.Messages[len(b.Messages)-1].Content)
		_ = json.NewEncoder(w).Encode(map[string]any{"message": map[string]string{"content": replies[min(len(sent), len(replies))-1]}, "done_reason": "stop"})
	}))
	t.Cleanup(srv.Close)
	c, err := ai.New(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	return &ai.Model{Client: c, Name: "m"}, &sent
}

func TestQuoteMustBeInTheDocument(t *testing.T) {
	d := sample("contract")
	q, ok := d.locate("Either party may end this contract with two months’ notice in writing,\nto the end of a month")
	if !ok || q.Page != 1 || string([]rune(d.Pages[1])[q.From:q.To]) != "either party may end this contract with two months' notice in writing, to the end of a month." {
		t.Errorf("%+v %v", q, ok)
	}
	for _, bad := range []string{"either party may end this contract with three months' notice", "gross monthly salary is BDT 18,500", "monthly salary is BDT 185", "", "the"} {
		if q, ok := d.locate(bad); ok {
			t.Errorf("%q accepted as %q", bad, q.Text)
		}
	}
}

func TestNoAnswerWithoutProof(t *testing.T) {
	d := sample("contract")
	m, sent := model(t, `{"found":true,"answer":"Three months.","quotes":["The notice period is three months."]}`)
	a, err := d.Ask(context.Background(), m, "What is my notice period?")
	if err != nil || a.Found || len(*sent) != 2 || !strings.Contains((*sent)[1], "word for word") {
		t.Errorf("%+v %v after %d requests", a, err, len(*sent))
	}
	m, _ = model(t, `{"found":true,"answer":"Two months, so 60 days.","quotes":["either party may end this contract with two months' notice in writing"]}`)
	if a, err = d.Ask(context.Background(), m, "What is my notice period?"); err != nil || !a.Found || len(a.Quotes) != 1 || len(a.Numbers) != 1 || a.Numbers[0] != "60" {
		t.Errorf("%+v %v", a, err)
	}
}

func TestLongDocumentSendsTheRightPart(t *testing.T) {
	d := &Document{Name: "long"}
	for i := 0; i < 120; i++ {
		d.Pages = append(d.Pages, strings.Repeat(fmt.Sprintf("Section %d talks about shipping, invoices and storage of goods. ", i), 12))
	}
	d.Pages[77] += "\nThe tenant may terminate the lease with ninety days of notice."
	m, sent := model(t, `{"words":["terminate","lease","notice"]}`, `{"found":true,"answer":"Ninety days.","quotes":["The tenant may terminate the lease with ninety days of notice."]}`)
	a, err := d.Ask(context.Background(), m, "How can I quit my flat?")
	if err != nil || !a.Found || !a.Part || a.Quotes[0].Page != 77 {
		t.Fatalf("%+v %v", a, err)
	}
	if s := (*sent)[1]; !strings.Contains(s, "ninety days") || len(s) > sendSize+3000 {
		t.Errorf("sent %d characters", len(s))
	}
}

func TestEveryQuestionHasItsLine(t *testing.T) {
	for _, q := range questions {
		if q.line == "" {
			continue
		}
		d := &Document{Pages: []string{orders}}
		if q.doc != "orders" {
			d = sample(q.doc)
		}
		if !strings.Contains(strings.Join(d.Pages, "\n"), q.line) {
			t.Errorf("%s: %q isn't in the document", q.ask, q.line)
		}
	}
}

func TestWord(t *testing.T) {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	f, _ := z.Create("word/document.xml")
	f.Write([]byte(`<w:document xmlns:w="x"><w:body><w:p><w:r><w:t>Net pay &amp; tax</w:t></w:r></w:p><w:p><w:r><w:instrText>HIDDEN</w:instrText><w:t>Second</w:t></w:r></w:p></w:body></w:document>`))
	z.Close()
	if s, err := readWord(b.Bytes()); err != nil || s != "Net pay & tax\nSecond" {
		t.Errorf("%q %v", s, err)
	}
	if _, err := readWord([]byte("%PDF")); err == nil {
		t.Error("accepted a PDF as Word")
	}
}
