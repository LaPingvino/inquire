package office

import "strings"

// Symbol fonts (Symbol, Wingdings) put their glyphs on code points of
// their own, which office files write as U+F020–U+F0FF (or the bare byte):
// a bullet "" in Wingdings is "➢". SymbolChar maps one to the Unicode
// character it draws, where that is known; the tables are LibreOffice's
// (unotools/source/misc/fontcvt.cxx: aSymbolExtraTab2 for Symbol,
// aWingDingsExtraTab for Wingdings, read the other way).

var symbolFont = map[byte]rune{
	0x20: ' ', 0x21: '!', 0x22: '∀', 0x23: '#', 0x24: '∃', 0x25: '%', 0x26: '&', 0x27: '∋',
	0x28: '(', 0x29: ')', 0x2A: '∗', 0x2B: '+', 0x2C: ',', 0x2D: '−', 0x2E: '.', 0x2F: '/',
	0x3A: ':', 0x3B: ';', 0x3C: '<', 0x3D: '=', 0x3E: '>', 0x40: '≅', 0x44: '∆', 0x57: 'Ω',
	0x5B: '[', 0x5D: ']', 0x5E: '⊥', 0x66: 'φ', 0x6A: 'ϕ', 0x6D: 'µ', 0x7B: '{', 0x7C: '|',
	0x7D: '}', 0x7E: '∼', 0xA0: '€', 0xA2: '′', 0xA3: '≤', 0xA4: '⁄', 0xA5: '∞', 0xA6: 'ƒ',
	0xA7: '♣', 0xA9: '♥', 0xAA: '♠', 0xAB: '↔', 0xAC: '←', 0xAD: '↑', 0xAE: '→', 0xAF: '↓',
	0xB0: '°', 0xB1: '±', 0xB3: '≥', 0xB4: '×', 0xB5: '∝', 0xB6: '∂', 0xB7: '•', 0xB8: '÷',
	0xB9: '≠', 0xBA: '≡', 0xBB: '≈', 0xBC: '…', 0xBF: '↵', 0xC0: 'ℵ', 0xC1: 'ℑ', 0xC2: 'ℜ',
	0xC3: '℘', 0xC4: '⊗', 0xC5: '⊕', 0xC6: '∅', 0xC7: '∩', 0xC8: '∪', 0xC9: '⊃', 0xCA: '⊇',
	0xCB: '⊄', 0xCC: '⊂', 0xCD: '⊆', 0xCE: '∈', 0xCF: '∉', 0xD1: '∇', 0xD5: '∏', 0xD6: '√',
	0xD7: '⋅', 0xD8: '¬', 0xD9: '∧', 0xDA: '∨', 0xDB: '⇔', 0xDC: '⇐', 0xDE: '⇒', 0xE1: '〈',
	0xE5: '∑', 0xF1: '〉', 0xF2: '∫', 0xF3: '⌠', 0xF5: '⌡',
}

var wingdingsFont = map[byte]rune{0x6C: '●', 0xFC: '✔', 0xFB: '✗', 0xE8: '➔', 0xD8: '➢'}

// SymbolChar is the Unicode character a symbol font draws for r (ok
// false if the font is not one of these or the glyph is not known).
func SymbolChar(font string, r rune) (rune, bool) {
	var tab map[byte]rune
	switch strings.ToLower(strings.TrimSpace(font)) {
	case "symbol":
		tab = symbolFont
	case "wingdings":
		tab = wingdingsFont
	default:
		return 0, false
	}
	switch {
	case r >= 0xF020 && r <= 0xF0FF:
		r -= 0xF000
	case r < 0x20 || r > 0xFF:
		return 0, false
	}
	u, ok := tab[byte(r)]
	return u, ok
}

// BulletChar is a list's bullet as text: a symbol font's glyph mapped to
// Unicode where it is known, else as written; ok false when it stays in
// the symbol font (a private-use code point that needs the font).
func BulletChar(font, s string) (string, bool) {
	rs := []rune(s)
	if len(rs) != 1 {
		return s, true
	}
	if u, ok := SymbolChar(font, rs[0]); ok {
		return string(u), true
	}
	if rs[0] >= 0xE000 && rs[0] <= 0xF8FF {
		return s, false
	}
	return s, true
}
