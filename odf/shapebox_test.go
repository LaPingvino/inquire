package odf

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/internal/office"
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

// A rounded frame with a paragraph before a table (and after it, and a
// second table): the paragraphs stand in the shape's text, each table
// in a box of its own (LibreOffice 24.2 was seen to draw no table after
// a paragraph in one box holding all the text); it reads back as it
// was, and so does 0.9.0's one box.
func TestRoundedFrameParagraphTable(t *testing.T) {
	src := `+++
[[layout.frames]]
name = "Box"
anchor = "page"
page = 1
x = "2cm"
y = "3cm"
w = "12cm"
h = "6cm"
background = "#ddeeff"
radius = "0.8cm"
padding = "0.4cm"
+++

::: {#Box frame=Box}
Intro.

::: {table=grid columns="3cm 3cm"}
::: {table=row}
::: {table=cell}
A1
:::

::: {table=cell}
B1
:::
:::
:::

Between.

::: {table=grid columns="3cm 3cm"}
::: {table=row}
::: {table=cell}
A2
:::

::: {table=cell}
B2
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
	names, parts := officetest.Parts(t, out.Bytes())
	content := string(parts["content.xml"])
	i := strings.Index(content, "<draw:custom-shape")
	j := strings.Index(content, "</draw:custom-shape>")
	if i < 0 || j < i {
		t.Fatalf("no shape:\n%.2000s", content)
	}
	shape := content[i:j]
	order := []string{">Intro.</text:p>", `draw:name="Box text" text:anchor-type="as-char"`, "A1", "</draw:frame></text:p>",
		">Between.</text:p>", `draw:name="Box text 2" text:anchor-type="as-char"`, "A2", "</draw:frame></text:p>"}
	at := 0
	for _, s := range order {
		k := strings.Index(shape[at:], s)
		if k < 0 {
			t.Fatalf("%q not after %d in:\n%s", s, at, shape)
		}
		at += k + len(s)
	}
	want := b.Content
	back, err := Read(out.Bytes(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(back.Content, "::: {#Box frame=Box}\nIntro.\n\n::: {table=grid") || !strings.Contains(back.Content, ":::\n\nBetween.\n\n::: {table=grid") ||
		strings.Contains(back.Content, "Box text") {
		t.Errorf("read back:\n%s\nwas:\n%s", back.Content, want)
	}

	// 0.9.0 wrote one box holding all the text (here: the first table and
	// the paragraph before it)
	intro := strings.Index(shape, "<text:p")
	introEnd := strings.Index(shape, ">Intro.</text:p>") + len(">Intro.</text:p>")
	open := `<draw:text-box fo:min-height="0pt">`
	box := strings.Index(shape, open) + len(open)
	old := shape[:intro] + shape[introEnd:box] + shape[intro:introEnd] + shape[box:]
	content = content[:i] + old + content[j:]
	var ps []office.Part
	for _, n := range names {
		d := parts[n]
		if n == "content.xml" {
			d = []byte(content)
		}
		ps = append(ps, office.Part{Name: n, Data: d})
	}
	back, err = Read(officetest.Zip(t, false, ps...), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(back.Content, "::: {#Box frame=Box}\nIntro.\n\n::: {table=grid") || strings.Contains(back.Content, "Box text") {
		t.Errorf("0.9.0's box read back:\n%s", back.Content)
	}
}
