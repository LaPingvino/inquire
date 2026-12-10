package slots

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/formats"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/ooxml"
)

func content(t *testing.T, name string) *bundle.Bundle {
	t.Helper()
	b, err := formats.ReadFile(name, formats.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// sameExcept checks the property merge is built on: every part of the
// sample but those allowed is in the result byte for byte, and nothing
// of it is gone.
func sameExcept(t *testing.T, sample, out []byte, allowed ...string) {
	t.Helper()
	a, err := office.OpenPackage(sample)
	if err != nil {
		t.Fatal(err)
	}
	b, err := office.OpenPackage(out)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range a.Names() {
		x, _ := a.Read(n)
		y, err := b.Read(n)
		if err != nil {
			t.Errorf("%s is gone", n)
			continue
		}
		if !bytes.Equal(x, y) && !slices.Contains(allowed, n) {
			t.Errorf("%s changed", n)
		}
	}
	for _, n := range b.Names() {
		if !a.Has(n) && !slices.ContainsFunc(allowed, func(p string) bool { ok, _ := filepath.Match(p, n); return ok }) {
			t.Errorf("%s added", n)
		}
		if d, _ := b.Read(n); strings.HasSuffix(n, ".xml") || strings.HasSuffix(n, ".rels") {
			if err := office.WellFormed(d); err != nil {
				t.Errorf("%s: %v", n, err)
			}
		}
	}
}

// text is a package's document text as InQuire reads it back.
func readBack(t *testing.T, data []byte) *bundle.Bundle {
	t.Helper()
	b, err := ooxml.Read(data, ooxml.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func docText(b *bundle.Bundle) string {
	var parts []string
	model.Walk(b.Doc.Blocks, func(x, _ *model.Block) bool {
		if x.Kind == model.Para || x.Kind == model.Heading {
			parts = append(parts, model.PlainText(x.Inlines))
		}
		if x.Kind == model.Table {
			for _, r := range x.Rows {
				for _, c := range r {
					parts = append(parts, model.PlainText(c))
				}
			}
		}
		return true
	})
	return strings.Join(parts, "\n")
}

func TestMergeWorkbook(t *testing.T) {
	for _, name := range []string{"workbook-sample.docx", "workbook-sample-nl.docx"} {
		t.Run(name, func(t *testing.T) {
			s := sample(t, name)
			out, rep, err := Merge(s, content(t, filepath.Join(templates, "workbook-content.dj")), Options{})
			if err != nil {
				t.Fatal(err)
			}
			// styles.xml, numbering, settings, header, footer, theme: the sample's
			sameExcept(t, s.Data, out, "word/document.xml", "word/_rels/document.xml.rels", "word/media/inquire*")
			if rep.Mode != "slots" || len(rep.Placed) != 21 || len(rep.Homeless) != 0 {
				t.Errorf("mode %s, %d placed, homeless %v", rep.Mode, len(rep.Placed), rep.Homeless)
			}
			// the sidebar's head and its text, each in its own spot
			for _, p := range rep.Placed {
				if p.Slot == "Sidebar-p1" && p.Words != 3 || p.Slot == "Sidebar-p2" && p.Words != 19 {
					t.Errorf("the sidebar: %+v", p)
				}
			}
			want := []string{"p15 (label", "p16 (label", "header1/p1 (header"}
			if len(rep.Left) != len(want) {
				t.Fatalf("left %v", rep.Left)
			}
			for i, w := range want {
				if !strings.HasPrefix(rep.Left[i], w) {
					t.Errorf("left %d: %s", i, rep.Left[i])
				}
			}
			got := readBack(t, out)
			text := docText(got)
			for _, w := range []string{"The Little River", "A workbook for young explorers", "Lesson 1: Water on the move",
				"Every river starts small.", "Did you know?", "A bridge over the little river", "A river never hurries",
				"— A saying of the valley people", "Draw a line from each word", "A valley is low land between hills.",
				"The place where a river begins.", "Think about it", "Where does the water in your town come from?"} {
				if !strings.Contains(text, w) {
					t.Errorf("%q missing", w)
				}
			}
			// what filler is left is what the report says is left: the
			// labels, and the header (read since DOCX headers are)
			for _, l := range strings.Split(text, "\n") {
				l = strings.TrimSpace(l)
				if FillerOf(l) != "" && !strings.HasPrefix(l, "Lorem ipsum:") && l != "Lorem ipsum dolor sit amet" {
					t.Errorf("filler left unsaid: %q", l)
				}
			}
			// the content's headings in the sample's heading styles (Kop1 in the Dutch one)
			h1 := "Heading1"
			if strings.Contains(name, "-nl") {
				h1 = "Kop1"
			}
			doc := part(t, out, "word/document.xml")
			if !regexp.MustCompile(`<w:pStyle w:val="` + h1 + `"/>.{0,400}Lesson 1: Water`).MatchString(doc) {
				t.Errorf("Lesson 1 not in %s", h1)
			}
			// a slot keeps its filler's paragraph settings: the caption stays centred
			if !regexp.MustCompile(`<w:pStyle w:val="[^"]+"/><w:jc w:val="center"/></w:pPr><w:r><w:t xml:space="preserve">A bridge over`).MatchString(doc) {
				t.Error("the caption lost its centring")
			}
			// the picture control holds the content's picture, fitted to its box
			if !strings.Contains(doc, `r:embed="rIdInq1"`) || strings.Contains(doc, "showingPlcHdr") {
				t.Error("picture control not filled")
			}
		})
	}
}

func part(t *testing.T, data []byte, name string) string {
	t.Helper()
	p, err := office.OpenPackage(data)
	if err != nil {
		t.Fatal(err)
	}
	d, err := p.Read(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(d)
}

// A text with no picture changes the document's body and nothing else.
func TestMergeOnlyBody(t *testing.T) {
	s := sample(t, "workbook-sample.docx")
	dir := t.TempDir()
	src, err := os.ReadFile(filepath.Join(templates, "workbook-content.dj"))
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Replace(string(src), "![A river under a bridge](river.png)\n", "", 1)
	if err := os.WriteFile(filepath.Join(dir, "c.dj"), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	out, rep, err := Merge(s, content(t, filepath.Join(dir, "c.dj")), Options{})
	if err != nil {
		t.Fatal(err)
	}
	sameExcept(t, s.Data, out, "word/document.xml")
	if len(rep.Changed) != 1 || rep.Changed[0] != "word/document.xml" {
		t.Errorf("changed %v", rep.Changed)
	}
}

func TestMergeSlotsMap(t *testing.T) {
	s := sample(t, "workbook-sample.docx")
	m, err := ReadMap([]byte("[slots]\np15 = \"My answer:\"\np16 = \"My friend's answer:\"\n\"header1/p1\" = \"The Little River — Book 3\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	out, rep, err := Merge(s, content(t, filepath.Join(templates, "workbook-content.dj")), Options{Map: m})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Left) != 0 {
		t.Errorf("left %v", rep.Left)
	}
	sameExcept(t, s.Data, out, "word/document.xml", "word/header1.xml", "word/_rels/document.xml.rels", "word/media/inquire*")
	h := part(t, out, "word/header1.xml")
	if !strings.Contains(h, "The Little River — Book 3") || !strings.Contains(h, "<w:drawing>") {
		t.Errorf("header: the text or the logo is not there:\n%s", h)
	}
	doc := part(t, out, "word/document.xml")
	if !regexp.MustCompile(`My answer:</w:t></w:r>.{0,200}<w:tab/>`).MatchString(doc) {
		t.Error("label not before its fill-in line")
	}
}

func TestMergeByOrderAndPlace(t *testing.T) {
	s := sample(t, "workbook-sample.docx")
	c := content(t, filepath.Join(templates, "workbook-content.dj"))
	if _, _, err := Merge(s, c, Options{By: "place"}); !errors.Is(err, ErrByPlace) {
		t.Errorf("--by place: %v", err)
	}
	_, rep, err := Merge(s, c, Options{By: "order"})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Placed) == 0 || rep.Placed[0].Slot != "p1" || rep.Placed[1].Slot != "p2" {
		t.Errorf("order: %+v", rep.Placed[:2])
	}
}

func TestMergeCertificateRows(t *testing.T) {
	s := sample(t, "certificate.docx")
	rowsData, err := os.ReadFile(filepath.Join(templates, "certificate-rows.csv"))
	if err != nil {
		t.Fatal(err)
	}
	rows, err := ReadRows(rowsData, "rows.csv")
	if err != nil || len(rows) != 3 {
		t.Fatalf("rows: %v %d", err, len(rows))
	}
	var docs [][]byte
	for i, r := range rows {
		vals := r.Values()
		vals["title"], vals["date"], vals["author"] = "Certificates", "1 June", "The team"
		out, rep, err := Merge(s, nil, Options{Values: vals})
		if err != nil {
			t.Fatal(err)
		}
		sameExcept(t, s.Data, out, "word/document.xml", "word/header1.xml", "word/footer1.xml")
		doc := part(t, out, "word/document.xml")
		text := docText(readBack(t, out))
		for _, w := range []string{r["name"], r["class"], "Place: " + r["place"], "Given on 1 June."} {
			if !strings.Contains(text, w) {
				t.Errorf("row %d: %q missing in\n%s", i+1, w, text)
			}
		}
		if strings.Contains(doc, "MERGEFIELD") || strings.Contains(doc, "showingPlcHdr") || strings.Contains(doc, "{{data") {
			t.Errorf("row %d: a field is left", i+1)
		}
		if teacher := strings.Contains(text, "Teacher:"); teacher != (r["teacher"] != "") {
			t.Errorf("row %d: teacher line %v", i+1, teacher)
		}
		if h := part(t, out, "word/header1.xml"); !strings.Contains(h, "Certificates") || strings.Contains(h, "{{") {
			t.Errorf("header: %s", h)
		}
		if !strings.Contains(part(t, out, "word/footer1.xml"), "Signed: The team") {
			t.Error("footer")
		}
		if !slices.ContainsFunc(rep.Fields, func(f FieldUse) bool { return f.Name == "data.name" && f.Filled }) {
			t.Errorf("report: %+v", rep.Fields)
		}
		docs = append(docs, out)
	}
	all, _, err := Combine(docs)
	if err != nil {
		t.Fatal(err)
	}
	doc := part(t, all, "word/document.xml")
	if n := strings.Count(doc, `<w:br w:type="page"/>`); n != 2 {
		t.Errorf("%d page breaks", n)
	}
	ids := regexp.MustCompile(`<w:id w:val="(\d+)"`).FindAllStringSubmatch(doc, -1)
	seen := map[string]bool{}
	for _, id := range ids {
		if seen[id[1]] {
			t.Errorf("id %s twice", id[1])
		}
		seen[id[1]] = true
	}
	if err := office.WellFormed([]byte(doc)); err != nil {
		t.Error(err)
	}
}

// A row with no value keeps a mail merge's field for Word.
func TestMergeFieldKept(t *testing.T) {
	s := sample(t, "certificate.docx")
	out, rep, err := Merge(s, nil, Options{Values: map[string]string{"name": "Ana"}})
	if err != nil {
		t.Fatal(err)
	}
	doc := part(t, out, "word/document.xml")
	if !strings.Contains(doc, "MERGEFIELD class") && !strings.Contains(doc, "MERGEFIELD  class") {
		t.Error("the class field is gone")
	}
	if !slices.ContainsFunc(rep.Fields, func(f FieldUse) bool { return f.Name == "data.class" && !f.Filled }) {
		t.Error("not reported as left")
	}
}

func TestMergeODT(t *testing.T) {
	s := sample(t, "lesson-sample.odt")
	out, rep, err := Merge(s, content(t, filepath.Join(templates, "workbook-content.dj")), Options{})
	if err != nil {
		t.Fatal(err)
	}
	sameExcept(t, s.Data, out, "content.xml", "styles.xml", "META-INF/manifest.xml", "Pictures/*")
	c := part(t, out, "content.xml")
	for _, w := range []string{"The Little River", "Draw a line from each word to its meaning.", "Did you know?", "The land along the side of a river."} {
		if !strings.Contains(c, w) {
			t.Errorf("%q missing", w)
		}
	}
	if strings.Contains(c, "text:placeholder") || strings.Contains(c, "Lorem") {
		t.Error("filler left in content.xml")
	}
	if !strings.Contains(part(t, out, "styles.xml"), ">The Little River<") {
		t.Error("{{title}} in the header not filled")
	}
	if !slices.ContainsFunc(rep.Homeless, func(h string) bool { return strings.Contains(h, "r3c2") }) {
		t.Errorf("the table's third row is not reported: %v", rep.Homeless)
	}
}

func TestMergePPTX(t *testing.T) {
	s := sample(t, "lesson-sample.pptx")
	out, rep, err := Merge(s, content(t, filepath.Join(templates, "workbook-content.dj")), Options{})
	if err != nil {
		t.Fatal(err)
	}
	sameExcept(t, s.Data, out, "ppt/slides/slide1.xml", "ppt/slides/slide2.xml", "ppt/slides/slide3.xml",
		"ppt/slides/_rels/slide2.xml.rels", "ppt/media/inquire*", "[Content_Types].xml")
	s2 := part(t, out, "ppt/slides/slide2.xml")
	if !strings.Contains(s2, "Lesson 1: Water on the move") || !strings.Contains(s2, "<p:pic>") || strings.Contains(s2, "Lorem") {
		t.Errorf("slide 2:\n%s", s2)
	}
	if !strings.Contains(part(t, out, "ppt/slides/slide1.xml"), "The Little River") {
		t.Error("title slide")
	}
	if !slices.ContainsFunc(rep.Placed, func(p Placement) bool { return p.Slot == "s2/title" && p.Over }) {
		t.Error("the long title is not said to be too long")
	}
}

func TestReadRows(t *testing.T) {
	want := []Row{{"name": "Ana", "class": "A"}, {"name": "Bo", "class": "B"}}
	for name, src := range map[string]string{
		"r.csv":  "name,class\nAna,A\nBo,B\n",
		"r.tsv":  "name\tclass\nAna\tA\nBo\tB\n",
		"r.json": `[{"name":"Ana","class":"A"},{"name":"Bo","class":"B"}]`,
		"r.toml": "[[rows]]\nname = \"Ana\"\nclass = \"A\"\n[[rows]]\nname = \"Bo\"\nclass = \"B\"\n",
		"":       "name\tclass\nAna\tA\nBo\tB\n",
	} {
		got, err := ReadRows([]byte(src), name)
		if err != nil || len(got) != 2 || got[0]["name"] != want[0]["name"] || got[1]["class"] != want[1]["class"] {
			t.Errorf("%s: %v %v", name, got, err)
		}
	}
	if n := OutName("out/cert-{{name}}-{{row}}.docx", Row{"name": "A/B"}, 2); n != "out/cert-A-B-2.docx" {
		t.Errorf("out name %s", n)
	}
}

// MERGEFIELD reads as a data field and one with no value writes as one.
func TestMergeFieldRoundTrip(t *testing.T) {
	s := sample(t, "certificate.docx")
	b, err := ooxml.Read(s.Data, ooxml.Options{})
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	model.WalkInlines(b.Doc.Blocks, func(in *model.Inline) {
		if in.Kind == model.Field {
			names = append(names, in.Text)
		}
	})
	if !slices.Contains(names, "data.name") || !slices.Contains(names, "data.class") {
		t.Fatalf("fields %v", names)
	}
	var buf bytes.Buffer
	if err := ooxml.Export(b, &buf); err != nil {
		t.Fatal(err)
	}
	if doc := part(t, buf.Bytes(), "word/document.xml"); !strings.Contains(doc, "MERGEFIELD name") {
		t.Error("written without its MERGEFIELD")
	}
}

// A sample written anew instead of patched is an error, not a result.
func TestMergeNotWrittenAnew(t *testing.T) {
	s := sample(t, "workbook-sample.docx")
	b, err := ooxml.Read(s.Data, ooxml.Options{})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := ooxml.Export(b, &buf); err != nil {
		t.Fatal(err)
	}
	if err := patchedOnly(s.Data, buf.Bytes()); err == nil {
		t.Error("a fresh package passed for a patched one")
	}
}

func TestMergeExplicitSlot(t *testing.T) {
	s := sample(t, "workbook-sample.docx")
	dir := t.TempDir()
	src := "{slot=Sidebar-p1}\nWater is shared.\n\nThe river runs.\n"
	if err := os.WriteFile(filepath.Join(dir, "c.dj"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	_, rep, err := Merge(s, content(t, filepath.Join(dir, "c.dj")), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Placed[0].Slot != "Sidebar-p1" || !slices.ContainsFunc(rep.Placed, func(p Placement) bool { return p.Slot == "p4" }) {
		t.Errorf("%+v", rep.Placed)
	}
}

// A MERGEFIELD merged once shows its value: read as the field, the value
// kept as the document's data, so a plain convert loses nothing.
func TestMergeFieldShownValue(t *testing.T) {
	s := sample(t, "certificate.docx")
	pkg, err := office.OpenPackage(s.Data)
	if err != nil {
		t.Fatal(err)
	}
	doc, _ := pkg.Read("word/document.xml")
	var buf bytes.Buffer
	if err := pkg.Rewrite(&buf, map[string][]byte{"word/document.xml": bytes.Replace(doc, []byte("«name»"), []byte("Ana"), 1)}, nil); err != nil {
		t.Fatal(err)
	}
	b, err := ooxml.Read(buf.Bytes(), ooxml.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if v, ok := b.Field("data.name"); !ok || v != "Ana" {
		t.Errorf("data.name = %q %v", v, ok)
	}
	if _, ok := b.Field("data.class"); ok {
		t.Error("«class» taken for a value")
	}
}

// {{content}}: the content goes there, the sample's text around it stays.
func TestMergeContentMode(t *testing.T) {
	s := sample(t, "certificate.docx")
	out, rep, err := Merge(s, content(t, filepath.Join(templates, "workbook-content.dj")), Options{Values: map[string]string{"name": "Ana"}})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Mode != "content" {
		t.Errorf("mode %s", rep.Mode)
	}
	// its styles are the sample's: list items and tables mapped, none added
	sameExcept(t, s.Data, out, "word/document.xml", "word/header1.xml", "word/footer1.xml", "word/numbering.xml",
		"word/_rels/document.xml.rels", "word/media/*")
	text := docText(readBack(t, out))
	i, j, k := strings.Index(text, "Certificate of Participation"), strings.Index(text, "Every river starts small"), strings.Index(text, "Place:")
	if i < 0 || j < i || k < j || strings.Contains(text, "{{content}}") {
		t.Errorf("order %d %d %d:\n%s", i, j, k, text)
	}
	if !strings.Contains(text, "given to Ana") {
		t.Error("the row's name")
	}
}

// No filler and no {{content}}: the content replaces the body; the
// sample's headers, styles and the like stay.
func TestMergeBodyMode(t *testing.T) {
	s := sample(t, "workbook-filled.docx")
	if len(s.Slots) != 0 {
		t.Fatalf("%d slots", len(s.Slots))
	}
	c := content(t, filepath.Join(templates, "workbook-content.dj"))
	c.Meta.Title = "Another title"
	out, rep, err := Merge(s, c, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Mode != "body" {
		t.Errorf("mode %s", rep.Mode)
	}
	sameExcept(t, s.Data, out, "word/document.xml", "word/numbering.xml", "word/_rels/document.xml.rels", "word/media/*")
	text := docText(readBack(t, out))
	if !strings.Contains(text, "Every river starts small") || strings.Contains(text, "Some rivers are so long that their water takes many weeks to travel from the hills to the sea.\nSome rivers") {
		t.Errorf("body:\n%s", text)
	}
	if !slices.ContainsFunc(rep.Notes, func(n string) bool { return strings.Contains(n, `"Another title" has no place`) }) {
		t.Errorf("the title's loss is not said: %v", rep.Notes)
	}
}

// {{#if x}} and {{/if}} as paragraphs of their own keep or take out the
// paragraphs between them.
func TestMergeBlockIf(t *testing.T) {
	s := sample(t, "certificate.docx")
	pkg, err := office.OpenPackage(s.Data)
	if err != nil {
		t.Fatal(err)
	}
	doc, _ := pkg.Read("word/document.xml")
	para := func(t string) string { return `<w:p><w:r><w:t>` + t + `</w:t></w:r></w:p>` }
	block := para("{{#if prize}}") + para("A prize for ") + para("{{data.prize}}") + para("{{/if}}")
	i := bytes.LastIndex(doc, []byte("<w:sectPr"))
	doc = append(append(append([]byte{}, doc[:i]...), block...), doc[i:]...)
	var buf bytes.Buffer
	if err := pkg.Rewrite(&buf, map[string][]byte{"word/document.xml": doc}, nil); err != nil {
		t.Fatal(err)
	}
	s, err = Find(buf.Bytes(), "docx")
	if err != nil {
		t.Fatal(err)
	}
	for _, prize := range []string{"", "the best drawing"} {
		out, _, err := Merge(s, nil, Options{Values: map[string]string{"prize": prize}})
		if err != nil {
			t.Fatal(err)
		}
		d := part(t, out, "word/document.xml")
		if strings.Contains(d, "{{#if") || strings.Contains(d, "{{/if") {
			t.Errorf("%q: markers left", prize)
		}
		if strings.Contains(d, "A prize for") != (prize != "") || (prize != "" && !strings.Contains(d, prize)) {
			t.Errorf("%q: the block", prize)
		}
	}
}

// A {slot=ID} or a --slots entry naming no slot is said, and where the
// content went instead: a block of a slot's run goes to that slot, an
// unknown id's block by its role, a literal for an unknown id nowhere.
func TestMergeUnknownSlot(t *testing.T) {
	s := sample(t, "workbook-sample.docx")
	dir := t.TempDir()
	src := "{slot=p99}\nThis text targets a slot that is not there.\n\n## A heading\n\n{slot=p5}\nThis goes where p5 is.\n"
	if err := os.WriteFile(filepath.Join(dir, "c.dj"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	m, err := ReadMap([]byte("[slots]\np98 = \"A label\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	_, rep, err := Merge(s, content(t, filepath.Join(dir, "c.dj")), Options{Map: m})
	if err != nil {
		t.Fatal(err)
	}
	has := func(xs []string, subs ...string) bool {
		return slices.ContainsFunc(xs, func(x string) bool {
			for _, sub := range subs {
				if !strings.Contains(x, sub) {
					return false
				}
			}
			return true
		})
	}
	if !has(rep.Warnings, "{slot=p99}", "no slot p99", "by its role, to p4") {
		t.Errorf("p99 not said: %q", rep.Warnings)
	}
	if !has(rep.Warnings, "{slot=p5}", "one of slot p4's blocks") {
		t.Errorf("p5 not said: %q", rep.Warnings)
	}
	if !has(rep.Warnings, "--slots names p98", "not placed") || !has(rep.Homeless, "p98") {
		t.Errorf("p98 not said: %q %q", rep.Warnings, rep.Homeless)
	}
}

// A text clearly longer than the Lorem Ipsum of the flow slot it goes
// to is said (longer, not too long: the flow grows); one about as long
// is not, nor one into a prompt.
func TestMergeLonger(t *testing.T) {
	s := sample(t, "workbook-sample.docx")
	body := s.Slot("p4")
	if body == nil || body.Capacity.PerLine == 0 || body.Capacity.Lines < 2 {
		t.Fatalf("p4 %+v", body)
	}
	dir := t.TempDir()
	long := strings.TrimSpace(strings.Repeat("The river runs on. ", body.Capacity.PerLine*(body.Capacity.Lines*2+2)/4))
	short := strings.TrimSpace(strings.Repeat("The river runs on. ", body.Capacity.Words/4))
	for _, c := range []struct {
		text string
		want bool
	}{{long, true}, {short, false}} {
		if err := os.WriteFile(filepath.Join(dir, "c.dj"), []byte("{slot=p4}\n"+c.text+"\n\n{slot=p11}\n"+long+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		_, rep, err := Merge(s, content(t, filepath.Join(dir, "c.dj")), Options{})
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range rep.Placed {
			switch p.Slot {
			case "p4":
				if p.Longer != c.want || p.SampleLines != body.Capacity.Lines || p.Over {
					t.Errorf("%d words: %+v, want longer %v", p.Words, p, c.want)
				}
			case "p11":
				if p.Longer {
					t.Errorf("a prompt's slot said longer: %+v", p)
				}
			}
		}
	}
	// the workbook's own text is about as long as its filler
	_, rep, err := Merge(s, content(t, filepath.Join(templates, "workbook-content.dj")), Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range rep.Placed {
		if p.Longer {
			t.Errorf("the workbook's text said longer: %+v", p)
		}
	}
}
