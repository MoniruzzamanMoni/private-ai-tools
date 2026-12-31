package translate

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/MoniruzzamanMoni/private-ai-tools/shared/ai"
)

func TestDetect(t *testing.T) {
	for _, q := range questions {
		if got := Detect(q.text); got != q.from {
			t.Errorf("%q: %q, want %q", q.text, got, q.from)
		}
	}
	for text, want := range map[string]string{
		"আমার laptop টা slow হয়ে গেছে, please একটু দেখবেন।": "bn",
		"Apni kemon achen? Ami bhalo achi.":                                   "bn-Latn",
		"کیا آپ مجھے یہ فارم بھیج سکتے ہیں؟":                                  "ur",
		"明日の会議は3時からです。":                                                       "ja",
		"请在周五之前付款。":                                                           "zh",
		"내일 회의는 3시입니다.":                                                       "ko",
		"कृपया यह फॉर्म भरें।":                                                "hi",
		"Пожалуйста, оплатите счёт.":                                          "ru",
		"Su contrato termina el 3 de marzo y no se renueva.":                  "es",
		"O seu contrato termina em março e não será renovado.":                "pt",
		"Il suo contratto non è valido per questa casa.":                      "it",
		"Kontrak anda akan berakhir dan tidak bisa diperpanjang untuk saya.":  "id",
		"Bu fatura için ödeme yapmak lütfen çok önemli değil.":                "tr",
		"Proszę przesłać formularz do nas, nie jest to możliwe przez telefon": "pl",
		"4471": "", "Priya Nair": "",
	} {
		if got := Detect(text); got != want {
			t.Errorf("%q: %q, want %q", text, got, want)
		}
	}
}

func TestCompare(t *testing.T) {
	for _, c := range []struct{ from, to, old, new, want string }{
		{"en", "bn", "You pay 1,250.50 euros on 14 January at 3:30 pm.", "আপনি ১৪ জানুয়ারি বিকেল ৩:৩০-এ ১,২৫০.৫০ ইউরো দেবেন।", ""},
		{"en", "de", "You pay 1,250.50 euros on 14 January at 3:30 pm.", "Sie zahlen am 14. Januar um 15:30 Uhr 1.250,50 Euro.", ""},
		{"en", "fr", "The price is 12,500 euros. It ends on 01/14/2027.", "Le prix est de 12 500 euros. Il se termine le 14/01/2027.", ""},
		{"en", "bn", "See https://a.example/x7 or mail a@b.example.", "https://a.example/x7 দেখুন বা a@b.example ঠিকানায় মেইল করুন।", ""},
		{"en", "bn", "See https://a.example/x7 now please.", "এখন https://a.example/x8 দেখুন।", "! The link or address https://a.example/x7 is missing\n"},
		{"en", "bn", "The code is 4471.", "কোডটি ৪৪৭৭।", "! The number 4471 is missing\nThe number 4477 isn't in your text\n"},
		{"bn", "en", "আমি ৩ দিন ছিলাম।", "I was there for three days.", "The number 3 isn't there as a digit. It may be written as a word\n"},
		{"en", "bn", "The office is closed on Sunday.", "The office is closed on Sunday.", "! This part doesn't look like Bangla\n"},
		{"de", "en", "Der Vertrag ist nicht mehr gültig.", "Der Vertrag ist nicht mehr gültig.", "! This part doesn't look like English\n"},
		{"en", "nl", "Please read this long letter about your contract, your salary and your holidays with care.", "Lees dit.", "! The translation is much shorter than your text, so something may be missing\n"},
	} {
		got := ""
		for _, f := range Compare(c.old, c.new, language(c.from), language(c.to)) {
			if f.Hard {
				got += "! "
			}
			got += f.Text + "\n"
		}
		if got != c.want {
			t.Errorf("%s\n%s\ngot:  %swant: %s", c.old, c.new, got, c.want)
		}
	}
}

func TestParts(t *testing.T) {
	text := strings.Repeat("এটি একটি বাক্য। ", 200) + "\n\nShort.\n\n" + strings.Repeat("x", 2000) + "\n \nEnd."
	list := parts(text)
	if strings.Join(list, "") != text {
		t.Error("the parts don't add up to the text")
	}
	for _, p := range list {
		if n := utf8.RuneCountInString(p); n > partSize || !utf8.ValidString(p) {
			t.Errorf("a part has %d characters", n)
		}
	}
}

// pretend is an Ollama that answers with say(prompt, try).
func pretend(t *testing.T, say func(body string, plain bool) string) *ai.Client {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			fmt.Fprint(w, `{"models":[{"name":"m","size":1},{"name":"translategemma:4b","size":1}]}`)
			return
		}
		var in struct {
			Messages []struct{ Role, Content string }
			Format   json.RawMessage
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		var body strings.Builder
		for _, m := range in.Messages {
			body.WriteString(m.Role + ": " + m.Content + "\n")
		}
		b, _ := json.Marshal(map[string]any{"message": map[string]string{"content": say(body.String(), in.Format == nil)}, "done_reason": "stop"})
		_, _ = w.Write(b)
	}))
	t.Cleanup(srv.Close)
	c, err := ai.New(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestTranslate(t *testing.T) {
	calls := 0
	c := pretend(t, func(body string, plain bool) string {
		calls++
		if plain {
			t.Error("an ordinary model gets a schema")
		}
		if !strings.Contains(body, "can't be used") {
			return `{"translation":"কোডটি ৪৪৭৭।"}` // wrong at first
		}
		return `{"translation":"কোডটি ৪৪৭১।"}`
	})
	text, bad, err := Translate(context.Background(), &ai.Model{Client: c, Name: "m"}, "\n The code is 4471. \n", language("en"), language("bn"), func(int, int, string) {})
	if err != nil || text != "\n কোডটি ৪৪৭১। \n" || len(bad) != 0 || calls != 2 {
		t.Errorf("%q %v %v, %d calls", text, bad, err, calls)
	}
}

// TranslateGemma gets one message of its own form, and never a second one.
func TestTranslateGemma(t *testing.T) {
	calls := 0
	c := pretend(t, func(body string, plain bool) string {
		calls++
		if !plain || !strings.HasPrefix(body, "user: You are a professional English (en) to Bengali (bn) translator.") || !strings.HasSuffix(body, "into Bengali:\n\n\nThe code is 4471.\n") {
			t.Errorf("wrong message: %s", body)
		}
		return "কোডটি ৪৪৭৭।"
	})
	text, bad, err := Translate(context.Background(), &ai.Model{Client: c, Name: "translategemma:4b"}, "The code is 4471.", language("en"), language("bn"), func(int, int, string) {})
	if err != nil || text != "কোডটি ৪৪৭৭।" || len(bad) != 2 || calls != 1 {
		t.Errorf("%q %v %v, %d calls", text, bad, err, calls)
	}
}
