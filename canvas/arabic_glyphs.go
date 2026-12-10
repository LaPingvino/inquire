package canvas

import (
	"slices"
	"strings"
	"sync"
	"unicode"

	"github.com/go-text/typesetting/di"
	gofont "github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/language"
	"github.com/go-text/typesetting/shaping"
	"golang.org/x/image/math/fixed"
)

// Arabic as glyphs. A proportional Arabic face of the computer's (Noto
// Sans Arabic, Noto Naskh, Amiri, Segoe UI, DejaVu Sans) is shaped by
// its own OpenType features (its letters' contextual forms, rlig and
// liga ligatures, its GPOS: marks on their letters, mark on mark,
// cursive attachment, kerning) and printed as the glyphs the shaper
// gives, where it puts them, as Devanagari is printed (devanagari.go):
// a glyph no character maps to by the private-use code glyphCoded gives
// it. Noto Sans Arabic builds beh, noon and the like from a dotless
// letter and its dots, glyphs no presentation form names, so composing
// the run as presentation forms (Compose: Courier Badi's way, for
// Lexington) would print them unjoined in it.
//
// The glyphs are shown, not read (an empty ActualText). The text read
// is printed beside them, invisible: each character in a span of its
// own whose ActualText it is, from one glyph of no advance to another
// (carrierCode) over its share of its cluster (a letter with its marks,
// a ligature's letters), a mark taking none, the cluster's characters
// right to left. A reader (pdftotext, a copy, a search) takes them right
// to left as it takes letters printed so, and gives them back as
// written: Poppler turns a span of several characters around only when
// all are letters (not a vowel mark, not a ZWNJ), so a span a cluster
// would read لَ back as َل. A font without a glyph of no advance (none
// known) has each cluster read from a span of its own.

// arabicGlyph is a glyph of a shaped run: its code in the coded font
// (glyphCoded), where it is drawn from the run's origin, in ems (Y up).
type arabicGlyph struct {
	code rune
	gid  gofont.GID
	x, y float64
}

// arabicCluster is a cluster of a shaped run, in visual order: its
// text as written and its glyphs.
type arabicCluster struct {
	start  int // its first character's index in the run
	text   string
	glyphs []arabicGlyph
	x0, x1 float64 // where its glyphs' advances start and end, in ems
}

// shapedArabic is a run shaped as glyphs: its clusters left to right
// and its width in ems; ok is false when a glyph is the font's .notdef
// or has no code (the face lacks a letter).
type shapedArabic struct {
	clusters []arabicCluster
	width    float64
	ok       bool
}

// arabicCache keeps shaped runs by text (a paragraph is measured and
// drawn by the same runs).
type arabicCache struct {
	mu   sync.Mutex
	runs map[string]shapedArabic
}

// ArabicGlyphs tells whether text (in logical order) is shaped whole by
// this font's own features into glyphs it can print: every glyph one of
// its own (not .notdef), and the joining word بيت taking forms other
// than its letters' own glyphs (the font has a usable GSUB for Arabic).
// A font that does not join Arabic by its GSUB (its forms only
// presentation-form characters) is composed (Compose) instead.
func (s *Shaper) ArabicGlyphs(text string) bool {
	if s == nil || !HasArabic(text) || !s.joinsArabic() {
		return false
	}
	return s.shapeArabic(text).ok
}

// joinsArabic tells whether the font's GSUB gives Arabic letters their
// contextual forms.
func (s *Shaper) joinsArabic() bool {
	s.joinOnce.Do(func() {
		word := []rune("بيت")
		out := s.shapeGlyphs(word)
		if len(out.Glyphs) != len(word) {
			s.joins = len(out.Glyphs) > 0
			return
		}
		for _, g := range out.Glyphs {
			r := word[g.TextIndex()]
			if nom, ok := s.face.NominalGlyph(r); !ok || nom == 0 {
				return // a letter it has not got
			} else if nom != g.GlyphID {
				s.joins = true
			}
		}
	})
	return s.joins
}

// shapeGlyphs is a run shaped right to left by the font's features, as
// Arabic, at a size of one unit an em.
func (s *Shaper) shapeGlyphs(run []rune) shaping.Output {
	upem := int(s.face.Upem())
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sh.Shape(shaping.Input{Text: run, RunStart: 0, RunEnd: len(run), Direction: di.DirectionRTL,
		Face: s.face, Size: fixed.I(upem), Script: language.Arabic, Language: arabicLanguage})
}

// shapeArabic is text (logical order, its direction controls left out)
// shaped as glyphs, made once a text.
func (s *Shaper) shapeArabic(text string) shapedArabic {
	text = withoutControls(text)
	s.arabic.mu.Lock()
	if r, ok := s.arabic.runs[text]; ok {
		s.arabic.mu.Unlock()
		return r
	}
	s.arabic.mu.Unlock()
	run := []rune(text)
	out := s.shapeGlyphs(run)
	em := float64(s.face.Upem()) * 64
	res := shapedArabic{ok: true}
	// the clusters' starts, in logical order: each cluster's text runs to
	// the next one's start
	var starts []int
	for _, g := range out.Glyphs {
		starts = append(starts, g.TextIndex())
	}
	slices.Sort(starts)
	starts = slices.Compact(starts)
	end := func(start int) int {
		if i, ok := slices.BinarySearch(starts, start); ok && i+1 < len(starts) {
			return starts[i+1]
		}
		return len(run)
	}
	pen := fixed.Int26_6(0)
	for _, g := range out.Glyphs {
		x, y := float64(pen+g.XOffset)/em, float64(g.YOffset)/em
		x0 := float64(pen) / em
		pen += g.Advance
		n := len(res.clusters)
		start := g.TextIndex()
		if start < 0 || start >= len(run) {
			res.ok = false
			continue
		}
		if n == 0 || res.clusters[n-1].start != start {
			res.clusters = append(res.clusters, arabicCluster{start: start, text: string(run[start:end(start)]), x0: x0})
			n++
		}
		c := &res.clusters[n-1]
		c.x1 = float64(pen) / em
		if g.GlyphID == 0 {
			res.ok = false
			continue
		}
		if s.codes.ign[g.GlyphID] || s.joiner[g.GlyphID] && strings.Trim(c.text, "\u200c\u200d") == "" {
			continue // a joiner: it sets the forms, prints nothing
		}
		code, ok := s.codes.code[g.GlyphID]
		if !ok {
			res.ok = false
			continue
		}
		c.glyphs = append(c.glyphs, arabicGlyph{code: code, gid: g.GlyphID, x: x, y: y})
	}
	res.width = float64(pen) / em
	s.arabic.mu.Lock()
	if s.arabic.runs == nil || len(s.arabic.runs) > 4096 {
		s.arabic.runs = map[string]shapedArabic{}
	}
	s.arabic.runs[text] = res
	s.arabic.mu.Unlock()
	return res
}

// ArabicWidth is text's width in d's current font (this shaper's) as
// CellArabic prints it: shaped as glyphs.
func (s *Shaper) ArabicWidth(d Drawer, text string) float64 {
	_, em := d.GetFontSize()
	return s.shapeArabic(text).width * em
}

// CellArabic prints text (in logical order: a run read right to left,
// its Arabic shaped by this font's own features, ArabicGlyphs) from d's
// position, w wide and h high, aligned, as CellFormat prints a cell: its
// glyphs left to right, each where the shaper puts it, shown and not
// read (an empty ActualText); and the text as written, to be read, not
// seen: each of its characters in its own span (its ActualText), a
// letter over its share of its cluster's advance, a mark (none) before
// it, the cluster's characters right to left, so that a reader takes them as it takes letters printed right to
// left (pdftotext turns a span of several around only when all are
// letters, not marks). family, style and size (in points) are d's
// current font, this shaper's; an underline is the caller's to draw.
//
//nolint:funlen // the glyphs shown, then the text read
func (s *Shaper) CellArabic(d Drawer, family, style string, size, w, h float64, text, align string) {
	r := s.shapeArabic(text)
	x, y := d.GetX(), d.GetY()
	_, em := d.GetFontSize()
	width := r.width * em
	cm := d.GetCellMargin()
	at := x + cm
	switch {
	case strings.Contains(align, "R"):
		at = x + w - cm - width
	case strings.Contains(align, "C"):
		at = x + (w-width)/2
	}
	d.SetCellMargin(0)
	defer d.SetCellMargin(cm)
	// its cell, empty: a page break breaks it as it would a cell
	d.CellFormat(max(width, MarkWidth), h, "", "", 0, "L", false, 0, "")
	y = d.GetY()
	auto, margin := d.GetAutoPageBreak()
	d.SetAutoPageBreak(false, margin)
	defer d.SetAutoPageBreak(auto, margin)
	if strings.Contains(strings.ToUpper(style), "U") {
		d.SetFont(family, strings.ReplaceAll(strings.ToUpper(style), "U", ""), size)
		defer d.SetFont(family, style, size)
	}
	upem := float64(s.face.Upem())
	carrier, carried := s.carrierCode()
	if carried {
		d.RawWriteStr("/Span <</ActualText ()>> BDC")
	}
	for _, c := range r.clusters {
		if len(c.glyphs) == 0 {
			continue
		}
		own := !carried
		if own { // no carrier: the cluster read from its glyphs' span
			d.RawWriteStr("/Span <</ActualText " + pdfTextString(c.text) + ">> BDC")
		}
		// the cluster's glyphs, a string each stretch that follows on by
		// the glyphs' own advances
		var b strings.Builder
		var gx, gy, next float64
		flush := func() {
			if b.Len() > 0 {
				d.SetXY(at+gx*em, y-gy*em)
				d.CellFormat(MarkWidth, h, b.String(), "", 0, "L", false, 0, "")
				b.Reset()
			}
		}
		for _, g := range c.glyphs {
			if b.Len() == 0 || g.y != gy || abs(next-g.x) > 1e-6 {
				flush()
				gx, gy, next = g.x, g.y, g.x
			}
			b.WriteRune(g.code)
			next += float64(s.face.HorizontalAdvance(g.gid)) / upem
		}
		flush()
		if own {
			d.RawWriteStr("EMC")
		}
	}
	if carried {
		d.RawWriteStr("EMC")
		// the text read: each character a span over its share of its
		// cluster, from one invisible glyph of no advance to another
		d.SetTextRenderingMode(3)
		for _, c := range r.clusters {
			rs := []rune(c.text)
			letters := 0
			for _, ch := range rs {
				if !unspaced(ch) {
					letters++
				}
			}
			share := (c.x1 - c.x0) / float64(max(letters, 1))
			ex := c.x0
			for k := range rs {
				ch := rs[len(rs)-1-k] // right to left: a letter's marks before it
				d.RawWriteStr("/Span <</ActualText " + pdfTextString(string(ch)) + ">> BDC")
				d.SetXY(at+ex*em, y)
				d.CellFormat(MarkWidth, h, string(carrier), "", 0, "L", false, 0, "")
				if !unspaced(ch) {
					// (a letter as wide as it shows: two alike, each a
					// sliver, a reader takes for one printed twice)
					ex += share
				}
				d.SetXY(at+ex*em, y)
				d.CellFormat(MarkWidth, h, string(carrier), "", 0, "L", false, 0, "")
				d.RawWriteStr("EMC")
			}
		}
		d.SetTextRenderingMode(0)
	}
	d.SetXY(x+w, y)
}

// unspaced tells whether a character takes no room of its own in the
// text read: a mark (on its letter), a joiner.
func unspaced(r rune) bool { return unicode.In(r, unicode.Mn, unicode.Me, unicode.Cf) }

// carrierCode is the code of a glyph of no advance in the font (the
// first such that has one), which the text read is printed in, invisible;
// false if it has none.
func (s *Shaper) carrierCode() (rune, bool) {
	s.carrierOnce.Do(func() {
		var best gofont.GID
		for g, r := range s.codes.code {
			if g != 0 && !s.codes.ign[g] && s.face.HorizontalAdvance(g) == 0 && (s.carrier == 0 || g < best) {
				best, s.carrier = g, r
			}
		}
	})
	return s.carrier, s.carrier != 0
}
