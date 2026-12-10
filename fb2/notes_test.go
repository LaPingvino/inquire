package fb2

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

// Speaker notes go to a body of their own, a section each, marked where
// they stood, and read back there as notes.
func TestSpeakerNotesKept(t *testing.T) {
	b, err := bundle.Parse("+++\n[meta]\nkind = \"slides\"\ntitle = \"Deck\"\n+++\n## One\n\nShown text.\n\n::: notes\nSay *this* slowly.[^1]\n:::\n\n## Two\n\nMore.\n\n[^1]: A note in the notes.\n")
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := Write(b, &buf, Options{}); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, want := range []string{`<p id="speaker-notes-1-at"></p>`, `<body name="speaker-notes">`, `<section id="speaker-notes-1">`, "A note in the notes."} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
	back, err := Read(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(back.Content, "Shown text.\n\n::: notes\nSay *this* slowly.[^") || !strings.Contains(back.Content, "A note in the notes.") {
		t.Errorf("notes read back:\n%s", back.Content)
	}
}
