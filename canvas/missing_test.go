package canvas_test

import (
	"slices"
	"testing"

	"golang.org/x/image/font/gofont/goregular"

	"github.com/LaPingvino/inquire/canvas"
	"github.com/LaPingvino/inquire/pdfw"
)

// A character no font has, the text's nor a fallback, is Missing (once,
// in the order printed); one printed invisibly (a shaped script's text
// beside its glyphs) is not. An ignorable one no font has (U+FE0F after
// ⚠, the ZWJ of an emoji sequence) prints as nothing, takes no room and
// is not missing: never a fallback's glyph (Unifont draws ZWJ as a
// dashed box).
func TestMissingAndIgnorable(t *testing.T) {
	r := canvas.NewRecorder(canvas.NewDoc("P", "pt", "A4"))
	canvas.AddFont(r, "Go", "", goregular.TTF)
	asked := map[rune]bool{}
	r.Fallback = func(c rune, _ string) *pdfw.FontFile { asked[c] = true; return nil }
	r.AddPage()
	r.SetFont("Go", "", 12)
	plain := r.GetStringWidth("ab")
	if w := r.GetStringWidth("a\uFE0Fb\u200D"); w != plain {
		t.Errorf("ignorables take room: %v, want %v", w, plain)
	}
	r.Text(10, 20, "a💡b\uFE0F💡\u200D📌\u180B\u17B4\u2065")
	r.SetTextRenderingMode(3)
	r.Text(10, 40, "ꙮ") // invisible: not said
	r.SetTextRenderingMode(0)
	if got := r.Missing(); !slices.Equal(got, []rune("💡📌")) {
		t.Errorf("missing %q, want 💡📌", string(got))
	}
	if asked['\uFE0F'] || asked['\u200D'] || asked['\u180B'] || asked['\u17B4'] || asked['\u2065'] {
		t.Error("an ignorable was asked of the fallback")
	}
}

// A character no font has prints as a box (tofu) in the text's colour,
// not as the font's .notdef (empty in many fonts): the drawing has the
// box and the text around it, its character not drawn as a glyph; the
// PDF keeps it in its text; Lacks names it.
func TestMissingPrintsAsBox(t *testing.T) {
	r := canvas.NewRecorder(canvas.NewDoc("P", "pt", "A4"))
	canvas.AddFont(r, "Go", "", goregular.TTF)
	r.Fallback = func(rune, string) *pdfw.FontFile { return nil }
	r.AddPage()
	r.SetFont("Go", "", 10)
	r.SetTextColor(200, 0, 0)
	if got := r.Lacks("a💡b💡"); !slices.Equal(got, []rune("💡")) {
		t.Errorf("lacks %q, want 💡", string(got))
	}
	r.Text(10, 20, "a💡b")
	d := r.Drawing()
	var texts []string
	boxes := 0
	for _, m := range d.Pages[0].Marks {
		switch v := m.(type) {
		case canvas.Text:
			texts = append(texts, v.Text)
		case canvas.Box:
			if v.Stroke && !v.Fill && v.StrokeColor.R == 200 && v.W > 0 && v.H > 0 {
				boxes++
			}
		}
	}
	if !slices.Equal(texts, []string{"a", "b"}) || boxes != 1 {
		t.Errorf("drawn texts %q and %d boxes, want a, b and one box", texts, boxes)
	}
}
