package check

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

// Muĉjo's style (findings 091 §2): every property InQuire does not have
// is said, with the one meant; a box's border on a character style is
// said to do nothing (on a paragraph style it draws its box: handover
// 112); a layout key InQuire does not have too.
func TestUnknownPropertiesWarn(t *testing.T) {
	b, err := bundle.Parse(`+++
[styles.paragraph.Wrong]
break-before = true
border = "1pt solid #cc0000"
padding = "6pt"
letter-spacing = "3pt"
colour = "#cc0000"
[styles.character.Pill]
border-left = "2pt #cc0000"
padding = "1pt 3pt"
[layout.page]
paper = "288pt×432pt"
page-numbering = false
[[layout.frames]]
name = "F"
anchor = "page"
page = 1
width = "1cm"
+++
{.Wrong}
Text.
`)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range Run(b) {
		if _, ok := Codes[p.Code]; !ok {
			t.Errorf("code %q is not in Codes", p.Code)
		}
		switch p.Code {
		case CodeUnknownProperty, CodeTableOnlyProperty, CodeUnknownLayoutKey:
			got = append(got, p.String())
		}
	}
	all := strings.Join(got, "\n")
	for _, want := range []string{
		"break-before is no style property: it is ignored (did you mean page-break-before?)",
		"colour is no style property: it is ignored (did you mean color?)",
		"table_only_property styles character.Pill: border-left is a paragraph style's box's",
		"layout page: page-numbering is no layout key: it is ignored (did you mean page-numbers?)",
		"layout frames: width is no layout key: it is ignored (did you mean w?)",
	} {
		if !strings.Contains(all, want) {
			t.Errorf("no %q in\n%s", want, all)
		}
	}
	if strings.Contains(all, "letter-spacing") {
		t.Errorf("letter-spacing is a property now:\n%s", all)
	}
	if strings.Contains(all, "paragraph.Wrong: border") || strings.Contains(all, "paragraph.Wrong: padding") {
		t.Errorf("a paragraph style's border and padding draw its box now:\n%s", all)
	}
	if len(got) != 5 {
		t.Errorf("%d problems, want 5:\n%s", len(got), all)
	}
}

// Every code check gives is documented in docs/CHECKS.md.
func TestCodesDocumented(t *testing.T) {
	data, err := readDoc()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range CodeList() {
		if !strings.Contains(data, "`"+c.Code+"`") {
			t.Errorf("docs/CHECKS.md does not list %s", c.Code)
		}
	}
}

// A box's properties InQuire cannot read or draw as written are said
// (handover 112): a border of neither width nor colour, an unknown
// badge corner, a badge picture the bundle lacks, a radius with a
// one-sided border; a box written right says nothing.
func TestBoxPropertyWarns(t *testing.T) {
	b, err := bundle.Parse(`+++
[styles.paragraph.Tip]
background = "#EEF6F3"
border-left = "4pt #007A33"
radius = "4pt"
badge = "!"
badge-corner = "upper-left"
[styles.paragraph.Good]
background = "#EEF6F3"
border = "1pt #007A33"
radius = "4pt"
padding = "6pt 8pt"
badge-image = "tip.png"
+++
::: {border="thick" badge-image="missing.svg"}
Text.
:::
`)
	if err != nil {
		t.Fatal(err)
	}
	b.Files["tip.png"] = []byte("png")
	var got []string
	for _, p := range Run(b) {
		if p.Code == CodeBoxProperty {
			got = append(got, p.String())
		}
	}
	all := strings.Join(got, "\n")
	for _, want := range []string{
		"styles paragraph.Tip: badge-corner = \"upper-left\"",
		"styles paragraph.Tip: radius with a border on some sides only",
		"block: border = \"thick\": no width",
		"block: badge-image = \"missing.svg\": the bundle has no such file",
	} {
		if !strings.Contains(all, want) {
			t.Errorf("no %q in\n%s", want, all)
		}
	}
	if strings.Contains(all, "Good") || len(got) != 4 {
		t.Errorf("%d problems, want 4 (none of Good):\n%s", len(got), all)
	}
}
