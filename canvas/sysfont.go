package canvas

import "github.com/LaPingvino/inquire/pdfw/sysfont"

// The computer's fonts (pdfw/sysfont), asked in a language (a BCP 47
// tag, "" for the system's default).

func systemGlyphs(runes []rune, bold bool, lang string) map[rune]sysGlyph {
	return sysfont.Glyphs(runes, bold, lang)
}
