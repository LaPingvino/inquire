package canvas

import (
	"encoding/binary"
	"os"
	"slices"
	"strings"
	"testing"

	gofont "github.com/go-text/typesetting/font"
	"golang.org/x/image/font/sfnt"

	font "github.com/LaPingvino/inquire/hostfonts/courierbadi"
	"github.com/LaPingvino/inquire/lekhan"
)

// devaWords are words that need every part of the shaping: conjuncts
// (क्ष, ज्ञ, त्र, द्ध), the i-matra before its consonant, reph and
// rakar, the eyelash ra (र्‍), the candrabindu.
var devaWords = []string{"क्षत्रिय", "कि", "की", "धर्म", "श्रद्धा", "ज्ञान", "र्\u200dय", "कृष्ण", "हिन्दी", "शर्मा", "माँ", "ट्रेन"}

// cells is how many cells a text takes: its Lekhan width, as Accolade
// counts it.
func cells(s string) int { return lekhan.Width(s) }

// vectorWords are the Devanagari texts of Lekhan monospace's test
// vectors (lekhan/testdata), and marks without a letter after a space.
func vectorWords(t *testing.T) []string {
	data, err := os.ReadFile("../lekhan/testdata/vectors.txt")
	if err != nil {
		t.Fatal(err)
	}
	out := []string{" \u093e", " \u0902", "\u0915 \u0902"}
	for _, line := range strings.Split(string(data), "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		text, _, _ := strings.Cut(line, "\t")
		text = strings.NewReplacer("|", "", "<ZWJ>", "\u200d", "<ZWNJ>", "\u200c").Replace(text)
		if HasDevanagari(text) && !strings.Contains(text, "<") {
			out = append(out, text)
		}
	}
	return out
}

// Shaped, each word is as wide as its cells (the Lekhan width), in each
// style, with a glyph for each of its letters (no dotted circle, no
// glyph left out): go-text as HarfBuzz (Courier Badi's
// check-devanagari.py).
func TestDevanagariShapedCells(t *testing.T) {
	words := append(slices.Clone(devaWords), vectorWords(t)...)
	for _, style := range []string{"", "B", "I", "BI"} {
		s := newShaper(font.GetFont(font.CourierPrimeName, style))
		cell := float64(s.face.HorizontalAdvance(mustGlyph(t, s, 'क'))) / float64(s.face.Upem())
		dotted, _ := s.face.NominalGlyph(0x25CC)
		for _, w := range words {
			runs, width := s.devanagari([]rune(w))
			if want := float64(cells(w)) * cell; abs(width-want) > 1e-6 {
				t.Errorf("%s %q: %.4f em wide, %d cells are %.4f", style, w, width, cells(w), want)
			}
			if len(runs) == 0 {
				t.Errorf("%s %q: no glyphs", style, w)
			}
			for _, r := range runs {
				for _, c := range r.Text {
					if g, ok := s.face.NominalGlyph(c); ok && g == dotted && !strings.HasPrefix(w, " ") &&
						!strings.HasSuffix(w, " \u0902") && w != "\u093e" && w != "\u0902" {
						t.Errorf("%s %q: a dotted circle", style, w)
					}
				}
			}
		}
	}
}

func mustGlyph(t *testing.T, s *Shaper, r rune) gofont.GID {
	g, ok := s.face.NominalGlyph(r)
	if !ok {
		t.Fatalf("no glyph for %q", r)
	}
	return g
}

// The font the PDF embeds maps a character to every glyph, the glyphs'
// own characters as before, in the cmap that gofpdf reads (format 4) and
// the one other readers prefer (format 12).
func TestGlyphCodedFont(t *testing.T) {
	data := font.GetFont(font.CourierPrimeName, "")
	c := glyphCoded(data)
	if glyphCoded(data) != c || glyphCoded(c.data) != c {
		t.Error("coded again")
	}
	orig, err := sfnt.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	coded, err := sfnt.Parse(c.data)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.code) != orig.NumGlyphs()-1 {
		t.Errorf("%d glyphs coded of %d", len(c.code), orig.NumGlyphs()-1)
	}
	face, err := gofont.ParseTTF(strings.NewReader(string(c.data)))
	if err != nil {
		t.Fatal(err)
	}
	var buf sfnt.Buffer
	for g, r := range c.code {
		if got, err := coded.GlyphIndex(&buf, r); err != nil || gofont.GID(got) != g {
			t.Fatalf("U+%04X: glyph %d (%v), want %d", r, got, err, g)
		}
		if got, _ := face.NominalGlyph(r); got != g {
			t.Fatalf("U+%04X: go-text's glyph %d, want %d", r, got, g)
		}
	}
	for _, r := range []rune{'A', 'क', 'ש', 'ب', 0x11B00} {
		a, _ := orig.GlyphIndex(&buf, r)
		b, _ := coded.GlyphIndex(&buf, r)
		if a != b || a == 0 {
			t.Errorf("U+%04X: glyph %d, was %d", r, b, a)
		}
	}
	// gofpdf's own reading (format 4)
	f := NewDoc("P", "in", "Letter")
	f.AddUTF8FontFromBytes("x", "", c.data)
	f.AddPage()
	f.SetFont("x", "", 12)
	if w := f.GetStringWidth(string(rune(0xE000))); w == 0 || f.Err() {
		t.Errorf("gofpdf: width %v of a coded glyph, %v", w, f.Error())
	}
}

// The text read out of the PDF is the text as written, each line where
// it was (Lexington's import, and pdftotext when there is one), though
// what is printed are the shaped glyphs.
// A line of Devanagari wraps where a line of as many Latin letters does:
// by its cells (a joiner, a virama, a mark none), and never inside a
// cluster.
// A page view draws what the PDF prints: the shaped glyphs, by
// characters the drawing's font has.
// A Piece of a line is as wide as it prints: CellWidth counts Devanagari
// by the Lekhan width, as the shaped run is wide (a styled word in a line,
// a right-aligned or centred line are PlacedMark by it).
func TestDevanagariCellWidth(t *testing.T) {
	pdf := NewDoc("P", "in", "Letter")
	AddFont(pdf, "CourierPrime", "", font.GetFont("CourierPrime", ""))
	pdf.SetFont("CourierPrime", "", 12)
	sh := newShaper(font.GetFont(font.CourierPrimeName, ""))
	space := pdf.GetStringWidth(" ")
	for _, w := range append(slices.Clone(devaWords), "का कि क्ष", "मगरमच्छ की पत्नी", "हिन्दी।", "(श्रीमान्)") {
		if got, want := CellWidth(pdf, w, false), float64(cells(w))*space; abs(got-want) > 1e-6 {
			t.Errorf("%q: CellWidth %.3f, %d cells are %.3f", w, got, cells(w), want)
		}
		if _, total := shapedParts(pdf, sh, w); abs(total-CellWidth(pdf, w, false)) > 2e-3 { // (the shaper's fixed point)
			t.Errorf("%q: printed %.3f wide, CellWidth %.3f", w, total, CellWidth(pdf, w, false))
		}
	}
}

// The coded font's cmap points each of its records at a subtable (an
// offset was lost when the table grew: the first record pointed at the
// cmap's own header, which a strict reader, fontTools, refuses).
func TestGlyphCodedCmapRecords(t *testing.T) {
	c := glyphCoded(font.GetFont(font.CourierPrimeName, ""))
	data := c.data
	n := int(binary.BigEndian.Uint16(data[4:]))
	for i := 0; i < n; i++ {
		rec := data[12+16*i:]
		if string(rec[:4]) != "cmap" {
			continue
		}
		off, length := binary.BigEndian.Uint32(rec[8:]), binary.BigEndian.Uint32(rec[12:])
		cmap := data[off : off+length]
		subs := int(binary.BigEndian.Uint16(cmap[2:]))
		for k := 0; k < subs; k++ {
			r := cmap[4+8*k:]
			p, e, at := binary.BigEndian.Uint16(r), binary.BigEndian.Uint16(r[2:]), binary.BigEndian.Uint32(r[4:])
			if at < uint32(4+8*subs) || at+2 > uint32(len(cmap)) {
				t.Fatalf("cmap record %d/%d points at %d", p, e, at)
			}
			if f := binary.BigEndian.Uint16(cmap[at:]); f != 4 && f != 12 && f != 14 && f != 6 && f != 0 {
				t.Errorf("cmap record %d/%d: format %d", p, e, f)
			}
		}
		return
	}
	t.Fatal("no cmap")
}

// A word of bare consonants is one word on the page: its headline runs
// unbroken from cell to cell (Courier Badi's pads, which overlap their
// neighbours), as painted at a screen's size. The space under the
// headline is the Lekhan cell's (a bare consonant narrower than its
// cell), the font's design, not the layout's.
