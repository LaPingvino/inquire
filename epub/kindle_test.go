package epub

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

// The Kindle contract: a reflowable book a Kindle converts to Enhanced
// Typesetting — layout declared reflowable, a raster cover (an SVG
// cover kills Enhanced Typesetting), direction said where the text
// reads right to left, no fixed-layout CSS, long words wrapped.
func kindleBook(t *testing.T, lang, cover string) map[string]string {
	t.Helper()
	src := "+++\n[meta]\ntitle = \"Prayers\"\nauthor = \"Bahá'í Writings\"\nlang = \"" + lang + "\"\n+++\n" +
		"# Sacrifice\n\n{lang=fa}\nای پروردگار مهربان\n\n" +
		"# Humanity\n\nO God! Refresh and gladden my spirit.\n"
	b, err := bundle.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	if cover != "" {
		if b.Files == nil {
			b.Files = map[string][]byte{}
		}
		b.Files["assets/"+cover] = []byte("not really an image")
	}
	var buf bytes.Buffer
	if err := Write(b, &buf, Options{}); err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, f := range z.File {
		rc, _ := f.Open()
		data, _ := io.ReadAll(rc)
		rc.Close()
		files[f.Name] = string(data)
	}
	return files
}

func TestKindleReflowable(t *testing.T) {
	files := kindleBook(t, "en", "cover.png")
	opf := files["EPUB/content.opf"]
	for _, want := range []string{
		`<meta property="rendition:layout">reflowable</meta>`,
		`<meta property="rendition:orientation">auto</meta>`,
		`properties="cover-image"`,
		`<meta name="cover"`,
	} {
		if !strings.Contains(opf, want) {
			t.Errorf("opf lacks %s:\n%s", want, opf)
		}
	}
	css := files["EPUB/style.css"]
	for _, bad := range []string{"position: fixed", "position: absolute", "@page", "viewport"} {
		if strings.Contains(css, bad) {
			t.Errorf("css has fixed-layout %q", bad)
		}
	}
	if !strings.Contains(css, "overflow-wrap") {
		t.Errorf("css does not wrap long words:\n%s", css)
	}
	// a fa block inside an English book says its language and direction
	if ch := files["EPUB/ch001.xhtml"]; !strings.Contains(ch, `lang="fa"`) || !strings.Contains(ch, `dir="rtl"`) {
		t.Errorf("fa block lacks lang/dir:\n%s", ch)
	}
}

func TestKindleSVGIsNotTheCover(t *testing.T) {
	files := kindleBook(t, "en", "cover.svg")
	opf := files["EPUB/content.opf"]
	if strings.Contains(opf, `properties="cover-image"`) || strings.Contains(opf, `<meta name="cover"`) {
		t.Errorf("an SVG is declared the cover (kills Kindle Enhanced Typesetting):\n%s", opf)
	}
}

func TestKindleRTLBook(t *testing.T) {
	files := kindleBook(t, "fa", "")
	opf := files["EPUB/content.opf"]
	if !strings.Contains(opf, `<dc:language>fa</dc:language>`) {
		t.Errorf("opf language:\n%s", opf)
	}
	if !strings.Contains(opf, `page-progression-direction="rtl"`) {
		t.Errorf("spine does not progress right to left:\n%s", opf)
	}
	for _, name := range []string{"EPUB/ch001.xhtml", "EPUB/nav.xhtml"} {
		if !strings.Contains(files[name], `dir="rtl"`) {
			t.Errorf("%s lacks dir=rtl:\n%s", name, files[name])
		}
	}
}
