package render

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/internal/office/officetest"
)

// streamingFixture is a book in miniature, everything that makes a
// page hard to finish: a title page, a table of contents with page
// numbers, a running head with the section and a foot with the page
// count (both settle first), headings linked from the contents and
// the text, footnotes, a table, a picture, a list, and a boxed div
// long enough to break over pages (its background is drawn under its
// lines, a part a page).
func streamingFixture(t *testing.T) *bundle.Bundle {
	t.Helper()
	var src strings.Builder
	src.WriteString(`+++
[meta]
title = "The Long Book"
author = "A. Keeper"
[layout.page]
paper = "A5"
title-page = true
header = "{{section}}"
footer = "{{page}} of {{pages}}"
[styles.paragraph.Tip]
background = "#EEF6F3"
border-left = "4pt solid #007A33"
padding = "6pt 8pt"
+++
::: toc {title="Contents"}
:::

# First Light {#first}

The wind came in over the water, and the keeper trimmed the lamp
and wrote the weather in the book, as keepers had done before
him.[^wind] See [the second chapter](#second) and
[the harbour office](https://example.org/harbour).

![The lamp](assets/star.png){width=2cm}

| Hour | Wind | Sea |
| --- | --- | --- |
| 0 | NW | slight |
| 6 | N | moderate |
| 12 | NE | rough |

- trim the lamp
- wind the clock
- write the weather

:::: Tip
`)
	for i := range 30 {
		fmt.Fprintf(&src, "A boxed paragraph %d, long enough that the box breaks over a page and its background is drawn under the lines on each.\n\n", i)
	}
	src.WriteString(`::::

# Second Watch {#second}

The rain followed, and the ferry did not come.[^ferry]

`)
	for i := range 40 {
		fmt.Fprintf(&src, "Paragraph %d of the second watch, with words enough to fill the page and go on to the next, as a long book's paragraphs do.\n\n", i)
	}
	src.WriteString(`
[^wind]: Not even the fishermen went out.

[^ferry]: Nor the ferry, nor the mail boat, nor anyone whose business could wait a day.
`)
	b, err := bundle.Parse(src.String())
	if err != nil {
		t.Fatal(err)
	}
	b.Files["assets/star.png"] = officetest.PNG(40, 40)
	return b
}

// Streaming and resident write the same PDF, byte for byte, and
// streaming really flushes: every page's content is out before the
// last page is finished, and no marks are kept. This is the contract
// the auto-fallback stands on: choosing streaming for a long book
// changes the memory, not the book.
func TestStreamingByteIdentical(t *testing.T) {
	b := streamingFixture(t)
	created := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)

	var resident bytes.Buffer
	res, err := PDF(b, &resident, Options{Resident: true, Created: created})
	if err != nil {
		t.Fatal(err)
	}
	if res.Memory.Mode != "resident" || len(res.Drawing.Pages) < 5 {
		t.Fatalf("resident: mode %q, %d pages", res.Memory.Mode, len(res.Drawing.Pages))
	}
	if len(res.Drawing.Pages[1].Marks) == 0 {
		t.Fatal("resident: no marks recorded")
	}

	var streamed bytes.Buffer
	var flushed []int
	var atFlush []int // bytes out when each page was flushed
	sres, err := PDF(b, &streamed, Options{Stream: true, Created: created, Flushed: func(n int) {
		flushed = append(flushed, n)
		atFlush = append(atFlush, streamed.Len())
	}})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(resident.Bytes(), streamed.Bytes()) {
		at := 0
		for at < min(resident.Len(), streamed.Len()) && resident.Bytes()[at] == streamed.Bytes()[at] {
			at++
		}
		t.Fatalf("streaming differs from resident at byte %d of %d/%d:\nresident %q\nstreamed %q",
			at, resident.Len(), streamed.Len(),
			resident.Bytes()[max(at-40, 0):min(at+80, resident.Len())],
			streamed.Bytes()[max(at-40, 0):min(at+80, streamed.Len())])
	}
	if sres.Memory.Mode != "streaming" {
		t.Errorf("mode %q, want streaming", sres.Memory.Mode)
	}
	if len(flushed) != len(res.Drawing.Pages) {
		t.Fatalf("flushed %v, want every one of %d pages", flushed, len(res.Drawing.Pages))
	}
	for i, n := range flushed {
		if n != i+1 {
			t.Fatalf("flushed out of order: %v", flushed)
		}
	}
	// the first page is out long before the document is: a streaming
	// render that quietly kept everything would flush nothing until
	// the end, and this is what fails then
	if atFlush[0] == 0 || atFlush[0] >= streamed.Len()/2 {
		t.Errorf("first flush at %d of %d bytes: not streaming", atFlush[0], streamed.Len())
	}
	for i, pg := range sres.Drawing.Pages {
		if len(pg.Marks) != 0 || pg.Width == 0 {
			t.Errorf("streaming page %d: %d marks, %gx%g; want sizes only", i+1, len(pg.Marks), pg.Width, pg.Height)
		}
	}
	if len(sres.Pages) != len(res.Pages) || len(sres.Lines) != len(res.Lines) {
		t.Errorf("streaming report: %d pages %d lines, resident %d and %d",
			len(sres.Pages), len(sres.Lines), len(res.Pages), len(res.Lines))
	}
}

// The estimator chooses: over the budget streams, under it stays
// resident, and the explicit modes win over the budget either way.
func TestStreamingAutoChoice(t *testing.T) {
	b := streamingFixture(t)
	for _, c := range []struct {
		what string
		o    Options
		want string
	}{
		{"a budget of a byte", Options{Memory: 1}, "streaming"},
		{"a budget of a terabyte", Options{Memory: 1 << 40}, "resident"},
		{"resident over a byte", Options{Resident: true, Memory: 1}, "resident"},
		{"stream under a terabyte", Options{Stream: true, Memory: 1 << 40}, "streaming"},
		{"no auto-fallback", Options{Memory: -1}, "resident"},
	} {
		res, err := PDF(b, &bytes.Buffer{}, c.o)
		if err != nil {
			t.Fatal(err)
		}
		if res.Memory.Mode != c.want {
			t.Errorf("%s: mode %q, want %q (estimated %d, budget %d)",
				c.what, res.Memory.Mode, c.want, res.Memory.Estimated, res.Memory.Budget)
		}
		if res.Memory.Estimated <= 0 || res.Memory.Words == 0 || res.Memory.Pictures != 1 {
			t.Errorf("%s: report %+v", c.what, res.Memory)
		}
	}
	if _, err := PDF(b, &bytes.Buffer{}, Options{Stream: true, Resident: true}); err == nil {
		t.Error("Stream and Resident both set: no error")
	}
}

// A one-page document goes unnumbered, a longer one is numbered, in
// both modes: what is over a page is drawn as it is finished, when
// only the last page knows it is the last.
func TestStreamingPageNumberGate(t *testing.T) {
	created := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	for _, src := range []string{"Only page.\n", "One.\n\n{.PageBreak}\nTwo.\n"} {
		b, err := bundle.Parse(src)
		if err != nil {
			t.Fatal(err)
		}
		var resident, streamed bytes.Buffer
		rres, err := PDF(b, &resident, Options{Resident: true, Created: created})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := PDF(b, &streamed, Options{Stream: true, Created: created}); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(resident.Bytes(), streamed.Bytes()) {
			t.Errorf("%q: modes differ", src)
		}
		last := texts(rres.Drawing.Pages[len(rres.Drawing.Pages)-1])
		numbered := find(last, "1") != nil || find(last, "2") != nil
		if want := len(rres.Drawing.Pages) > 1; numbered != want {
			t.Errorf("%q: %d pages, numbered %v, want %v", src, len(rres.Drawing.Pages), numbered, want)
		}
	}
}
