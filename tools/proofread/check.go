package proofread

import (
	"regexp"
	"strings"
	"unicode"
)

// Finding is something code noticed about a new version.
type Finding struct {
	Text string `json:"text"`
	Hard bool   `json:"hard"` // a fact is gone or new; else only worth a look
}

var (
	reLink   = regexp.MustCompile(`(?i)\bhttps?://[^\s<>"]+|\bwww\.[^\s<>"]+|[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)*\.[A-Za-z]{2,}`)
	reCode   = regexp.MustCompile("`[^`\n]+`|\\[[A-Z]+_\\d+\\]")
	reNumber = regexp.MustCompile(`\d+(?:[.,:/-]\d+)*`)
	reWord   = regexp.MustCompile(`[\p{L}\p{M}]+(?:['’][\p{L}]+)*`)
	reNot    = regexp.MustCompile(`(?i)\b(?:not|never|no|none|nothing|nobody|cannot|without|(?:do|does|did|is|are|was|were|ca|could|wo|would|should|has|have|had|must|need|ai)n['’]?t)\b`)
)

func counts(list []string, clean func(string) string) map[string]int {
	m := map[string]int{}
	for _, x := range list {
		if x = clean(x); x != "" {
			m[x]++
		}
	}
	return m
}

// names returns capitalised words that don't start a sentence: names, days, places.
func names(s string) []string {
	var out []string
	for _, m := range reWord.FindAllStringIndex(s, -1) {
		w := s[m[0]:m[1]]
		before := strings.TrimRight(s[:m[0]], " \t\"“‘'(*-•")
		if r := []rune(w); len(r) < 2 || !unicode.IsUpper(r[0]) || before == "" || strings.ContainsAny(before[len(before)-1:], ".!?:\n") {
			continue
		}
		out = append(out, w)
	}
	return out
}

// distance counts the letters that differ between two words.
func distance(a, b string) int {
	x, y := []rune(a), []rune(b)
	row := make([]int, len(y)+1)
	for j := range row {
		row[j] = j
	}
	for i := range x {
		prev := row[0]
		row[0] = i + 1
		for j := range y {
			cost := prev
			if x[i] != y[j] {
				cost++
			}
			prev = row[j+1]
			row[j+1] = min(cost, row[j]+1, row[j+1]+1)
		}
	}
	return row[len(y)]
}

// Compare looks for facts that changed between two versions.
func Compare(old, new string) []Finding {
	out := []Finding{}
	same := func(s string) string { return s }
	exact := func(re *regexp.Regexp, what string, clean func(string) string) {
		a, b := counts(re.FindAllString(old, -1), clean), counts(re.FindAllString(new, -1), clean)
		for _, x := range order(re.FindAllString(old, -1), clean) {
			if b[x] < a[x] && b[x] == 0 {
				out = append(out, Finding{what + " " + x + " is missing", true})
			}
		}
		for _, x := range order(re.FindAllString(new, -1), clean) {
			if a[x] == 0 {
				out = append(out, Finding{what + " " + x + " is new", true})
			}
		}
	}
	link := func(s string) string { return strings.TrimRight(s, ".,;:!?)") }
	exact(reLink, "The link or address", link)
	exact(reCode, "The code", same)
	noLinks := func(s string) string { return reCode.ReplaceAllString(reLink.ReplaceAllString(s, " "), " ") }
	keepOld, keepNew := old, new
	old, new = noLinks(old), noLinks(new)
	exact(reNumber, "The number", func(s string) string { return strings.ReplaceAll(s, ",", "") })

	words := map[string]bool{}
	for _, w := range reWord.FindAllString(new, -1) {
		words[strings.ToLower(w)] = true
		words[strings.TrimSuffix(strings.TrimSuffix(strings.ToLower(w), "'s"), "’s")] = true
	}
	seen := map[string]bool{}
	for _, n := range names(old) {
		l := strings.TrimSuffix(strings.TrimSuffix(strings.ToLower(n), "'s"), "’s")
		if words[l] || seen[l] {
			continue
		}
		seen[l] = true
		near := ""
		for _, w := range reWord.FindAllString(new, -1) {
			if d := distance(l, strings.ToLower(w)); d <= 2 && len(l) > 3 && (near == "" || d < distance(l, strings.ToLower(near))) {
				near = w
			}
		}
		if near != "" {
			out = append(out, Finding{n + " became " + near, false})
		} else {
			out = append(out, Finding{n + " is missing", true})
		}
	}
	if a, b := len(reNot.FindAllString(keepOld, -1)), len(reNot.FindAllString(keepNew, -1)); a != b {
		out = append(out, Finding{"A “not” or “no” was added or removed, so the meaning may have changed", false})
	}
	return out
}

func order(list []string, clean func(string) string) []string {
	var out []string
	seen := map[string]bool{}
	for _, x := range list {
		if x = clean(x); x != "" && !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	return out
}

// Change is a stretch of text: unchanged (Old equals New) or changed.
type Change struct {
	Old string `json:"old"`
	New string `json:"new"`
}

var reToken = regexp.MustCompile(`[\p{L}\p{M}\p{N}]+(?:['’][\p{L}]+)*|\s+|[^\s]`)

// Diff lists the changes word by word.
func Diff(old, new string) []Change {
	a, b := reToken.FindAllString(old, -1), reToken.FindAllString(new, -1)
	// long[i][j]: the longest common part of a[i:] and b[j:]
	long := make([][]int32, len(a)+1)
	for i := range long {
		long[i] = make([]int32, len(b)+1)
	}
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			if a[i] == b[j] {
				long[i][j] = long[i+1][j+1] + 1
			} else {
				long[i][j] = max(long[i+1][j], long[i][j+1])
			}
		}
	}
	out := []Change{}
	add := func(o, n string, changed bool) {
		if k := len(out) - 1; k >= 0 && (out[k].Old != out[k].New) == changed {
			out[k].Old += o
			out[k].New += n
			return
		}
		out = append(out, Change{o, n})
	}
	// Differences are collected first, so "went" and "have went" end up in one change.
	i, j, o, n := 0, 0, "", ""
	flush := func() {
		if o != n {
			add(o, n, true)
		}
		o, n = "", ""
	}
	for i < len(a) || j < len(b) {
		switch {
		case i < len(a) && j < len(b) && a[i] == b[j]:
			// A lone space between two changes belongs to them.
			if (o != "" || n != "") && strings.TrimSpace(a[i]) == "" && !strings.Contains(a[i], "\n") && i+1 < len(a) && j+1 < len(b) && a[i+1] != b[j+1] {
				o += a[i]
				n += a[i]
			} else {
				flush()
				add(a[i], a[i], false)
			}
			i++
			j++
		case j == len(b) || (i < len(a) && long[i+1][j] >= long[i][j+1]):
			o += a[i]
			i++
		default:
			n += b[j]
			j++
		}
	}
	flush()
	return out
}
