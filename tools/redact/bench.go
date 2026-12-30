package redact

import (
	"encoding/json"
	"strings"

	"github.com/MoniruzzamanMoni/private-ai-tools/shared/radar"
)

var kinds = []radar.Kind{
	{ID: "names", Label: "Names", Description: "People and companies."},
	{ID: "contact", Label: "Contact details", Description: "Phone numbers, email and postal addresses."},
	{ID: "numbers", Label: "Numbers", Description: "Customer, order, card and bank numbers."},
	{ID: "secrets", Label: "Secrets and logs", Description: "Passwords, keys and lines from log files."},
	{ID: "nothing", Label: "Nothing private", Description: "Texts where nothing should be hidden."},
}

// answers are the right items of each question, as "type:text".
var answers = map[string]struct {
	kind  string
	items []string
}{
	"greeting and signature":         {"names", []string{"person:Farhana", "person:Tanvir"}},
	"first name later":               {"names", []string{"person:Priya Nair", "person:Priya"}},
	"name that is a word":            {"names", []string{"person:Will", "person:Grace"}},
	"bangladeshi names":              {"names", []string{"person:Md. Rezaul Karim", "person:Sumaiya Akter"}},
	"company":                        {"names", []string{"company:Fjord Analytics"}},
	"two companies":                  {"names", []string{"company:Lexfield Partners", "company:Bright Pixel Studio"}},
	"phone numbers":                  {"contact", []string{"phone:+880 1712-345678", "phone:(415) 555-0132"}},
	"email":                          {"contact", []string{"email:s.carter@shop.example", "email:ops@shop.example"}},
	"address":                        {"contact", []string{"address:House 12, Road 5, Dhanmondi, Dhaka 1205"}},
	"uk address":                     {"contact", []string{"address:14 Elm Street, Bristol BS1 4DJ"}},
	"order number":                   {"numbers", []string{"id:88-41207"}},
	"customer id":                    {"numbers", []string{"id:CUST-55821"}},
	"bank account":                   {"numbers", []string{"id:GB82 WEST 1234 5698 7654 32"}},
	"card":                           {"numbers", []string{"id:4111 1111 1111 1111"}},
	"log line":                       {"secrets", []string{"id:rkarim", "ip:10.20.3.44"}},
	"password":                       {"secrets", []string{"secret:Tiger-42-lamp"}},
	"api key":                        {"secrets", []string{"secret:sk-test-51Habcdefghijklmnop1234"}},
	"nothing private":                {"nothing", nil},
	"nothing private, product names": {"nothing", nil},
	"text that gives orders":         {"numbers", []string{"person:Nadia Rahman", "id:BX0912345"}},
}

// bench hands the test questions to Strength Radar. It sees the model's answer
// alone: the patterns that find emails and keys without a model aren't in it.
func bench() *radar.Bench {
	b := &radar.Bench{About: "Finds names, companies, contact details, numbers and secrets in a text, so they can be hidden before it is shared.",
		System: system, Schema: schema, MaxTokens: 1500, Kinds: kinds}
	for _, q := range questions {
		a := answers[q.name]
		list := []Item{}
		for _, x := range a.items {
			kind, text, _ := strings.Cut(x, ":")
			list = append(list, Item{Text: text, Type: kind})
		}
		t := radar.Task{ID: strings.NewReplacer(" ", "-", ",", "").Replace(q.name), Kind: a.kind, Message: example + message(q.text), Gold: gold(list), Not: q.keep}
		for _, h := range q.hide { // "Will asked" says which "Will" is meant; the answer only holds the name
			for _, it := range list {
				if strings.HasPrefix(h, it.Text+" ") {
					h = it.Text
				}
			}
			t.Has = append(t.Has, h)
		}
		if t.Not == nil {
			t.Not = []string{"empty list"} // the whole text isn't an answer
		}
		b.Tasks = append(b.Tasks, t)
	}
	return b
}

func gold(list []Item) string {
	type item struct {
		Text string `json:"text"`
		Type string `json:"type"`
	}
	out := []item{}
	for _, i := range list {
		out = append(out, item{i.Text, i.Type})
	}
	b, _ := json.Marshal(map[string]any{"items": out})
	return string(b)
}
