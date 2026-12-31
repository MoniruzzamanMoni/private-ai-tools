package redact

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Piece is a stretch of the cleaned text: plain text, or a hidden detail.
type Piece struct {
	Text  string `json:"text"`            // what the cloud AI will see
	Value string `json:"value,omitempty"` // the real value behind a placeholder
	Item  string `json:"item,omitempty"`  // the item it belongs to
	Type  string `json:"type,omitempty"`
	Fixed bool   `json:"fixed,omitempty"` // from the private list: it can't be shown
	Swap  bool   `json:"swap,omitempty"`  // Text is other words, not a placeholder
}

var rePlaceholder = regexp.MustCompile(`\[?\b(PERSON|COMPANY|EMAIL|PHONE|ADDRESS|ID|IP|SECRET|PRIVATE)_(\d+)\b\]?`)

// Hide replaces every item, everywhere in the text, with a placeholder such as
// [PERSON_1]. The same value always gets the same one. It also returns what
// each placeholder stands for.
func Hide(text string, items []Item) ([]Piece, map[string]string) {
	type target struct {
		value, item, typ, mark string
		swap                   bool
		at                     []span
	}
	var targets []target
	real := map[string]string{}
	// Numbers already used in the text would be mixed up on the way back.
	count := map[string]int{}
	for _, m := range rePlaceholder.FindAllStringSubmatch(text, -1) {
		n := 0
		fmt.Sscan(m[2], &n)
		count[m[1]] = max(count[m[1]], min(n, 9999))
	}
	known, shared := map[string]bool{}, map[string]string{}
	for _, it := range items {
		if it.Text == "" || known[it.Text] && it.at == nil {
			continue
		}
		label, ok := labels[it.Type]
		if !ok {
			it.Type, label = "other", labels["other"]
		}
		known[it.Text] = true
		if as := strings.Join(strings.Fields(it.As), " "); as != "" && !rePlaceholder.MatchString(as) {
			targets = append(targets, target{value: it.Text, item: it.Text, typ: it.Type, mark: as, swap: true})
			continue
		}
		mark := shared[it.Same]
		if it.Same == "" || mark == "" {
			count[label]++
			mark = fmt.Sprintf("[%s_%d]", label, count[label])
			shared[it.Same] = mark
			real[mark] = it.Text
		}
		targets = append(targets, target{value: it.Text, item: it.Text, typ: it.Type, mark: mark, at: it.at})
	}
	// "Priya" on its own is hidden like "Priya Nair", unless two people share the name.
	owner := map[string][]target{}
	for _, t := range targets {
		words := strings.Fields(t.value)
		if t.typ != "person" || len(words) < 2 || t.at != nil || t.swap { // the list looks for its own first names
			continue
		}
		short := map[string]bool{}
		for _, w := range []string{words[0], words[len(words)-1]} {
			w = strings.Trim(w, ".,")
			first, _ := utf8.DecodeRuneInString(w)
			letters := strings.IndexFunc(w, func(r rune) bool { return !unicode.IsLetter(r) }) < 0
			if utf8.RuneCountInString(w) > 1 && unicode.IsUpper(first) && letters && !known[w] && !short[w] {
				short[w] = true
				owner[w] = append(owner[w], t)
			}
		}
	}
	for w, list := range owner {
		t := list[0]
		if len(list) > 1 { // shared: hide it, under a placeholder of its own
			if len(places(text, w)) == 0 {
				continue
			}
			count["PERSON"]++
			t.mark = fmt.Sprintf("[PERSON_%d]", count["PERSON"])
		}
		targets = append(targets, target{value: w, item: t.item, typ: "person", mark: t.mark})
		if len(list) > 1 {
			real[t.mark] = w
		}
	}

	// Longest first, so "Priya Nair" wins over "Priya".
	sort.SliceStable(targets, func(i, j int) bool { return len(targets[i].value) > len(targets[j].value) })
	type hit struct {
		span
		target
	}
	var hits []hit
	var taken []span
	for _, t := range targets {
		where := t.at
		if where == nil {
			where = places(text, t.value)
		}
		for _, s := range where {
			for _, rest := range s.without(taken) {
				v := strings.TrimFunc(text[rest.from:rest.to], func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r) })
				x := t
				if rest != s { // partly hidden by a longer detail: hide what is left of it
					if v == "" {
						continue
					}
					rest.from += strings.Index(text[rest.from:rest.to], v)
					rest.to = rest.from + len(v)
					count[labels[t.typ]]++
					x.mark = fmt.Sprintf("[%s_%d]", labels[t.typ], count[labels[t.typ]])
					x.value, x.swap, real[x.mark] = v, false, v
				}
				taken = append(taken, rest)
				hits = append(hits, hit{rest, x})
			}
		}
	}
	sort.Slice(hits, func(i, j int) bool { return hits[i].from < hits[j].from })
	out := []Piece{}
	at := 0
	for _, x := range hits {
		if x.from > at {
			out = append(out, Piece{Text: text[at:x.from]})
		}
		out = append(out, Piece{Text: x.mark, Value: x.value, Item: x.item, Type: x.typ, Fixed: x.at != nil, Swap: x.swap})
		at = x.to
	}
	if at < len(text) {
		out = append(out, Piece{Text: text[at:]})
	}
	return out, real
}

// Restore puts the real values back into an answer. It accepts placeholders
// without brackets too, and lists the ones it doesn't know.
func Restore(text string, real map[string]string) (pieces []Piece, unknown []string) {
	pieces, unknown = []Piece{}, []string{}
	at := 0
	for _, m := range rePlaceholder.FindAllStringSubmatchIndex(text, -1) {
		mark := "[" + text[m[2]:m[3]] + "_" + text[m[4]:m[5]] + "]"
		v, ok := real[mark]
		if !ok {
			unknown = append(unknown, text[m[0]:m[1]])
			continue
		}
		from, to := m[0], m[1]
		// Take both brackets or neither.
		if open, shut := text[from] == '[', text[to-1] == ']'; open != shut {
			if open {
				from++
			} else {
				to--
			}
		}
		if from > at {
			pieces = append(pieces, Piece{Text: text[at:from]})
		}
		pieces = append(pieces, Piece{Text: v, Value: mark})
		at = to
	}
	if at < len(text) {
		pieces = append(pieces, Piece{Text: text[at:]})
	}
	return pieces, unknown
}
