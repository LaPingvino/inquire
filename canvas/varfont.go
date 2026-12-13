package canvas

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"

	gofont "github.com/go-text/typesetting/font"
	ot "github.com/go-text/typesetting/font/opentype"

	"github.com/LaPingvino/inquire/pdfw/sysfont"
)

// Variable fonts. A variable font (Source Serif 4, Cantarell, Inter) is
// one file for every weight: its outlines are the default instance's,
// with deltas (gvar for TrueType outlines, CFF2's blends) that move them
// to another place on its axes (wght, ital, slnt, opsz). The PDF has no
// variable fonts: a weight of one prints in a static font made of it,
// each glyph's outline and advance at the instance's coordinates (read
// by go-text, which applies gvar, CFF2, HVAR, MVAR and avar), its glyphs
// keeping their numbers, so the font's cmap, GSUB, GPOS and GDEF stay
// right for it. What is not instanced: the deltas of GPOS's values
// (kerning keeps the default instance's), GSUB's feature variations (a
// glyph swapped at heavy weights keeps its default form) and hinting
// (none is kept: a PDF is not hinted).

// instances are the instances made, by font (its SHA-256) and
// coordinates.
var instances sync.Map

// errNotVariable is a font with no axes asked to be instanced.
var errNotVariable = errors.New("not a variable font")

// InstanceFont is a variable font file (TrueType outlines with gvar, or
// CFF2) at coordinates (design units, by axis tag; an axis not given at
// its default) as a static TrueType font file; made once for a font and
// coordinates.
func InstanceFont(data []byte, axes map[string]float64) ([]byte, error) {
	sum := fontSum(data)
	tags := make([]string, 0, len(axes))
	for t := range axes {
		tags = append(tags, t)
	}
	slices.Sort(tags)
	key := fmt.Sprintf("%x", sum[:12])
	for _, t := range tags {
		key += " " + t + "=" + strconv.FormatFloat(axes[t], 'f', -1, 64)
	}
	if v, ok := instances.Load(key); ok {
		r := v.(instanced) //nolint:errcheck // instances holds instanced values only
		return r.data, r.err
	}
	out, err := instanceFont(data, axes)
	instances.Store(key, instanced{out, err})
	return out, err
}

type instanced struct {
	data []byte
	err  error
}

// instanceFont is InstanceFont, made.
func instanceFont(data []byte, axes map[string]float64) ([]byte, error) {
	face, err := gofont.ParseTTF(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("variable font unreadable: %w", err)
	}
	tables := map[string][]byte{}
	for _, t := range sfntTables(data, 0) {
		tables[t.tag] = t.data
	}
	if tables["fvar"] == nil {
		return nil, errNotVariable
	}
	var vs []gofont.Variation
	for tag, v := range axes {
		if len(tag) == 4 {
			vs = append(vs, gofont.Variation{Tag: ot.MustNewTag(tag), Value: float32(v)})
		}
	}
	face.SetVariations(vs)

	be := binary.BigEndian
	maxp := tables["maxp"]
	if len(maxp) < 6 {
		return nil, errors.New("variable font has no maxp table")
	}
	n := int(be.Uint16(maxp[4:]))
	upem := int(face.Upem())
	glyphs := make([]outlineGlyph, n)
	for gid := range n {
		g := gofont.GID(gid)
		glyphs[gid].adv = float64(face.HorizontalAdvance(g))
		if o, ok := face.GlyphDataOutline(g); ok {
			glyphs[gid].segs = o.Segments
		}
	}
	b := buildGlyphs(glyphs, float64(upem)/2048)

	weight, italic, slant := instanceStyle(tables, axes)
	bold := weight >= 600
	asc, desc, gap := 0, 0, 0
	if ext, ok := face.FontHExtents(); ok {
		asc, desc, gap = int(math.Round(float64(ext.Ascender))), int(math.Round(float64(ext.Descender))), int(math.Round(float64(ext.LineGap)))
	}
	replace := map[string][]byte{
		"head": b.head(tables["head"], upem, bold, italic),
		"hhea": b.hhea(tables["hhea"], asc, desc, gap),
		"maxp": b.maxp(),
		"hmtx": b.hmtx,
		"loca": b.loca,
		"glyf": b.glyf,
		"name": instanceNames(sysfont.ReadNames(tables["name"]), weight, italic),
	}
	if os2 := tables["OS/2"]; len(os2) >= 64 {
		os2 = slices.Clone(os2)
		be.PutUint16(os2[4:], uint16(max(1, min(1000, weight))))
		be.PutUint16(os2[62:], fsSelection(be.Uint16(os2[62:]), bold, italic))
		replace["OS/2"] = os2
	}
	under, thick := -100, 50
	if post := tables["post"]; len(post) >= 12 {
		under, thick = int(int16(be.Uint16(post[8:]))), int(int16(be.Uint16(post[10:])))
	}
	replace["post"] = postTable(slant, under, thick, false)
	if gdef := tables["GDEF"]; len(gdef) >= 4 && be.Uint16(gdef) == 1 && be.Uint16(gdef[2:]) >= 3 {
		gdef = slices.Clone(gdef) // version 1.2: its variation store (of the axes, gone) not read
		be.PutUint16(gdef[2:], 2)
		replace["GDEF"] = gdef
	}
	// what is kept: the cmap, the layout, the rest of what a static
	// TrueType font has; the variations, the CFF2 outlines, the vertical
	// metrics and the hinting go
	for _, tag := range []string{"cmap", "GSUB", "GPOS", "GDEF", "kern", "gasp", "OS/2"} {
		if _, made := replace[tag]; !made && tables[tag] != nil {
			replace[tag] = tables[tag]
		}
	}
	out := make([]sfntTable, 0, len(replace))
	for tag, t := range replace {
		out = append(out, sfntTable{tag, t})
	}
	slices.SortFunc(out, func(a, b sfntTable) int { return strings.Compare(a.tag, b.tag) })
	return writeSfnt([]byte{0, 1, 0, 0}, out), nil
}

// instanceStyle is an instance's weight, slant and italic angle: its
// wght, ital and slnt (else the font's own OS/2 and post's).
func instanceStyle(tables map[string][]byte, axes map[string]float64) (weight int, italic bool, slant float64) {
	be := binary.BigEndian
	weight = 400
	if os2 := tables["OS/2"]; len(os2) >= 64 {
		weight = int(be.Uint16(os2[4:]))
		italic = be.Uint16(os2[62:])&1 != 0
	}
	if post := tables["post"]; len(post) >= 12 {
		slant = float64(int32(be.Uint32(post[4:]))) / 65536
	}
	if w, ok := axes["wght"]; ok {
		weight = int(math.Round(w))
	}
	if v, ok := axes["ital"]; ok {
		italic = v >= 0.5
	}
	if v, ok := axes["slnt"]; ok {
		italic, slant = italic || v < 0, v
	}
	return weight, italic, slant
}

// fsSelection is OS/2's fsSelection with a style's bits (italic,
// bold, regular) set and oblique's cleared.
func fsSelection(sel uint16, bold, italic bool) uint16 {
	sel &^= 1 | 1<<5 | 1<<6 | 1<<9
	switch {
	case bold && italic:
		sel |= 1 | 1<<5
	case bold:
		sel |= 1 << 5
	case italic:
		sel |= 1
	default:
		sel |= 1 << 6
	}
	return sel
}

// instanceNames are a variable font's names for its instance at a weight
// and slant: its family's, its style's ("SemiBold Italic"), its
// PostScript name of both, its copyright and licence kept.
func instanceNames(old map[int]string, weight int, italic bool) []byte {
	family := old[16]
	if family == "" {
		family = old[1]
	}
	sub := styleName(weight, italic)
	ribbi := sub == "Regular" || sub == "Bold" || sub == "Italic" || sub == "Bold Italic"
	names := map[int]string{0: old[0], 13: old[13], 14: old[14], 16: family, 17: sub, 4: family + " " + sub}
	if sub == "Regular" {
		names[4] = family
	}
	ps := old[25] // the variations' PostScript name prefix
	if ps == "" {
		ps = old[6]
		if i := strings.IndexByte(ps, '-'); i > 0 {
			ps = ps[:i]
		}
	}
	if ps == "" {
		ps = family
	}
	names[6] = psName(ps + "-" + strings.ReplaceAll(sub, " ", ""))
	if ribbi {
		names[1], names[2] = family, sub
	} else { // a weight Windows's four styles have not got: a family of its own
		names[1], names[2] = family+" "+strings.TrimSuffix(sub, " Italic"), "Regular"
		if italic {
			names[2] = "Italic"
		}
	}
	return nameTable(names)
}

// styleName is a style's name for a weight and slant: "Bold",
// "SemiBold Italic", "W450".
func styleName(w int, italic bool) string {
	names := map[int]string{100: "Thin", 200: "ExtraLight", 300: "Light", 400: "Regular", 500: "Medium",
		600: "SemiBold", 700: "Bold", 800: "ExtraBold", 900: "Black"}
	s, ok := names[w]
	if !ok {
		s = "W" + strconv.Itoa(w)
	}
	if italic {
		s = strings.TrimPrefix(s+" Italic", "Regular ")
	}
	return s
}
