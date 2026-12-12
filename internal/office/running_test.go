package office

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/layout"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/style"
)

const keptRunning = `[page]
header = "S: {{section}}"
footer = "F {{page}}"

[[starts]]
text = "Gone"
part = "front"

[[starts]]
text = "Two"
part = "body"
`

func runningBlocks(header string) ([]*model.Block, *layout.Layout) {
	h := &model.Block{Kind: model.Div, Children: []*model.Block{{Kind: model.Para, Inlines: djot.ParseInlines(header)}}}
	h.Attr.Set("frame", "Header")
	lay := &layout.Layout{AnchoredFrames: []layout.Frame{{Name: "Header", Region: layout.RegionHeader}}}
	return []*model.Block{
		{Kind: model.Heading, Level: 1, Inlines: djot.ParseInlines("One")},
		{Kind: model.Heading, Level: 1, Inlines: djot.ParseInlines("Two")},
		h,
	}, lay
}

// The running keys come back over the header frames they were written as;
// a part whose block is gone is said, the later ones still placed; a
// header edited since stays the frame it is, said.
func TestRunningIn(t *testing.T) {
	bs, lay := runningBlocks("S: {{section}}")
	out, notes := RunningIn(bs, lay, style.Default(), map[string]string{RunningProp: keptRunning})
	if len(out) != 2 || len(lay.AnchoredFrames) != 0 || lay.Page.Header != "S: {{section}}" {
		t.Errorf("as written: %d blocks, frames %v, header %q", len(out), lay.AnchoredFrames, lay.Page.Header)
	}
	if out[1].Attr.Get("part") != "body" || len(notes) != 1 || !strings.Contains(notes[0], "part front") {
		t.Errorf("parts: %v, notes %q", out[1].Attr, notes)
	}
	bs, lay = runningBlocks("Edited head")
	out, notes = RunningIn(bs, lay, style.Default(), map[string]string{RunningProp: keptRunning})
	if len(out) != 3 || len(lay.AnchoredFrames) != 1 || lay.Page.Header != "" || len(notes) != 2 {
		t.Errorf("edited: %d blocks, frames %v, header %q, notes %q", len(out), lay.AnchoredFrames, lay.Page.Header, notes)
	}
}
