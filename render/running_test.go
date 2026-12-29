package render

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

const bookSrc = `+++
[meta]
title = "La Libro"
[styles.paragraph.Heading1]
based-on = "Normal"
size = 20
page-break-before = "recto"
[styles.paragraph.Heading2]
based-on = "Heading1"
size = 14
page-break-before = false
[layout.page]
paper = "432pt×648pt"
margins = "58pt 52pt 62pt 52pt"
mirror-margins = true
header-recto = "S: {{section}}"
header-verso = "T: {{title}}"
footer = "F {{page}}"
number-format = "lower-roman"
pad-pages = 4
[layout.parts.body]
start = "right"
numbering = { restart = 1, format = "decimal" }
+++
# Antaŭparolo

Front.

# Unua {part=body}

One.

{.PageBreak}
Verso page.

{.PageBreak}
Recto page.

## Mid

Under mid.

# Dua

Two.
`

// pageText is what page i (from 0) prints, a word at a time joined.
func pageText(res *Result, i int) string {
	var all string
	for _, x := range texts(res.Drawing.Pages[i]) {
		all += x.Text + " "
	}
	return strings.Join(strings.Fields(all), " ")
}

// Breaks to a recto put in blank pages; the count is padded; running
// heads take the side's text and leave opening pages (their foot kept)
// and blank ones; {{section}} is the heading in force; a part restarts
// the numbers in its own form.
func TestRunningHeads(t *testing.T) {
	b, err := bundle.Parse(bookSrc)
	if err != nil {
		t.Fatal(err)
	}
	var pdf bytes.Buffer
	res, err := PDF(b, &pdf, Options{})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"Antaŭparolo Front. F i", // opening: no head
		"",                       // blank: the next is a recto
		"Unua One. F 1",          // part restarts at 1, decimal
		"Verso page. T: La Libro F 2",
		"Recto page. Mid Under mid. S: Unua F 3",
		"", // blank before Dua's recto
		"Dua Two. F 5",
		"", // padded to 8
	}
	if len(res.Drawing.Pages) != len(want) {
		t.Fatalf("%d pages, want %d", len(res.Drawing.Pages), len(want))
	}
	for i, w := range want {
		if got := pageText(res, i); got != w {
			t.Errorf("page %d: %q, want %q", i+1, got, w)
		}
	}
	if got := res.Blank; len(got) != 3 || got[0] != 2 || got[1] != 6 || got[2] != 8 {
		t.Errorf("blank pages %v, want [2 6 8]", got)
	}
	if !bytes.Contains(inflatedPDF(t, pdf.Bytes()), []byte("/PageLabels << /Nums [ 0 << /S /r >> 2 << /S /D >> ]")) {
		t.Error("page labels: no roman run then decimal from page 3")
	}
}

// page-break-before = "verso" starts on the next even page.
func TestPageBreakSides(t *testing.T) {
	b, err := bundle.Parse("+++\n[styles.paragraph.Chapter]\nbased-on = \"Normal\"\npage-break-before = true\n+++\nA\n\n{page-break-before=verso}\nB\n")
	if err != nil {
		t.Fatal(err)
	}
	res, err := PDF(b, &bytes.Buffer{}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if n := len(res.Drawing.Pages); n != 2 || pageText(res, 1) == "" {
		t.Errorf("verso break: %d pages, page 2 %q", n, pageText(res, min(1, n-1)))
	}
}

// {{section}} on a page is the level-1 heading first begun on it, else
// the one in force; a new level-1 heading clears the level-2 one.
func TestRunningHeading(t *testing.T) {
	rn := newRunning()
	rn.heads = []headAt{{3, 1, "A"}, {3, 2, "a1"}, {5, 2, "a2"}, {5, 1, "B"}, {6, 2, "b1"}}
	for _, c := range []struct {
		page, level int
		want        string
	}{{2, 1, ""}, {3, 1, "A"}, {4, 1, "A"}, {4, 2, "a1"}, {5, 1, "B"}, {5, 2, "a2"}, {6, 2, "b1"}, {7, 1, "B"}} {
		if got := rn.heading(c.page, c.level); got != c.want {
			t.Errorf("page %d level %d: %q, want %q", c.page, c.level, got, c.want)
		}
	}
}
