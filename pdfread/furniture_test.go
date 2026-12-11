package pdfread

import (
	"strconv"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/layout"
	"github.com/LaPingvino/inquire/model"
)

// A page's furniture is kept as header frames: the first page's
// masthead its own, the running head of every page after it with its
// page number a field; what fits neither is said to be lost.
func TestFurniture(t *testing.T) {
	head := func(p int, text string) Line { return ln(p, 0.6, at(0.8, text)) }
	lines := []Line{
		head(1, "The Newsletter"), ln(1, 1.2, at(1, "issue 127, autumn")),
		head(2, "The Newsletter page 2 issue 127"), head(3, "The Newsletter page 3 issue 127"),
		head(4, "The Newsletter page 4 issue 127"),
		ln(3, 5, at(1, "a stray mark")),
	}
	lay := &layout.Layout{}
	blocks, lost := furniture(lines, 4, lay)
	if len(lay.AnchoredFrames) != 2 || len(blocks) != 2 {
		t.Fatalf("%d frames, %d blocks", len(lay.AnchoredFrames), len(blocks))
	}
	first, run := lay.AnchoredFrames[0], lay.AnchoredFrames[1]
	if first.Page != 1 || first.Pages != "" || first.Region != layout.RegionHeader ||
		run.Page != 1 || run.Pages != "after" || run.Region != layout.RegionHeader {
		t.Errorf("frames %+v %+v", first, run)
	}
	if n := len(blocks[0].Children); n != 2 || blocks[0].Attr.Get("frame") != first.Name {
		t.Errorf("first page's block: %d paragraphs, frame %q", n, blocks[0].Attr.Get("frame"))
	}
	ins := blocks[1].Children[0].Inlines
	if len(ins) != 3 || ins[1].Kind != model.Field || ins[1].Text != "page" ||
		plain(ins) != "The Newsletter page page issue 127" {
		t.Errorf("running head: %+v", ins)
	}
	if len(lost) != 1 || !strings.Contains(lost[0], "a stray mark") {
		t.Errorf("lost: %q", lost)
	}
}

// A running line's numbers: the page's own a page field, the number of
// pages a pages field; a page number alone at the foot is InQuire's
// own (no frame), one in a frame turns those off.
func TestPageFields(t *testing.T) {
	ls := []Line{ln(2, 0.5, at(1, "Data — 2/3")), ln(3, 0.5, at(1, "Data — 3/3"))}
	ins := pageField(ls, 3)
	if len(ins) != 4 || ins[1].Text != "page" || ins[3].Text != "pages" || ins[2].Text != "/" {
		t.Errorf("got %+v", ins)
	}
	lay := &layout.Layout{}
	var lines []Line
	for p := 1; p <= 3; p++ {
		lines = append(lines, ln(p, 10.5, at(4, "- "+strconv.Itoa(p)+" -")))
	}
	if blocks, lost := furniture(lines, 3, lay); len(blocks) != 0 || len(lost) != 0 || lay.Page.PageNumbers != nil {
		t.Errorf("a page number alone: %d blocks, lost %q", len(blocks), lost)
	}
	lay = &layout.Layout{}
	lines = nil
	for p := 1; p <= 3; p++ {
		lines = append(lines, ln(p, 0.5, at(1, "Head page "+strconv.Itoa(p))))
	}
	if furniture(lines, 3, lay); lay.Page.PageNumbers == nil || *lay.Page.PageNumbers {
		t.Error("a header with the page number leaves InQuire's own on")
	}
}

// Page 1's own furniture at its head and at its foot are two frames,
// not one as tall as the page.
func TestFirstPageRegions(t *testing.T) {
	lay := &layout.Layout{}
	lines := []Line{ln(1, 0.6, at(1, "Letterhead")), ln(1, 10.8, at(1, "Registered office"))}
	if blocks, _ := furniture(lines, 1, lay); len(blocks) != 2 || len(lay.AnchoredFrames) != 2 ||
		lay.AnchoredFrames[0].Region != layout.RegionHeader || lay.AnchoredFrames[1].Region != layout.RegionFooter {
		t.Errorf("frames %+v", lay.AnchoredFrames)
	}
}
