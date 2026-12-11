package odf

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/internal/office/officetest"
)

// A shape's text holds paragraphs and lists only (ODF): a rounded frame
// holding a table has it in a text box in the shape's one paragraph,
// and reads back as the frame with the table.
func TestRoundedFrameTable(t *testing.T) {
	src := `+++
[[layout.frames]]
name = "Colophon"
anchor = "page"
page = 1
x = "2cm"
y = "26cm"
w = "17cm"
h = "1.5cm"
background = "#ddef4a"
radius = "0.2cm"
padding = "0.1cm"
+++

::: {#Colophon frame=Colophon}
::: {table=grid columns="3cm 14cm"}
::: {table=row}
::: {table=cell}
Label:
:::

::: {table=cell}
The text.
:::
:::
:::
:::

Body.
`
	b, err := bundle.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := Export(b, &out); err != nil {
		t.Fatal(err)
	}
	_, parts := officetest.Parts(t, out.Bytes())
	content := string(parts["content.xml"])
	i := strings.Index(content, "<draw:custom-shape")
	j := strings.Index(content, "</draw:custom-shape>")
	if i < 0 || j < i {
		t.Fatalf("no shape:\n%.2000s", content)
	}
	shape := content[i:j]
	k := strings.Index(shape, "<table:table ")
	box := strings.Index(shape, `draw:name="Colophon text" text:anchor-type="as-char"`)
	if k < 0 || box < 0 || box > k || !strings.Contains(shape, `<draw:text-box`) {
		t.Errorf("the table not in a box in the shape:\n%s", shape)
	}
	back, err := Read(out.Bytes(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	f, ok := back.Layout.Anchored("Colophon")
	if !ok || f.Radius <= 0 || f.Background != "#ddef4a" {
		t.Errorf("frame back as %+v (%v)", f, ok)
	}
	if !strings.Contains(back.Content, "::: {#Colophon frame=Colophon}\n::: {table=grid") || strings.Contains(back.Content, "Colophon text") {
		t.Errorf("read back:\n%s", back.Content)
	}
}
