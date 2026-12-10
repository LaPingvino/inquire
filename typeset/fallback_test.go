package typeset

import (
	"testing"

	"github.com/LaPingvino/inquire/pdfw"
)

// A character the face has not got is looked for beside a proportional
// face in the text and beside a monospaced one in code (a Chinese
// document's text was set in Noto Sans Mono CJK).
func TestTextFallbackBySetting(t *testing.T) {
	mono, sans := &pdfw.FontFile{}, &pdfw.FontFile{}
	family := faceText
	none := func(rune, string) *pdfw.FontFile { return nil }
	f := textFallback(func() string { return family }, func(rune, string) *pdfw.FontFile { return mono },
		func(rune, string) *pdfw.FontFile { return sans })
	if f('是', "") != sans {
		t.Error("text: not the proportional face's")
	}
	family = faceMono
	if f('是', "") != mono {
		t.Error("code: not the monospaced face's")
	}
	family = faceText
	if g := textFallback(func() string { return family }, func(rune, string) *pdfw.FontFile { return mono }, none); g('是', "") != mono {
		t.Error("no proportional face: not the monospaced one's")
	}
}
