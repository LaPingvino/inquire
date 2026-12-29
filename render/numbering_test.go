package render

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

func pageTexts(t *testing.T, src string) ([]string, []byte) {
	t.Helper()
	b, err := bundle.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	res, err := PDF(b, &buf, Options{})
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, pg := range res.Drawing.Pages {
		var ts []string
		for _, tx := range texts(pg) {
			ts = append(ts, tx.Text)
		}
		out = append(out, strings.Join(ts, "|"))
	}
	return out, buf.Bytes()
}

// findings 091 §6: numbering that skips the cover. first-number = 0
// counts the cover 0, number-first-page = false leaves its number off.
func TestNumberingSkipsCover(t *testing.T) {
	pages, pdf := pageTexts(t, `+++
[styles.paragraph.Break]
page-break-before = true
[layout.page]
first-number = 0
number-first-page = false
+++
Cover.

{.Break}
Two.

{.Break}
Three.
`)
	if len(pages) != 3 || pages[0] != "Cover." || pages[1] != "Two.|1" || pages[2] != "Three.|2" { // (no number on the cover)
		t.Errorf("pages: %q", pages)
	}
	if !bytes.Contains(inflatedPDF(t, pdf), []byte("/PageLabels")) {
		t.Error("no page labels for the numbering")
	}
}

// A running foot of the document's own (a footer region) shows each
// page's number and the count, and InQuire adds none of its own.
func TestRegionFooterNumbers(t *testing.T) {
	pages, _ := pageTexts(t, `+++
[styles.paragraph.Break]
page-break-before = true
[layout.page]
first-number = 5
[[layout.frames]]
name = "Foot"
anchor = "page"
page = 1
pages = "all"
region = "footer"
x = "2cm"
y = "27cm"
w = "17cm"
h = "1cm"
+++
One.

{.Break}
Two.

::: {#Foot frame=Foot}
Page {{page}} of {{pages}}
:::
`)
	want := []string{"Page 5 of 2|One.", "Page 6 of 2|Two."}
	for i := range pages {
		pages[i] = strings.ReplaceAll(strings.ReplaceAll(pages[i], "| |", " "), "|of|", " of ")
	}
	if len(pages) != 2 || pages[0] != want[0] || pages[1] != want[1] {
		t.Errorf("pages: %q, want %q", pages, want)
	}
}

