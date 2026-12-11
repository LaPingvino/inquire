package odf

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/internal/office/officetest"
	"github.com/LaPingvino/inquire/style"
	"github.com/LaPingvino/inquire/units"
)

// styleEl is the style:style element named name in styles.xml.
func styleEl(s, name string) string {
	i := strings.Index(s, `style:name="`+name+`"`)
	if i < 0 {
		return ""
	}
	i = strings.LastIndex(s[:i], "<style:style ")
	t := s[i:]
	if j := strings.Index(t, ">"); t[j-1] == '/' {
		return t[:j+1]
	}
	return t[:strings.Index(t, "</style:style>")+len("</style:style>")]
}

// Any edit to a foreign style is made in place: what InQuire does not
// model stays, what would override the new value goes (style:font-name
// over fo:font-family), the Asian and complex scripts' size follows, a
// style written empty is opened, and nothing is said.
func TestStylePatchInPlace(t *testing.T) {
	src, err := os.ReadFile("../internal/office/testdata/client.odt")
	if err != nil {
		t.Fatal(err)
	}
	b, err := Read(src, Options{Passthrough: true})
	if err != nil {
		t.Fatal(err)
	}
	p := *b.Styles.Get(style.Paragraph, "Heading")
	font, color, size, after := "Georgia", "#112233", units.Length(16), units.Length(9)
	p.Font, p.Color, p.Size, p.SpaceAfter = &font, &color, &size, &after
	b.Styles.Set(style.Paragraph, "Heading", &p)
	n := *b.Styles.Get(style.Paragraph, "Normal")
	n.Color = &color
	b.Styles.Set(style.Paragraph, "Normal", &n)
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
	h := styleEl(string(parts["styles.xml"]), "Heading")
	for _, k := range []string{`style:contextual-spacing="false"`, `fo:keep-with-next="always"`, `fo:margin-top="0.1665in"`,
		`fo:margin-bottom="9pt"`, `style:font-name-asian="Lucida Sans Unicode"`, `style:font-name-complex="Tahoma"`,
		`style:font-size-asian="16pt"`, `style:font-size-complex="16pt"`, `fo:font-size="16pt"`, `fo:font-family="Georgia"`,
		`fo:color="#112233"`, `style:next-style-name="Text_20_body"`} {
		if !strings.Contains(h, k) {
			t.Errorf("no %s in:\n%s", k, h)
		}
	}
	if strings.Contains(h, `style:font-name="Arial"`) {
		t.Errorf("style:font-name left over the new font:\n%s", h)
	}
	if s := styleEl(string(parts["styles.xml"]), "Standard"); !strings.Contains(s, `style:class="text"`) || !strings.Contains(s, `<style:text-properties fo:color="#112233"/></style:style>`) {
		t.Errorf("Standard:\n%s", s)
	}
	if a, b := styleEl(string(before["styles.xml"]), "Caption"), styleEl(string(parts["styles.xml"]), "Caption"); a != b {
		t.Errorf("Caption touched:\n%s\n%s", a, b)
	}
	back, err := Read(out.Bytes(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	q := back.Styles.Get(style.Paragraph, "Heading")
	if *q.Color != color || *q.Font != font || q.Size.Pt() != 16 || q.SpaceAfter.Pt() != 9 {
		t.Errorf("read back as %+v", q)
	}
}
