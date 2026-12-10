package slides

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/model"
)

// A footnotes box reads back as footnotes, and the superscripts citing
// them (raised as references; adjacent ones run together too) as
// references; an ordinary superscript, and a box that does not start
// with a label, stay.
func TestJoinFootnotes(t *testing.T) {
	foot := djot.Parse("^1^ First note.\n\n^2^ Second note.\n\nIts second paragraph.\n").Blocks
	body := djot.Parse("Words^1^{.noteref} and more^12^{.noteref} and x^2^.\n").Blocks
	out := djot.Write(Join([]Part{{ID: "s1", Title: []model.Inline{model.T("T")}, Body: body, Foot: foot},
		{ID: "s2", Title: []model.Inline{model.T("U")}, Body: djot.Parse("Again^1^{.noteref}.\n").Blocks, Foot: djot.Parse("^1^ Another note.\n").Blocks}}))
	for _, want := range []string{"Words[^1] and more[^1][^2] and x^2^.", "Again[^1-2].", "[^1]: First note.", "[^2]: Second note.\n\n  Its second paragraph.", "[^1-2]: Another note."} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
	plain := djot.Write(Join([]Part{{ID: "s1", Body: djot.Parse("x^2^{.noteref}\n").Blocks, Foot: djot.Parse("Plain text box\n").Blocks}}))
	if !strings.Contains(plain, "x^2^") || strings.Contains(plain, "noteref") || !strings.Contains(plain, "Plain text box") || strings.Contains(plain, "[^") {
		t.Errorf("not a footnotes box:\n%s", plain)
	}
}

// Notes no slide cites go with the last slide.
func TestUncitedNotesOnLastSlide(t *testing.T) {
	ss := SplitDoc(djot.Parse("## A\n\nText[^a].\n\n## B\n\nMore.\n\n[^a]: Cited.\n\n[^b]: Not cited.\n"), 2)
	if len(ss) != 2 || len(ss[0].Footnotes) != 1 || len(ss[1].Footnotes) != 1 || ss[1].Footnotes[0].Label != "b" {
		t.Fatalf("footnotes: %+v", ss)
	}
}
