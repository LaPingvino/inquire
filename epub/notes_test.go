package epub

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

// Speaker notes are kept as <aside epub:type="notes"> and read back as
// notes.
func TestSpeakerNotesKept(t *testing.T) {
	b, err := bundle.Parse("+++\n[meta]\nkind = \"slides\"\ntitle = \"Deck\"\n+++\n## One\n\nShown text.\n\n::: notes\nSay *this* slowly.\n:::\n\n## Two\n\nMore.\n")
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := Write(b, &buf, Options{}); err != nil {
		t.Fatal(err)
	}
	back, err := Read(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(back.Content, "::: notes\nSay *this* slowly.\n:::") {
		t.Errorf("notes read back:\n%s", back.Content)
	}
}
