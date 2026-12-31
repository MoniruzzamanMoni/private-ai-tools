package scan

import (
	"bytes"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"testing"
)

func TestQuestions(t *testing.T) {
	list, err := cases("")
	if err != nil {
		t.Fatal(err)
	}
	for i, c := range list {
		if len(c.Groups) != len(c.Rules) {
			t.Errorf("%s: %d groups, %d rules", c.Name, len(c.Groups), len(c.Rules))
		}
		b, _ := web.ReadFile("web/samples/" + questions[i].file)
		if _, _, err := image.Decode(bytes.NewReader(b)); err != nil {
			t.Errorf("%s: %v", c.Name, err)
		}
	}
	// Spaces and capitals may differ, digits may not.
	text := "CORNER  CAFE\nTotal EUR 9.65"
	if err := missing(text, []string{"Corner Cafe", "9.65"}); err != nil {
		t.Error(err)
	}
	if missing(text, []string{"9.85"}) == nil {
		t.Error("a wrong number counts as right")
	}
}
