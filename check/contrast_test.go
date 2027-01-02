package check

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

// The same colours on spans throughout are said once, with how often.
func TestLowContrastOnce(t *testing.T) {
	b := bundle.New("document")
	b.Content = "[red]{color=#FF0000} one.\n\n[red]{color=#ff0000} two.\n\n[red]{color=#FF0000} three.\n"
	b.Reparse()
	var got []string
	for _, p := range Run(b) {
		if p.Code == CodeLowContrast {
			got = append(got, p.Message)
		}
	}
	if len(got) != 1 || !strings.Contains(got[0], "in 3 places") {
		t.Errorf("got %q", got)
	}
}

// A style meant not to be seen (finding 094 §2: white 1pt anchors) is
// not said: named in [check] invisible-styles, or tiny by itself; a
// real low contrast still is, and a name that is no style is said.
func TestLowContrastInvisible(t *testing.T) {
	src := func(check string) string {
		return `+++
` + check + `
[styles.paragraph.Anchor]
color = "#ffffff"
size = "1pt"
[styles.paragraph.Hidden]
color = "#ffffff"
size = "9pt"
[styles.character.Ghost]
color = "#ffffff"
size = "6pt"
[styles.paragraph.Gold]
color = "#d4af37"
size = "20pt"
+++
{.Anchor}
x [y]{color="#fefefe"}

{.Hidden}
x

[z]{.Ghost}
`
	}
	said := func(src string) string {
		b, err := bundle.Parse(src)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, p := range Run(b) {
			if p.Code == CodeLowContrast || p.Code == CodeCheckSetting {
				got = append(got, p.Address+": "+p.Message)
			}
		}
		return strings.Join(got, "\n")
	}
	got := said(src(""))
	if strings.Contains(got, "Anchor") || strings.Contains(got, "#fefefe") {
		t.Errorf("tiny text said:\n%s", got)
	}
	if !strings.Contains(got, "paragraph.Hidden") || !strings.Contains(got, `invisible-styles = ["Hidden"]`) ||
		!strings.Contains(got, "character.Ghost") || !strings.Contains(got, "paragraph.Gold") {
		t.Errorf("not said, or no hint:\n%s", got)
	}
	got = said(src("[check]\ninvisible-styles = [\"Hidden\", \"Ghost\", \"Nope\"]"))
	if strings.Contains(got, "Hidden") || strings.Contains(got, "Ghost") || !strings.Contains(got, "paragraph.Gold") {
		t.Errorf("invisible-styles not kept to:\n%s", got)
	}
	if !strings.Contains(got, `no paragraph or character style "Nope"`) {
		t.Errorf("an unknown style in invisible-styles not said:\n%s", got)
	}
}

// A table style's header text is contrast-checked on its
// header-background: the readable default (white on a black bar) is
// silent, an explicit header-color that does not read is said.
func TestTableHeaderContrast(t *testing.T) {
	run := func(extra string) string {
		b, err := bundle.Parse(`+++
[styles.table.Tiles]
background = "#FFFFFF"
header-background = "#111111"
` + extra + `+++
{.Tiles}
| Fact | Detail |
|------|--------|
| Alpha | first fact row |
`)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, p := range Run(b) {
			got = append(got, p.String())
		}
		return strings.Join(got, "\n")
	}
	if all := run(""); strings.Contains(all, "low_contrast") {
		t.Errorf("readable default header ink warned:\n%s", all)
	}
	all := run("header-color = \"#222222\"\n")
	if !strings.Contains(all, "low_contrast") || !strings.Contains(all, "header-background") {
		t.Errorf("unreadable header-color not said:\n%s", all)
	}
}
