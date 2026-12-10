package odp

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/internal/office/officetest"
	"github.com/LaPingvino/inquire/model"
)

// Every picture gets a frame: those in text, titles, table cells and
// notes beside the text, one in a link in a draw:a, metafiles (SVM
// too) and SVGs embedded as they are, pictures the bundle lacks linked; read back, all are pictures again and no description shows as
// text.
func TestPicturesPlaced(t *testing.T) {
	b, alts := officetest.PictureDeck(t)
	data, err := Write(b)
	if err != nil {
		t.Fatal(err)
	}
	_, parts := officetest.Parts(t, data)
	officetest.WellFormed(t, parts)
	content := string(parts["content.xml"])
	for _, want := range []string{`xlink:href="https://example.org/r.png"`, `xlink:href="../images/gone.png"`,
		`<draw:a xlink:type="simple" xlink:href="https://ci.example.org/run"><draw:frame`, `.emf"`, `.wmf"`, `.svm"`, `.svg"`} {
		if !strings.Contains(content, want) {
			t.Errorf("content lacks %s", want)
		}
	}
	man := string(parts["META-INF/manifest.xml"])
	for _, want := range []string{`image/x-emf`, `image/x-wmf`, `image/x-svm`} {
		if !strings.Contains(man, want) {
			t.Errorf("manifest lacks %s:\n%s", want, man)
		}
	}
	back, err := Read(data)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	urls := map[string]bool{}
	model.WalkInlines(back.Doc.Blocks, func(in *model.Inline) {
		if in.Kind == model.Image {
			n++
			urls[in.URL] = true
		}
	})
	if n != len(alts) {
		t.Errorf("%d pictures read back, want %d:\n%s", n, len(alts), back.Content)
	}
	for _, u := range []string{"https://example.org/r.png", "images/gone.png", "https://img.example.org/badge.svg"} {
		if !urls[u] {
			t.Errorf("no picture %s read back:\n%s", u, back.Content)
		}
	}
	if !strings.Contains(back.Content, "[![badge alt](https://img.example.org/badge.svg)](https://ci.example.org/run)") {
		t.Errorf("the badge's link:\n%s", back.Content)
	}
	text := stripImages(back.Doc.Blocks)
	for _, a := range alts {
		if strings.Contains(text, a) {
			t.Errorf("%q written as text:\n%s", a, back.Content)
		}
	}
	for _, w := range []string{"Words before", "words after.", "Say this"} {
		if !strings.Contains(back.Content, w) {
			t.Errorf("lost %q:\n%s", w, back.Content)
		}
	}
}

// stripImages is blocks' text without pictures' descriptions.
func stripImages(bs []*model.Block) string {
	var sb strings.Builder
	model.WalkInlines(bs, func(in *model.Inline) {
		if in.Kind == model.Text {
			sb.WriteString(in.Text + " ")
		}
	})
	return sb.String()
}
