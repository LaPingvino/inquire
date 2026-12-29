package pdfread

import (
	"context"
	"image"
	"strings"
	"testing"

	"github.com/LaPingvino/tompouce"
)

// structuredFixture is a page as tompouce reports one: a header
// region, a bold coloured heading line, body with a suspect speck
// and a low-confidence real word with alternatives, a footer region.
// 300 dpi, so 300px = 1in.
func structuredFixture() *tompouce.Page {
	word := func(text string, x, y, w, h int, conf float64) tompouce.Word {
		return tompouce.Word{Text: text, Confidence: conf,
			Box: image.Rect(x, y, x+w, y+h)}
	}
	heading := word("Chapter", 300, 300, 300, 60, 0.97)
	heading.Style = tompouce.Style{Bold: true, Confidence: 0.9}
	heading.Weight = 1.6 // the primary evidence InQuire thresholds
	heading.Ink = "#2040c0"
	one := word("One", 630, 300, 150, 60, 0.96)
	one.Style = tompouce.Style{Bold: true, Confidence: 0.9}
	one.Weight = 1.6
	one.Ink = "#2040c0"
	speck := word("~", 300, 600, 30, 30, 0.21)
	real := word("wrld", 360, 600, 150, 45, 0.42)
	real.Alternatives = []tompouce.Alternative{{Text: "world", Confidence: 0.4}}
	note := word("1", 540, 585, 24, 30, 0.9)
	note.Rise = 30 // raised 0.1in: a footnote marker
	return &tompouce.Page{
		Bounds: image.Rect(0, 0, 2550, 3300), DPI: 300,
		Regions: []tompouce.Region{
			{Kind: tompouce.RegionFooter, Order: 2, Lines: []tompouce.Line{
				{Box: image.Rect(1200, 3150, 1350, 3195), Words: []tompouce.Word{word("12", 1200, 3150, 150, 45, 0.99)}},
			}},
			{Kind: tompouce.RegionHeader, Order: 0, Lines: []tompouce.Line{
				{Box: image.Rect(300, 90, 900, 135), Words: []tompouce.Word{
					word("Running", 300, 90, 240, 45, 0.98), word("Head", 570, 90, 180, 45, 0.98)}},
			}},
			{Kind: tompouce.RegionText, Order: 1, Lines: []tompouce.Line{
				{Box: image.Rect(300, 300, 780, 360), Size: 75, Words: []tompouce.Word{heading, one}},
				{Box: image.Rect(300, 585, 564, 645), Words: []tompouce.Word{speck, real, note}},
			}},
		},
	}
}

func TestStructuredLines(t *testing.T) {
	lines := StructuredLines(3, structuredFixture())
	if len(lines) != 4 {
		t.Fatalf("lines = %d, want 4", len(lines))
	}
	// reading order by region Order, not slice order
	if lines[0].Text() != "Running Head" || lines[3].Text() != "12" {
		t.Fatalf("order = %q … %q, want header first, footer last", lines[0].Text(), lines[3].Text())
	}
	// header/footer regions are furniture on the engine's evidence
	for _, l := range []Line{lines[0], lines[3]} {
		if !l.Artifact {
			t.Errorf("%q (%s) not Artifact", l.Text(), l.Region)
		}
	}
	if lines[1].Artifact || lines[1].Region != "text" {
		t.Errorf("heading line Artifact=%v Region=%q", lines[1].Artifact, lines[1].Region)
	}
	// heading evidence: bold, ink, size in points (75px @300dpi = 18pt)
	h := lines[1].Runs[0]
	if !h.Bold || h.Size != 18 || h.Inks["#2040c0"] == 0 {
		t.Errorf("heading run = %+v, want bold 18pt inked", h)
	}
	if h.X != 1 || lines[1].Y != 360.0/300 {
		t.Errorf("heading at x=%v y=%v, want 1in, 1.2in", h.X, lines[1].Y)
	}
	// confidence kept, alternatives on the span, speck suspect, the
	// low-confidence real word not
	body := lines[2]
	if body.Confidence <= 0 {
		t.Error("body line confidence dropped")
	}
	var speck, real, note *Span
	for _, r := range body.Runs {
		for i := range r.Spans {
			switch r.Spans[i].Text {
			case "~":
				speck = &r.Spans[i]
			case "wrld":
				real = &r.Spans[i]
			case "1":
				note = &r.Spans[i]
			}
		}
	}
	if speck == nil || !speck.Suspect {
		t.Errorf("speck span = %+v, want suspect", speck)
	}
	if real == nil || real.Suspect || len(real.Alternatives) != 1 || real.Alternatives[0] != "world" {
		t.Errorf("real span = %+v, want not suspect, alternative world", real)
	}
	if note == nil || note.Rise != 0.1 {
		t.Errorf("note span = %+v, want rise 0.1in", note)
	}
}

// The furniture promotion: header/footer-region lines leave the body
// and become header/footer frames, without repetition having to
// prove them (one page is enough here).
func TestStructuredFurniturePromotion(t *testing.T) {
	var pages [][]Line
	for p := 1; p <= 3; p++ {
		ls := StructuredLines(p, structuredFixture())
		for i := range ls { // body differs per page, as a book's does
			if ls[i].Region == "text" {
				ls[i].Runs[0].Text += " page" + string(rune('a'+p))
			}
		}
		pages = append(pages, ls)
	}
	body, furn := proseSplit(pages)
	for _, l := range body {
		if l.Region == "header" || l.Region == "footer" {
			t.Errorf("furniture in body: %q", l.Text())
		}
	}
	if len(furn) != 6 {
		t.Fatalf("furniture lines = %d, want 6 (header+footer × 3 pages)", len(furn))
	}
}

// An OCR engine without structured evidence still reads through
// hOCR, and a StructuredOCR is preferred by the reading path: the
// same engine wrapped to hide ReadPage loses confidence, unwrapped
// keeps it. (Model-less baseline: it says so in warnings, which the
// reading path surfaces.)
func TestStructuredPreferredOverHOCR(t *testing.T) {
	b := NewBuiltinOCR(nil, "en")
	page, err := b.ReadPage(context.Background(), inkImage(), 300)
	if err != nil {
		t.Fatal(err)
	}
	lines := StructuredLines(1, page)
	if len(lines) == 0 || !strings.Contains(lines[0].Text(), "tompouce") {
		t.Fatalf("structured baseline lines = %+v", lines)
	}
	if len(page.Warnings) == 0 {
		t.Error("baseline warnings lost")
	}
}

// A scene number in the margin stands on the heading's baseline:
// one line, runs apart, as HOCRLines makes of Tesseract's lines.
func TestStructuredMarginNumberMerges(t *testing.T) {
	p := &tompouce.Page{Bounds: image.Rect(0, 0, 2550, 3300), DPI: 300,
		Regions: []tompouce.Region{{Kind: tompouce.RegionText, Order: 0, Lines: []tompouce.Line{
			{Box: image.Rect(150, 300, 210, 345), Words: []tompouce.Word{
				{Text: "12", Confidence: 0.9, Box: image.Rect(150, 300, 210, 345)}}},
			{Box: image.Rect(900, 300, 1500, 345), Words: []tompouce.Word{
				{Text: "INT.", Confidence: 0.95, Box: image.Rect(900, 300, 1050, 345)},
				{Text: "ROOM", Confidence: 0.95, Box: image.Rect(1080, 300, 1500, 345)}}},
		}}}}
	lines := StructuredLines(1, p)
	if len(lines) != 1 || len(lines[0].Runs) != 2 || lines[0].Text() != "12 INT. ROOM" {
		t.Fatalf("lines = %+v, want one line '12 INT. ROOM' in two runs", lines)
	}
}
