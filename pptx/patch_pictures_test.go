package pptx

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/internal/office/officetest"
	"github.com/LaPingvino/inquire/model"
)

// Editing a deck read back: a picture put in a paragraph's text becomes
// a picture shape, a changed footnote changes the footnotes box, and a
// new reference on a slide without notes adds one.
func TestPatchPicturesAndFootnotes(t *testing.T) {
	b, err := bundle.Parse("+++\n[meta]\nkind = \"slides\"\n+++\n## One\n\nA footnote[^1] here.\n\n## Two\n\nPlain words.\n\n[^1]: The first note.\n")
	if err != nil {
		t.Fatal(err)
	}
	data, err := Write(b)
	if err != nil {
		t.Fatal(err)
	}
	rb, err := Read(data)
	if err != nil {
		t.Fatal(err)
	}
	rb.Files["assets/new.png"] = officetest.PNG(30, 10)
	text := rb.Text()
	text = strings.Replace(text, "Plain words.", "Plain words ![new alt](assets/new.png) and a second note[^2].\n\n[^2]: A note added.", 1)
	text = strings.Replace(text, "The first note.", "The first note, changed.", 1)
	nb, err := bundle.Parse(text)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range rb.Files {
		nb.Files[k] = v
	}
	var buf bytes.Buffer
	if err := Export(nb, &buf); err != nil {
		t.Fatal(err)
	}
	back, err := Read(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	pics := 0
	model.WalkInlines(back.Doc.Blocks, func(in *model.Inline) {
		if in.Kind == model.Image && in.Text == "new alt" {
			pics++
		}
	})
	if pics != 1 {
		t.Errorf("%d pictures for the one added:\n%s", pics, back.Content)
	}
	for _, want := range []string{"[^1]: The first note, changed.", "and a second note[^2].", "[^2]: A note added."} {
		if !strings.Contains(back.Content, want) {
			t.Errorf("missing %q in\n%s", want, back.Content)
		}
	}
	if strings.Contains(back.Content, "words new alt") {
		t.Errorf("the description as text:\n%s", back.Content)
	}
}
