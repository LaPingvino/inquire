// SPDX-License-Identifier: MIT

package metafile

import (
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gobolditalic"
	"golang.org/x/image/font/gofont/goitalic"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/gomonobold"
	"golang.org/x/image/font/gofont/gomonobolditalic"
	"golang.org/x/image/font/gofont/gomonoitalic"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"

	"github.com/LaPingvino/inquire/pdfw"
	"github.com/LaPingvino/inquire/pdfw/sysfont"
)

// Text is printed in the face found for it (an SVG's font-family, as
// the document finds a family: File), else in the PDF's standard fonts
// (Helvetica, Times, Courier: a metafile's face by its name's kind),
// measured by their widths; characters they lack in the computer's
// fonts (pdfw/sysfont, none in the browser), embedded. A PNG paints a
// found face's own outlines, the standard fonts in the Go fonts, each
// run stretched to its standard width, as canvas does.

// fontSpec is a metafile's font: its face's name, weight (100–900) and
// slant; File the face found for it (nil: the standard font of its
// kind).
type fontSpec struct {
	Family string
	Weight int
	Italic bool
	File   *pdfw.FontFile
}

func (f fontSpec) bold() bool { return f.Weight >= 600 }

// std is the standard family standing for the face.
func (f fontSpec) std() string {
	n := strings.ToLower(f.Family)
	has := func(s ...string) bool {
		for _, x := range s {
			if strings.Contains(n, x) {
				return true
			}
		}
		return false
	}
	switch {
	case has("courier", "mono", "consol", "console", "fixed", "typewriter", "menlo"):
		return "Courier"
	case has("sans", "arial", "helvet", "verdana", "tahoma", "calibri", "segoe", "gothic", "liberation sans", "dejavu sans"):
		return "Helvetica"
	case has("times", "roman", "serif", "georgia", "garamond", "cambria", "palatino", "century", "bookman", "minion",
		"thorndale", "song", "ming", "mincho"):
		return "Times"
	}
	return "Helvetica"
}

// stdStyle is the standard font's style: "", "B", "I", "BI".
func (f fontSpec) stdStyle() string {
	s := ""
	if f.bold() {
		s += "B"
	}
	if f.Italic {
		s += "I"
	}
	return s
}

// stdName is the standard font's PostScript name.
func (f fontSpec) stdName() string { return pdfw.StdName(f.std(), f.stdStyle()) }

// textPiece is a run of text in one font: the standard font (File nil),
// the face found for it or a font of the computer's.
type textPiece struct {
	Text  string
	File  *pdfw.FontFile
	Width float64 // in ems
}

// pieces splits text into runs of the face found (or the standard
// font) and of the computer's fonts for what it lacks (none found: left
// to the standard font, printed as '?').
func pieces(f fontSpec, text string) []textPiece {
	var out []textPiece
	widths := pdfw.StdWidths(f.stdName())
	add := func(s string, file *pdfw.FontFile) {
		if s == "" {
			return
		}
		if n := len(out); n > 0 && out[n-1].File == file {
			out[n-1].Text += s
		} else {
			out = append(out, textPiece{Text: s, File: file})
		}
	}
	for _, r := range text {
		s := string(r)
		if r < 0x20 && r != '\t' {
			continue
		}
		if f.File != nil && f.File.Has(r) {
			add(s, f.File)
			continue
		}
		if _, ok := pdfw.WinAnsi(s); ok || unicode.IsSpace(r) {
			add(s, nil)
			continue
		}
		if unicode.Is(unicode.Co, r) { // a private character: no font says what it is
			add(" ", nil)
			continue
		}
		file := sysFont(r, f.bold())
		if file == nil {
			add("?", nil)
			continue
		}
		add(s, file)
	}
	for i := range out {
		p := &out[i]
		if p.File == nil {
			enc, _ := pdfw.WinAnsi(p.Text)
			for j := 0; j < len(enc); j++ {
				if widths != nil {
					p.Width += float64(widths[enc[j]]) / 1000
				}
			}
			continue
		}
		for _, r := range p.Text {
			gid, _ := p.File.GlyphIndex(r)
			p.Width += p.File.Advance(gid) / 1000
		}
	}
	return out
}

// sysFonts are the computer's fonts found for a character.
var sysFonts sync.Map // sysKey → *pdfw.FontFile (nil: none)

type sysKey struct {
	r    rune
	bold bool
}

func sysFont(r rune, bold bool) *pdfw.FontFile {
	k := sysKey{r, bold}
	if f, ok := sysFonts.Load(k); ok {
		ff, _ := f.(*pdfw.FontFile)
		return ff
	}
	f := sysfont.SansFont(r, bold, "")
	if f == nil {
		f = sysfont.Font(r, bold, "")
	}
	sysFonts.Store(k, f)
	return f
}

// textWidth is text's natural width in the font, in points at size.
func textWidth(f fontSpec, text string, size float64) float64 {
	w := 0.0
	for _, p := range pieces(f, text) {
		w += p.Width
	}
	return w * size
}

// goFonts are the Go fonts painting the standard ones in a PNG.
var goFonts = map[string][]byte{
	"Helvetica": goregular.TTF, "Helvetica-Bold": gobold.TTF, "Helvetica-Oblique": goitalic.TTF,
	"Helvetica-BoldOblique": gobolditalic.TTF,
	"Times-Roman":           goregular.TTF, "Times-Bold": gobold.TTF, "Times-Italic": goitalic.TTF,
	"Times-BoldItalic": gobolditalic.TTF,
	"Courier":          gomono.TTF, "Courier-Bold": gomonobold.TTF, "Courier-Oblique": gomonoitalic.TTF,
	"Courier-BoldOblique": gomonobolditalic.TTF,
}

var (
	parsedMu sync.Mutex
	parsed   = map[any]*sfnt.Font{} // a Go font's name or a *pdfw.FontFile to it parsed (nil: unreadable)
)

// outlineFont is the sfnt font painting a piece.
func outlineFont(f fontSpec, p textPiece) *sfnt.Font {
	var key any = f.stdName()
	if p.File != nil {
		key = p.File
	}
	parsedMu.Lock()
	defer parsedMu.Unlock()
	if sf, ok := parsed[key]; ok {
		return sf
	}
	var sf *sfnt.Font
	if p.File != nil {
		data, index := p.File.Data()
		if c, err := sfnt.ParseCollection(data); err == nil {
			if index >= c.NumFonts() {
				index = 0
			}
			sf, _ = c.Font(index)
		}
	} else if data := goFonts[f.stdName()]; data != nil {
		sf, _ = sfnt.Parse(data)
	}
	parsed[key] = sf
	return sf
}

// glyphs lays a run out: each character's outline (in ems, y down from
// the baseline, from its own origin) and its pen position along the
// baseline in points.
type placedGlyph struct {
	segs sfnt.Segments
	upem float64
	x    float64 // along the baseline, in points
	sx   float64 // the horizontal stretch of the glyph
}

// naturalWidth is a run's width in points as its fonts set it, its
// letter spacing after each character.
func naturalWidth(t *textRun, ps []textPiece) float64 {
	w := 0.0
	for _, p := range ps {
		w += p.Width*t.Size + t.Spacing*float64(utf8.RuneCountInString(p.Text))
	}
	return w
}

// layout places a run's glyphs: by its Advances if given, else at the
// fonts' widths (and its letter spacing), the whole stretched to Width
// if given.
func layout(t *textRun) []placedGlyph {
	ps := pieces(t.Font, t.Text)
	natural := naturalWidth(t, ps)
	stretch := 1.0
	if t.Width > 0 && natural > 0 && t.Advances == nil {
		stretch = t.Width / natural
	}
	var out []placedGlyph
	var buf sfnt.Buffer
	x := 0.0
	i := 0 // the character's index in the run, for Advances
	widths := pdfw.StdWidths(t.Font.stdName())
	for _, p := range ps {
		sf := outlineFont(t.Font, p)
		for _, r := range p.Text {
			adv := 0.0 // the character's advance in points
			if p.File != nil {
				gid, _ := p.File.GlyphIndex(r)
				adv = p.File.Advance(gid) / 1000 * t.Size
			} else if enc, _ := pdfw.WinAnsi(string(r)); widths != nil && len(enc) == 1 {
				adv = float64(widths[enc[0]]) / 1000 * t.Size
			}
			glyphAdv := adv
			g := placedGlyph{x: x, sx: stretch}
			if sf != nil {
				upem := float64(sf.UnitsPerEm())
				if gi, err := sf.GlyphIndex(&buf, r); err == nil && gi != 0 {
					if segs, err := sf.LoadGlyph(&buf, gi, fixed.I(int(upem)), nil); err == nil {
						g.segs, g.upem = append(sfnt.Segments(nil), segs...), upem
						// the Go font's glyph stretched to the standard width
						if p.File == nil {
							if a, err := sf.GlyphAdvance(&buf, gi, fixed.I(int(upem)), font.HintingNone); err == nil && a > 0 {
								g.sx *= glyphAdv / t.Size / (float64(a) / 64 / upem)
							}
						}
					}
				}
			}
			out = append(out, g)
			if t.Advances != nil {
				if i < len(t.Advances) {
					adv = t.Advances[i]
				}
			} else {
				adv = (adv + t.Spacing) * stretch
			}
			x += adv
			i++
		}
	}
	return out
}
