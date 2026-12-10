package check

import (
	"strings"
	"testing"
)

func TestGlossary(t *testing.T) {
	g, err := ParseGlossary([]byte(`
[nl]
"Spiritual Assembly" = "Geestelijke Raad*"
"junior youth" = ["tieners", "junior jongeren"]
`))
	if err != nil {
		t.Fatal(err)
	}
	pairs := []Pair{
		{"p1", "The Spiritual Assembly met.", "De Geestelijke Raads vergadering."}, // prefix: ok
		{"p2", "Junior youth groups and junior youth.", "Groepen tieners."},          // 2× in source, 1× in target
		{"p3", "The spiritual assemblyman.", "x"},                                    // not a whole word: no term
		{"p4", "A Spiritual Assembly.", "Een Plaatselijk Bestuur."},                  // wrong term
		{"p5", "Spiritual Assembly", ""},                                             // not translated: not checked
	}
	ps := GlossaryProblems(g, "nl-BE", pairs)
	var got []string
	for _, p := range ps {
		got = append(got, p.Address+" "+p.Message)
	}
	s := strings.Join(got, "\n")
	if len(ps) != 2 || !strings.Contains(s, "#p2") || !strings.Contains(s, "found 1×") || !strings.Contains(s, "#p4") {
		t.Errorf("problems:\n%s", s)
	}
	if ps := GlossaryProblems(g, "de", pairs); len(ps) != 1 || ps[0].Code != "glossary_language" {
		t.Errorf("de: %v", ps)
	}
}
