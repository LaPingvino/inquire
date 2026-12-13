package render

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

// Maps drawn ahead, side by side, print what they print drawn in turn:
// the same drawings, placed the same, said the same (diagram.Cache.Ahead
// draws what the laying out would, sooner).
func TestDiagramsAheadSame(t *testing.T) {
	data, err := os.ReadFile("../diagram/testdata/harbour.toml")
	if err != nil {
		t.Fatal(err)
	}
	src := "# Maps\n\nText first.\n\n"
	for _, id := range []string{"a", "b", "c", "d"} {
		src += "::: diagram {#" + id + " spec=maps/harbour.toml caption=\"Map " + id + "\"}\n:::\n\nBetween.\n\n"
	}
	src += "``` dot {#flow}\ndigraph { a -> b }\n```\n"
	draw := func(workers int) (string, [][]byte) {
		t.Helper()
		was := aheadWorkers
		aheadWorkers = func() int { return workers }
		defer func() { aheadWorkers = was }()
		b, err := bundle.Parse(src)
		if err != nil {
			t.Fatal(err)
		}
		b.Files = map[string][]byte{"maps/harbour.toml": data}
		b.Meta.DiagramStyle = "pocket-guide"
		res, err := PDF(b, &bytes.Buffer{}, Options{})
		if err != nil {
			t.Fatal(err)
		}
		var notes []string
		var svgs [][]byte
		for _, d := range res.Diagrams {
			notes = append(notes, d.Address+": "+d.Drawn.FitNote())
			svgs = append(svgs, d.Drawn.SVG)
		}
		return strings.Join(notes, "\n"), svgs
	}
	serial, serialSVG := draw(0)
	ahead, aheadSVG := draw(4)
	if serial != ahead {
		t.Errorf("drawn in turn:\n%s\ndrawn ahead:\n%s", serial, ahead)
	}
	if len(serialSVG) != 5 || len(aheadSVG) != 5 {
		t.Fatalf("%d and %d diagrams drawn, want 5", len(serialSVG), len(aheadSVG))
	}
	for i := range serialSVG {
		if !bytes.Equal(serialSVG[i], aheadSVG[i]) {
			t.Errorf("diagram %d drawn otherwise ahead", i)
		}
	}
	if !strings.Contains(serial, "style: pocket-guide (the document's)") {
		t.Errorf("the house sheet is not said:\n%s", serial)
	}
}
