package style

import (
	"testing"

	"github.com/LaPingvino/inquire/units"
)

// A style property InQuire does not have is kept as unknown, with the
// one meant; one it has is read (letter-spacing).
func TestUnknownProperties(t *testing.T) {
	s, err := Parse(`
[paragraph.Wrong]
break-before = true
colour = "#cc0000"
letter-spacing = "3pt"
padding = "6pt"

[page]
paper = "a5"
fonts = "x"

[paragraphs.Typo]
size = 10
`)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, k := range s.Unknown {
		got[k.Where()] = k.Suggest
	}
	want := map[string]string{
		"paragraph.Wrong.break-before": "page-break-before",
		"paragraph.Wrong.colour":       "color",
		"paragraph.Wrong.padding":      "",
		"page.fonts":                   "",
		"paragraphs":                   "paragraph",
	}
	if len(got) != len(want) {
		t.Errorf("unknown: %v, want %v", got, want)
	}
	for k, v := range want {
		if s, ok := got[k]; !ok || s != v {
			t.Errorf("%s: suggested %q (found %v), want %q", k, s, ok, v)
		}
	}
	p := s.Resolve(Paragraph, "Wrong")
	if p.LetterSpacing == nil || *p.LetterSpacing != units.Length(3) {
		t.Errorf("letter-spacing = %v, want 3pt", p.LetterSpacing)
	}
	if Hint("padding") == "" {
		t.Error("padding has no hint")
	}
}

// letter-spacing is inherited, and written back readable.
func TestLetterSpacingInherited(t *testing.T) {
	s, err := Parse("[paragraph.A]\nletter-spacing = \"0.1cm\"\n[paragraph.B]\nbased-on = \"A\"\n")
	if err != nil {
		t.Fatal(err)
	}
	if p := s.Resolve(Paragraph, "B"); p.LetterSpacing == nil {
		t.Fatal("B does not inherit A's letter-spacing")
	}
	enc, err := s.Encode()
	if err != nil {
		t.Fatal(err)
	}
	if want := `letter-spacing = "1mm"`; !contains(enc, want) {
		t.Errorf("encoded:\n%s\nwant %s", enc, want)
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
