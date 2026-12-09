package canvas

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/font"
)

// needSystemCJK skips a test when no font on the computer has Japanese.
func needSystemCJK(t *testing.T) {
	t.Helper()
	if len(systemGlyphs([]rune("パ症"), false, "")) < 2 {
		t.Skip("no font on this computer has Japanese")
	}
}

// A character Courier Badi lacks takes the cells the Lekhan width gives
// it (CJK two), found on the computer or not: the title is centred by them.
// With a font on the computer that has them, they print: the Drawing's
// font has their glyphs, and its pages paint them.
// A character no font has gets an empty glyph of its cells; a font that
// lacks nothing of the script is the font itself, byte for byte.
func TestMergeGlyphs(t *testing.T) {
	base := font.GetFont(font.CourierPrimeName, "")
	if out := WithFallback(base, "", []rune("Ĉu Русский"), ""); !bytes.Equal(out, base) {
		t.Error("a script Courier Badi has all of changed its font")
	}
	out := mergeGlyphs(base, []rune("パ"), nil)
	if out == nil {
		t.Fatal("not merged")
	}
	f := NewDoc("P", "pt", "Letter")
	f.AddUTF8FontFromBytes("m", "", out)
	f.SetFont("m", "", 12)
	if w := f.GetStringWidth("パ"); w < 14.35 || w > 14.45 {
		t.Errorf("an empty glyph is %.2fpt wide, want two cells", w)
	}
	if w := f.GetStringWidth("A"); w < 7.19 || w > 7.21 {
		t.Errorf("A is %.2fpt wide after merging", w)
	}
}

// A combining mark the font lacks (a Bengali u, a Thai vowel above) is
// wanted from the computer's fonts too, else it prints as the font's
// box; merged, it takes no cell: it is drawn on the letter before.
func TestFallbackMarks(t *testing.T) {
	base := font.GetFont(font.CourierPrimeName, "")
	want := Lacked(hasGlyph(base), []rune("কুমির สวัสดี"))
	for _, r := range "ুัี" {
		if !strings.ContainsRune(string(want), r) {
			t.Errorf("U+%04X not wanted from the computer's fonts", r)
		}
	}
	out := mergeGlyphs(base, []rune("কু"), nil)
	if out == nil {
		t.Fatal("not merged")
	}
	f := NewDoc("P", "pt", "Letter")
	f.AddUTF8FontFromBytes("m", "", out)
	f.SetFont("m", "", 12)
	if w := f.GetStringWidth("ক"); w < 7.19 || w > 7.21 {
		t.Errorf("ক is %.2fpt wide, want a cell", w)
	}
	if w := f.GetStringWidth("ু"); w != 0 {
		t.Errorf("ু is %.2fpt wide, want none", w)
	}
}

// Hekaya's script is asked for in Arabic.
// A Japanese script's font and a Chinese one's, made of the computer's
// fonts for the same Han characters, differ (each its region's forms).
func TestLanguageFallbackFontsDiffer(t *testing.T) {
	const han = "直骨"
	ja, zh := systemGlyphs([]rune(han), false, "ja"), systemGlyphs([]rune(han), false, "zh")
	if ja['直'].Face == "" || ja['直'].Face == zh['直'].Face {
		t.Skip("no Japanese and Chinese faces of their own here")
	}
	base := font.GetFont("CourierPrime", "")
	jaF, zhF := WithFallback(base, "", []rune(han), "ja"), WithFallback(base, "", []rune(han), "zh")
	if bytes.Equal(jaF, zhF) || bytes.Equal(jaF, base) {
		t.Error("the Japanese and the Chinese script's fonts are the same")
	}
}
