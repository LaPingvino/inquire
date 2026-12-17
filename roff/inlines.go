package roff

import (
	"strings"

	"github.com/LaPingvino/inquire/model"
)

// This file is the reading of roff's escapes in a line of text: font
// escapes (\fB, \fI, \fR, \f(CR and the numbered fonts) become strong,
// emphasis and code runs, the character escapes (\-, \(en, \[em] and
// the common ones) become their characters, and the typesetter's own
// instructions (\s, \h, \w, strings and registers) are left out.

// font is the run a stretch of text is in.
type font int

const (
	roman font = iota
	bold
	italic
	mono
	boldItalic
)

func (f font) kind() model.InlineKind {
	switch f {
	case bold, boldItalic:
		return model.Strong
	case italic:
		return model.Emph
	case mono:
		return model.CodeSpan
	}
	return model.Text
}

// run is a stretch of text in one font.
type run struct {
	f    font
	text string
}

// parseInlines is a line of man text as inlines.
func parseInlines(s string) []model.Inline {
	var runs []run
	cur := roman
	var sb strings.Builder
	flush := func() {
		if sb.Len() > 0 {
			runs = append(runs, run{cur, sb.String()})
			sb.Reset()
		}
	}
	rest := s
	for len(rest) > 0 {
		i := strings.IndexByte(rest, '\\')
		if i < 0 {
			sb.WriteString(rest)
			break
		}
		sb.WriteString(rest[:i])
		rest = rest[i:]
		esc, n, f := escape(rest)
		if f != nil {
			flush()
			cur = *f
		} else {
			sb.WriteString(esc)
		}
		rest = rest[n:]
	}
	flush()
	var out []model.Inline
	for _, r := range runs {
		if r.f == roman {
			out = append(out, model.T(r.text))
			continue
		}
		if r.f == mono {
			out = append(out, model.Inline{Kind: model.CodeSpan, Text: r.text})
			continue
		}
		if r.f == boldItalic {
			out = append(out, model.Inline{Kind: model.Strong, Children: []model.Inline{{Kind: model.Emph, Children: []model.Inline{model.T(r.text)}}}})
			continue
		}
		out = append(out, model.Inline{Kind: r.f.kind(), Children: []model.Inline{model.T(r.text)}})
	}
	return out
}

// stripEscapes is a line of man text with its escapes resolved and its
// fonts left out (a code block's lines, a heading's text).
func stripEscapes(s string) string {
	var sb strings.Builder
	rest := s
	for len(rest) > 0 {
		i := strings.IndexByte(rest, '\\')
		if i < 0 {
			sb.WriteString(rest)
			break
		}
		sb.WriteString(rest[:i])
		rest = rest[i:]
		esc, n, _ := escape(rest)
		sb.WriteString(esc)
		rest = rest[n:]
	}
	return sb.String()
}

// glyphs are the named characters of \(xx and \[name].
var glyphs = map[string]string{
	"en": "–", "em": "—", "hy": "-", "bu": "•", "co": "©", "rg": "®", "tm": "™",
	"aq": "'", "ga": "`", "lq": "“", "rq": "”", "oq": "‘", "cq": "’", "dq": "\"",
	"rs": "\\", "at": "@", "sh": "#", "do": "$", "pc": "%", "ct": "¢", "eu": "€",
	"pl": "+", "mi": "-", "eq": "=", "sl": "/", "br": "¦", "dd": "‡", "dg": "†",
	"sc": "§", "de": "°", "ae": "æ", "AE": "Æ", "oe": "œ", "OE": "Œ", "ss": "ß",
	"Fo": "«", "Fc": "»", "Po": "£", "Ye": "¥", "Eu": "€",
	// the bracket names the writer writes (groff's accented letters)
	"a:": "ä", "e:": "ë", "i:": "ï", "o:": "ö", "u:": "ü", "y:": "ÿ",
	"A:": "Ä", "E:": "Ë", "I:": "Ï", "O:": "Ö", "U:": "Ü",
	"a'": "á", "e'": "é", "i'": "í", "o'": "ó", "u'": "ú", "y'": "ý",
	"A'": "Á", "E'": "É", "I'": "Í", "O'": "Ó", "U'": "Ú", "Y'": "Ý",
	"a`": "à", "e`": "è", "i`": "ì", "o`": "ò", "u`": "ù",
	"A`": "À", "E`": "È", "I`": "Ì", "O`": "Ò", "U`": "Ù",
	"a^": "â", "e^": "ê", "i^": "î", "o^": "ô", "u^": "û",
	"A^": "Â", "E^": "Ê", "I^": "Î", "O^": "Ô", "U^": "Û",
	"a~": "ã", "n~": "ñ", "o~": "õ", "A~": "Ã", "N~": "Ñ", "O~": "Õ",
	"c,": "ç", "C,": "Ç", "o/": "ø", "O/": "Ø", "ao": "å", "Ao": "Å",
	"oA": "Å", "oa": "å", "oS": "Ø", "os": "ø", ":u": "ü", ":a": "ä", ":o": "ö",
	"'a": "á", "'e": "é", "'i": "í", "'o": "ó", "'u": "ú", "`a": "à", "`e": "è",
	"^a": "â", "~n": "ñ", "~a": "ã", ",c": "ç",
	"half": "½", "14": "¼", "34": "¾", "S1": "¹", "S2": "²", "S3": "³",
	"->": "→", "<-": "←", "<>": "↔", "=>": "⇒", "OK": "✓", "mu": "×", "di": "÷",
	"+-": "±", ">=": "≥", "<=": "≤", "!=": "≠", "~~": "≈", "if": "∞", "pd": "∂",
	"no": "¬", "or": "∨", "an": "∧", "fa": "∀", "te": "∃", "is": "∫", "su": "∑",
	"es": "∅", "ca": "∩", "cu": "∪", "sb": "⊂", "sp": "⊃", "ib": "⊆", "ip": "⊇",
	"gr": "∇", "sr": "√", "al": "α", "be": "β", "ga2": "γ", "de2": "δ", "ep": "ε",
	"th": "θ", "la": "λ", "pi": "π", "si": "σ", "ta": "τ", "ph": "φ", "om": "ω",
	"AL": "Α", "BE": "Β", "GA": "Γ", "DE": "Δ", "TH": "Θ", "LA": "Λ", "PI": "Π",
	"SI": "Σ", "PH": "Φ", "OM": "Ω",
}

// escape reads one escape at the start of s (s begins with a
// backslash) and gives the text it stands for, how much of s it takes,
// and the font it switches to (nil: no switch). An escape that is the
// typesetter's own (a size, a space, a string or register) gives "".
func escape(s string) (string, int, *font) {
	if len(s) < 2 {
		return `\`, 1, nil
	}
	switch s[1] {
	case 'e':
		return `\`, 2, nil
	case '-':
		return "-", 2, nil
	case ' ':
		return " ", 2, nil
	case '0', '~':
		return " ", 2, nil
	case ',', '/', '&', ':', '|', '^', 'c', 'p', 'u', 'd':
		return "", 2, nil // thin space, corrections, continuations, half-line motions (a \u…\d pair's text stays, as plain text)
	case 'f':
		return fontEscape(s)
	case '(':
		if len(s) >= 4 {
			if g, ok := glyphs[s[2:4]]; ok {
				return g, 4, nil
			}
			return "", 4, nil
		}
		return "", len(s), nil
	case '[':
		end := strings.IndexByte(s, ']')
		if end < 0 {
			return "", len(s), nil
		}
		name := s[2:end]
		if name == "R" || strings.HasPrefix(name, "CR") || strings.HasPrefix(name, "CW") || strings.HasPrefix(name, "CB") || strings.HasPrefix(name, "CI") {
			f := mono
			return "", end + 1, &f
		}
		if g, ok := glyphs[name]; ok {
			return g, end + 1, nil
		}
		return "", end + 1, nil
	case 'n', '*': // a register or string: \n[..], \nX, \*[..], \*X
		if len(s) >= 3 && s[2] == '[' {
			if end := strings.IndexByte(s, ']'); end >= 0 {
				return "", end + 1, nil
			}
			return "", len(s), nil
		}
		if len(s) >= 4 && s[2] == '(' {
			return "", 4, nil
		}
		return "", min(3, len(s)), nil
	case 's': // a size: \sN, \s+N, \s(NN, \s[..]
		n := 2
		if n < len(s) && s[n] == '[' {
			if end := strings.IndexByte(s, ']'); end >= 0 {
				return "", end + 1, nil
			}
			return "", len(s), nil
		}
		if n < len(s) && (s[n] == '+' || s[n] == '-') {
			n++
		}
		if n < len(s) && s[n] == '(' {
			return "", min(n+3, len(s)), nil
		}
		for n < len(s) && s[n] >= '0' && s[n] <= '9' {
			n++
		}
		return "", n, nil
	case 'h', 'v', 'w', 'k', 'x', 'b', 'z', 'o', 'L', 'l': // spacing and drawing: \h'..' and kin
		if len(s) >= 3 && s[2] == '\'' {
			if end := strings.IndexByte(s[3:], '\''); end >= 0 {
				return "", 3 + end + 1, nil
			}
			return "", len(s), nil
		}
		if len(s) >= 3 && s[2] == '(' {
			return "", min(4, len(s)), nil
		}
		return "", 2, nil
	case 'g', 'r', 't', 'y', 'j', 'J', 'O', 'H', 'm', 'M', 'X', 'Y', 'Z', 'a', 'A', 'C', 'D', 'F', 'G', 'N', 'S', 'T', 'W', '#', '$':
		// other one-letter instructions with an argument in '..' , (..) or [..]
		if len(s) >= 3 {
			switch s[2] {
			case '\'':
				if end := strings.IndexByte(s[3:], '\''); end >= 0 {
					return "", 3 + end + 1, nil
				}
				return "", len(s), nil
			case '[':
				if end := strings.IndexByte(s, ']'); end >= 0 {
					return "", end + 1, nil
				}
				return "", len(s), nil
			case '(':
				return "", min(4, len(s)), nil
			}
		}
		return "", 2, nil
	}
	return string(s[1]), 2, nil
}

// fontEscape reads a \f escape at the start of s: the font it switches
// to and how much it takes (\fB, \f(CR, \f[BI], \f1, \fP back to the
// previous — read as roman, the stack is not kept).
func fontEscape(s string) (string, int, *font) {
	romanF, boldF, italicF, monoF, biF := roman, bold, italic, mono, boldItalic
	name := ""
	n := 2
	switch {
	case len(s) >= 3 && s[2] == '(':
		if len(s) < 5 {
			return "", len(s), nil
		}
		name, n = s[3:5], 5
	case len(s) >= 3 && s[2] == '[':
		end := strings.IndexByte(s, ']')
		if end < 0 {
			return "", len(s), nil
		}
		name, n = s[3:end], end+1
	case len(s) >= 3:
		name, n = string(s[2]), 3
	}
	switch name {
	case "B", "3", "CB", "CO", "H", "HB":
		return "", n, &boldF
	case "I", "2", "CI", "HO":
		return "", n, &italicF
	case "BI", "4":
		return "", n, &biF
	case "C", "CR", "CW", "CO2", "Courier":
		return "", n, &monoF
	case "R", "P", "1", "", "S", "SY", "T", "TR":
		return "", n, &romanF
	}
	if strings.HasPrefix(name, "C") {
		return "", n, &monoF
	}
	return "", n, &romanF
}

// plainText is inlines as their text (a heading's, a tag's).
func plainText(ins []model.Inline) string { return model.PlainText(ins) }
