package odp

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/edit"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/slides"
)

// unzip is a package's parts.
func unzip(t *testing.T, data []byte) map[string][]byte {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string][]byte{}
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		out[f.Name], _ = io.ReadAll(r)
		r.Close()
	}
	return out
}

func export(t *testing.T, b *bundle.Bundle) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := Export(b, &buf); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// reload is a bundle as saved and loaded again (the text only).
func reload(t *testing.T, b *bundle.Bundle) *bundle.Bundle {
	t.Helper()
	nb, err := bundle.Parse(b.Text())
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range b.Files {
		nb.Files[k] = v
	}
	return nb
}

// samePartsBut checks that every part but those named is byte-equal.
func samePartsBut(t *testing.T, a, b map[string][]byte, but ...string) {
	t.Helper()
	skip := map[string]bool{}
	for _, n := range but {
		skip[n] = true
	}
	for n, d := range a {
		if !skip[n] && !bytes.Equal(d, b[n]) {
			t.Errorf("part %s changed", n)
		}
	}
	for n := range b {
		if _, ok := a[n]; !ok && !skip[n] {
			t.Errorf("part %s added", n)
		}
	}
}

// diffSpan is where two strings differ: the common prefix's length and
// the differing middles.
func diffSpan(a, b string) (int, string, string) {
	i := 0
	for i < len(a) && i < len(b) && a[i] == b[i] {
		i++
	}
	j := 0
	for j < len(a)-i && j < len(b)-i && a[len(a)-1-j] == b[len(b)-1-j] {
		j++
	}
	return i, a[i : len(a)-j], b[i : len(b)-j]
}

// decks are the two decks the passthrough tests run on: InQuire's own
// and a LibreOffice-like one.
func decks(t *testing.T) map[string][]byte {
	t.Helper()
	own, err := Write(ownDeck(t))
	if err != nil {
		t.Fatal(err)
	}
	return map[string][]byte{"own": own, "foreign": foreignODP(t)}
}

// TestPassthroughUnedited: import → export without edits gives every
// part byte for byte, also after the bundle is saved and loaded.
func TestPassthroughUnedited(t *testing.T) {
	for name, src := range decks(t) {
		b, err := Read(src)
		if err != nil {
			t.Fatal(name, err)
		}
		samePartsBut(t, unzip(t, src), unzip(t, export(t, reload(t, b))))
	}
}

// elementAround is where the element tag that holds the text starts and
// ends in content.
func elementAround(content, text, tag string) (int, int) {
	i := strings.Index(content, text)
	s := strings.LastIndex(content[:i], "<"+tag)
	e := strings.Index(content[i:], "</"+tag+">") + i + len("</"+tag+">")
	return s, e
}

// TestSetChangesOneElement: one set on a paragraph changes exactly that
// element's bytes in content.xml.
func TestSetChangesOneElement(t *testing.T) {
	cases := map[string]struct{ addr, old, tag string }{
		"own":     {"#s3-2", "After the list", "text:list"},
		"foreign": {"#s2-2", "A plain paragraph", "text:p"},
	}
	for name, src := range decks(t) {
		c := cases[name]
		b, err := Read(src)
		if err != nil {
			t.Fatal(err)
		}
		if err := edit.Set(b, c.addr, "A new sentence here."); err != nil {
			t.Fatal(name, err)
		}
		before, after := unzip(t, src), unzip(t, export(t, reload(t, b)))
		samePartsBut(t, before, after, "content.xml")
		old := string(before["content.xml"])
		s, e := elementAround(old, c.old, c.tag)
		at, was, now := diffSpan(old, string(after["content.xml"]))
		cur := string(after["content.xml"])
		if at < s || at+len(was) > e || !strings.Contains(cur[s:e-len(was)+len(now)], "A new sentence here.") {
			t.Errorf("%s: changed %q → %q at %d, element at %d–%d", name, was, now, at, s, e)
		}
		nb, err := Read(export(t, reload(t, b)))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(nb.Content, "A new sentence here.") || !strings.Contains(nb.Content, "{#s1-1}") {
			t.Errorf("%s: read back:\n%s", name, nb.Content)
		}
	}
}

// TestEditEmphasis: new looks become automatic styles with a fresh
// prefix; the rest of the slide stays.
func TestEditEmphasis(t *testing.T) {
	for name, src := range decks(t) {
		b, err := Read(src)
		if err != nil {
			t.Fatal(err)
		}
		if err := edit.Set(b, "#s1-1", "Now *strong* and _new_."); err != nil {
			t.Fatal(err)
		}
		out := export(t, reload(t, b))
		content := string(unzip(t, out)["content.xml"])
		if err := office.WellFormed([]byte(content)); err != nil {
			t.Fatal(name, err)
		}
		// own: the package's own automatic styles serve; foreign: its
		// bold has more properties, so a new one is made
		if made := strings.Contains(content, `style:name="InQ_T`); made != (name == "foreign") {
			t.Errorf("%s: new automatic style made: %v\n%s", name, made, content)
		}
		nb, err := Read(out)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(nb.Content, "Now *strong* and _new_.") {
			t.Errorf("%s: read back:\n%s", name, nb.Content)
		}
	}
}

// pageBytes are the draw:page elements of content.xml.
func pageBytes(content string) []string {
	var out []string
	for {
		i := strings.Index(content, "<draw:page ")
		if i < 0 {
			return out
		}
		j := strings.Index(content[i:], "</draw:page>") + i + len("</draw:page>")
		out = append(out, content[i:j])
		content = content[j:]
	}
}

// TestDeleteAndAddSlides: a deleted slide's page goes, a new slide gets
// a page on its master, the other pages stay byte for byte, and the
// deck reads back with the change.
func TestDeleteAndAddSlides(t *testing.T) {
	for name, src := range decks(t) {
		b, err := Read(src)
		if err != nil {
			t.Fatal(err)
		}
		text := b.Content
		var i, j int
		if name == "own" {
			// own: s2 is "# Part one", a section slide on one line
			i = strings.Index(text, "# Part one")
			j = strings.Index(text, "## Why a pilot")
		} else {
			i = strings.Index(text, "## Second")
			j = strings.Index(text, "## Third")
		}
		b.Content = text[:i] + text[j:] + "\n## Added slide\n\nAdded *text*.\n"
		b.Reparse()
		out := export(t, reload(t, b))
		before, after := unzip(t, src), unzip(t, out)
		samePartsBut(t, before, after, "content.xml")
		old, cur := pageBytes(string(before["content.xml"])), pageBytes(string(after["content.xml"]))
		if len(cur) != len(old) {
			t.Fatalf("%s: %d pages for %d", name, len(cur), len(old))
		}
		for k, p := range old {
			switch {
			case k == 1:
				if strings.Contains(string(after["content.xml"]), p) {
					t.Errorf("%s: deleted page kept", name)
				}
			case cur[map[bool]int{true: k, false: k - 1}[k == 0]] != p:
				t.Errorf("%s: page %d changed", name, k+1)
			}
		}
		nb, err := Read(out)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(nb.Content, "## Added slide") || !strings.Contains(nb.Content, "Added *text*.") {
			t.Errorf("%s: read back:\n%s", name, nb.Content)
		}
	}
}

// TestEditNotes: changed notes are written again; the slide's shapes
// stay.
func TestEditNotes(t *testing.T) {
	for name, src := range decks(t) {
		b, err := Read(src)
		if err != nil {
			t.Fatal(err)
		}
		was := map[string]string{"own": "Stress the *review*.", "foreign": "Speak _slowly_."}[name]
		if !strings.Contains(b.Content, was) {
			t.Fatalf("%s: no notes %q in\n%s", name, was, b.Content)
		}
		b.Content = strings.Replace(b.Content, was, "Different notes.", 1)
		b.Reparse()
		out := export(t, reload(t, b))
		content := string(unzip(t, out)["content.xml"])
		old := string(unzip(t, src)["content.xml"])
		_, oldWas, _ := diffSpan(old, content)
		if strings.Contains(oldWas, "draw:image") || strings.Contains(oldWas, "presentation:class=\"title\"") {
			t.Errorf("%s: more than the notes changed: %q", name, oldWas)
		}
		nb, err := Read(out)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(nb.Content, "Different notes.") || strings.Contains(nb.Content, was) {
			t.Errorf("%s: read back:\n%s", name, nb.Content)
		}
	}
}

// TestEditTableAndPicture: a changed table is made again where it was;
// a new picture gets a part and a manifest entry.
func TestEditTableAndPicture(t *testing.T) {
	b, err := Read(decks(t)["own"])
	if err != nil {
		t.Fatal(err)
	}
	b.Content = strings.Replace(b.Content, "| Pilot | 6 |", "| Pilot | 7 |", 1)
	b.Content = strings.Replace(b.Content, "Untitled slide text.", "Untitled slide text.\n\n![New](assets/new.png)", 1)
	b.Files["assets/new.png"] = pngBytes(t)
	b.Reparse()
	out := export(t, reload(t, b))
	parts := unzip(t, out)
	if !strings.Contains(string(parts["META-INF/manifest.xml"]), "Pictures/image2.png") || parts["Pictures/image2.png"] == nil {
		t.Errorf("new picture not added: %v", string(parts["META-INF/manifest.xml"]))
	}
	nb, err := Read(out)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(nb.Content, "| Pilot | 7 |") || !strings.Contains(nb.Content, "![New](assets/image2.png)") {
		t.Errorf("read back:\n%s", nb.Content)
	}
}

// TestFillEmptyPlaceholder: new text on a slide without a text shape
// goes into its empty body placeholder, which stops being one.
func TestFillEmptyPlaceholder(t *testing.T) {
	b, err := Read(foreignODP(t))
	if err != nil {
		t.Fatal(err)
	}
	b.Content = strings.Replace(b.Content, "## Third {#s3 master=TitleAndContent}", "## Third {#s3 master=TitleAndContent}\n\nFilled body.", 1)
	b.Reparse()
	content := string(unzip(t, export(t, reload(t, b)))["content.xml"])
	if strings.Count(content, `presentation:class="outline"`) != 2 || strings.Count(content, `presentation:placeholder="true"`) != 1 {
		t.Errorf("placeholder not filled:\n%s", content)
	}
	if _, err := Read(nil); err == nil {
		t.Error("no package read")
	}
}

// TestNewPictures: two new pictures get two parts; an unchanged picture
// in a changed frame keeps its part.
func TestNewPictures(t *testing.T) {
	b, err := Read(decks(t)["own"])
	if err != nil {
		t.Fatal(err)
	}
	other := pngBytes(t)
	other[len(other)-20] ^= 1 // another picture (the CRC does not matter to the test)
	b.Files["assets/a.png"], b.Files["assets/b.png"] = pngBytes(t), other
	b.Content = strings.Replace(b.Content, "![Cost per week]", "![Cost a week]", 1)
	b.Content = strings.Replace(b.Content, "Untitled slide text.", "Untitled slide text.\n\n![A](assets/a.png)\n\n![B](assets/b.png)", 1)
	b.Reparse()
	parts := unzip(t, export(t, reload(t, b)))
	man := string(parts["META-INF/manifest.xml"])
	for _, n := range []string{"Pictures/image2.png", "Pictures/image3.png"} {
		if parts[n] == nil || strings.Count(man, `"`+n+`"`) != 1 {
			t.Errorf("%s missing or twice:\n%s", n, man)
		}
	}
	if parts["Pictures/image4.png"] != nil {
		t.Error("unchanged picture copied again")
	}
	if !strings.Contains(string(parts["content.xml"]), "<svg:desc>Cost a week</svg:desc>") {
		t.Error("alt text not changed")
	}
}

// TestEditTitleAndDeletes: a changed title keeps its frame and look; a
// deleted paragraph leaves its neighbours byte for byte; a deleted
// picture and a shape whose text is gone take their shapes with them.
func TestEditTitleAndDeletes(t *testing.T) {
	src := decks(t)["foreign"]
	b, err := Read(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := edit.Set(b, "#s2", "## Second, renamed"); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"#s2-2", "#s2-3", "#s3-1"} {
		if err := edit.Delete(b, id); err != nil {
			t.Fatal(err)
		}
	}
	old := string(unzip(t, src)["content.xml"])
	content := string(unzip(t, export(t, reload(t, b)))["content.xml"])
	for _, want := range []string{`presentation:style-name="pr1" svg:width="20cm" svg:height="2cm" svg:x="1cm" svg:y="1cm" presentation:class="title"><draw:text-box><text:p>Second, renamed</text:p>`,
		`<text:list text:style-name="L1"><text:list-item><text:p>First <text:span text:style-name="T1">bold</text:span></text:p></text:list-item>`} {
		if !strings.Contains(content, want) {
			t.Errorf("no %q in\n%s", want, content)
		}
	}
	for _, gone := range []string{"A plain paragraph", "Pictures/logo.png", "Shape text"} {
		if !strings.Contains(old, gone) || strings.Contains(content, gone) {
			t.Errorf("%q not removed", gone)
		}
	}
	if !strings.Contains(content, "<text:p/></draw:text-box>") {
		t.Error("empty paragraph (glue) lost")
	}
}

// TestNotesIntoPlaceholder: notes added to a slide whose notes are an
// empty placeholder fill it.
func TestNotesIntoPlaceholder(t *testing.T) {
	b, err := Read(decks(t)["foreign"])
	if err != nil {
		t.Fatal(err)
	}
	b.Content = strings.Replace(b.Content, "Subtitle line\n", "Subtitle line\n\n::: notes\nOpening words.\n:::\n", 1)
	b.Reparse()
	out := export(t, reload(t, b))
	content := string(unzip(t, out)["content.xml"])
	if strings.Count(content, `presentation:placeholder="true"`) != 1 || strings.Count(content, "</presentation:notes>") != 2 {
		t.Errorf("notes:\n%s", content)
	}
	nb, err := Read(out)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(nb.Content, "::: notes\nOpening words.\n:::") {
		t.Errorf("read back:\n%s", nb.Content)
	}
}

// The writer's whole test deck (columns, builds, a footnote) reads back
// slide for slide and exports unedited as it was.
func TestReadFullDeck(t *testing.T) {
	data := build(t)
	b, err := bundle.Parse(testDeck)
	if err != nil {
		t.Fatal(err)
	}
	nb, err := Read(data)
	if err != nil {
		t.Fatal(err)
	}
	a, c := slides.Split(b), slides.Split(nb)
	if len(a) != len(c) {
		t.Fatalf("%d slides, want %d", len(c), len(a))
	}
	for i := range a {
		if a[i].TitleText() != c[i].TitleText() {
			t.Errorf("slide %d: %q, want %q", i+1, c[i].TitleText(), a[i].TitleText())
		}
	}
	samePartsBut(t, unzip(t, data), unzip(t, export(t, nb)))
}

// A custom shape's text reads as a text box's; an edit keeps the shape
// and its geometry.
func TestEditShapeText(t *testing.T) {
	b, err := Read(decks(t)["foreign"])
	if err != nil {
		t.Fatal(err)
	}
	if err := edit.Set(b, "#s3-1", "{#s3-1}\nNew shape text"); err != nil {
		t.Fatal(err)
	}
	content := string(unzip(t, export(t, reload(t, b)))["content.xml"])
	if !strings.Contains(content, `New shape text</text:p><draw:enhanced-geometry draw:type="ellipse"/></draw:custom-shape>`) {
		t.Errorf("shape:\n%s", content)
	}
}
