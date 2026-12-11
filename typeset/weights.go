// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package typeset

import (
	"fmt"
	"strconv"

	"github.com/LaPingvino/inquire/canvas"
	"github.com/LaPingvino/inquire/pdfw/sysfont"
)

// FaceFound is a face PDFFonts.Face found: its file, the family and
// style it is ("Lato", "Light Italic"), its weight and slant, and
// whether it is the metric-compatible stand-in of the family asked.
type FaceFound struct {
	Data    []byte
	Family  string
	Sub     string
	Weight  int
	Italic  bool
	StandIn bool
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
	if !ok || reg.Data != nil && canvas.ShaperOf(reg.Data) == nil {
		p.famFace[key] = ""
		p.doc.warn("font_substituted", fmt.Sprintf("font %q is not on this computer: its text prints in the document's "+
			"own face (Noto Sans unless the PDF's fonts are set)", name))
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
