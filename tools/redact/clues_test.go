package redact

import (
	"strings"
	"testing"
)

func TestCluesAreCheckedAgainstTheText(t *testing.T) {
	pieces := []Piece{{Text: "[PERSON_1]", Value: "Priya Nair", Item: "Priya Nair", Type: "person"}, {Text: " is the only  lighthouse keeper in Skerrin Bay, daughter of "}, {Text: "[PERSON_2]", Value: "Will Hill", Item: "Will Hill", Type: "other"},
		{Text: ". She won a medal in 2019 and will chill in Nairobi. See www.nairdesign.example/about, or login=pnair, or willing people."}}
	got := checkClues(pieces, []rawClue{
		{"[PERSON_1] is the only lighthouse keeper in Skerrin Bay", "Only one person has this job.", "one", "A person who works by the sea."},
		{"WON A MEDAL IN 2019", "It was in the news", "few", "won a prize in 2019"},
		{"She won a medal", "again", "few", "x y z"},         // overlaps with the one before
		{"a famous singer", "invented", "one", "a musician"}, // not in the text
		{"will chill", "many people do", "many", "rests"},
		{"[PERSON_2]", "a placeholder", "one", "someone"},
	})
	want := []Clue{
		{"is the only  lighthouse keeper in Skerrin Bay", "Only one person has this job", "one", "A person who works by the sea"},
		{"won a medal in 2019", "It was in the news", "few", ""},
		{"www.nairdesign.example/about", "It contains “Nair”, which is hidden in the text", "one", ""},
		{"login=pnair", "It contains “Nair”, which is hidden in the text", "one", ""},
	}
	if len(got) != len(want) {
		t.Fatalf("%d clues: %+v", len(got), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("got  %+v\nwant %+v", got[i], want[i])
		}
	}
	if got := checkClues([]Piece{{Text: strings.Repeat("a very long line of text ", 20)}}, []rawClue{{strings.Repeat("a very long line of text ", 20), "all of it", "one", ""}}); len(got) != 0 {
		t.Error("the whole text is a clue")
	}
}

func TestVagueWordsGiveNothingAway(t *testing.T) {
	for _, x := range [][3]string{
		{"head of surgery at Skerrin Hospital", "a senior doctor", "a senior doctor"},
		{"head of surgery at Skerrin Hospital", "a doctor in Skerrin", ""},
		{"Skerrin Hospital", "the skerrin clinic", ""},
		{"The only baker", "the baker of the village", "the baker of the village"},
		{"born on 4 May 1981", "born in 1981", ""},
		{"born on 4 May 1981", "born in the eighties", "born in the eighties"},
		{"the mayor", "[PERSON_9]", ""},
		{"the mayor", "The Mayor.", ""},
		{"the mayor", "", ""},
	} {
		if got := vague(x[0], x[1]); got != x[2] {
			t.Errorf("%q for %q gave %q", x[1], x[0], got)
		}
	}
}

func TestOtherWordsInsteadOfAPlaceholder(t *testing.T) {
	text := "Priya Nair is the mayor of Elmsby. The code is 77."
	pieces, real := Hide(text, []Item{{Text: "Priya Nair", Type: "person"}, {Text: "the mayor of Elmsby", Type: "other", By: "clue", As: " a  politician\n"}, {Text: "77", Type: "other", By: "clue", As: "[PERSON_1]"}})
	if s := clean(pieces); s != "[PERSON_1] is a politician. The code is [PRIVATE_1]." || len(real) != 2 {
		t.Error(s, real)
	}
	// Nobody can slip a listed value back in through the other words.
	l := open(t, Entry{"Priya Nair", ""})
	pieces, _ = Hide(text, []Item{{Text: "the mayor of Elmsby", Type: "other", As: "married to priya nair"}, {Text: "Priya Nair", Type: "person"}})
	if left := l.Left(pieces); len(left) != 1 {
		t.Error(clean(pieces), left)
	}
}

func TestClueQuestions(t *testing.T) {
	list, err := cases("")
	if err != nil || len(list) != len(questions)+len(clueQuestions) {
		t.Fatal(err, len(list))
	}
	for _, q := range clueQuestions {
		for _, w := range append(append([]string{}, q.find...), q.leave...) {
			if !strings.Contains(q.text, w) {
				t.Errorf("%s: %q isn't in the text", q.name, w)
			}
		}
	}
}
