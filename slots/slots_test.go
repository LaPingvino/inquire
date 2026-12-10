package slots

import (
	"bytes"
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
	{"Sidebar-p1", Frame, RoleSidebar, Prompt}, {"p4", Flow, RoleBody, Lorem}, {"p6", PictureBox, RolePicture, Picture},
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
	if side == nil || side.Capacity.Elastic || side.Capacity.Words < 20 || side.Capacity.Words > 120 || side.Frame != "Sidebar" {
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
	if err := pkg.Rewrite(&buf, map[string][]byte{"word/document.xml": doc}, nil); err != nil {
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
