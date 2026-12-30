package score

import (
	"math"
	"sort"
)

// Place is a model's place among others.
type Place struct {
	Place   int  `json:"place"`
	Percent int  `json:"percent"`
	Equal   bool `json:"equal"` // shares its place
}

// near is how close two scores must be to count as equal. With about 20
// questions, one or two right answers more or less say little.
const near = 0.1

// Rank sorts list, best first, and gives the places. get reads a model's right
// answers, all questions and seconds. Models close to the best of a group share
// its place. With the same score, the faster one comes first.
func Rank[T any](list []T, get func(T) (right, total int, seconds float64)) []Place {
	rate := func(x T) float64 {
		r, t, _ := get(x)
		if t == 0 {
			return 0
		}
		return float64(r) / float64(t)
	}
	sort.SliceStable(list, func(i, j int) bool {
		if a, b := rate(list[i]), rate(list[j]); a != b {
			return a > b
		}
		_, _, a := get(list[i])
		_, _, b := get(list[j])
		return a < b
	})
	out := make([]Place, len(list))
	for from := 0; from < len(list); {
		to := from + 1
		for to < len(list) && rate(list[from])-rate(list[to]) <= near+1e-9 {
			to++
		}
		for i := from; i < to; i++ {
			out[i] = Place{from + 1, int(math.Round(100 * rate(list[i]))), to-from > 1}
		}
		from = to
	}
	return out
}
