package ooxml

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/internal/office/officetest"
)

// Margin notes go out as frames anchored to their paragraphs in the
// outside margin and come back as the notes.
func TestMarginNotesRoundTrip(t *testing.T) {
	officetest.MarginNotes(t, ".docx", func(b *bundle.Bundle) ([]byte, error) {
		var out bytes.Buffer
		err := Export(b, &out)
		return out.Bytes(), err
	}, func(d []byte) (*bundle.Bundle, error) { return Read(d, Options{}) })
}

// The margin-note frame's place is Word's outside alignment against the
// page (it flips with the page's side under mirrored margins), which
// LibreOffice's DOCX filter drops on import — so the encoding is pinned
// here, the print checked through ODT (officetest.MarginNotes).
func TestMarginNoteEncoding(t *testing.T) {
	b, err := bundle.Parse(officetest.MarginSource)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := Export(b, &out); err != nil {
		t.Fatal(err)
	}
	_, parts := officetest.Parts(t, out.Bytes())
	doc := string(parts["word/document.xml"])
	if n := strings.Count(doc, `<wp:positionH relativeFrom="page"><wp:align>outside</wp:align></wp:positionH>`); n != 2 {
		t.Errorf("outside-aligned note frames: %d, want 2\n%s", n, doc)
	}
	for _, name := range []string{`name="MarginNote-1"`, `name="MarginNote-2"`} {
		if !strings.Contains(doc, name) {
			t.Errorf("document.xml lacks %s", name)
		}
	}
	if s := string(parts["word/settings.xml"]); !strings.Contains(s, "<w:mirrorMargins/>") {
		t.Errorf("settings.xml lacks mirrorMargins:\n%s", s)
	}
}
