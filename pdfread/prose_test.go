package pdfread

import (
	"testing"
)

func TestJoinLine(t *testing.T) {
	for _, c := range []struct{ a, b, want string }{
		{"the light-", "house", "the lighthouse"},
		{"a well-", "Known", "a well-Known"},   // a hyphenated name broken at its hyphen
		{"the self-", "made", "the self-made"}, // spelt so elsewhere
		{"Dutch-", "speaking", "Dutch-speaking"},
		{"at https://x.org/a-", "b", "at https://x.org/a-b"},
		{"a 20-", "year", "a 20-year"},
		{"ends -", "next", "ends - next"},
		{"broken\u00ad", "word", "brokenword"},
		{"a", "b", "a b"},
	} {
		ws := words("a self-made man, the self-made woman, a selfmade one", "Dutch")
		if got := joinLine(c.a, c.b, ws); got != c.want {
			t.Errorf("joinLine(%q, %q) = %q, want %q", c.a, c.b, got, c.want)
		}
	}
}

func TestProseMarkdownEscapes(t *testing.T) {
	p := Prose{{Text: "# not a heading"}, {Text: "1. not a list, *nor* this"}, {List: "3)", Text: "an item"}}
	want := "\\# not a heading\n\n1\\. not a list, \\*nor\\* this\n\n3. an item\n"
	if got := p.Markdown(); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// Lines without sizes (as OCR may give them) still make paragraphs: a
// short last line ends one, a page break does not.
func TestProseWithoutSizes(t *testing.T) {
	full := func(page int, y float64, text string) Line {
		return Line{Page: page, Y: y, Runs: []Run{{X: 1, End: 7.4, Text: text}}}
	}
	short := func(page int, y float64, text string) Line {
		return Line{Page: page, Y: y, Runs: []Run{{X: 1, End: 3, Text: text}}}
	}
	pages := [][]Line{
		{full(1, 1, "One two"), full(1, 1.2, "three four"), short(1, 1.4, "five."), full(1, 1.6, "Six seven"), full(1, 1.8, "eight"), short(1, 10.5, "1")},
		{full(2, 1, "nine ten"), short(2, 1.2, "eleven."), short(2, 10.5, "2")},
	}
	got := proseOf(pages).Markdown()
	want := "One two three four five.\n\nSix seven eight nine ten eleven.\n"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	// a chapter's number in large type at the top of a page is kept
	big := func(page int, y float64, text string) Line {
		return Line{Page: page, Y: y, Runs: []Run{{X: 1, End: 1.5, Text: text, Size: 24}}}
	}
	sized := func(l Line) Line { l.Runs[0].Size = 12; return l }
	pages = [][]Line{
		{big(1, 1, "IV"), sized(full(1, 1.6, "One two")), sized(short(1, 1.8, "three.")), sized(short(1, 10.5, "12"))},
	}
	got = proseOf(pages).Markdown()
	want = "# IV\n\nOne two three.\n"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// OCR's lines get their size from Tesseract's x_size, the line's height,
// so a heading stands out from the text.
func TestHOCRSizes(t *testing.T) {
	hocr := `<span class='ocr_line' title="bbox 100 100 900 160; baseline 0 -10; x_size 60; x_descenders 12; x_ascenders 15">` +
		`<span class='ocrx_word' title='bbox 100 100 400 160; x_wconf 95'>Chapter</span></span>` +
		`<span class='ocr_line' title="bbox 100 300 900 330; baseline 0 -5; x_size 30">` +
		`<span class='ocrx_word' title='bbox 100 300 300 330; x_wconf 95'>Some</span>` +
		`<span class='ocrx_word' title='bbox 310 300 400 330; x_wconf 95'>text.</span></span>`
	ls := HOCRLines(1, hocr, 300)
	if len(ls) != 2 || lineSize(ls[0]) != 14.4 || lineSize(ls[1]) != 7.2 {
		for _, l := range ls {
			t.Logf("%q %.1f", l.Text(), lineSize(l))
		}
		t.Fatal("sizes not read")
	}
}

// A tagged PDF's paragraph joins a word broken at a line's end with a
// word processor's hyphen, and keeps a hyphenated word's.
func TestTaggedHyphens(t *testing.T) {
	tg := &tagged{words: words("example")}
	ls := []Line{ln(1, 1, at(1, "an ex-")), ln(1, 1.2, at(1, "ample of Anglo-")), ln(1, 1.4, at(1, "Saxon text"))}
	if got := plain(tg.inlines(ls)); got != "an example of Anglo-Saxon text" {
		t.Errorf("got %q", got)
	}
}
