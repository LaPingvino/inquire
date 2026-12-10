package slides

import (
	"testing"

	"github.com/LaPingvino/inquire/djot"
)

// Pictures in text get regions of their own after the text, a picture
// alone in a link is a figure that keeps its link, and the text keeps
// no description.
func TestArrangeHoistsPictures(t *testing.T) {
	bs := djot.Parse("Before ![a](x.png) after.\n\n[![b](y.png)](https://example.org)\n\n- item ![c](z.png)\n").Blocks
	if !IsFigure(bs[1]) || FigureLink(bs[1]) != "https://example.org" || Figure(bs[1]).URL != "y.png" {
		t.Fatalf("a linked picture is a figure: %v %q", IsFigure(bs[1]), FigureLink(bs[1]))
	}
	rs := Arrange(Slide{Body: bs}, Box{0, 0, 800, 500}, 20)
	var pics []string
	for _, r := range rs {
		if r.Picture != nil {
			pics = append(pics, r.Picture.URL+"|"+r.Link)
		}
		for _, p := range r.Paras {
			for _, run := range Runs(p.Inlines, nil) {
				if run.Text == "a" || run.Text == "c" {
					t.Errorf("a description as text: %q", run.Text)
				}
			}
		}
	}
	want := []string{"x.png|", "y.png|https://example.org", "z.png|"}
	if len(pics) != len(want) {
		t.Fatalf("pictures %v, want %v", pics, want)
	}
	for i := range want {
		if pics[i] != want[i] {
			t.Errorf("picture %d: %s, want %s", i, pics[i], want[i])
		}
	}
}
