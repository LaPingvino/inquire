// Package printcheck is check's print profiles (docs/CHECKS.md): what a
// printer or KDP turns a file down for, measured on the pages as laid
// out: pictures' resolution at their placed size, ink outside the safe
// margin or stopping short in the bleed, frames past the trim, KDP's
// gutter for the page count.
package printcheck

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/canvas"
	"github.com/LaPingvino/inquire/check"
	"github.com/LaPingvino/inquire/houses"
	"github.com/LaPingvino/inquire/press"
	"github.com/LaPingvino/inquire/render"
)

// inch is an inch in points.
const inch = 72.0

// slack is how far past a line a mark may go before it counts (half a
// point: a rounding, an antialiased edge).
const slack = 0.5

// geometry is a profile's lines on a page, in points from its top left.
type geometry struct {
	bleed, safe float64
	dpi         int
	// inside, under kdp, is KDP's least gutter for the page count: the
	// binding's side (a recto's left, a verso's right) keeps ink that far
	// in (0: the safe margin there too)
	inside float64
}

func geometryOf(s check.Settings) geometry {
	g := geometry{bleed: s.Bleed.Pt(), safe: s.Safe.Pt(), dpi: s.DPI}
	if g.dpi <= 0 {
		g.dpi = 300
	}
	if g.safe <= 0 {
		g.safe = 0.125 * inch
		if h, ok := check.House(s); ok { // the house's safe margin (registry)
			g.safe = h.SafeMargin * inch
			if s.Profile == "kdp" && g.bleed > 0 { // KDP's, with bleed
				g.safe = 0.375 * inch
			}
		}
	}
	return g
}

// rect is a rectangle: its left, top, right and bottom edges.
type rect struct{ x0, y0, x1, y1 float64 }

func (r rect) inset(d float64) rect { return rect{r.x0 + d, r.y0 + d, r.x1 - d, r.y1 - d} }

// Run is the profile's checks of a document laid out as res.
func Run(b *bundle.Bundle, res *render.Result, s check.Settings) []check.Problem {
	if !check.PrintProfile(s) || res == nil {
		return nil
	}
	g := geometryOf(s)
	house, isHouse := check.House(s)
	if isHouse && len(res.Drawing.Pages) > 1 {
		if inside, ok := house.GutterFor(len(res.Drawing.Pages)); ok {
			g.inside = inside * inch
		}
	}
	var ps []check.Problem
	ps = append(ps, resolution(res.Drawing, g)...)
	ps = append(ps, ink(res.Drawing, g)...)
	ps = append(ps, pastTrim(res, g)...)
	ps = append(ps, unembedded(res.Drawing)...)
	if isHouse {
		ps = append(ps, gutter(b, house, len(res.Drawing.Pages))...)
		ps = append(ps, customTrim(res.Drawing, house, g)...)
	}
	if !isHouse || house.Colour == "cmyk" { // (KDP and Lulu take RGB and convert it themselves)
		if s.Profile != "kdp" {
			ps = append(ps, rgbColors(b, res.Drawing)...)
		}
	}
	if prof, ok := press.Of(check.PressProfile(s)); ok {
		limit := prof.InkLimit
		if isHouse && house.InkLimit > 0 {
			limit = house.InkLimit / 100
		}
		ps = append(ps, pressProof(b, res.Drawing, prof, limit, true)...)
	} else if isHouse && house.InkLimit > 0 {
		// a house that converts RGB itself (Lulu): its ink limit and
		// rich black still proof, its gamut is its converter's
		ps = append(ps, pressProof(b, res.Drawing, press.FOGRA39, house.InkLimit/100, false)...)
	}
	return ps
}

// resolution: each picture under the resolution at its placed size,
// once, at its lowest.
func resolution(d canvas.Drawing, g geometry) []check.Problem {
	type low struct {
		ppi  float64
		page int
	}
	lows := map[string]low{}
	for i, pg := range d.Pages {
		for _, m := range pg.Marks {
			im, ok := m.(canvas.Image)
			if !ok || strings.HasPrefix(im.Name, "vector#") || im.W <= 0 || im.H <= 0 {
				continue // a vector picture's stand-in has no resolution of its own
			}
			src := d.Images[im.Name]
			if src == nil {
				continue
			}
			px := src.Bounds()
			ppi := math.Min(float64(px.Dx())/(im.W/inch), float64(px.Dy())/(im.H/inch))
			if ppi >= float64(g.dpi) {
				continue
			}
			name := cmpOr(d.Sources[im.Name], im.Name)
			if l, ok := lows[name]; !ok || ppi < l.ppi {
				lows[name] = low{ppi, i + 1}
			}
		}
	}
	var ps []check.Problem
	for _, name := range sortedKeys(lows) {
		l := lows[name]
		ps = append(ps, check.Problem{Severity: check.Warning, Code: check.CodeLowResolution, Address: name,
			Message: fmt.Sprintf("picture %s prints at %.0f dpi on page %d, under %d: it will look soft or blocky "+
				"(a larger file, or the picture smaller)", name, l.ppi, l.page, g.dpi)})
	}
	return ps
}

// sides are a page's edges by name, for messages.
var sides = []string{"top", "right", "bottom", "left"}

// over is a side of the page crossed: on which pages, how far at most.
type over struct {
	pages []int
	depth float64
}

// overs are the sides crossed, by side.
type overs map[string]*over

func (m overs) note(side string, page int, depth float64) {
	o := m[side]
	if o == nil {
		o = &over{}
		m[side] = o
	}
	if len(o.pages) == 0 || o.pages[len(o.pages)-1] != page {
		o.pages = append(o.pages, page)
	}
	o.depth = math.Max(o.depth, depth)
}

// ink measures each page's ink against the trim (the page less its
// bleed) and the safe margin inside it. Art reaching the trim (a
// full-bleed background, a picture) must run on to the page's edge
// through a bleed: else in_bleed. The rest of the ink, drawn as it
// prints (glyphs with their bearings, strokes with their width), must
// stay inside the safe margin: else outside_safe_margin, said per side
// with the pages and how far.
func ink(d canvas.Drawing, g geometry) []check.Problem {
	bleedShort, unsafe, binding := overs{}, overs{}, overs{}
	r := canvas.NewRasterizer(&d)
	for i, pg := range d.Pages {
		page := rect{0, 0, pg.Width, pg.Height}
		trim := page.inset(g.bleed)
		rest := bleedArt(canvas.Unturned(pg.Marks), page, trim, g, func(side string, short float64) { bleedShort.note(side, i+1, short) })
		if len(rest) == 0 {
			continue
		}
		cp := pg
		cp.Marks = rest
		ext, ok := inkExtent(r, cp)
		if !ok {
			continue
		}
		safe := trim.inset(g.safe)
		inside := -1 // the binding's side, under kdp: a recto's left (3), a verso's right (1)
		if g.inside > 0 {
			inside = 3
			if (i+1)%2 == 0 {
				inside = 1
			}
		}
		depths := [4]float64{safe.y0 - ext.y0, ext.x1 - safe.x1, ext.y1 - safe.y1, safe.x0 - ext.x0}
		for k, dp := range depths {
			if k == inside {
				dp += g.inside - g.safe // the gutter's line, not the safe margin's
				if dp > slack {
					binding.note("inside", i+1, dp)
				}
				continue
			}
			if dp > slack {
				unsafe.note(sides[k], i+1, dp)
			}
		}
	}
	var ps []check.Problem
	for _, side := range sides {
		if o := bleedShort[side]; o != nil {
			msg := fmt.Sprintf("art runs past the trim at the %s on %s but stops %.1fpt short of the page's edge: a cut "+
				"may leave a white hairline (run it on through the bleed, %s)", side, pageList(o.pages), o.depth, bleedOf(g))
			if g.bleed == 0 {
				msg = fmt.Sprintf("art runs to the page's edge at the %s on %s with no bleed: a cut may leave a white "+
					"hairline (make the page larger by the bleed, 0.125in a side, and say it: [check] bleed)", side, pageList(o.pages))
			}
			ps = append(ps, check.Problem{Severity: check.Warning, Code: check.CodeInBleed, Message: msg})
		}
	}
	if o := binding["inside"]; o != nil {
		ps = append(ps, check.Problem{Severity: check.Warning, Code: check.CodeGutter,
			Message: fmt.Sprintf("ink comes within KDP's least gutter (%s from the binding's edge for %d pages) on %s, "+
				"by up to %.1fpt: KDP turns the file down (\"insufficient gutter\")", length(g.inside), len(d.Pages),
				pageList(o.pages), o.depth)})
	}
	for _, side := range sides {
		if o := unsafe[side]; o != nil {
			ps = append(ps, check.Problem{Severity: check.Warning, Code: check.CodeOutsideSafe,
				Message: fmt.Sprintf("ink crosses the safe margin (%s inside the trim) at the %s on %s, by up to %.1fpt: "+
					"a cut may take it", length(g.safe), side, pageList(o.pages), o.depth)})
		}
	}
	return ps
}

// bleedArt sorts a page's marks: art reaching the trim, each side it
// reaches told how short of the page's edge it stops (short) when it
// does not run on through the bleed; the rest returned.
func bleedArt(marks []canvas.Mark, page, trim rect, g geometry, short func(side string, by float64)) []canvas.Mark {
	var rest []canvas.Mark
	for _, m := range marks {
		art, ok := artRect(m)
		reach := [4]bool{art.y0 <= trim.y0+slack, art.x1 >= trim.x1-slack, art.y1 >= trim.y1-slack, art.x0 <= trim.x0+slack}
		if !ok || reach == [4]bool{} {
			rest = append(rest, m)
			continue
		}
		gap := [4]float64{art.y0 - page.y0, page.x1 - art.x1, page.y1 - art.y1, art.x0 - page.x0}
		for k := range 4 {
			if reach[k] && (g.bleed == 0 || gap[k] > slack) {
				short(sides[k], gap[k])
			}
		}
	}
	return rest
}

// inkExtent is the rectangle a page's ink covers as drawn (at two
// pixels a point); ok false when it has none.
func inkExtent(r *canvas.Rasterizer, pg canvas.DrawnPage) (rect, bool) {
	const scale = 2
	img := r.Paint(pg, scale)
	b := img.Bounds()
	minX, minY, maxX, maxY := b.Dx(), b.Dy(), -1, -1
	for y := 0; y < b.Dy(); y++ {
		row := img.Pix[y*img.Stride:]
		for x := 0; x < b.Dx(); x++ {
			if p := row[x*4:]; p[0] > 245 && p[1] > 245 && p[2] > 245 {
				continue // white: no ink
			}
			minX, minY, maxX, maxY = min(minX, x), min(minY, y), max(maxX, x), max(maxY, y)
		}
	}
	if maxX < 0 {
		return rect{}, false
	}
	return rect{float64(minX) / scale, float64(minY) / scale, float64(maxX+1) / scale, float64(maxY+1) / scale}, true
}

// artRect is the rectangle a filled box or a picture covers (a
// background, full-bleed art); ok false for other marks.
func artRect(m canvas.Mark) (rect, bool) {
	switch m := m.(type) {
	case canvas.Box:
		if m.Fill {
			return rect{m.X, m.Y, m.X + m.W, m.Y + m.H}, true
		}
	case canvas.Image:
		return rect{m.X, m.Y, m.X + m.W, m.Y + m.H}, true
	}
	return rect{}, false
}

// pastTrim: a frame (a block with an id, as drawn) running past the
// page's edge, the bleed's: what is there is cut off.
func pastTrim(res *render.Result, g geometry) []check.Problem {
	if len(res.Drawing.Pages) == 0 {
		return nil
	}
	first := len(res.Drawing.Pages) - len(res.Pages) // a title page before the text's
	var ps []check.Problem
	seen := map[string]bool{}
	for _, bx := range res.Boxes {
		i := bx.Page - 1 + max(first, 0)
		if i < 0 || i >= len(res.Drawing.Pages) || seen[bx.ID] {
			continue
		}
		pg := res.Drawing.Pages[i]
		by := math.Max(math.Max(-bx.X, -bx.Y), math.Max(bx.X+bx.W-pg.Width, bx.Y+bx.H-pg.Height))
		if by > slack {
			seen[bx.ID] = true
			ps = append(ps, check.Problem{Severity: check.Warning, Code: check.CodePastTrim, Address: "#" + bx.ID,
				Message: fmt.Sprintf("#%s runs %.1fpt past the page's edge on page %d (the trim%s): what is there is cut off",
					bx.ID, by, bx.Page, map[bool]string{true: " and its bleed"}[g.bleed > 0])})
		}
	}
	return ps
}

// customTrim: a trim the house prints as a custom size, with the
// distribution trade-off the registry records for it (KDP: Amazon
// only, no Expanded Distribution). A size the house does not list
// at all, where it takes custom sizes, is the same trade-off.
func customTrim(d canvas.Drawing, house houses.House, g geometry) []check.Problem {
	if len(d.Pages) == 0 {
		return nil
	}
	var custom *houses.Trim
	for i := range house.Trims {
		if house.Trims[i].Custom {
			custom = &house.Trims[i]
		}
	}
	if custom == nil {
		return nil
	}
	pg := d.Pages[0]
	w := (pg.Width - g.bleed) / inch
	h := (pg.Height - 2*g.bleed) / inch
	tr, ok := house.TrimOf(w, h)
	if ok && !tr.Custom {
		return nil
	}
	note := custom.Distribution
	if ok {
		note = tr.Distribution
	}
	return []check.Problem{{Severity: check.Warning, Code: check.CodeCustomTrim,
		Message: fmt.Sprintf("the trim %.2f×%.2fin is a custom size for %s: %s; a standard trim keeps the wider distribution",
			w, h, house.Label, note)}}
}

// gutter: the inside margin against the house's least (or
// recommended) gutter for the page count, from the registry.
func gutter(b *bundle.Bundle, house houses.House, pages int) []check.Problem {
	if pages < 2 { // a cover (one page, or a spread): no binding
		return nil
	}
	insideIn, ok := house.GutterFor(pages)
	if !ok {
		return nil
	}
	inside, how := render.InsideMargin(b)
	need := insideIn * inch
	if inside+0.01 >= need {
		return nil
	}
	return []check.Problem{{Severity: check.Warning, Code: check.CodeGutter,
		Message: fmt.Sprintf("the inside margin is %s (%s), under %s's least gutter of %s for %d pages; "+
			"set layout.toml's [page] margins, or mirror-margins and gutter",
			length(inside), how, house.Label, length(need), pages)}}
}

// length is a length in inches and points: "0.25in (18pt)".
func length(pt float64) string {
	return strconv.FormatFloat(pt/inch, 'f', -1, 64) + "in (" + strconv.FormatFloat(math.Round(pt*10)/10, 'f', -1, 64) + "pt)"
}

func bleedOf(g geometry) string { return length(g.bleed) + " a side" }

// pageList is pages as "page 3", "pages 1–4, 7".
func pageList(ps []int) string {
	sort.Ints(ps)
	var parts []string
	for i := 0; i < len(ps); {
		j := i
		for j+1 < len(ps) && ps[j+1] == ps[j]+1 {
			j++
		}
		if j > i {
			parts = append(parts, strconv.Itoa(ps[i])+"–"+strconv.Itoa(ps[j]))
		} else {
			parts = append(parts, strconv.Itoa(ps[i]))
		}
		i = j + 1
	}
	if len(ps) == 1 {
		return "page " + parts[0]
	}
	return "pages " + strings.Join(parts, ", ")
}

func sortedKeys[V any](m map[string]V) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// unembedded is a font the PDF uses without embedding it: a press, KDP
// among them, turns such a PDF down. InQuire embeds every font it
// prints in; one is a bug, or a writer of its own asking canvas for a
// standard font by name.
func unembedded(d canvas.Drawing) []check.Problem {
	if len(d.Unembedded) == 0 {
		return nil
	}
	return []check.Problem{{Severity: check.Error, Code: check.CodeFontNotEmbedded,
		Message: fmt.Sprintf("the PDF uses %s without embedding it: a press, KDP among them, turns it down",
			strings.Join(d.Unembedded, ", "))}}
}
