// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package typeset

import (
	"cmp"
	"fmt"
	"strconv"

	"github.com/LaPingvino/inquire/canvas"
	courier "github.com/LaPingvino/inquire/font"
	"github.com/LaPingvino/inquire/metafile"
	"github.com/LaPingvino/inquire/pdfw"
	"github.com/LaPingvino/inquire/pdfw/sysfont"
)

// FaceFound is a face PDFFonts.Face found: its file, the family and
// style it is ("Lato", "Light Italic"), its weight and slant, and
// whether it is the metric-compatible stand-in of the family asked.
// Problem, when the computer has the family but its face cannot be read
// (ok false), says why.
type FaceFound struct {
	Data    []byte
	Family  string
	Sub     string
	Weight  int
	Italic  bool
	StandIn bool
	Problem string
}

// boldOf is the weight bold text takes over a family's weight w.
func boldOf(w int) int {
	if w < 600 {
		return 700
	}
	return 900
}

// faceNote is what a face's slot prints otherwise than asked, said when
// text is first drawn in it.
type faceNote struct{ code, msg string }

// weightedFace is the PDF face of a family at a weight (PDFFonts.Face):
// its regular slot the face nearest the weight, its bold one the face
// nearest boldOf it, each italic too; "" when the computer has none of
// it (or it is the text's own face). A face that is not the one asked
// (another weight or slant, a stand-in, another family) is said.
func (p *pdfWriter) weightedFace(name string, weight int) string {
	key := name + "|" + strconv.Itoa(weight)
	if f, ok := p.famFace[key]; ok {
		return f
	}
	if p.famFace == nil {
		p.famFace, p.famData = map[string]string{}, map[string]map[string][]byte{}
	}
	_, named, namedItalic := sysfont.SplitStyle(name)
	asked := weight
	if asked == 0 {
		asked = named
	}
	if asked == 0 {
		asked = 400
	}
	reg, ok := p.f.Face(name, asked, namedItalic)
	if ok && reg.Data != nil && canvas.ShaperOf(reg.Data) == nil {
		ok, reg.Problem = false, "its font file cannot be shaped"
	}
	if !ok {
		p.famFace[key] = ""
		if reg.Problem != "" {
			p.doc.warn("font_substituted", fmt.Sprintf("font %q is on this computer but cannot be printed (%s): its text "+
				"prints in the document's own face (Noto Sans unless the PDF's fonts are set)", name, reg.Problem))
		} else {
			p.doc.warn("font_substituted", fmt.Sprintf("font %q is not on this computer: its text prints in the document's "+
				"own face (Noto Sans unless the PDF's fonts are set)", name))
		}
		return ""
	}
	if reg.Data == nil { // the text's own face
		p.famFace[key] = ""
		return ""
	}
	if reg.StandIn {
		p.doc.warn("font_stand_in", fmt.Sprintf("font %q is not on this computer: it prints in %s, drawn to its widths",
			name, reg.Family))
	}
	face := "fam" + strconv.Itoa(len(p.famData)+1)
	p.famFace[key] = face
	data := p.slots(face, name, reg, weight, named, asked, namedItalic)
	p.famData[face] = data
	for st, d := range data {
		canvas.AddFont(p.d, face, st, d)
	}
	p.has[face] = glyphs(data[""])
	return face
}

// slots are a family's four PDF faces (regular, bold, italic, bold
// italic) from its face nearest the weight asked, each said when it is
// not the one asked (faceNotes).
func (p *pdfWriter) slots(face, name string, reg FaceFound, weight, named, asked int, namedItalic bool) map[string][]byte {
	data := map[string][]byte{}
	for _, sl := range []struct {
		style  string
		weight int
		italic bool
	}{{"", asked, namedItalic}, {"B", boldOf(asked), namedItalic}, {"I", asked, true}, {"BI", boldOf(asked), true}} {
		got := reg
		if sl.style != "" {
			var ok bool
			if got, ok = p.f.Face(name, sl.weight, sl.italic); !ok || got.Data == nil || canvas.ShaperOf(got.Data) == nil {
				got = reg // as before: bold as the regular face when there is none
			}
		}
		data[sl.style] = got.Data
		gotWeight := got.Weight
		if weight == 0 && named > 0 { // asked by the face's name ("Lato Hairline"): its style's name is what counts
			if _, w, _ := sysfont.SplitStyle("x " + got.Sub); w > 0 {
				gotWeight = w
				if w == named {
					gotWeight = asked
				}
			}
		}
		if gotWeight != sl.weight || got.Italic != sl.italic {
			if p.faceNotes == nil {
				p.faceNotes = map[string]faceNote{}
			}
			p.faceNotes[face+sl.style] = faceNote{"font_face", fmt.Sprintf("%s at %s is not on this computer: prints in %s %s (%s)",
				familyOf(name, reg), weightName(sl.weight, sl.italic), got.Family, got.Sub, weightName(got.Weight, got.Italic))}
		}
	}
	return data
}

// familyOf is the family a name asks for ("Lato" of "Lato Light").
func familyOf(name string, reg FaceFound) string {
	base, _, _ := sysfont.SplitStyle(name)
	if reg.StandIn || base == "" {
		return name
	}
	return base
}

// weightName is a weight and slant in words: "weight 300 italic".
func weightName(w int, italic bool) string {
	s := "weight " + strconv.Itoa(w)
	if italic {
		s += " italic"
	}
	return s
}

// faceUsed says, the first time text is drawn in a face's slot, how it
// prints otherwise than asked.
func (p *pdfWriter) faceUsed(face, style string) {
	n, ok := p.faceNotes[face+style]
	if !ok {
		return
	}
	delete(p.faceNotes, face+style)
	p.doc.warn(n.code, n.msg)
}

// svgFonts finds an SVG's font families as the document's text finds
// them (PDFFonts.Face, else Family): the computer's faces, a family's
// stand-in, the document's own face (Data nil) by weight and slant. A
// generic family (sans-serif, serif, monospace) is the document's own
// face of that kind: its text's if the text's is of it
// (metafile.FaceKind), its code's (Courier Badi) for monospace; else
// metafile finds one of the computer's, embedded either way.
func (p *pdfWriter) svgFonts() metafile.Fonts { return p.f.SVGFonts() }

// SVGFonts finds an SVG's font families with these fonts, as the PDF
// does (pdfWriter.svgFonts): what a drawing laid out for the PDF (an
// InqWire diagram) measures its text with.
func (f PDFFonts) SVGFonts() metafile.Fonts {
	f = f.orGo()
	own := func(weight int, italic bool) []byte {
		switch {
		case weight >= 600 && italic:
			return f.BoldItalic
		case weight >= 600:
			return f.Bold
		case italic:
			return f.Italic
		}
		return f.Regular
	}
	file := func(data []byte) *pdfw.FontFile {
		if data == nil || canvas.ShaperOf(data) == nil {
			return nil
		}
		ff, err := canvas.FaceFile(data)
		if err != nil {
			return nil
		}
		return ff
	}
	textKind, textFamily := metafile.FaceKind(f.Regular, 0), metafile.FaceFamily(f.Regular, 0)
	generic := func(kind string, weight int, italic bool) (metafile.Face, bool) {
		var data []byte
		family := ""
		switch kind {
		case "monospace":
			style := map[bool]string{true: "B"}[weight >= 600] + map[bool]string{true: "I"}[italic]
			data, family = courier.GetFont(courier.CourierBadiName, style), "Courier Badi"
		case textKind:
			data, family = own(weight, italic), textFamily
		}
		ff := file(data)
		if ff == nil {
			return metafile.Face{}, false
		}
		return metafile.Face{File: ff, Family: cmp.Or(family, ff.PostScriptName), Weight: weight, Italic: italic}, true
	}
	isGeneric := func(name string) bool {
		switch name {
		case "sans-serif", "serif", "monospace":
			return true
		}
		return false
	}
	switch {
	case f.Face != nil:
		return func(name string, weight int, italic bool) (metafile.Face, bool) {
			if isGeneric(name) {
				return generic(name, weight, italic)
			}
			got, ok := f.Face(name, weight, italic)
			if !ok {
				return metafile.Face{}, false
			}
			if got.Data == nil { // the document's own face
				got = FaceFound{Data: own(weight, italic), Family: name, Weight: weight, Italic: italic}
			}
			ff := file(got.Data)
			return metafile.Face{File: ff, Family: got.Family, Sub: got.Sub, Weight: got.Weight, Italic: got.Italic,
				StandIn: got.StandIn}, ff != nil
		}
	case f.Family != nil:
		return func(name string, weight int, italic bool) (metafile.Face, bool) {
			if isGeneric(name) {
				return generic(name, weight, italic)
			}
			ff := file(f.Family(name, weight >= 600, italic))
			return metafile.Face{File: ff, Family: name, Weight: weight, Italic: italic}, ff != nil
		}
	}
	return func(name string, weight int, italic bool) (metafile.Face, bool) { // (no families: the generic ones)
		if isGeneric(name) {
			return generic(name, weight, italic)
		}
		return metafile.Face{}, false
	}
}
