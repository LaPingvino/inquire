package spec

import (
	"fmt"
	"image"
	"sort"
	"strings"

	"github.com/LaPingvino/inquire/canvas"
	"github.com/LaPingvino/inquire/houses"
	"github.com/LaPingvino/inquire/press"
)

// Print and colour assertions: what a press file must be, measured
// on the pages as laid out (the Drawing's proof fields, canvas).
// max-ink, black-text, images-cmyk and max-gamut scope with the
// spec's `in` section, as words and the fills do.

// pressOutcomes are the colour assertions a spec asks.
func pressOutcomes(d Doc, ix *index, s Spec) []Outcome {
	s = housePreset(s)
	if s.ColorSpace == "" && s.MaxInk == nil && !s.BlackText && s.OutputIntent == nil && s.MaxGamut == nil && !s.ImagesCMYK {
		return nil
	}
	scope, scoped, err := pressScope(d, ix, s)
	if err != nil {
		return []Outcome{{Name: "in " + s.In, OK: false, Detail: err.Error()}}
	}
	var out []Outcome
	if s.ColorSpace != "" {
		out = append(out, colorSpaceOutcome(d, s))
	}
	if s.MaxInk != nil {
		out = append(out, maxInkOutcome(d, s, scope, scoped))
	}
	if s.BlackText {
		out = append(out, blackTextOutcome(d, s, scope, scoped))
	}
	if s.OutputIntent != nil {
		out = append(out, outputIntentOutcome(d, s))
	}
	if s.ImagesCMYK {
		out = append(out, imagesCMYKOutcome(d, s, scope, scoped))
	}
	if s.MaxGamut != nil {
		out = append(out, maxGamutOutcome(d, s, scope, scoped))
	}
	return out
}

// housePreset fills the colour assertions a house's requirements
// imply (package houses), each only where the spec does not give
// the key itself: a CMYK house asks CMYK, its press condition, an
// output intent, CMYK pictures, black text on K alone and its ink
// limit; an RGB house asks its ink limit and black text only.
func housePreset(s Spec) Spec {
	h, ok := houses.Of(s.House)
	if !ok {
		return s
	}
	if h.Colour == "cmyk" {
		if s.ColorSpace == "" {
			s.ColorSpace = h.PressProfile
			if s.ColorSpace == "" {
				s.ColorSpace = "cmyk"
			}
		}
		if s.OutputIntent == nil && h.PressProfile != "" {
			s.OutputIntent = h.PressProfile
		}
		s.ImagesCMYK = true
		if s.MaxGamut == nil {
			zero := 0.0
			s.MaxGamut = &zero
		}
	}
	s.BlackText = true
	if s.MaxInk == nil && h.InkLimit > 0 {
		limit := h.InkLimit
		s.MaxInk = &limit
	}
	return s
}

// pressScope is the text pages the spec's `in` section occupies.
func pressScope(d Doc, ix *index, s Spec) (map[int]bool, bool, error) {
	if s.In == "" {
		return nil, false, nil
	}
	es, _, err := scopeOf(ix, s.In)
	if err != nil {
		return nil, false, err
	}
	pages := map[int]bool{}
	for _, e := range es {
		for _, p := range ix.pages[e.b] {
			pages[p] = true
		}
	}
	return pages, true, nil
}

// textPage is a PDF page number as the text counts it (a title page
// before the text's is page 0 or less).
func textPage(d Doc, pdfPage int) int {
	return pdfPage - (len(d.Res.Drawing.Pages) - pageCount(d.Res))
}

func inScope(scope map[int]bool, scoped bool, page int) bool {
	return !scoped || scope[page]
}

func scopedName(name string, s Spec, scoped bool) string {
	if scoped {
		return name + " in " + s.In
	}
	return name
}

// colorSpaceOutcome: the output colour space is as asked — "cmyk":
// no RGB ink painted and no RGB picture; "fogra39"/"fogra47":
// painted for that press condition; "rgb": not separated for a press.
func colorSpaceOutcome(d Doc, s Spec) Outcome {
	dr := d.Res.Drawing
	o := Outcome{Name: "colour space " + s.ColorSpace, OK: true}
	switch s.ColorSpace {
	case "rgb":
		if dr.Press != "" {
			o.OK, o.Detail = false, "painted for "+dr.Press
		}
	case "fogra39", "fogra47":
		if dr.Press != s.ColorSpace {
			o.OK = false
			o.Detail = "painted for " + cmpOr(dr.Press, "no press condition") +
				" ([layout.page] color-space = \"" + s.ColorSpace + "\" separates for it)"
		}
	case "cmyk":
		var bad []string
		if dr.RGB {
			bad = append(bad, "RGB ink painted")
		}
		for _, name := range rgbPictures(d) {
			bad = append(bad, "picture "+name+" is RGB")
		}
		if len(bad) > 0 {
			o.OK, o.Detail = false, strings.Join(bad, "; ")
		}
	}
	return o
}

// rgbPictures are the RGB pictures drawn, named as the document
// names them.
func rgbPictures(d Doc) []string {
	seen := map[string]bool{}
	var out []string
	for _, pg := range d.Res.Drawing.Pages {
		for _, m := range pg.Marks {
			im, ok := m.(canvas.Image)
			if !ok || strings.HasPrefix(im.Name, "vector#") || seen[im.Name] {
				continue
			}
			seen[im.Name] = true
			if src := d.Res.Drawing.Images[im.Name]; src != nil && rgbPictureImage(src) {
				out = append(out, cmpOr(d.Res.Drawing.Sources[im.Name], im.Name))
			}
		}
	}
	sort.Strings(out)
	return out
}

// rgbPictureImage reports whether a picture's pixels are RGB (not
// CMYK, not grey).
func rgbPictureImage(img image.Image) bool {
	switch img.(type) {
	case *image.CMYK, *image.Gray, *image.Gray16:
		return false
	}
	return true
}

// maxInkOutcome: no page lays down more than the asked total ink.
func maxInkOutcome(d Doc, s Spec, scope map[int]bool, scoped bool) Outcome {
	o := Outcome{Name: scopedName(fmt.Sprintf("total ink at most %.0f%%", *s.MaxInk), s, scoped), OK: true}
	worst, worstPage := 0.0, 0
	for pdfPage, ink := range d.Res.Drawing.PageInk {
		page := textPage(d, pdfPage)
		if !inScope(scope, scoped, page) {
			continue
		}
		if ink*100 > worst {
			worst, worstPage = ink*100, page
		}
	}
	if worst == 0 {
		o.Detail = "no CMYK ink measured"
		return o
	}
	o.Detail = fmt.Sprintf("most %.0f%% on page %d", worst, worstPage)
	if worst > *s.MaxInk+0.5 {
		o.OK, o.Page = false, worstPage
	}
	return o
}

// blackTextOutcome: no text in a rich black; black text is K100
// (or a grey on K alone).
func blackTextOutcome(d Doc, s Spec, scope map[int]bool, scoped bool) Outcome {
	o := Outcome{Name: scopedName("black text on K alone", s, scoped), OK: true}
	var pages []int
	for pdfPage := range d.Res.Drawing.RichBlack {
		if page := textPage(d, pdfPage); inScope(scope, scoped, page) {
			pages = append(pages, page)
		}
	}
	sort.Ints(pages)
	if len(pages) > 0 {
		o.OK, o.Page = false, pages[0]
		o.Detail = "rich-black text on " + pageList(pages)
	}
	return o
}

// outputIntentOutcome: the PDF carries an output intent, the named
// condition's when a name is given. (An intent embedded is not a
// PDF/X claim; the outcome says what is there.)
func outputIntentOutcome(d Doc, s Spec) Outcome {
	want, _ := s.OutputIntent.(string)
	name := "output intent present"
	if want != "" {
		name = "output intent " + want
	}
	o := Outcome{Name: name, OK: true}
	dr := d.Res.Drawing
	switch {
	case !dr.OutputIntent:
		o.OK, o.Detail = false, "no output intent ([layout.page] color-space = \"fogra39\" embeds one)"
	case want != "" && dr.Press != want:
		o.OK, o.Detail = false, "the intent is "+cmpOr(dr.Press, "another condition's")
	default:
		o.Detail = dr.Press + " intent embedded (not a PDF/X claim)"
	}
	return o
}

// imagesCMYKOutcome: every picture drawn is CMYK or grey.
func imagesCMYKOutcome(d Doc, s Spec, scope map[int]bool, scoped bool) Outcome {
	o := Outcome{Name: scopedName("pictures CMYK", s, scoped), OK: true}
	var bad []string
	for _, name := range picturePages(d, scope, scoped) {
		bad = append(bad, name)
	}
	if len(bad) > 0 {
		o.OK, o.Detail = false, "RGB: "+strings.Join(bad, ", ")
	}
	return o
}

// maxGamutOutcome: no picture has more than the asked share of its
// colours outside the press gamut. The profile is the document's
// press condition, else fogra39 (said in the detail).
func maxGamutOutcome(d Doc, s Spec, scope map[int]bool, scoped bool) Outcome {
	o := Outcome{Name: scopedName(fmt.Sprintf("out of gamut at most %.0f%%", *s.MaxGamut), s, scoped), OK: true}
	prof, ok := press.Of(d.Res.Drawing.Press)
	note := ""
	if !ok {
		prof, note = press.FOGRA39, " (estimated for fogra39; the document names no press condition)"
	}
	worst, worstName := 0.0, ""
	for _, name := range drawnPictures(d, scope, scoped) {
		st, converted := d.Res.Drawing.ImageProof[name]
		if !converted {
			src := d.Res.Drawing.Images[name]
			if src == nil || !rgbPictureImage(src) {
				continue
			}
			st = prof.ProofOf(src, press.Perceptual)
		}
		if st.OutOfGamut*100 > worst {
			worst, worstName = st.OutOfGamut*100, cmpOr(d.Res.Drawing.Sources[name], name)
		}
	}
	if worstName == "" {
		o.Detail = "no pictures measured" + note
		return o
	}
	o.Detail = fmt.Sprintf("most %.0f%% (%s)%s", worst, worstName, note)
	if worst > *s.MaxGamut+0.5 {
		o.OK = false
	}
	return o
}

// drawnPictures are the picture names drawn on the scoped pages.
func drawnPictures(d Doc, scope map[int]bool, scoped bool) []string {
	seen := map[string]bool{}
	var out []string
	for i, pg := range d.Res.Drawing.Pages {
		if !inScope(scope, scoped, textPage(d, i+1)) {
			continue
		}
		for _, m := range pg.Marks {
			if im, ok := m.(canvas.Image); ok && !strings.HasPrefix(im.Name, "vector#") && !seen[im.Name] {
				seen[im.Name] = true
				out = append(out, im.Name)
			}
		}
	}
	sort.Strings(out)
	return out
}

// picturePages are the RGB pictures drawn on the scoped pages, named
// as the document names them.
func picturePages(d Doc, scope map[int]bool, scoped bool) []string {
	var out []string
	for _, name := range drawnPictures(d, scope, scoped) {
		if src := d.Res.Drawing.Images[name]; src != nil && rgbPictureImage(src) {
			out = append(out, cmpOr(d.Res.Drawing.Sources[name], name))
		}
	}
	sort.Strings(out)
	return out
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
