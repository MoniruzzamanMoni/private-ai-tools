package redact

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// The private list must find a value however it is written: in capitals, with
// other spaces or dashes, with or without accents, or across a line end. So
// texts are compared word by word, in a plain form of each word.

type word struct {
	plain string
	span
}

var plainLetters = func() map[rune]string {
	m := map[rune]string{'ß': "ss", 'æ': "ae", 'œ': "oe", 'þ': "th"}
	for to, from := range map[string]string{"a": "àáâãäåāăąǎạảấầẩẫậắằẳẵặ", "c": "çćĉċč", "d": "ðďđ", "e": "èéêëēĕėęěẹẻẽếềểễệ", "g": "ĝğġģ", "h": "ĥħ", "i": "ìíîïĩīĭįıỉịǐ",
		"j": "ĵ", "k": "ķ", "l": "ĺļľŀł", "n": "ñńņňŋ", "o": "òóôõöøōŏőǒọỏốồổỗộớờởỡợơ", "r": "ŕŗř", "s": "śŝşšș", "t": "ţťŧț", "u": "ùúûüũūŭůűųǔụủứừửữựư", "w": "ŵẁẃẅ", "y": "ýÿŷỳỵỷỹ", "z": "źżž"} {
		for _, r := range from {
			m[r] = to
		}
	}
	return m
}()

// The first digit of scripts that have their own.
var zeros = []rune{'٠', '۰', '०', '০'}

// plain gives the simple form of a letter or digit. ok is false for a sign
// between words, and an empty form means the character can't be seen.
func plain(r rune) (form string, ok bool) {
	if r >= 0xFF01 && r <= 0xFF5E { // wide letters
		r -= 0xFEE0
	}
	switch {
	case r < utf8.RuneSelf:
		if r >= 'A' && r <= 'Z' {
			r += 'a' - 'A'
		}
		return string(r), r >= 'a' && r <= 'z' || r >= '0' && r <= '9'
	case r == 0xAD || r >= 0x200B && r <= 0x200F || r == 0x2060 || r == 0xFEFF || r >= 0x300 && r <= 0x36F:
		return "", true
	}
	for _, z := range zeros {
		if r >= z && r <= z+9 {
			return string('0' + r - z), true
		}
	}
	r = unicode.ToLower(r)
	if s := plainLetters[r]; s != "" {
		return s, true
	}
	return string(r), unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r)
}

// words cuts a text into words. In scripts without spaces every sign is one.
func words(text string) []word {
	var out []word
	in := false
	for i, r := range text {
		form, ok := plain(r)
		end := i + utf8.RuneLen(r)
		if r == utf8.RuneError {
			end = i + 1
		}
		switch {
		case !ok:
			in = false
		case form == "":
			if in {
				out[len(out)-1].to = end
			}
		case in && !noSpaces(r):
			out[len(out)-1].plain += form
			out[len(out)-1].to = end
		default:
			out = append(out, word{form, span{i, end}})
			in = !noSpaces(r)
		}
	}
	return out
}

func noSpaces(r rune) bool {
	return r > 0xE00 && unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Thai, unicode.Lao, unicode.Khmer, unicode.Myanmar)
}

// near reports whether two words can belong to the same value: only a few
// signs, spaces and at most one line end between them.
func near(gap string) bool {
	signs, lines := 0, 0
	for _, r := range gap {
		if r == '\n' {
			lines++
		} else if !unicode.IsSpace(r) {
			signs++
		}
	}
	return signs <= 3 && lines <= 1 && len(gap) <= 60
}

// value is something to look for.
type value struct {
	words []string
	all   string // the words without anything between them
	phone string // the digits of a phone number
}

func newValue(text, typ string) value {
	var v value
	for _, w := range words(text) {
		v.words = append(v.words, w.plain)
		v.all += w.plain
	}
	if d := digits(v.all); typ == "phone" && len(d) >= 9 {
		v.phone = d
	}
	return v
}

// samePhone compares numbers with and without the country code and the first
// zero: +44 (0)20 7946 0958, 0044 2079460958 and 020 7946 0958 are the same.
func samePhone(a, b string) bool {
	a, b = strings.TrimLeft(a, "0"), strings.TrimLeft(b, "0")
	n := 0
	for n < len(a) && n < len(b) && a[len(a)-1-n] == b[len(b)-1-n] {
		n++
	}
	a, b = a[:len(a)-n], b[:len(b)-n]
	if len(a) < len(b) {
		a, b = b, a
	}
	code := len(a) <= 3 || len(a) == 4 && a[3] == '0'
	return n >= 9 && (b == "" && code || a == b+"0")
}

func (v value) in(text string, list []word) []span {
	var out []span
	size := utf8.RuneCountInString(v.all)
	for i := 0; i < len(list); i++ {
		if to := v.at(text, list, i, size); to >= 0 {
			s := span{list[i].from, list[to].to}
			for v.phone != "" && s.from > 0 && strings.ContainsRune("+(", rune(text[s.from-1])) {
				s.from--
			}
			out = append(out, s)
			i = to
		}
	}
	return out
}

// at returns the last word of the value that starts at word i, or -1.
func (v value) at(text string, list []word, i, size int) int {
	got := ""
	for j := i; j < len(list); j++ {
		if j > i && !near(text[list[j-1].to:list[j].from]) {
			return -1
		}
		got += list[j].plain
		if v.phone != "" {
			if len(got) > 15 || digits(got) != got {
				return -1
			}
			if samePhone(got, v.phone) {
				return j
			}
			continue
		}
		if !strings.HasPrefix(v.all, got) {
			return -1
		}
		// A short value must have the same words: 1405 isn't 14:05.
		if size < 6 && (j-i >= len(v.words) || list[j].plain != v.words[j-i]) {
			return -1
		}
		if got == v.all {
			return j
		}
	}
	return -1
}
