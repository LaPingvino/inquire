// SPDX-License-Identifier: MIT

package metafile

import (
	"math"
	"slices"
	"sort"
	"strings"
	"sync"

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

	"github.com/LaPingvino/inquire/canvas"
	"github.com/LaPingvino/inquire/pdfw"
)

// A picture's text the document names no face for (a generic family, a
// family neither the document nor the computer has, a metafile's face
// by its name) prints in an embedded face of its kind, never in the
// PDF's standard fonts, which are not embedded: a press, KDP among
// them, turns a PDF that uses them down.

// kindFamilies are the computer's families tried for a kind, in order:
// those most computers have, metric-compatible with Arial, Times New
// Roman and Courier New first.
var kindFamilies = map[string][]string{
	kindSans:  {"Liberation Sans", "Arimo", "DejaVu Sans", "Noto Sans"},
	kindSerif: {"Liberation Serif", "Tinos", "DejaVu Serif", "Noto Serif"},
	kindMono:  {"Liberation Mono", "Cousine", "DejaVu Sans Mono", "Noto Sans Mono"},
}

type kindKey struct {
	kind   string
	weight int
	italic bool
}

var kindFaces sync.Map // kindKey → Face

// kindFace is a face of a kind (kindSans, kindSerif, kindMono) at a
// weight and slant: the computer's (kindFamilies), else the Go fonts
// built in (the Go font for serif too: it has none). Its File is nil only
// if a built-in font cannot be read.
func kindFace(kind string, weight int, italic bool) Face {
	k := kindKey{kind, weight, italic}
	if f, ok := kindFaces.Load(k); ok {
		face, _ := f.(Face)
		return face
	}
	face, found := Face{}, false
	for _, name := range kindFamilies[kind] {
		if f, ok := SystemFonts(name, weight, italic); ok && f.File != nil {
			face, found = f, true
			break
		}
	}
	if !found {
		face = goFace(kind, weight >= 600, italic)
	}
	kindFaces.Store(k, face)
	return face
}

// goFace is a Go font as a face of a kind.
func goFace(kind string, bold, italic bool) Face {
	data, sub := goregular.TTF, "Regular"
	switch {
	case kind == kindMono && bold && italic:
		data, sub = gomonobolditalic.TTF, "Bold Italic"
	case kind == kindMono && bold:
		data, sub = gomonobold.TTF, "Bold"
	case kind == kindMono && italic:
		data, sub = gomonoitalic.TTF, "Italic"
	case kind == kindMono:
		data = gomono.TTF
	case bold && italic:
		data, sub = gobolditalic.TTF, "Bold Italic"
	case bold:
		data, sub = gobold.TTF, "Bold"
	case italic:
		data, sub = goitalic.TTF, "Italic"
	}
	family := "Go"
	if kind == kindMono {
		family = "Go Mono"
	}
	ff, err := canvas.FaceFile(data)
	if err != nil {
		return Face{}
	}
	w := 400
	if bold {
		w = 700
	}
	return Face{File: ff, Family: family, Sub: sub, Weight: w, Italic: italic}
}

// kind is the kind of face a family's name says it is: monospaced,
// serif, else sans serif.
func (f fontSpec) kind() string {
	n := strings.ToLower(f.Family)
	if k, ok := genericFamilies[n]; ok {
		return k
	}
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
		return kindMono
	case has("sans", "arial", "helvet", "verdana", "tahoma", "calibri", "segoe", "gothic"):
		return kindSans
	case has("times", "roman", "serif", "georgia", "garamond", "cambria", "palatino", "century", "bookman", "minion",
		"thorndale", "song", "ming", "mincho"):
		return kindSerif
	}
	return kindSans
}

type namedKey struct {
	family string
	weight int
	italic bool
}

var namedFaces sync.Map // namedKey → *pdfw.FontFile

// face is the face the text prints in: the one found for it (File),
// else, for a metafile's face by its name, the computer's face of that
// family (or its stand-in), else a face of its kind (kindFace).
func (f fontSpec) face() *pdfw.FontFile {
	if f.File != nil {
		return f.File
	}
	k := namedKey{strings.ToLower(f.Family), f.Weight, f.Italic}
	if ff, ok := namedFaces.Load(k); ok {
		file, _ := ff.(*pdfw.FontFile)
		return file
	}
	var file *pdfw.FontFile
	if fc, ok := SystemFonts(f.Family, f.Weight, f.Italic); ok && fc.File != nil && f.Family != "" {
		file = fc.File
	} else {
		file = kindFace(f.kind(), f.Weight, f.Italic).File
	}
	namedFaces.Store(k, file)
	return file
}

// FaceKind is the kind of face a font is, by its shapes: "monospace"
// when its i and m are as wide, else "sans-serif" when its I or its l is
// a bare bar, else "serif"; "" when it has neither letter (a script's
// font, a symbol font) or cannot be read.
func FaceKind(data []byte, index int) string {
	c, err := sfnt.ParseCollection(data)
	if err != nil {
		return ""
	}
	if index < 0 || index >= c.NumFonts() {
		index = 0
	}
	f, err := c.Font(index)
	if err != nil {
		return ""
	}
	var buf sfnt.Buffer
	upem := fixed.I(int(f.UnitsPerEm()))
	gi := func(r rune) sfnt.GlyphIndex {
		g, err := f.GlyphIndex(&buf, r)
		if err != nil {
			return 0
		}
		return g
	}
	if i, m := gi('i'), gi('m'); i != 0 && m != 0 {
		ai, err1 := f.GlyphAdvance(&buf, i, upem, 0)
		am, err2 := f.GlyphAdvance(&buf, m, upem, 0)
		if err1 == nil && err2 == nil && ai == am {
			return kindMono
		}
	}
	// a sans serif's I or l is a bare bar, filling its hull (a few
	// sans serifs give one of them feet, Noto Sans its I, or a tail);
	// a serif's has its feet, a flared one its curves
	read := false
	for _, r := range []rune{'I', 'l'} {
		g := gi(r)
		if g == 0 {
			continue
		}
		segs, err := f.LoadGlyph(&buf, g, upem, nil)
		if err != nil || len(segs) == 0 {
			continue
		}
		read = true
		if barLike(segs) {
			return kindSans
		}
	}
	if !read {
		return ""
	}
	return kindSerif
}

// barLike: an outline's area is most of its convex hull's (a bar, upright
// or slanted, is its own hull; curves taken by their points).
func barLike(segs sfnt.Segments) bool {
	type pt struct{ x, y float64 }
	var pts []pt
	area := 0.0
	var contour []pt
	shoelace := func(ps []pt) float64 {
		a := 0.0
		for i, p := range ps {
			q := ps[(i+1)%len(ps)]
			a += p.x*q.y - q.x*p.y
		}
		return a / 2
	}
	closeContour := func() {
		if len(contour) > 2 {
			area += math.Abs(shoelace(contour))
		}
		contour = contour[:0]
	}
	for _, s := range segs {
		n := map[sfnt.SegmentOp]int{sfnt.SegmentOpMoveTo: 1, sfnt.SegmentOpLineTo: 1, sfnt.SegmentOpQuadTo: 2,
			sfnt.SegmentOpCubeTo: 3}[s.Op]
		if s.Op == sfnt.SegmentOpMoveTo {
			closeContour()
		}
		for _, a := range s.Args[:n] {
			p := pt{float64(a.X), float64(a.Y)}
			contour = append(contour, p)
			pts = append(pts, p)
		}
	}
	closeContour()
	// the hull (Andrew's monotone chain)
	sort.Slice(pts, func(i, j int) bool { return pts[i].x < pts[j].x || pts[i].x == pts[j].x && pts[i].y < pts[j].y })
	cross := func(o, a, b pt) float64 { return (a.x-o.x)*(b.y-o.y) - (a.y-o.y)*(b.x-o.x) }
	var hull []pt
	for pass := 0; pass < 2; pass++ {
		start := len(hull)
		for _, p := range pts {
			for len(hull) >= start+2 && cross(hull[len(hull)-2], hull[len(hull)-1], p) <= 0 {
				hull = hull[:len(hull)-1]
			}
			hull = append(hull, p)
		}
		hull = hull[:len(hull)-1]
		slices.Reverse(pts)
	}
	if len(hull) < 3 {
		return false
	}
	box := math.Abs(shoelace(hull))
	return box > 0 && area/box > 0.9
}

// FaceFamily is a font's family name ("" if it cannot be read).
func FaceFamily(data []byte, index int) string {
	c, err := sfnt.ParseCollection(data)
	if err != nil {
		return ""
	}
	if index < 0 || index >= c.NumFonts() {
		index = 0
	}
	f, err := c.Font(index)
	if err != nil {
		return ""
	}
	var buf sfnt.Buffer
	for _, id := range []sfnt.NameID{sfnt.NameIDTypographicFamily, sfnt.NameIDFamily} {
		if n, err := f.Name(&buf, id); err == nil && n != "" {
			return n
		}
	}
	return ""
}
