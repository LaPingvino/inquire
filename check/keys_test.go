package check

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

// Muĉjo's style (findings 091 §2): every property InQuire does not have
// is said, with the one meant; border on a paragraph style is said to do
// nothing; a layout key InQuire does not have too.
func TestUnknownPropertiesWarn(t *testing.T) {
	b, err := bundle.Parse(`+++
[styles.paragraph.Wrong]
break-before = true
border = "1pt solid #cc0000"
padding = "6pt"
letter-spacing = "3pt"
colour = "#cc0000"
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
		"padding and radius are a character style's",
		"table_only_property styles paragraph.Wrong: border is drawn by table styles only",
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
	if len(got) != 6 {
		t.Errorf("%d problems, want 6:\n%s", len(got), all)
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
