package canvas

import (
	"os"
	"strings"

	"github.com/LaPingvino/inquire/pdfw"
	"github.com/LaPingvino/inquire/pdfw/sysfont"
)

// System fonts as fallbacks at printing time: a character the text's
// font has not got prints in the computer's font for it (pdfw/sysfont
// finds it, in the text's language), embedded beside the text's font and
// subset to what it prints: the text is measured and printed in it, not
// grafted into the text's font.

func init() {
	if os.Getenv("INQUIRE_FONT_TRACE") != "" {
		sysfont.Trace = true
	}
}

// SystemFont is the computer's font for r in a language (a BCP 47 tag,
// "" the computer's), bold if asked and it has
// one; nil if none has r (and always in the browser).
func SystemFont(r rune, bold bool, lang string) *pdfw.FontFile {
	return sysfont.Font(r, bold, lang)
}

// SystemFallback is a Doc's Fallback from the computer's fonts, in a
// language.
func SystemFallback(lang string) func(r rune, style string) *pdfw.FontFile {
	return func(r rune, style string) *pdfw.FontFile {
		return SystemFont(r, strings.Contains(style, "B"), lang)
	}
}

// SystemSansFont is SystemFont from the fonts the computer ranks first
// beside a proportional sans serif: a script's face for proportional
// text (Arabic in DejaVu Sans or Noto Sans Arabic, not a monospaced
// face's).
func SystemSansFont(r rune, bold bool, lang string) *pdfw.FontFile {
	return sysfont.SansFont(r, bold, lang)
}

// PrefetchSystemFonts looks up the computer's fonts for runes in a
// language all at once (a script's at a time), before a document is laid
// out: SystemFallback then finds them known instead of asking the system
// a character at a time.
func PrefetchSystemFonts(runes []rune, lang string) { sysfont.Prefetch(runes, lang) }

// SystemFamily is the computer's face of a family in a style (a
// metric-compatible stand-in's when it lacks the family: Liberation Sans
// for Arial), as a font file of its own; nil if it has none.
func SystemFamily(name string, bold, italic bool) []byte {
	face := sysfont.Family(name, bold, italic)
	if face == "" {
		return nil
	}
	path, index := sysfont.SplitFace(face)
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	return CollectionFace(data, index)
}
