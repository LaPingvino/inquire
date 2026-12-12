package officetest

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/model"
)

// TOCSource is a small book with a table of contents: levels 2 to 3, a
// title, no leader, an entry with a subtitle, a heading left out.
const TOCSource = `+++
[layout.page]
paper = "432pt×648pt"
margins = "54pt"
+++
{levels="2-3" leaders=none title="Enhavo"}
::: toc
:::

# Parto

## Unua {toc-subtitle="§§ 1–10"}

One.

{page-break-before=true}
## Dua

Two.

### Sub

## Kaŝita {toc=false}

Hidden.
`

// TOC checks that a table of contents goes out as the format's own and
// comes back as it was (its attributes, the headings' entry attributes),
// and that LibreOffice prints its entries with the pages InQuire found.
func TOC(t *testing.T, ext string, export func(*bundle.Bundle) ([]byte, error), read func([]byte) (*bundle.Bundle, error)) {
	t.Helper()
	b, err := bundle.Parse(TOCSource)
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
	var toc *model.Block
	model.Walk(back.Doc.Blocks, func(bl, _ *model.Block) bool {
		if model.IsTOC(bl) && toc == nil {
			toc = bl
		}
		return true
	})
	if toc == nil {
		t.Fatalf("%s: no table of contents read back:\n%s", ext, back.Content)
	}
	if got := model.TOCOf(toc); got.From != 2 || got.To != 3 || got.Leader != "" || got.Title != "Enhavo" {
		t.Errorf("%s: table of contents read back as %+v (%s)", ext, got, toc.Attr.String())
	}
	for _, want := range []string{`## Unua {toc-subtitle="§§ 1–10"}`, `## Kaŝita {toc=false}`} {
		if !strings.Contains(back.Content, want) {
			t.Errorf("%s: %q not read back:\n%s", ext, want, back.Content)
		}
	}
	pages := PDFText(t, LibreOfficePDF(t, data, ext), "-layout")
	got := strings.Join(strings.Fields(pages[0]), " ")
	if want := "Enhavo Unua 1 §§ 1–10 Dua 2 Sub 2"; !strings.HasPrefix(got, want) {
		t.Errorf("%s: LibreOffice's contents: %q, want %q", ext, got, want)
	}
}

// TOCStyledSource is a table of contents styled to stand for a book's
// hand-made contents page: a leader a level, its page numbers and
// leaders in character styles, ornaments under its title, between its
// parts and at its end, a subtitle style for its first level.
const TOCStyledSource = `+++
[layout.page]
paper = "432pt×648pt"
margins = "54pt"
[styles.character.TOCPage]
color = "#8a6d1f"
[styles.character.TOCPage1]
bold = true
[styles.character.TOCLeader]
color = "#999999"
[styles.paragraph.TOCSubtitle1]
italic = true
size = 9
+++
::: toc {levels="1-2" title="Enhavo" leaders="none dots" separator="✦ ✦ ✦" separator-at="title groups end"}
:::

# Unua {toc-subtitle="§§ 1–10"}

## Ĉapitro

One.

# Dua

Two.
`

// TOCStyled checks that a styled table of contents goes out and comes
// back with its attributes and styles, its ornaments not read as blocks
// of its own, and that LibreOffice prints them where InQuire does.
func TOCStyled(t *testing.T, ext string, export func(*bundle.Bundle) ([]byte, error), read func([]byte) (*bundle.Bundle, error)) {
	t.Helper()
	data, back, toc := tocThrough(t, ext, TOCStyledSource, export, read)
	got := model.TOCOf(toc)
	if got.LeaderAt(1) != "" || got.LeaderAt(2) != "." || got.Separator != "✦ ✦ ✦" || !got.SeparatorAt["title"] ||
		!got.SeparatorAt["groups"] || !got.SeparatorAt["end"] || len(toc.Children) != 0 {
		t.Errorf("%s: read back as %s with %d blocks", ext, toc.Attr.String(), len(toc.Children))
	}
	for _, st := range [][2]string{{"character", "TOCPage"}, {"character", "TOCPage1"}, {"character", "TOCLeader"},
		{"paragraph", "TOCSubtitle1"}} {
		if !back.Styles.Has(st[0], st[1]) {
			t.Errorf("%s: style %s not read back", ext, st[1])
		}
	}
	for _, v := range []struct{ from, to string }{
		{`separator="✦ ✦ ✦"`, `separator="rule"`}, // a rule
		{`title="Enhavo" `, ``},                   // no title: the ornament where it would be
	} {
		_, _, vt := tocThrough(t, ext, strings.Replace(TOCStyledSource, v.from, v.to, 1), export, read)
		want := "✦ ✦ ✦"
		if v.to != "" {
			want = "rule"
		}
		if model.TOCOf(vt).Separator != want || len(vt.Children) != 0 {
			t.Errorf("%s: %s read back as %s with %d blocks", ext, v.to, vt.Attr.String(), len(vt.Children))
		}
	}
	pages := PDFText(t, LibreOfficePDF(t, data, ext), "-layout")
	text := strings.Join(strings.Fields(pages[0]), "") // (pdftotext runs the ornament's spaced stars together)
	if want := "Enhavo✦✦✦Unua1§§1–10Ĉapitro"; !strings.HasPrefix(text, want) || !strings.Contains(text, "1✦✦✦Dua1✦✦✦") {
		t.Errorf("%s: LibreOffice's contents: %q, want %q…, 1✦✦✦Dua1✦✦✦", ext, text, want)
	}
}

// tocThrough writes src in the format and reads it back: the file, the
// document read and its first table of contents.
func tocThrough(t *testing.T, ext, src string, export func(*bundle.Bundle) ([]byte, error),
	read func([]byte) (*bundle.Bundle, error)) ([]byte, *bundle.Bundle, *model.Block) {
	t.Helper()
	b, err := bundle.Parse(src)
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
	var toc *model.Block
	model.Walk(back.Doc.Blocks, func(bl, _ *model.Block) bool {
		if model.IsTOC(bl) && toc == nil {
			toc = bl
		}
		return true
	})
	if toc == nil {
		t.Fatalf("%s: no table of contents read back:\n%s", ext, back.Content)
	}
	return data, back, toc
}
