package translate

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Finding is something code noticed about a translation.
type Finding struct {
	Text string `json:"text"`
	Hard bool   `json:"hard"` // likely wrong; else only worth a look
}

var (
	reLink   = regexp.MustCompile(`(?i)\bhttps?://[^\s<>"।]+|\bwww\.[^\s<>"।]+|[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)*\.[A-Za-z]{2,}`)
	reNumber = regexp.MustCompile(`\d+(?:[.,:/'’\x{00A0}\x{202F}\x{066B}\x{066C}-]\d+)*`)
	reSpaced = regexp.MustCompile(`\d{1,3}(?: \d{3})+(?:[.,]\d+)?`)
	reDigits = regexp.MustCompile(`\d+`)
)

// zeros are the first digits of other scripts: Bangla ৪ is 4 too.
var zeros = []rune{'০', '०', '٠', '۰', '０'}

func plainDigits(s string) string {
	return strings.Map(func(r rune) rune {
		for _, z := range zeros {
			if r >= z && r < z+10 {
				return '0' + r - z
			}
		}
		return r
	}, s)
}

func digits(s string) string { return strings.Join(reDigits.FindAllString(s, -1), "") }

// numbers returns the numbers of a text as they stand, and a set of every
// number without its signs: 1,250.50 and 1.250,50 are the same amount.
func numbers(s string) (list []string, set map[string]bool) {
	s = plainDigits(reLink.ReplaceAllString(s, " "))
	list = reNumber.FindAllString(s, -1)
	set = map[string]bool{}
	for _, n := range append(append([]string{}, list...), reSpaced.FindAllString(s, -1)...) {
		set[digits(n)] = true
		for _, part := range reDigits.FindAllString(n, -1) {
			set[strings.TrimLeft(part, "0")] = true
			set[part] = true
		}
	}
	return list, set
}

// there says whether a number of one text is in the other one, also when a
// date has another order or a time counts to 24.
func there(n string, set map[string]bool) bool {
	if set[digits(n)] {
		return true
	}
	parts := reDigits.FindAllString(n, -1)
	if k := len(parts) - 1; k > 0 && parts[k] == "00" && set[strings.Join(parts[:k], "")] {
		return true // 12.00 became 12
	}
	if strings.Contains(n, ":") && len(parts) == 2 {
		h, _ := strconv.Atoi(parts[0])
		full := set[parts[1]] || parts[1] == "00"
		return full && (set[fmt.Sprint(h)] || set[fmt.Sprint(h+12)] || set[fmt.Sprint(h-12)])
	}
	if len(parts) == 3 || strings.ContainsAny(n, "/-") {
		for _, p := range parts {
			if !set[p] && !set[strings.TrimLeft(p, "0")] {
				return false
			}
		}
		return true
	}
	return false
}

// size makes texts comparable: one Chinese sign says as much as three letters.
func size(s string) int {
	n := 0
	for _, r := range s {
		switch {
		case unicode.In(r, unicode.Han):
			n += 3
		case unicode.In(r, unicode.Hiragana, unicode.Katakana, unicode.Hangul):
			n += 2
		case !unicode.IsMark(r) && !unicode.IsSpace(r):
			n++
		}
	}
	return n
}

// Compare looks for things that a translation must not change.
func Compare(old, new string, from, to *Language) []Finding {
	out := []Finding{}
	link := func(s string) string { return strings.TrimRight(s, ".,;:!?)") }
	for _, l := range reLink.FindAllString(old, -1) {
		if l = link(l); !strings.Contains(new, l) {
			out = append(out, Finding{"The link or address " + l + " is missing", true})
		}
	}
	listOld, setOld := numbers(old)
	listNew, setNew := numbers(new)
	seen := map[string]bool{}
	for _, n := range listOld {
		if seen[n] || there(n, setNew) {
			continue
		}
		seen[n] = true
		if v, err := strconv.Atoi(n); err == nil && v <= 12 {
			out = append(out, Finding{fmt.Sprintf("The number %s isn't there as a digit. It may be written as a word", n), false})
		} else {
			out = append(out, Finding{"The number " + n + " is missing", true})
		}
	}
	for _, n := range listNew {
		if v, err := strconv.Atoi(n); seen[n] || there(n, setOld) || err == nil && v <= 12 {
			continue
		}
		seen[n] = true
		out = append(out, Finding{"The number " + n + " isn't in your text", false})
	}
	if !spoken(new, to, from) {
		out = append(out, Finding{"This part doesn't look like " + to.Name, true})
	}
	if a, b := size(old), size(new); a > 40 && b*5 < a*2 {
		out = append(out, Finding{"The translation is much shorter than your text, so something may be missing", true})
	} else if b > a*3+60 {
		out = append(out, Finding{"The translation is much longer than your text, so something may be made up", true})
	}
	return out
}

const partSize = 900 // characters for one request; Bangla takes many tokens

var reGap = regexp.MustCompile(`\n\s*\n`)

// parts splits a text at empty lines and joins short paragraphs again. Joining
// the result gives back the same text.
func parts(text string) []string {
	var paras []string
	at := 0
	for _, m := range reGap.FindAllStringIndex(text, -1) {
		paras = append(paras, text[at:m[1]])
		at = m[1]
	}
	paras = append(paras, text[at:])
	var out []string
	for _, p := range paras {
		for utf8.RuneCountInString(p) > partSize {
			cut := cutAt(p)
			out = append(out, p[:cut])
			p = p[cut:]
		}
		if k := len(out) - 1; k >= 0 && utf8.RuneCountInString(out[k])+utf8.RuneCountInString(p) <= partSize {
			out[k] += p
		} else {
			out = append(out, p)
		}
	}
	return out
}

// cutAt finds the end of a sentence, a line or a word before partSize.
func cutAt(p string) int {
	end, n := 0, 0
	for i := range p {
		if n == partSize {
			end = i
			break
		}
		n++
	}
	sentence, word := 0, 0
	for _, stop := range []string{"\n", ". ", "! ", "? ", "। ", "؟ ", "۔ ", "。", "！", "？"} {
		if i := strings.LastIndex(p[:end], stop); i >= 0 {
			sentence = max(sentence, i+len(stop))
		}
	}
	if i := strings.LastIndex(p[:end], " "); i >= 0 {
		word = i + 1
	}
	switch {
	case sentence > end/4:
		return sentence
	case word > end/4:
		return word
	}
	return end
}
