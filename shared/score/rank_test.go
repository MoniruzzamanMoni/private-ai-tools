package score

import "testing"

func TestRank(t *testing.T) {
	type m struct {
		name  string
		right int
		secs  float64
	}
	list := []m{{"bad", 4, 1}, {"slow", 19, 9}, {"close", 17, 2}, {"fast", 19, 3}, {"mid", 14, 1}}
	got := Rank(list, func(x m) (int, int, float64) { return x.right, 20, x.secs })
	want := []struct {
		name  string
		place Place
	}{{"fast", Place{1, 95, true}}, {"slow", Place{1, 95, true}}, {"close", Place{1, 85, true}}, {"mid", Place{4, 70, false}}, {"bad", Place{5, 20, false}}}
	for i, w := range want {
		if list[i].name != w.name || got[i] != w.place {
			t.Errorf("%d: %s %+v, want %+v", i, list[i].name, got[i], w)
		}
	}
}
