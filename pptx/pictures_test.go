package pptx

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/internal/office/officetest"
	"github.com/LaPingvino/inquire/model"
)

// Every picture gets a picture shape: those in text, links, titles,
// table cells and notes beside the text, metafiles embedded as they
// are, an SVG with a PNG drawing of it, pictures the bundle lacks
// linked; read back, all are pictures again and no description shows as
// text.
func TestPicturesPlaced(t *testing.T) {
	b, alts := officetest.PictureDeck(t)
	data, err := Write(b)
	if err != nil {
		t.Fatal(err)
	}
	_, parts := officetest.Parts(t, data)
	officetest.WellFormed(t, parts)
	ct := string(parts["[Content_Types].xml"])
	for _, want := range []string{`Extension="emf" ContentType="image/x-emf"`, `Extension="wmf" ContentType="image/x-wmf"`, `Extension="svg" ContentType="image/svg+xml"`} {
		if !strings.Contains(ct, want) {
			t.Errorf("content types lack %s:\n%s", want, ct)
		}
	}
	var rels, slidesXML string
	for name, p := range parts {
		if strings.HasPrefix(name, "ppt/slides/_rels/") {
			rels += string(p)
		}
		if strings.HasPrefix(name, "ppt/slides/slide") {
			slidesXML += string(p)
		}
	}
	for _, want := range []string{`Target="https://example.org/r.png" TargetMode="External"`, `Target="images/gone.png" TargetMode="External"`,
		`Target="https://ci.example.org/run" TargetMode="External"`} {
		if !strings.Contains(rels, want) {
			t.Errorf("relationships lack %s:\n%s", want, rels)
		}
	}
	if !strings.Contains(slidesXML, "asvg:svgBlip") {
		t.Error("no SVG blip")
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
