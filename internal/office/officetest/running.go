package officetest

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

// RunningSource is a small book: roman front matter, a part restarting
// the numbers in decimal on a recto, running heads by side, openings with
// the foot only, a pad to 4 pages.
const RunningSource = `+++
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

{page-break-before=true}
Verso page.

{page-break-before=true}
Recto page.

## Mid

Under mid.

# Dua

Two.
`

// RunningPages are what LibreOffice prints of RunningSource, page by
// page (InQuire's PDF pads it with an eighth, blank page).
var RunningPages = []string{"Antaŭparolo Front. Fi", "", "Unua One. F1", "T: La Libro Verso page. F2",
	"S: Unua Recto page. Mid Under mid. F3", "", "Dua Two. F5"}

// Running checks that the running heads and feet, parts and sides come
// back from an office file as they were, and that LibreOffice prints the
// pages as InQuire does (but for the padding). LibreOffice shows a DOCX
// section's own first page only where its page style changes: lastHead
// is what it prints on the last page's head ("" none).
//
// The print check is ODT-only: LibreOffice's DOCX filter (seen on
// 24.2.7.2) collapses a section whose w:type is oddPage/evenPage onto the
// current page when its parity already matches, instead of breaking to
// the next odd/even page as Word does — the recto starts (and with them
// the blank versos and the numbering restart's page) vanish, 3 pages
// where 7 belong; the same file with w:type nextPage breaks, restarts
// and heads correctly in LibreOffice. The encoding is Word's (sectPr
// w:type oddPage on the section starting recto, w:pgNumType restart;
// pinned by the ooxml package's tests). The read-back check runs for both.
func Running(t *testing.T, ext string, export func(*bundle.Bundle) ([]byte, error), read func([]byte) (*bundle.Bundle, error),
	lastHead string) {
	t.Helper()
	b, err := bundle.Parse(RunningSource)
	if err != nil {
		t.Fatal(err)
	}
	data, err := export(b)
	if err != nil {
		t.Fatal(err)
	}
	back, err := read(data)
	if err != nil {
		t.Fatal(err)
	}
	runningBack(t, ext, back)
	if ext == ".docx" {
		t.Run("LibreOffice print", func(t *testing.T) {
			t.Skipf("LibreOffice %s DOCX filter collapses w:type oddPage sections onto a parity-matching current page (3 pages for 7); encoding pinned in ooxml tests, print checked via ODT", LibreOfficeVersion())
		})
		return
	}
	pages := PDFText(t, LibreOfficePDF(t, data, ext))
	for len(pages) > 0 && strings.TrimSpace(pages[len(pages)-1]) == "" {
		pages = pages[:len(pages)-1]
	}
	want := slicesClone(RunningPages)
	if lastHead != "" {
		want[len(want)-1] = lastHead + " " + want[len(want)-1]
	}
	if len(pages) != len(want) {
		t.Fatalf("%s: LibreOffice printed %d pages, want %d: %q", ext, len(pages), len(want), pages)
	}
	for i, w := range want {
		if got := strings.Join(strings.Fields(pages[i]), " "); got != w {
			t.Errorf("%s: LibreOffice's page %d: %q, want %q", ext, i+1, got, w)
		}
	}
}

// runningBack checks the bundle read back from RunningSource's export.
func runningBack(t *testing.T, ext string, back *bundle.Bundle) {
	t.Helper()
	pg := back.Layout.Page
	if pg.HeaderRecto != "S: {{section}}" || pg.HeaderVerso != "T: {{title}}" || pg.Footer != "F {{page}}" ||
		pg.NumberFormat != "lower-roman" || pg.PadPages != 4 || len(back.Layout.AnchoredFrames) != 0 {
		t.Errorf("%s: layout read back:\n%s", ext, back.LayoutTOML)
	}
	if p := back.Layout.Parts["body"]; p == nil || p.Start != "right" || p.Numbering == nil || p.Numbering.Format != "decimal" {
		t.Errorf("%s: part read back: %+v", ext, p)
	}
	if !strings.Contains(back.Content, "# Unua {part=body}") || strings.Contains(back.Content, "page-break-before=false") {
		t.Errorf("%s: content read back:\n%s", ext, back.Content)
	}
	if br := back.Styles.Get("paragraph", "Heading1").PageBreakBefore; br == nil || string(*br) != "recto" {
		t.Errorf("%s: Heading1's break read back as %v", ext, br)
	}
}

func slicesClone(s []string) []string { return append([]string(nil), s...) }
