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
}

var rePlaceholder = regexp.MustCompile(`\[?\b(PERSON|COMPANY|EMAIL|PHONE|ADDRESS|ID|IP|SECRET|PRIVATE)_(\d+)\b\]?`)

// Hide replaces every item, everywhere in the text, with a placeholder such as
// [PERSON_1]. The same value always gets the same one. It also returns what
// each placeholder stands for.
func Hide(text string, items []Item) ([]Piece, map[string]string) {
	type target struct{ value, item, typ, mark string }
	var targets []target
	real := map[string]string{}
	// Numbers already used in the text would be mixed up on the way back.
	count := map[string]int{}
	for _, m := range rePlaceholder.FindAllStringSubmatch(text, -1) {
		n := 0
		fmt.Sscan(m[2], &n)
		count[m[1]] = max(count[m[1]], min(n, 9999))
	}
	known := map[string]bool{}
	for _, it := range items {
		if it.Text == "" || known[it.Text] {
			continue
		}
		label, ok := labels[it.Type]
		if !ok {
			it.Type, label = "other", labels["other"]
		}
		known[it.Text] = true
		count[label]++
		mark := fmt.Sprintf("[%s_%d]", label, count[label])
		targets = append(targets, target{it.Text, it.Text, it.Type, mark})
		real[mark] = it.Text
	}
	// "Priya" on its own is hidden like "Priya Nair", unless two people share the name.
	owner := map[string][]target{}
	for _, t := range targets {
		words := strings.Fields(t.value)
		if t.typ != "person" || len(words) < 2 {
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
		targets = append(targets, target{w, t.item, "person", t.mark})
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
		for _, s := range places(text, t.value) {
			if !s.hits(taken) {
				taken = append(taken, s)
				hits = append(hits, hit{s, t})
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
		out = append(out, Piece{Text: x.mark, Value: x.value, Item: x.item, Type: x.typ})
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
