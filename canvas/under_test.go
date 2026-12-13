package canvas

import (
	"bytes"
	"testing"
)

// DrawUnder draws at a place drawn past: its marks and its content go
// before what was drawn after the place, a place inside it (a box in a
// box) moves on, and what it sets is its own (q … Q).
func TestDrawUnder(t *testing.T) {
	r := NewRecorder(NewDocSize(200, 200))
	r.AddPage()
	outer := r.Here()
	r.SetFillInk(RGBInk(0, 0, 255))
	r.Rect(10, 10, 5, 5, "F") // a line of the outer box
	inner := r.Here()
	r.Rect(10, 20, 5, 5, "F") // a line of the inner box
	r.DrawUnder(inner, func() {
		r.SetFillInk(RGBInk(0, 255, 0))
		r.Rect(0, 18, 50, 10, "F")
	})
	r.DrawUnder(outer, func() {
		r.SetFillInk(RGBInk(255, 0, 0))
		r.Rect(0, 0, 60, 40, "F")
	})
	r.Rect(10, 30, 5, 5, "F") // blue still: its colour set again after
	marks := r.Drawing().Pages[0].Marks
	var order []uint8
	for _, m := range marks {
		b, _ := m.(Box)
		order = append(order, b.FillColor.R+b.FillColor.G/2+b.FillColor.B/3)
	}
	want := []uint8{255, 85, 127, 85, 85} // red, blue, green, blue, blue
	if !bytes.Equal(order, want) {
		t.Errorf("marks drawn %v, want red, blue, green, blue, blue %v", order, want)
	}
	content := string(r.cur().Content())
	red, blue := bytes.Index([]byte(content), []byte("1.000 0.000 0.000 rg")), bytes.Index([]byte(content), []byte("0.000 0.000 1.000 rg"))
	green := bytes.Index([]byte(content), []byte("0.000 1.000 0.000 rg"))
	if red < 0 || blue < 0 || green < 0 || red >= blue || blue >= green {
		t.Errorf("content order red %d, blue %d, green %d:\n%s", red, blue, green, content)
	}
	if n := bytes.Count([]byte(content), []byte("q\n")); n != 2 || !bytes.HasSuffix([]byte(content), []byte("re f\n")) {
		t.Errorf("%d q, want each drawing under in a graphics state of its own:\n%s", n, content)
	}
}
