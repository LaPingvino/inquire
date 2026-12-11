package ooxml

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/internal/office/officetest"
	"github.com/LaPingvino/inquire/style"
	"github.com/LaPingvino/inquire/units"
)

// styleEl is the w:style element of id in styles.xml.
func styleEl(s, id string) string {
	i := strings.Index(s, `w:styleId="`+id+`"`)
	if i < 0 {
		return ""
	}
	i = strings.LastIndex(s[:i], "<w:style ")
	j := strings.Index(s[i:], "</w:style>")
	return s[i : i+j+len("</w:style>")]
}

// Any edit to a foreign style (colour, size, spacing, alignment, font) is
// made in place: what InQuire does not model in it stays, what would
// override the new value goes, a new element stands in its schema place,
// and nothing is said (nothing is lost).
func TestStylePatchInPlace(t *testing.T) {
	src, err := os.ReadFile("../internal/office/testdata/client.docx")
	if err != nil {
		t.Fatal(err)
	}
	b, err := Read(src, Options{Passthrough: true})
	if err != nil {
		t.Fatal(err)
	}
	p := *b.Styles.Get(style.Paragraph, "Heading1")
	color, font, align := "#112233", "Georgia", "center"
	size, after := units.Length(18), units.Length(9)
	p.Color, p.Font, p.Align, p.Size, p.SpaceAfter = &color, &font, &align, &size, &after
	b.Styles.Set(style.Paragraph, "Heading1", &p)
	var out bytes.Buffer
	var warned []string
	if err := ExportWarn(b, &out, func(l string) { warned = append(warned, l) }); err != nil {
		t.Fatal(err)
	}
	if len(warned) > 0 {
		t.Errorf("warned: %v", warned)
	}
	_, before := officetest.Parts(t, src)
	_, parts := officetest.Parts(t, out.Bytes())
	h := styleEl(string(parts["word/styles.xml"]), "Heading1")
	for _, k := range []string{`<w:link w:val="Heading1Char" />`, "<w:keepLines />", `<w:uiPriority w:val="9" />`, `<w:rsid w:val="00A10FD9" />`,
		`w:eastAsiaTheme="majorEastAsia"`, `w:ascii="Georgia"`, `<w:color w:val="112233"`, `<w:sz w:val="36"`,
		`<w:szCs w:val="36"`, `w:after="180" w:before="360"`, `<w:jc w:val="center"`} {
		if !strings.Contains(h, k) {
			t.Errorf("no %s in:\n%s", k, h)
		}
	}
	for _, k := range []string{"asciiTheme", "hAnsiTheme", "cstheme", "themeColor", "themeShade"} {
		if strings.Contains(h, k) {
			t.Errorf("%s left over the new value:\n%s", k, h)
		}
	}
	if i, j, k := strings.Index(h, "<w:spacing"), strings.Index(h, "<w:jc"), strings.Index(h, "<w:outlineLvl"); i > j || j > k {
		t.Errorf("w:jc not in its schema place:\n%s", h)
	}
	if a, b := styleEl(string(before["word/styles.xml"]), "Heading2"), styleEl(string(parts["word/styles.xml"]), "Heading2"); a != b {
		t.Errorf("Heading2 touched:\n%s\n%s", a, b)
	}
	back, err := Read(out.Bytes(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	q := back.Styles.Get(style.Paragraph, "Heading1")
	if *q.Color != color || *q.Font != font || *q.Align != align || q.Size.Pt() != 18 || q.SpaceAfter.Pt() != 9 {
		t.Errorf("read back as %+v", q)
	}
}

// What cannot change in place (a table style's header row) is written
// anew, and said.
func TestStylePatchWarns(t *testing.T) {
	x := `<w:style w:type="table" w:styleId="Grid"><w:name w:val="Grid"/><w:uiPriority w:val="59"/></w:style>`
	was := &style.Props{}
	bold := true
	if _, lost := patchStyle(x, style.Table, was, &style.Props{HeaderBold: &bold}); len(lost) == 0 {
		t.Error("the header row's bold changed in place")
	}
	border := "0.5pt #888888"
	out, lost := patchStyle(x, style.Table, was, &style.Props{Border: &border})
	if len(lost) > 0 || !strings.Contains(out, `<w:uiPriority w:val="59"/><w:tblPr><w:tblBorders>`) {
		t.Errorf("borders not in place (%v):\n%s", lost, out)
	}
}

// Through the export: a styles.xml whose prefix is not the usual one
// cannot be changed in place; the style is written anew, and the export
// says so.
func TestStylePatchWarnsExport(t *testing.T) {
	src, err := os.ReadFile("../internal/office/testdata/client.docx")
	if err != nil {
		t.Fatal(err)
	}
	names, parts := officetest.Parts(t, src)
	var ps []office.Part
	for _, n := range names {
		data := parts[n]
		if n == "word/styles.xml" {
			data = []byte(strings.ReplaceAll(strings.ReplaceAll(string(data), "w:", "ww:"), "xmlns:w=", "xmlns:ww="))
		}
		ps = append(ps, office.Part{Name: n, Data: data})
	}
	b, err := Read(officetest.Zip(t, false, ps...), Options{Passthrough: true})
	if err != nil {
		t.Fatal(err)
	}
	p := *b.Styles.Get(style.Paragraph, "Heading1")
	color := "#112233"
	p.Color = &color
	b.Styles.Set(style.Paragraph, "Heading1", &p)
	var out bytes.Buffer
	var warned []string
	if err := ExportWarn(b, &out, func(l string) { warned = append(warned, l) }); err != nil {
		t.Fatal(err)
	}
	if len(warned) != 1 || !strings.Contains(warned[0], "style Heading1 is written anew") {
		t.Errorf("warned: %q", warned)
	}
}
