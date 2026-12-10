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
