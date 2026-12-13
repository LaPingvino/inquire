package typeset

import (
	"fmt"
	"strings"

	"github.com/LaPingvino/inquire/pdfw/sysfont"
)

// maxNamed is how many missing characters a warning names.
const maxNamed = 12

// missingWarnings are the warnings of characters printed that no font
// has, each named with its code point: one for those only a colour font
// has (its pictures are not drawn: colour finds them), one for the
// rest.
func missingWarnings(missing []rune, colour func([]rune) map[rune]sysfont.ColourFont) []string {
	if len(missing) == 0 {
		return nil
	}
	var inColour map[rune]sysfont.ColourFont
	if colour != nil {
		inColour = colour(missing)
	}
	var none []rune
	byFont := map[sysfont.ColourFont][]rune{}
	var fonts []sysfont.ColourFont
	for _, r := range missing {
		cf, ok := inColour[r]
		if !ok {
			none = append(none, r)
			continue
		}
		if byFont[cf] == nil {
			fonts = append(fonts, cf)
		}
		byFont[cf] = append(byFont[cf], r)
	}
	const prints = "prints as a box (tofu), its character kept in the PDF's text"
	var out []string
	if len(none) > 0 {
		out = append(out, fmt.Sprintf("no font has %s, neither the text's nor any on this computer: each %s",
			named(none), prints))
	}
	for _, cf := range fonts {
		out = append(out, fmt.Sprintf("%s: only in %s, a colour font (%s pictures), which the PDF does not draw: emoji "+
			"print from outline fonts only (Noto Emoji, Symbola, Unifont Upper); each %s", named(byFont[cf]), cf.Family,
			cf.Table, prints))
	}
	return out
}

// named are characters with their code points: "💡 (U+1F4A1), ⚠ (U+26A0)",
// at most maxNamed of them and how many more.
func named(runes []rune) string {
	var parts []string
	for i, r := range runes {
		if i == maxNamed {
			parts = append(parts, fmt.Sprintf("and %d more", len(runes)-maxNamed))
			break
		}
		parts = append(parts, fmt.Sprintf("%c (U+%04X)", r, r))
	}
	return strings.Join(parts, ", ")
}
