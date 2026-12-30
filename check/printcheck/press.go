package printcheck

import (
	"fmt"
	"sort"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/canvas"
	"github.com/LaPingvino/inquire/check"
	"github.com/LaPingvino/inquire/press"
)

// pressProof is a fogra profile's proof checks: total ink over the
// condition's limit, pictures with out-of-gamut colours, rich-black
// text. The numbers are the parametric model's (package press):
// measured on the pages as painted where the document separated for
// the press, estimated from the RGB picture where it did not.
func pressProof(b *bundle.Bundle, d canvas.Drawing, prof press.Profile, limit float64, gamut bool) []check.Problem {
	var ps []check.Problem
	ps = append(ps, totalInk(d, prof, limit)...)
	if gamut {
		ps = append(ps, outOfGamut(b, d, prof)...)
	}
	ps = append(ps, richBlack(d)...)
	return ps
}

// totalInk: a page whose most total ink is over the limit, named
// with its coverage. A separation InQuire made is limited already;
// this finds the author's own CMYK colours and CMYK pictures.
func totalInk(d canvas.Drawing, prof press.Profile, limit float64) []check.Problem {
	var pages []int
	for page, ink := range d.PageInk {
		if ink > limit+0.005 {
			pages = append(pages, page)
		}
	}
	sort.Ints(pages)
	var ps []check.Problem
	for _, page := range pages {
		ps = append(ps, check.Problem{Severity: check.Warning, Code: check.CodeTotalInk,
			Message: fmt.Sprintf("page %d lays down %.0f%% total ink, over %s's %.0f%% limit: "+
				"it will not dry clean (less chromatic ink under the black, or a lighter colour)",
				page, d.PageInk[page]*100, prof.Label, limit*100)})
	}
	return ps
}

// outOfGamut: a picture with a share of its pixels estimated
// outside the press gamut (over 1%: a saturated accent is not a
// proof problem, a painting's sky is). Converted pictures carry
// their proof; an RGB one is estimated before conversion.
func outOfGamut(b *bundle.Bundle, d canvas.Drawing, prof press.Profile) []check.Problem {
	intent := press.Perceptual
	if b != nil && b.Layout != nil {
		if i, ok := press.IntentOf(strings.ToLower(b.Layout.Page.ColorIntent)); ok {
			intent = i
		}
	}
	pages := map[string]int{}
	for i, pg := range d.Pages {
		for _, m := range pg.Marks {
			if im, ok := m.(canvas.Image); ok && !strings.HasPrefix(im.Name, "vector#") {
				if _, seen := pages[im.Name]; !seen {
					pages[im.Name] = i + 1
				}
			}
		}
	}
	var ps []check.Problem
	for _, name := range sortedKeys(pages) {
		st, converted := d.ImageProof[name]
		if !converted {
			src := d.Images[name]
			if src == nil || !rgbImage(src) {
				continue
			}
			st = prof.ProofOf(src, intent)
		}
		if st.OutOfGamut <= 0.01 {
			continue
		}
		shown := cmpOr(d.Sources[name], name)
		when := "before separation"
		if converted {
			when = "separated for " + prof.Label
		}
		ps = append(ps, check.Problem{Severity: check.Warning, Code: check.CodeOutOfGamut, Address: shown,
			Message: fmt.Sprintf("picture %s (page %d) has %.0f%% of its colours outside %s's gamut (%s): "+
				"they print duller or shifted (the %s intent decides how; proof it)",
				shown, pages[name], st.OutOfGamut*100, prof.Label, when, intent)})
	}
	return ps
}

// richBlack: text printed in a rich black, per page, its inks named.
func richBlack(d canvas.Drawing) []check.Problem {
	var pages []int
	for page := range d.RichBlack {
		pages = append(pages, page)
	}
	sort.Ints(pages)
	var ps []check.Problem
	for _, page := range pages {
		c := d.RichBlack[page]
		ps = append(ps, check.Problem{Severity: check.Warning, Code: check.CodeRichBlack,
			Message: fmt.Sprintf("page %d prints text in a rich black (cmyk(%.0f%%, %.0f%%, %.0f%%, %.0f%%)): "+
				"small text so printed misregisters; black text wants K100 alone",
				page, c.C*100, c.M*100, c.Y*100, c.K*100)})
	}
	return ps
}
