package render

import (
	"bytes"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

const manuscript = `+++
[meta]
title = "The Lighthouse"
author = "A. Keeper"
[layout.page]
title-page = true
notes = "end"
+++
# One

The wind came in.[^1]

{.PageBreak}
# Two

The rain followed.[^2]

[^1]: Not even the fishermen.

[^2]: Nor the ferry.
`

// layout.toml's title page is a page of its own before the text, the
// title and the author on it, unnumbered: the layout's and the page
// report's pages are the text's. Its notes print after the text.
func TestTitlePageAndEndNotes(t *testing.T) {
	b, err := bundle.Parse(manuscript)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	res, err := PDF(b, &buf, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Drawing.Pages) != 3 || len(res.Pages) != 2 {
		t.Fatalf("%d pages, %d in the report; want 3 and 2", len(res.Drawing.Pages), len(res.Pages))
	}
	title := texts(res.Drawing.Pages[0])
	if find(title, "Lighthouse") == nil || find(title, "Keeper") == nil || find(title, "1") != nil {
		t.Errorf("title page: %v", title)
	}
	one, two := texts(res.Drawing.Pages[1]), texts(res.Drawing.Pages[2])
	if find(one, "One") == nil || find(one, "fishermen") != nil {
		t.Errorf("page 1 (the text's): %v", one)
	}
	if find(two, "fishermen") == nil || find(two, "ferry") == nil || find(two, "2") == nil {
		t.Errorf("the notes at the end, the page numbered 2: %v", two)
	}
	if res.Pages[0].First == "" || res.Pages[1].First == "" {
		t.Errorf("page report: %+v", res.Pages)
	}
	if !bytes.Contains(inflatedPDF(t, buf.Bytes()), []byte("/PageLabels")) {
		t.Error("no page labels (the title page's, then 1…)")
	}
}

// A note referred to twice is one note: printed once, its number kept.
func TestNoteReferredTwice(t *testing.T) {
	b, err := bundle.Parse("A claim.[^a] Again.[^a]\n\n[^a]: The one note.\n")
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	res, err := PDF(b, &buf, Options{})
	if err != nil {
		t.Fatal(err)
	}
	notes, ones := 0, 0
	for _, tx := range texts(res.Drawing.Pages[0]) {
		if tx.Text == "note." {
			notes++
		}
		if tx.Text == "1" {
			ones++
		}
	}
	if notes != 1 || ones != 2 {
		t.Errorf("the note printed %d times, its number %d times in the text (want 1, 2)", notes, ones)
	}
}
