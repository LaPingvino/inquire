package pdfread

import (
	"image"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/tompouce"
)

// rolePage is a page of one region per (role, confidence, text) at
// 300dpi, lines a third of an inch apart from y=300px.
func rolePage(specs ...struct {
	role tompouce.BlockRole
	conf float64
	text string
},
) *tompouce.Page {
	p := &tompouce.Page{Bounds: image.Rect(0, 0, 2550, 3300), DPI: 300}
	for i, sp := range specs {
		y := 300 + i*100
		var words []tompouce.Word
		x := 300
		for _, w := range strings.Fields(sp.text) {
			words = append(words, tompouce.Word{Text: w, Confidence: 0.95,
				Box: image.Rect(x, y, x+30*len(w), y+45)})
			x += 30*len(w) + 30
		}
		kind := tompouce.RegionText
		switch sp.role {
		case tompouce.BlockHeader:
			kind = tompouce.RegionHeader
		case tompouce.BlockFooter:
			kind = tompouce.RegionFooter
		case tompouce.BlockCaption:
			kind = tompouce.RegionCaption
		case tompouce.BlockTable:
			kind = tompouce.RegionTable
		}
		p.Regions = append(p.Regions, tompouce.Region{
			Kind: kind, Role: sp.role, Confidence: sp.conf, Order: i,
			Box:   image.Rect(300, y, x, y+45),
			Lines: []tompouce.Line{{Box: image.Rect(300, y, x, y+45), Words: words}},
		})
	}
	return p
}

type roleSpec = struct {
	role tompouce.BlockRole
	conf float64
	text string
}

// A header/footer block at the engine's confidence is furniture on
// that evidence; below the threshold the role is carried but the
// line stays in the body for repetition to judge.
func TestStructuredHeaderFooterThreshold(t *testing.T) {
	lines := StructuredLines(1, rolePage(
		roleSpec{tompouce.BlockHeader, 0.65, "Running Head"},
		roleSpec{tompouce.BlockBody, 0.7, "Body text here"},
		roleSpec{tompouce.BlockFooter, 0.4, "Maybe footer"},
	))
	if len(lines) != 3 {
		t.Fatalf("lines = %d, want 3", len(lines))
	}
	if !lines[0].Artifact || lines[0].Role != "header" || lines[0].RoleConfidence != 0.65 {
		t.Errorf("header line = %+v, want Artifact header at 0.65", lines[0])
	}
	if lines[2].Artifact || lines[2].Role != "footer" {
		t.Errorf("low-confidence footer = %+v, want role carried, not Artifact", lines[2])
	}
	body, furn := proseSplit([][]Line{lines})
	if len(furn) != 1 || len(body) != 2 {
		t.Errorf("body %d furniture %d, want 2 and 1", len(body), len(furn))
	}
}

// A heading block the structure stage measured is a heading in
// prose even at body size; below threshold, or ending as a
// sentence, it is not.
func TestStructuredHeadingRole(t *testing.T) {
	page := func(conf float64, head string) Prose {
		ls := StructuredLines(1, rolePage(
			roleSpec{tompouce.BlockHeading, conf, head},
			roleSpec{tompouce.BlockBody, 0.7, "Ordinary body text follows here now"},
			roleSpec{tompouce.BlockBody, 0.7, "and more body text to set the size"},
		))
		return proseOf([][]Line{ls})
	}
	if got := page(0.85, "Chapter One"); len(got) == 0 || got[0].Heading == 0 {
		t.Errorf("heading at 0.85 = %+v, want a heading block", got)
	}
	if got := page(0.6, "Chapter One"); len(got) == 0 || got[0].Heading != 0 {
		t.Errorf("weight-only heading at 0.6 = %+v, want no heading", got)
	}
	if got := page(0.85, "A sentence ends here."); len(got) == 0 || got[0].Heading != 0 {
		t.Errorf("sentence-ending heading role = %+v, want no heading", got)
	}
}

// A dialogue measure is its own prose block, marked, not merged
// into the action around it.
func TestStructuredDialogueBlock(t *testing.T) {
	ls := StructuredLines(1, rolePage(
		roleSpec{tompouce.BlockBody, 0.7, "Action line one is here"},
		roleSpec{tompouce.BlockDialogue, 0.7, "Spoken words"},
		roleSpec{tompouce.BlockBody, 0.7, "Action resumes after it"},
	))
	got := proseOf([][]Line{ls})
	if len(got) != 3 || got[1].Role != "dialogue" || got[1].Text != "Spoken words" {
		t.Fatalf("prose = %+v, want dialogue its own marked block", got)
	}
}

// A caption is its own block; in the guessed document it attaches
// to the picture beside it as its title, and alone it is a caption
// paragraph.
func TestStructuredCaption(t *testing.T) {
	ls := StructuredLines(1, rolePage(
		roleSpec{tompouce.BlockBody, 0.7, "Body text before the figure"},
		roleSpec{tompouce.BlockCaption, 0.6, "Figure one caption"},
		roleSpec{tompouce.BlockBody, 0.7, "Body text after the figure"},
	))
	got := proseOf([][]Line{ls})
	if len(got) != 3 || got[1].Role != "caption" {
		t.Fatalf("prose = %+v, want caption its own block", got)
	}
	// caption line stands at y=400px=1.33in baseline; a picture just
	// above it on the page
	lay := &Layout{Pages: []PageLayout{{Number: 1, Width: 8.5, Height: 11, Lines: ls,
		Pictures: []Picture{{Page: 1, Box: Box{Left: 1, Top: 1.2, Right: 3, Bottom: 1.35},
			Data: []byte{1}, Ext: ".png"}}}}}
	blocks := guessed(lay, map[string][]byte{})
	found := false
	for _, b := range blocks {
		for _, in := range b.Inlines {
			if in.Title == "Figure one caption" {
				found = true
			}
		}
		if strings.Contains(plain(b.Inlines), "Figure one caption") {
			t.Errorf("caption left as its own paragraph beside its picture: %+v", b)
		}
	}
	if !found {
		t.Errorf("caption not attached to picture: %+v", blocks)
	}
	// no picture: a caption paragraph, classed
	lay.Pages[0].Pictures = nil
	blocks = guessed(lay, map[string][]byte{})
	found = false
	for _, b := range blocks {
		if len(b.Attr.Classes) == 1 && b.Attr.Classes[0] == "caption" {
			found = true
		}
	}
	if !found {
		t.Errorf("unclaimed caption not a caption paragraph: %+v", blocks)
	}
}

// Table cells keep their row and column through the adapter (same
// baseline, not merged into one line), prose Rows, and the guessed
// model table.
func TestStructuredTable(t *testing.T) {
	cell := func(text string, row, col, x, y int) tompouce.Cell {
		return tompouce.Cell{Row: row, Column: col, Box: image.Rect(x, y, x+200, y+45),
			Lines: []tompouce.Line{{Box: image.Rect(x, y, x+200, y+45), Role: tompouce.LineTableCell,
				Words: []tompouce.Word{{Text: text, Confidence: 0.95, Box: image.Rect(x, y, x+150, y+45)}}}}}
	}
	p := &tompouce.Page{Bounds: image.Rect(0, 0, 2550, 3300), DPI: 300,
		Regions: []tompouce.Region{{Kind: tompouce.RegionTable, Role: tompouce.BlockTable,
			Confidence: 0.8, Order: 0, Cells: []tompouce.Cell{
				cell("Name", 0, 0, 300, 300), cell("Count", 0, 1, 700, 300),
				cell("Apples", 1, 0, 300, 400), cell("12", 1, 1, 700, 400),
			}}}}
	ls := StructuredLines(1, p)
	if len(ls) != 4 {
		t.Fatalf("lines = %d, want 4 cell lines unmerged", len(ls))
	}
	if ls[3].CellRow != 2 || ls[3].CellColumn != 2 || ls[3].Role != "table" {
		t.Errorf("cell line = %+v, want row 2 column 2 table", ls[3])
	}
	got := proseOf([][]Line{ls})
	if len(got) != 1 || got[0].Role != "table" || len(got[0].Rows) != 2 ||
		got[0].Rows[1][0] != "Apples" || got[0].Rows[1][1] != "12" {
		t.Fatalf("prose = %+v, want one table block with its rows", got)
	}
	if md := got.Markdown(); !strings.Contains(md, "| Name | Count |") ||
		!strings.Contains(md, "| Apples | 12 |") {
		t.Errorf("markdown table:\n%s", md)
	}
	lay := &Layout{Pages: []PageLayout{{Number: 1, Lines: ls}}}
	blocks := guessed(lay, map[string][]byte{})
	if len(blocks) != 1 || blocks[0].Kind != model.Table {
		t.Fatalf("guessed = %+v, want one table block", blocks)
	}
	if len(blocks[0].Rows) != 3 || plain(blocks[0].Rows[2][0]) != "Apples" {
		t.Errorf("model table rows = %+v, want empty header over the cells", blocks[0].Rows)
	}
}

// Spot-classified ink makes the word over it suspect whatever its
// shape; text-classified ink (punctuation in a line band) and a
// spot the engine is unsure of do not.
func TestStructuredSpotInkSuspect(t *testing.T) {
	word := func(text string, x int) tompouce.Word {
		return tompouce.Word{Text: text, Confidence: 0.95, Box: image.Rect(x, 300, x+150, 345)}
	}
	p := &tompouce.Page{Bounds: image.Rect(0, 0, 2550, 3300), DPI: 300,
		Regions: []tompouce.Region{{Kind: tompouce.RegionText, Role: tompouce.BlockBody,
			Confidence: 0.7, Order: 0, Lines: []tompouce.Line{
				{Box: image.Rect(300, 300, 1200, 345),
					Words: []tompouce.Word{word("clean", 300), word("spotty", 600), word(".", 900)}},
			}}},
		Structure: &tompouce.Structure{Ink: []tompouce.ClassifiedInk{
			{Box: image.Rect(620, 305, 700, 345), Class: tompouce.InkSpot, Confidence: 0.9},
			{Box: image.Rect(920, 320, 940, 345), Class: tompouce.InkText, Confidence: 0.9},
			{Box: image.Rect(340, 310, 370, 340), Class: tompouce.InkSpot, Confidence: 0.5},
		}}}
	ls := StructuredLines(1, p)
	suspect := map[string]bool{}
	for _, l := range ls {
		for _, r := range l.Runs {
			for _, sp := range r.Spans {
				suspect[sp.Text] = sp.Suspect
			}
		}
	}
	if suspect["clean"] || !suspect["spotty"] || suspect["."] {
		t.Errorf("suspect = %v, want only the word mostly covered by sure spot ink", suspect)
	}
}

// Two real columns read column by column (the structure blocks'
// suggested order), not baseline by baseline; a short second
// cluster is not a column page and keeps found order.
func TestStructuredColumnMajor(t *testing.T) {
	build := func(perColumn int) *tompouce.Page {
		p := &tompouce.Page{Bounds: image.Rect(0, 0, 2550, 3300), DPI: 300}
		st := &tompouce.Structure{}
		// blocks: left column block (order 0), right column (order 1);
		// regions in found order interleaving the columns per baseline
		st.Blocks = []tompouce.StructureBlock{
			{Role: tompouce.BlockBody, Order: 0, Column: 0},
			{Role: tompouce.BlockBody, Order: 1, Column: 1},
		}
		for c := 0; c < 2; c++ {
			col := tompouce.StructureColumn{Index: c}
			for i := 0; i < perColumn; i++ {
				col.LineIndexes = append(col.LineIndexes, i)
			}
			st.Columns = append(st.Columns, col)
		}
		p.Structure = st
		for i := 0; i < perColumn; i++ {
			y := 300 + i*100
			for c := 0; c < 2; c++ {
				x := 300 + c*1000
				text := string(rune('a' + i))
				if c == 1 {
					text = string(rune('A' + i))
				}
				p.Regions = append(p.Regions, tompouce.Region{
					Kind: tompouce.RegionText, Role: tompouce.BlockBody, Confidence: 0.7,
					Order: len(p.Regions),
					Lines: []tompouce.Line{{Box: image.Rect(x, y, x+300, y+45),
						Block: c, Column: c,
						Words: []tompouce.Word{{Text: "col" + text, Confidence: 0.95,
							Box: image.Rect(x, y, x+300, y+45)}}}},
				})
			}
		}
		return p
	}
	ls := StructuredLines(1, build(6))
	var texts []string
	for _, l := range ls {
		texts = append(texts, l.Text())
	}
	want := "cola colb colc cold cole colf colA colB colC colD colE colF"
	if strings.Join(texts, " ") != want {
		t.Errorf("column order = %v, want %s", texts, want)
	}
	if ls[0].Column != 1 || ls[6].Column != 2 || ls[0].Block != 1 || ls[6].Block != 2 {
		t.Errorf("column/block evidence lost: %+v … %+v", ls[0], ls[6])
	}
	ls = StructuredLines(1, build(3))
	texts = texts[:0]
	for _, l := range ls {
		for _, r := range l.Runs {
			texts = append(texts, r.Text)
		}
	}
	if strings.Join(texts, " ") != "cola colA colb colB colc colC" {
		t.Errorf("short clusters reordered: %v, want found order", texts)
	}
}

// Lines the engine grouped into different blocks are different
// prose blocks, however small the gap between them.
func TestStructuredBlockBreak(t *testing.T) {
	mk := func(text string, y float64, block int) Line {
		return Line{Page: 1, Y: y, Block: block, Role: "body",
			Runs: []Run{{X: 1, End: 6, Text: text, Size: 12}}}
	}
	got := proseOf([][]Line{{mk("First paragraph line", 1, 1), mk("Second paragraph line", 1.2, 2),
		mk("wrapped on", 1.4, 2)}})
	if len(got) != 2 || !strings.Contains(got[1].Text, "wrapped on") {
		t.Errorf("prose = %+v, want the block change to break, the wrap to join", got)
	}
}

// The RegionHints policy: furniture read without the dictionary by
// default, skipped only on the caller's say-so, everything else at
// page defaults.
func TestRegionHintsPolicy(t *testing.T) {
	head := tompouce.StructureBlock{Role: tompouce.BlockHeader, Confidence: 0.65}
	if o := regionHints(false)(head); o == nil || !o.NoDictionary || o.Skip {
		t.Errorf("default furniture hint = %+v, want NoDictionary, kept", o)
	}
	if o := regionHints(true)(head); o == nil || !o.Skip {
		t.Errorf("skip furniture hint = %+v, want Skip", o)
	}
	weak := tompouce.StructureBlock{Role: tompouce.BlockFooter, Confidence: 0.4}
	if o := regionHints(true)(weak); o != nil {
		t.Errorf("weak footer hint = %+v, want none", o)
	}
	for _, role := range []tompouce.BlockRole{tompouce.BlockBody, tompouce.BlockHeading,
		tompouce.BlockDialogue, tompouce.BlockTable, tompouce.BlockCaption} {
		if o := regionHints(false)(tompouce.StructureBlock{Role: role, Confidence: 0.9}); o != nil {
			t.Errorf("hint for %s = %+v, want page defaults", role, o)
		}
	}
}

// Style is InQuire's threshold on the primary evidence, not the
// engine's named call: a word the engine calls bold at Weight 1.4
// is not bold here (capitals run heavy), one at 1.5 is; Shear
// likewise. Unmeasured style (confidence 0) decides nothing, and
// the evidence itself rides on the span either way. Line evidence
// (baseline, cell width, x/cap height, ink, rise) lands too.
func TestStructuredWeightShear(t *testing.T) {
	word := func(text string, x int, weight, shear float64, conf float64) tompouce.Word {
		return tompouce.Word{Text: text, Confidence: 0.95, Weight: weight, Shear: shear,
			Style: tompouce.Style{Bold: weight >= 1.35, Italic: shear >= 0.12, Confidence: conf},
			Box:   image.Rect(x, 300, x+200, 345)}
	}
	note := word("2", 1500, 1, 0, 0.7)
	note.Rise = 30
	p := &tompouce.Page{Bounds: image.Rect(0, 0, 2550, 3300), DPI: 300,
		Regions: []tompouce.Region{{Kind: tompouce.RegionText, Role: tompouce.BlockBody,
			Confidence: 0.7, Order: 0, Lines: []tompouce.Line{
				{Box: image.Rect(300, 300, 1700, 345), Baseline: 340, Size: 50,
					XHeight: 25, CapHeight: 35, CellWidth: 30, Ink: "#2040c0",
					Words: []tompouce.Word{
						word("heavy", 300, 1.4, 0, 0.8),
						word("bold", 600, 1.5, 0, 0.8),
						word("slanted", 900, 1, 0.2, 0.8),
						word("italic", 1200, 1, 0.7, 0.8),
						note,
					}},
			}}}}
	ls := StructuredLines(1, p)
	if len(ls) != 1 {
		t.Fatalf("lines = %d, want 1", len(ls))
	}
	l := ls[0]
	if l.Y != 340.0/300 || l.CellWidth != 0.1 || l.XHeight != 6 || l.CapHeight != 8.4 {
		t.Errorf("line evidence Y=%v cell=%v xh=%v cap=%v", l.Y, l.CellWidth, l.XHeight, l.CapHeight)
	}
	byText := map[string]Span{}
	for _, r := range l.Runs {
		for _, sp := range r.Spans {
			byText[sp.Text] = sp
		}
	}
	if byText["heavy"].Bold || !byText["bold"].Bold {
		t.Errorf("bold threshold: heavy=%v bold=%v, want false/true",
			byText["heavy"].Bold, byText["bold"].Bold)
	}
	if byText["slanted"].Italic || !byText["italic"].Italic {
		t.Errorf("italic threshold: slanted=%v italic=%v, want false/true",
			byText["slanted"].Italic, byText["italic"].Italic)
	}
	if byText["bold"].Weight != 1.5 || byText["italic"].Shear != 0.7 {
		t.Errorf("primary evidence lost: %+v %+v", byText["bold"], byText["italic"])
	}
	if byText["2"].Rise != 0.1 {
		t.Errorf("footnote marker rise = %v, want 0.1in", byText["2"].Rise)
	}
	if byText["heavy"].Ink != "#2040c0" {
		t.Errorf("line ink fallback = %q, want #2040c0", byText["heavy"].Ink)
	}
}

// Info narration is filtered by kind, caveats stay; a page without
// details keeps its warnings.
func TestPageWarningsFilter(t *testing.T) {
	p := &tompouce.Page{
		Warnings: []string{"real LSTM engine", "structure: 3 blocks", "2 junk line(s) suppressed"},
		WarningDetails: []tompouce.Warning{
			{Kind: "info", Severity: tompouce.SeverityInfo, Text: "real LSTM engine"},
			{Kind: "info", Severity: tompouce.SeverityInfo, Text: "structure: 3 blocks"},
			{Kind: "suppression", Severity: tompouce.SeverityInfo, Text: "2 junk line(s) suppressed"},
		}}
	got := pageWarnings(p)
	if len(got) != 1 || got[0] != "2 junk line(s) suppressed" {
		t.Errorf("pageWarnings = %v, want only the caveat", got)
	}
	if got := pageWarnings(&tompouce.Page{Warnings: []string{"a", "b"}}); len(got) != 2 {
		t.Errorf("no details: %v, want both kept", got)
	}
}

// Header-role lines whose OCR text varies page to page still
// promote to one running frame, on role and place; the frame text
// is the reading most pages agree on, and nothing is said lost.
func TestStructuredFurnitureVaryingText(t *testing.T) {
	var pages [][]Line
	heads := []string{"THE STORY", "THE STORY", "THE ST0RY", "THE STORY", "THE STORY", "THE STORY"}
	for i, h := range heads {
		ls := StructuredLines(i+1, rolePage(
			roleSpec{tompouce.BlockHeader, 0.65, h},
			roleSpec{tompouce.BlockBody, 0.7, "Body text of the page"},
			roleSpec{tompouce.BlockFooter, 0.65, "7"},
		))
		// the footer stands at the page's foot, the page number its own
		ls[2].Y = 10.5
		ls[2].Runs[0].Text = string(rune('1' + i))
		ls[2].Runs[0].Spans[0].Text = ls[2].Runs[0].Text
		pages = append(pages, ls)
	}
	lay := &Layout{}
	for i, ls := range pages {
		lay.Pages = append(lay.Pages, PageLayout{Number: i + 1, Width: 8.5, Height: 11, Lines: ls})
	}
	b := lay.Bundle()
	if b.Layout == nil || len(b.Layout.AnchoredFrames) != 1 {
		t.Fatalf("frames = %+v, want one running header frame", b.Layout)
	}
	for _, n := range b.Notes {
		if strings.Contains(n, "not kept") {
			t.Errorf("furniture said lost despite role evidence: %s", n)
		}
	}
	found := false
	for _, bl := range b.Doc.Blocks {
		if strings.Contains(plain(bl.Inlines), "THE STORY") {
			found = true
		}
		for _, c := range bl.Children {
			if strings.Contains(plain(c.Inlines), "THE STORY") {
				found = true
			}
		}
	}
	if !found {
		t.Error("running head text not in the frame")
	}
}

// A dialogue block's capitals (a speaker's name, heavy strokes and
// all) are not a heading.
func TestDialogueCapitalsNotHeading(t *testing.T) {
	ls := StructuredLines(1, rolePage(
		roleSpec{tompouce.BlockBody, 0.7, "Action line one is here"},
		roleSpec{tompouce.BlockDialogue, 0.7, "RIPLEY"},
		roleSpec{tompouce.BlockDialogue, 0.7, "Spoken words follow"},
		roleSpec{tompouce.BlockBody, 0.7, "Action resumes after it"},
	))
	for i := range ls[1].Runs {
		ls[1].Runs[i].Bold = true
	}
	got := proseOf([][]Line{ls})
	for _, b := range got {
		if b.Heading > 0 {
			t.Errorf("dialogue capitals became a heading: %+v", got)
		}
	}
}
