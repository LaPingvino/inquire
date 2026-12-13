//go:build js

package sysfont

// In the browser the PDF writer has no fonts of the computer's to read:
// a character its font lacks has none (fallback.go).

func Glyphs([]rune, bool, string) map[rune]Glyph { return nil }

func SansGlyphs([]rune, bool, string) map[rune]Glyph { return nil }

func Has([]rune) map[rune]bool { return nil }

func SplitFace(face string) (string, int) { return face, 0 }

// Trace writes the fonts looked in (none here).
var Trace bool

func Prefetch([]rune, string) {}

// Family is no face in the browser.
func Family(string, bool, bool) string { return "" }

// StandIns are none in the browser.
func StandIns(string) []string { return nil }

// Face is no face in the browser.
func Face(string, int, bool) (Found, bool) { return Found{}, false }

// ColourFonts are none in the browser.
func ColourFonts([]rune) map[rune]ColourFont { return nil }
