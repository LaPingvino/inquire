package ooxml

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/edit"
	"github.com/LaPingvino/inquire/internal/office/officetest"
	"github.com/LaPingvino/inquire/layout"
	"github.com/LaPingvino/inquire/model"
)

// chainedDOCX is a fresh DOCX of a document whose text flows through its
// masters' frames: two columns under a masthead on the first page, three
// on the others.
func chainedDOCX(t *testing.T) (*bundle.Bundle, []byte) {
	t.Helper()
	b, err := bundle.Parse(chainSrc(t))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := Export(b, &out); err != nil {
		t.Fatal(err)
	}
	return b, out.Bytes()
}

// chainSrc is chainedDOCX's document.
func chainSrc(t *testing.T) string {
	t.Helper()
	var s strings.Builder
	s.WriteString(`+++
[layout.page]
size = "a4"
margins = "2cm"
page-numbers = false

[[layout.master.First.frames]]
name = "col1"
x = "2cm"
y = "6cm"
w = "8cm"
h = "20cm"
flow = "main"

[[layout.master.First.frames]]
name = "col2"
x = "11cm"
y = "6cm"
w = "8cm"
h = "20cm"
flow = "main"

[[layout.master.Rest.frames]]
name = "col1"
x = "2cm"
y = "2cm"
w = "5cm"
h = "25cm"
flow = "main"

[[layout.master.Rest.frames]]
name = "col2"
x = "8cm"
y = "2cm"
w = "5cm"
h = "25cm"
flow = "main"

[[layout.master.Rest.frames]]
name = "col3"
x = "14cm"
y = "2cm"
w = "5cm"
h = "25cm"
flow = "main"

[[layout.sequence]]
master = "First"
pages = 1

[[layout.sequence]]
master = "Rest"
+++
`)
	for i := range 60 {
		s.WriteString("{#para" + string(rune('a'+i%26)) + string(rune('a'+i/26)) + "}\n")
		s.WriteString(strings.Repeat("Lorem ipsum dolor sit amet, consectetur adipiscing elit. ", 4) + "\n\n")
	}
	return s.String()
}

// The main flow is written as linked text boxes over the pages (a
// paragraph for each page), and read
// back as the same masters and sequence with the text in the body.
func TestMainChainFreshDOCX(t *testing.T) {
	b, src := chainedDOCX(t)
	_, parts := officetest.Parts(t, src)
	content := string(parts["word/document.xml"])
	boxes := strings.Count(content, "<wps:txbx")
	links := strings.Count(content, "<wps:linkedTxbx")
	if boxes != 1 || links < 4 || !strings.Contains(content, `name="First/col1/1"`) ||
		!strings.Contains(content, `name="Rest/col3/2"`) {
		t.Fatalf("%d boxes, %d links in\n%.2000s", boxes, links, content)
	}
	back, err := Read(src, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := len(back.Doc.Blocks), len(b.Doc.Blocks); got != want {
		t.Errorf("%d blocks back, want %d", got, want)
	}
	for _, bl := range back.Doc.Blocks {
		if bl.Kind != model.Para || layout.FrameOf(bl) != "" {
			t.Fatalf("a block that is not the body's paragraph: %+v", bl)
		}
	}
	lay := back.Layout
	for _, m := range []struct {
		name string
		n    int
	}{{"First", 2}, {"Rest", 3}} {
		fs := lay.FlowFrames(m.name, "main")
		if len(fs) != m.n {
			t.Errorf("master %s: %d flow frames, want %d\n%s", m.name, len(fs), m.n, lay.Encode())
			continue
		}
		want := b.Layout.FlowFrames(m.name, "main")
		for i, f := range fs {
			if f.Name != want[i].Name || layout.Cm(f.X) != layout.Cm(want[i].X) || layout.Cm(f.H) != layout.Cm(want[i].H) {
				t.Errorf("master %s frame %d: %+v, want %+v", m.name, i, f, want[i])
			}
		}
	}
	if len(lay.Sequence) != 2 || lay.Sequence[0] != (layout.Step{Master: "First", Pages: 1}) || lay.Sequence[1].Master != "Rest" {
		t.Errorf("sequence %+v", lay.Sequence)
	}
}

// Read and written again unchanged, a chained DOCX is the same; a
// paragraph edited changes only the first box, where the text is.
func TestMainChainPassthroughDOCX(t *testing.T) {
	_, src := chainedDOCX(t)
	b, err := Read(src, Options{Passthrough: true})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := Export(b, &buf); err != nil {
		t.Fatal(err)
	}
	officetest.SameParts(t, src, buf.Bytes())
	id := "#" + b.Doc.Blocks[3].ID()
	removed, added, _ := edited(t, src, func(b *bundle.Bundle) {
		if err := edit.Set(b, id, "A new sentence here."); err != nil {
			t.Fatal(err)
		}
	})
	if len(removed) != 1 || len(added) != 1 {
		t.Fatalf("removed %d, added %d", len(removed), len(added))
	}
	was, is := removed[0], added[0]
	if !strings.Contains(was, `name="First/col1/1"`) || !strings.Contains(is, "A new sentence here.") ||
		strings.Count(is, "<text:p") != strings.Count(was, "<text:p") {
		t.Errorf("not the one paragraph in the first box:\n%.600s\n%.600s", was, is)
	}
}

// Word allows no notes in a text box: a chained flow with notes is a
// plain body, and the loss is said.
func TestMainChainNotesDOCX(t *testing.T) {
	src := strings.Replace(chainSrc(t), "+++\n{#paraaa}\n", "+++\n{#paraaa}\nA note here.[^n]\n\n[^n]: The note.\n\n", 1)
	b, err := bundle.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	if got := WriteLosses(b); len(got) != 1 || !strings.Contains(got[0], "notes") {
		t.Errorf("losses %q", got)
	}
	out := export(t, b)
	_, parts := officetest.Parts(t, out)
	doc := string(parts["word/document.xml"])
	if strings.Contains(doc, "<wps:txbx") || !strings.Contains(doc, "w:footnoteReference") {
		t.Errorf("not a plain body with its note:\n%.1500s", doc)
	}
	plain, _ := bundle.Parse(chainSrc(t))
	if got := WriteLosses(plain); len(got) != 1 || !strings.Contains(got[0], "hidden in the last box") {
		t.Errorf("losses of a chain without notes %q", got)
	}
}
