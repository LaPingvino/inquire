package canvas

import (
	"fmt"
	"os"
	"path/filepath"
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
// for Arial), as a font file of its own; nil if it has none (or none
// that can be read).
func SystemFamily(name string, bold, italic bool) []byte {
	w := 400
	if bold {
		w = 700
	}
	if _, named, _ := sysfont.SplitStyle(name); named > 0 && !bold {
		w = named
	}
	data, _, ok := SystemFace(name, w, italic)
	if !ok {
		return nil
	}
	return data
}

// SystemFace is the computer's face of a family at a weight (100–900; 0:
// what the name says, else 400) and slant, as a TrueType or OpenType
// font file of its own, and which face it is (sysfont.Face: "Lato Light"
// is Lato at 300, a family the computer lacks its metric-compatible
// stand-in's); ok false if it has none. A variable font's face is its
// instance at the face's coordinates (InstanceFont), a Type 1 font's
// is converted (Type1Font). One that cannot be made so is not ok, and
// found.Problem says why.
func SystemFace(name string, weight int, italic bool) (data []byte, found sysfont.Found, ok bool) {
	found, ok = sysfont.Face(name, weight, italic)
	if !ok {
		return nil, found, false
	}
	data, err := faceData(found)
	if err != nil {
		found.Problem = err.Error()
		return nil, found, false
	}
	return data, found, true
}

// faceData is a face's font file as the PDF prints it: a collection's
// face alone, a variable font's instance, a Type 1 font converted.
func faceData(found sysfont.Found) ([]byte, error) {
	path, index := sysfont.SplitFace(found.Face)
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if IsType1(b) {
		out, err := Type1Font(b)
		if err != nil {
			return nil, fmt.Errorf("its Type 1 font %s cannot be read: %w", filepath.Base(path), err)
		}
		return out, nil
	}
	data := CollectionFace(b, index)
	if data == nil {
		return nil, fmt.Errorf("its file %s cannot be read", filepath.Base(path))
	}
	if found.Axes != nil {
		out, err := InstanceFont(data, found.Axes)
		if err != nil {
			return nil, fmt.Errorf("its variable font %s cannot be instanced: %w", filepath.Base(path), err)
		}
		return out, nil
	}
	return data, nil
}

// FaceFile is a font file's face as the PDF prints it, the same one
// (and so the same embedded subset) text set in it with AddFont uses:
// a picture's text in the document's face shares its font.
func FaceFile(data []byte) (*pdfw.FontFile, error) {
	return pdfw.CachedFont(glyphCoded(data).data, 0)
}

// SystemColourFonts are, of runes, those only a colour font of the
// computer's has (sysfont.ColourFonts): their pictures are not drawn.
func SystemColourFonts(runes []rune) map[rune]sysfont.ColourFont { return sysfont.ColourFonts(runes) }
