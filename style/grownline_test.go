package style

import (
	"testing"

	"github.com/LaPingvino/inquire/units"
)

func TestGrownLine(t *testing.T) {
	s := &Sheet{}
	lh, big, small := "14pt", units.Length(18), units.Length(10)
	s.Set(Paragraph, "Normal", &Props{LineHeight: &lh})
	s.Set(Paragraph, "Big", &Props{BasedOn: "Normal", Size: &big})
	s.Set(Paragraph, "Small", &Props{BasedOn: "Normal", Size: &small})
	lead := 1.2
	s.Set(Paragraph, "Own", &Props{BasedOn: "Big", LineHeight: &lh})
	s.Set(Paragraph, "Led", &Props{BasedOn: "Big", Size: &big, Leading: &lead})
	for name, want := range map[string]string{"Normal": "", "Big": "at-least 14pt", "Small": "", "Own": "", "Led": ""} {
		if got := s.GrownLine(name); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
	q, mark := s.WithExactLeading("Big", s.Get(Paragraph, "Big"))
	back := *q
	if *q.LineHeight != "at-least 14pt" || !ReadLeadingMark(&back, mark) || back.LineHeight != nil {
		t.Errorf("written %+v (%s), read back %+v", q, mark, back)
	}
}
