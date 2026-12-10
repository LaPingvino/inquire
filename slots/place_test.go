package slots

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/model"
)

func line(y float64, runs ...RefRun) RefLine {
	l := RefLine{X0: runs[0].X0, X1: runs[len(runs)-1].X1, Y0: y, Y1: y + 12, Runs: runs}
	return l
}

func run1(x float64, t string) RefRun {
	return RefRun{X0: x, X1: x + 6*float64(len(t)), Text: t, Size: 12}
}

func TestLinesJoined(t *testing.T) {
	ls := []RefLine{
		line(100, run1(72, "Every river starts small, and the rain gath-")),
		line(114, run1(72, "ers in streams. A well-")),
		line(128, run1(72, "Known bridge."), RefRun{X0: 160, X1: 200, Text: " Look", Size: 12, Italic: true}),
		line(160, run1(90, "A new paragraph after a gap.")), // wider gap
	}
	bs := paragraphs(ls, lookSum{size: 12})
	got := djot.Write(bs)
	want := "Every river starts small, and the rain gathers in streams. A well-Known bridge. _Look_\n\nA new paragraph after a gap.\n"
	if got != want {
		t.Errorf("got\n%q\nwant\n%q", got, want)
	}
}

func TestListMarks(t *testing.T) {
	ls := []RefLine{
		line(100, run1(90, "1."), run1(108, "A stream is small.")),
		line(114, run1(90, "2."), run1(108, "A bridge helps people")),
		line(128, run1(108, "cross the water.")),
	}
	l := listOf(ls, lookSum{size: 12})
	if !l.Ordered || len(l.Children) != 2 {
		t.Fatalf("list %+v", l)
	}
	if got := model.BlockText(l.Children[1]); got != "A bridge helps people cross the water." {
		t.Errorf("item 2: %q", got)
	}
	if got := model.BlockText(l.Children[0]); !strings.HasPrefix(got, "A stream") {
		t.Errorf("item 1: %q", got)
	}
}

// A paragraph going on over a page break is one paragraph; the next
// page's first line starts one when the line before it ended short (the
// word would have fitted), or when it is indented.
func TestParagraphOverPages(t *testing.T) {
	on := func(page int, l RefLine) RefLine { l.page = page; return l }
	full := func(y float64, t string) RefLine { // a line to the measure's end
		l := line(y, run1(72, t))
		l.X1 = 72 + 450
		l.Runs[0].X1 = l.X1
		return l
	}
	for _, c := range []struct {
		name string
		ls   []RefLine
		want int
	}{
		{"goes on", []RefLine{on(1, full(700, "The water runs on and on through the hills and")),
			on(1, full(714, "down into the valley, where it slows and spreads")), on(2, full(72, "out over the fields before it reaches the sea.")),
			on(2, line(86, run1(72, "The end.")))}, 1},
		{"ended short", []RefLine{on(1, full(700, "The water runs on and on through the hills and")),
			on(1, line(714, run1(72, "down into the valley."))), on(2, full(72, "A new paragraph starts on the next page and")),
			on(2, line(86, run1(72, "goes on.")))}, 2},
		{"indented", []RefLine{on(1, full(700, "The water runs on and on through the hills and")),
			on(1, full(714, "down into the valley, where it slows and spreads")), on(2, full(72, "out over the fields.")),
			on(2, line(86, run1(90, "Indented, a new one.")))}, 2},
		{"a short paragraph alone at a page's foot", []RefLine{on(1, line(724, run1(72, "Short."))),
			on(2, full(72, "A new paragraph starts on the next page and")), on(2, line(86, run1(72, "goes on.")))}, 2},
		{"indented after a page", []RefLine{on(1, full(700, "The water runs on and on through the hills and")),
			on(1, full(714, "down into the valley, where it slows and spreads")), on(2, line(72, run1(90, "A new one, indented."))),
			on(2, full(86, "It goes on here to the measure's end, as lines do"))}, 2},
	} {
		if got := len(paragraphs(c.ls, lookSum{size: 12})); got != c.want {
			t.Errorf("%s: %d paragraphs, want %d", c.name, got, c.want)
		}
	}
}
