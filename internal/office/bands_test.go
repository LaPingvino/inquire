package office_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/internal/office/officetest"
	"github.com/LaPingvino/inquire/model"
)

// A running frame's band is where it lies; --drop-frames leaves out
// those of the regions asked, their text with them.
func TestDropRegions(t *testing.T) {
	b, err := bundle.Parse(officetest.BandsSource)
	if err != nil {
		t.Fatal(err)
	}
	var bands []string
	for _, f := range b.Layout.AnchoredFrames {
		bands = append(bands, f.Name+":"+office.BandOf(b, f))
	}
	if got := strings.Join(bands, " "); got != "head:header folio:footer tag:header thumb:margin side:margin" {
		t.Errorf("bands: %s", got)
	}
	for _, c := range []struct {
		regions []string
		want    string
	}{
		{[]string{"header"}, "head tag"},
		{[]string{"margin", "footer"}, "folio thumb side"},
		{[]string{"all"}, "head folio tag thumb side"},
	} {
		nb, names := office.DropRegions(b, c.regions)
		if strings.Join(names, " ") != c.want {
			t.Errorf("%v: dropped %v", c.regions, names)
		}
		model.Walk(nb.Doc.Blocks, func(x, _ *model.Block) bool {
			if slices.Contains(names, x.Attr.Get("frame")) {
				t.Errorf("%v: %s's text kept", c.regions, x.Attr.Get("frame"))
			}
			return true
		})
		if len(nb.Layout.AnchoredFrames)+len(names) != 5 || len(b.Layout.AnchoredFrames) != 5 {
			t.Errorf("%v: %d frames left (the original %d)", c.regions, len(nb.Layout.AnchoredFrames), len(b.Layout.AnchoredFrames))
		}
	}
}

// --drop-frames margin takes the margin notes too.
func TestDropMarginNotes(t *testing.T) {
	b, err := bundle.Parse("{margin-note=\"1\"}\nOne.\n\n::: quote\n{margin-note=\"2\"}\nTwo.\n:::\n")
	if err != nil {
		t.Fatal(err)
	}
	nb, names := office.DropRegions(b, []string{"margin"})
	if strings.Join(names, ",") != "2 margin note(s)" {
		t.Errorf("dropped %v", names)
	}
	model.Walk(nb.Doc.Blocks, func(x, _ *model.Block) bool {
		if x.Attr.Get("margin-note") != "" {
			t.Errorf("kept %v", x.Attr)
		}
		return true
	})
	n := 0
	model.Walk(b.Doc.Blocks, func(x, _ *model.Block) bool {
		if x.Attr.Get("margin-note") != "" {
			n++
		}
		return true
	})
	if n != 2 {
		t.Errorf("the original lost its notes: %d left", n)
	}
}
