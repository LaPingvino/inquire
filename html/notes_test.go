package html

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

const notesDeck = "+++\n[meta]\nkind = \"slides\"\n+++\n## One\n\nShown text.\n\n::: notes\nSay *this* slowly.\n:::\n\n## Two\n\nMore.\n"

// Speaker notes are kept as an <aside class="notes">, hidden by the style
// sheet unless in print-notes mode, and read back as notes.
func TestSpeakerNotesKept(t *testing.T) {
	b, err := bundle.Parse(notesDeck)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := Write(b, &buf, Options{}); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, want := range []string{`<aside class="notes" role="note">`, "body aside.notes {", "display: none", ".print-notes aside.notes {"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
	back, err := Read(bytes.NewReader(buf.Bytes()), int64(buf.Len()), ReadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(back.Content, "::: notes\nSay *this* slowly.\n:::") {
		t.Errorf("notes read back:\n%s", back.Content)
	}
}
