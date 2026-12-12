// SPDX-License-Identifier: MIT

package metafile

import (
	"sync"
	"unicode"
	"unicode/utf8"

	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"

	"github.com/LaPingvino/inquire/pdfw"
	"github.com/LaPingvino/inquire/pdfw/sysfont"
)

// Text is printed in the face found for it (an SVG's font-family, as
// the document finds a family: File), else in an embedded face of its
// kind (fontSpec.face: a metafile's face by its name, the computer's or
// the Go fonts built in); characters it lacks in the computer's fonts
// (pdfw/sysfont, none in the browser), embedded. A PNG paints the same
// faces' outlines.

// fontSpec is a metafile's font: its face's name, weight (100–900) and
// slant; File the face found for it (nil: fontSpec.face finds one).
type fontSpec struct {
	Family string
	Weight int
	Italic bool
	File   *pdfw.FontFile
}

func (f fontSpec) bold() bool { return f.Weight >= 600 }

// textPiece is a run of text in one font: the face found or of the
// computer's for what it lacks.
type textPiece struct {
	Text  string
	File  *pdfw.FontFile
	Width float64 // in ems
}

// pieces splits text into runs of the face (fontSpec.face) and of the
// computer's fonts for what it lacks (none found: '?' in the face).
// None if no face can be read.
func pieces(f fontSpec, text string) []textPiece {
	base := f.face()
	if base == nil {
		return nil
	}
	var out []textPiece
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
		switch {
		case r < 0x20 && r != '\t':
			continue
		case base.Has(r):
			add(s, base)
		case unicode.IsSpace(r) || unicode.Is(unicode.Co, r): // a private character: no font says what it is
			add(" ", base)
		default:
			if file := sysFont(r, f.bold()); file != nil {
				add(s, file)
			} else {
				add("?", base)
			}
		}
	}
	for i := range out {
		p := &out[i]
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

var (
	parsedMu sync.Mutex
	parsed   = map[*pdfw.FontFile]*sfnt.Font{} // a face parsed (nil: unreadable)
)

// outlineFont is the sfnt font painting a piece.
func outlineFont(p textPiece) *sfnt.Font {
	parsedMu.Lock()
	defer parsedMu.Unlock()
	if sf, ok := parsed[p.File]; ok {
		return sf
	}
	var sf *sfnt.Font
	data, index := p.File.Data()
	if c, err := sfnt.ParseCollection(data); err == nil {
		if index >= c.NumFonts() {
			index = 0
		}
		sf, _ = c.Font(index)
	}
	parsed[p.File] = sf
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
	for _, p := range ps {
		sf := outlineFont(p)
		for _, r := range p.Text {
			gid, _ := p.File.GlyphIndex(r)
			adv := p.File.Advance(gid) / 1000 * t.Size // the character's advance in points
			g := placedGlyph{x: x, sx: stretch}
			if sf != nil {
				upem := float64(sf.UnitsPerEm())
				if gi, err := sf.GlyphIndex(&buf, r); err == nil && gi != 0 {
					if segs, err := sf.LoadGlyph(&buf, gi, fixed.I(int(upem)), nil); err == nil {
						g.segs, g.upem = append(sfnt.Segments(nil), segs...), upem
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
