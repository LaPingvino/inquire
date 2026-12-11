package slots

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/internal/office"
)

var templates = filepath.Join("..", "testdata", "templates")

func sample(t *testing.T, name string) *Sample {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(templates, name))
	if err != nil {
		t.Fatal(err)
	}
	s, err := Find(data, FormatOf(name))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// want is a slot's id, container, role and filler.
type want struct{ id, container, role, filler string }

func check(t *testing.T, s *Sample, wants []want) {
	t.Helper()
	got := map[string]Slot{}
	for _, sl := range s.Slots {
		got[sl.ID] = sl
	}
	for _, w := range wants {
		sl, ok := got[w.id]
		if !ok {
			t.Errorf("no slot %s (%s %s)", w.id, w.container, w.role)
			continue
		}
		if sl.Container != w.container || sl.Role != w.role || sl.Filler != w.filler {
			t.Errorf("%s: %s %s %s, want %s %s %s", w.id, sl.Container, sl.Role, sl.Filler, w.container, w.role, w.filler)
		}
	}
	if len(s.Slots) != len(wants) {
		var ids []string
		for _, sl := range s.Slots {
			ids = append(ids, sl.ID)
		}
		t.Errorf("%d slots, want %d: %v", len(s.Slots), len(wants), ids)
	}
}

var workbookSlots = []want{
	{"p1", Flow, RoleTitle, Control}, {"p2", Flow, RoleSubtitle, Lorem}, {"p3", Flow, "heading1", Lorem},
	{"Sidebar-p1", Frame, RoleSidebar, Prompt}, {"Sidebar-p2", Frame, RoleSidebar, Lorem}, {"p4", Flow, RoleBody, Lorem}, {"p6", PictureBox, RolePicture, Picture},
	{"p7", Flow, RoleCaption, Lorem}, {"p8", Flow, RoleQuote, Lorem}, {"p9", Flow, RoleSource, Lorem},
	{"p10", Flow, "heading2", Lorem}, {"p11", Flow, RoleBody, Control}, {"p12", Flow, RoleList, Lorem},
	{"p15", Flow, RoleLabel, Lorem}, {"p16", Flow, RoleLabel, Lorem},
	{"p18/r1c1", Cell, RoleCell, Lorem}, {"p18/r1c2", Cell, RoleCell, Lorem}, {"p18/r2c1", Cell, RoleCell, Lorem},
	{"p18/r2c2", Cell, RoleCell, Lorem}, {"p18/r3c1", Cell, RoleCell, Lorem}, {"p18/r3c2", Cell, RoleCell, Control},
	{"p19", Flow, "heading2", Lorem}, {"p20", Flow, RoleBody, Lorem}, {"header1/p1", Header, RoleHeader, Lorem},
}

// TestWorkbookSlots: the workbook sample's filler, each kind in its
// container with its role; the Dutch-styled one the same; the filled
// workbook has none.
func TestWorkbookSlots(t *testing.T) {
	s := sample(t, "workbook-sample.docx")
	check(t, s, workbookSlots)
	check(t, sample(t, "workbook-sample-nl.docx"), workbookSlots)
	if f := sample(t, "workbook-filled.docx"); len(f.Slots) != 0 {
		t.Errorf("the filled workbook has slots: %+v", f.Slots)
	}
	body := s.Slot("p4")
	if body == nil || len(body.Blocks) != 2 || body.Blocks[1] != "p5" || !body.Capacity.Elastic || body.Capacity.PerLine < 5 {
		t.Errorf("the body slot is not p4–p5, elastic: %+v", body)
	}
	side := s.Slot("Sidebar-p1")
	// the frame has no height of its own: it is measured from its text in
	// the system's fonts (20 words on Linux's, 10 on macOS's and Windows')
	if side == nil || side.Capacity.Elastic || side.Capacity.Words < 8 || side.Capacity.Words > 120 || side.Frame != "Sidebar" {
		t.Errorf("the sidebar holds a fixed number of words: %+v", side)
	}
	if pic := s.Slot("p6"); pic == nil || pic.Capacity.W != 216 || pic.Capacity.H != 144 {
		t.Errorf("the picture placeholder is 216×144pt: %+v", pic)
	}
	for _, id := range []string{"p1", "p4", "Sidebar-p1", "p18/r2c2", "header1/p1"} {
		if sl := s.Slot(id); sl == nil || len(sl.Boxes) == 0 || sl.Boxes[0].Page != 1 {
			t.Errorf("%s has no box on page 1: %+v", id, sl)
		}
	}
	// the header's box is its paragraph's, in the page's top margin
	if h := s.Slot("header1/p1"); h != nil && len(h.Boxes) > 0 && (h.Boxes[0].Y > 72 || h.Boxes[0].W < 100) {
		t.Errorf("the header's box %+v is not its paragraph's", h.Boxes[0])
	}
	if len(s.Fields) != 1 || s.Fields[0].Name != "title" {
		t.Errorf("fields %+v, want the title control", s.Fields)
	}
}

func TestCertificateFields(t *testing.T) {
	s := sample(t, "certificate.docx")
	check(t, s, []want{{"p5", Flow, RoleBody, Control}})
	if sl := s.Slot("p5"); sl == nil || !sl.Partial || sl.Before != "Place:" || sl.Tag != "data.place" {
		t.Errorf("the place control is part of its line: %+v", sl)
	}
	names := map[string]string{}
	for _, f := range s.Fields {
		if names[f.Name+"@"+f.Part] == "" || f.Kind != "text" {
			names[f.Name+"@"+f.Part] = f.Kind
		}
	}
	for k, kind := range map[string]string{"data.name@word/document.xml": "mergefield", "data.class@word/document.xml": "mergefield",
		"content@word/document.xml": "text", "data.teacher@word/document.xml": "if", "data.place@word/document.xml": "control",
		"date@word/document.xml": "text", "title@word/header1.xml": "text", "author@word/footer1.xml": "text"} {
		if names[k] != kind {
			t.Errorf("field %s: %q, want %q (%v)", k, names[k], kind, names)
		}
	}
}

func TestODTSlots(t *testing.T) {
	check(t, sample(t, "lesson-sample.odt"), []want{
		{"p1", Flow, RoleTitle, Placeholder}, {"p2", Flow, "heading1", Lorem}, {"Sidebar-p1", Frame, RoleSidebar, Lorem},
		{"p3", Flow, RoleBody, Lorem}, {"p5", Flow, RoleQuote, Lorem}, {"p6", Flow, "heading2", Lorem},
		{"p7", Flow, RoleBody, Placeholder},
		{"p8/r1c1", Cell, RoleCell, Lorem}, {"p8/r1c2", Cell, RoleCell, Lorem}, {"p8/r2c1", Cell, RoleCell, Lorem},
		{"p8/r2c2", Cell, RoleCell, Lorem},
	})
}

func TestPPTXSlots(t *testing.T) {
	s := sample(t, "lesson-sample.pptx")
	check(t, s, []want{
		{"s1/ctrTitle", Shape, RoleTitle, Placeholder}, {"s1/subTitle1", Shape, RoleSubtitle, Placeholder},
		{"s2/title", Shape, RoleTitle, Lorem}, {"s2/body1", Shape, RoleBody, Lorem}, {"s2/pic2", PictureBox, RolePicture, Picture},
		{"s3/title", Shape, RoleTitle, Placeholder}, {"s3/body1", Shape, RoleBody, Placeholder}, {"s3/pic2", PictureBox, RolePicture, Picture},
	})
	if b := s.Slot("s3/body1"); b == nil || b.Text != "Type the lesson's key points here" || b.Capacity.Words < 10 {
		t.Errorf("the body takes its layout's custom prompt and a capacity: %+v", b)
	}
	if b := s.Slot("s1/ctrTitle"); b == nil || b.Text != "Click to add title" || len(b.Boxes) != 1 {
		t.Errorf("the title takes PowerPoint's own prompt and its layout's box: %+v", b)
	}
}

// bodySample is the certificate sample with its body's paragraphs
// replaced (its section, header and footer kept): an invented sample.
func bodySample(t *testing.T, body string) *Sample {
	t.Helper()
	return partsSample(t, body, nil)
}

// partsSample is bodySample with other parts replaced too.
func partsSample(t *testing.T, body string, parts map[string][]byte) *Sample {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(templates, "certificate.docx"))
	if err != nil {
		t.Fatal(err)
	}
	pkg, err := office.OpenPackage(data)
	if err != nil {
		t.Fatal(err)
	}
	doc, _ := pkg.Read("word/document.xml")
	i, j := bytes.Index(doc, []byte("<w:body>"))+len("<w:body>"), bytes.LastIndex(doc, []byte("<w:sectPr"))
	doc = append(append(append([]byte{}, doc[:i]...), body...), doc[j:]...)
	var buf bytes.Buffer
	changed := map[string][]byte{"word/document.xml": doc}
	for name, d := range parts {
		changed[name] = d
	}
	if err := pkg.Rewrite(&buf, changed, nil); err != nil {
		t.Fatal(err)
	}
	s, err := Find(buf.Bytes(), "docx")
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// wp is a paragraph of text, in a style ("" none).
func wp(style, text string) string {
	p := "<w:p>"
	if style != "" {
		p += `<w:pPr><w:pStyle w:val="` + style + `"/></w:pPr>`
	}
	return p + `<w:r><w:t xml:space="preserve">` + text + `</w:t></w:r></w:p>`
}

// Word's gallery brackets are slots when they are the whole paragraph,
// fields among a paragraph's own text; a linked "Click here" and an
// editor's bracket are neither.
func TestBracketPlaceholders(t *testing.T) {
	s := bodySample(t, wp("Heading1", "A letter")+wp("", "[Document Title]")+wp("", "We write about the river.")+
		wp("", "Dear [Name],")+wp("", "He said it [the river] was cold, as noted [1].")+wp("", "[Write your answer here]")+
		wp("", "The end.")+
		`<w:p><w:hyperlink w:anchor="plan"><w:r><w:t>Click here to see the plan</w:t></w:r></w:hyperlink></w:p>`)
	check(t, s, []want{{"p2", Flow, RoleBody, Prompt}, {"p6", Flow, RoleBody, Prompt}})
	var got []string
	for _, f := range s.Fields {
		if f.Kind == "bracket" {
			got = append(got, f.Name+" "+f.Text)
		}
	}
	if strings.Join(got, ";") != "data.name [Name]" {
		t.Errorf("bracket fields %q", got)
	}
	for _, v := range []map[string]string{{"Name": "Ana"}, nil} {
		out, rep, err := Merge(s, nil, Options{Values: v})
		if err != nil {
			t.Fatal(err)
		}
		doc := part(t, out, "word/document.xml")
		i := slices.IndexFunc(rep.Fields, func(f FieldUse) bool { return f.Kind == "bracket" })
		if v != nil {
			if !strings.Contains(doc, "Dear Ana,") || i < 0 || !rep.Fields[i].Filled || rep.Fields[i].Text != "[Name]" {
				t.Errorf("[Name] not filled from Name: %+v", rep.Fields)
			}
		} else if !strings.Contains(doc, "Dear [Name],") || i < 0 || rep.Fields[i].Filled {
			t.Errorf("[Name] with no value not kept and said: %+v", rep.Fields)
		}
		if !strings.Contains(doc, "[the river]") || !strings.Contains(doc, "[1]") || !strings.Contains(doc, "[Document Title]") {
			t.Error("an editor's bracket, a reference or a slot's filler was touched")
		}
	}
}

// A run of filler is cut where its kind changes: a prompt is a spot of
// its own, Lorem Ipsum paragraphs next to each other one; a merge deals
// the content's paragraphs out over the run in order.
func TestRunsCutByKind(t *testing.T) {
	lorem := "Lorem ipsum dolor sit amet, consectetur adipiscing elit."
	s := bodySample(t, wp("Heading1", "A letter")+wp("", "Click here to enter a subtitle.")+wp("", lorem)+wp("", lorem)+
		wp("", "[Type your address here]")+wp("", "Click here to enter text.")+wp("", lorem)+wp("", "The end."))
	check(t, s, []want{{"p2", Flow, RoleBody, Prompt}, {"p3", Flow, RoleBody, Lorem}, {"p5", Flow, RoleBody, Prompt},
		{"p6", Flow, RoleBody, Prompt}, {"p7", Flow, RoleBody, Lorem}})
	if sl := s.Slot("p3"); sl == nil || strings.Join(sl.Blocks, " ") != "p3 p4" {
		t.Errorf("the Lorem Ipsum paragraphs are not one slot: %+v", sl)
	}
	if run := s.Run("p2"); len(run) != 5 {
		t.Errorf("the run is %d slots", len(run))
	}
	dir := t.TempDir()
	for _, c := range []struct {
		paras []string
		want  map[string]string
	}{
		{[]string{"A subtitle.", "Body one.", "Body two.", "An address.", "A text.", "The rest.", "And more."},
			map[string]string{"p2": "A subtitle.", "p3": "Body one. Body two.", "p5": "An address.", "p6": "A text.", "p7": "The rest. And more."}},
		{[]string{"A subtitle.", "Body one."}, map[string]string{"p2": "A subtitle.", "p3": "Body one."}},
	} {
		if err := os.WriteFile(filepath.Join(dir, "c.dj"), []byte(strings.Join(c.paras, "\n\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		for _, by := range []string{"role", "order"} {
			_, rep, err := Merge(s, content(t, filepath.Join(dir, "c.dj")), Options{By: by})
			if err != nil {
				t.Fatal(err)
			}
			got := map[string]string{}
			for _, p := range rep.Placed {
				got[p.Slot] = fmt.Sprint(p.Words)
			}
			for id, text := range c.want {
				if got[id] != fmt.Sprint(len(strings.Fields(text))) {
					t.Errorf("%s, %d paragraphs: %s got %s words, want %q (%+v)", by, len(c.paras), id, got[id], text, rep.Placed)
				}
			}
			if len(got) != len(c.want) || len(rep.Left) != 5-len(c.want) {
				t.Errorf("%s: placed %v, left %v", by, got, rep.Left)
			}
		}
	}
}

// A footer's slot has its box at the page's foot; a linked prompt in a
// header or a table cell is a link, not a slot.
func TestRegionBoxesAndLinks(t *testing.T) {
	const ns = `xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"`
	linked := `<w:p><w:hyperlink w:anchor="top"><w:r><w:t>Click here to enter text.</w:t></w:r></w:hyperlink></w:p>`
	s := partsSample(t, wp("", "A letter.")+`<w:tbl><w:tr><w:tc>`+linked+`</w:tc><w:tc>`+wp("", "Lorem ipsum dolor")+`</w:tc></w:tr></w:tbl>`+
		wp("", "The end."), map[string][]byte{
		"word/header1.xml": []byte(`<w:hdr ` + ns + `>` + linked + `</w:hdr>`),
		"word/footer1.xml": []byte(`<w:ftr ` + ns + `>` + wp("Footer", "Lorem ipsum dolor sit amet") + `</w:ftr>`),
	})
	check(t, s, []want{{"p2/r1c2", Cell, RoleCell, Lorem}, {"footer1/p1", Footer, RoleFooter, Lorem}})
	if f := s.Slot("footer1/p1"); f == nil || len(f.Boxes) != 1 || f.Boxes[0].Y < 700 {
		t.Errorf("the footer's box is not at the page's foot: %+v", f)
	}
}

// An ODT's "Dear [Name]," is a field too, listed and filled.
func TestBracketFieldODT(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(templates, "lesson-sample.odt"))
	if err != nil {
		t.Fatal(err)
	}
	pkg, err := office.OpenPackage(data)
	if err != nil {
		t.Fatal(err)
	}
	c, _ := pkg.Read("content.xml")
	c = bytes.Replace(c, []byte("<office:text>"), []byte("<office:text><text:p>Dear [Name], welcome.</text:p>"), 1)
	var buf bytes.Buffer
	if err := pkg.Rewrite(&buf, map[string][]byte{"content.xml": c}, nil); err != nil {
		t.Fatal(err)
	}
	s, err := Find(buf.Bytes(), "odt")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(s.Fields, func(f Field) bool { return f.Kind == "bracket" && f.Name == "data.name" && f.Text == "[Name]" }) {
		t.Errorf("fields %+v", s.Fields)
	}
	out, _, err := Merge(s, nil, Options{Values: map[string]string{"name": "Ana"}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(part(t, out, "content.xml"), "Dear Ana, welcome.") {
		t.Error("[Name] not filled in the ODT")
	}
}
