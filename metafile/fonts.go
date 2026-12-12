// SPDX-License-Identifier: MIT

package metafile

import (
	"cmp"
	"fmt"
	"strings"

	"github.com/LaPingvino/inquire/canvas"
	"github.com/LaPingvino/inquire/pdfw"
)

// An SVG's text prints in the faces its font-family names, found as the
// document finds a family (Fonts): the first family of the list that is
// found prints, embedded and subset as the document's own text is. A
// generic family (sans-serif, serif, monospace…) prints in a face of its
// kind, embedded too (kindFace): the document's own if it has one of
// that kind, else the computer's, else the Go fonts built in. Nothing
// prints in the PDF's standard fonts, which are not embedded (a press
// turns a PDF with them down). What prints otherwise than asked is said
// (Notes): a list none of whose families is found (and the face printing
// instead), a family's stand-in, a face of another weight or slant.

// Face is a face found for a family: its font file and which face it
// is (the family it is of, its style's name, weight and slant), and
// whether it is the metric-compatible stand-in of the family asked.
type Face struct {
	File    *pdfw.FontFile
	Family  string
	Sub     string
	Weight  int
	Italic  bool
	StandIn bool
}

// Fonts finds a family's face nearest a weight (100–900) and slant; ok
// false when there is none of the family. It is also asked for a generic
// family ("sans-serif", "serif", "monospace"): the document's own face of
// that kind, if it has one (ok false: kindFace finds one).
type Fonts func(family string, weight int, italic bool) (Face, bool)

// SystemFonts finds a family among the computer's fonts (or its
// metric-compatible stand-in), as the PDF's text does with no fonts of
// its own (canvas.SystemFace).
func SystemFonts(family string, weight int, italic bool) (Face, bool) {
	if _, generic := genericFamilies[strings.ToLower(family)]; generic {
		return Face{}, false // (a document's own face of the kind: none)
	}
	data, f, ok := canvas.SystemFace(family, weight, italic)
	if !ok {
		return Face{}, false
	}
	ff, err := canvas.FaceFile(data)
	if err != nil {
		return Face{}, false
	}
	return Face{File: ff, Family: f.Family, Sub: f.Sub, Weight: f.Weight, Italic: f.Italic, StandIn: f.StandIn}, true
}

// Note is something a picture prints otherwise than it asks: a check's
// code (font_substituted, font_stand_in, font_face) and what to say.
type Note struct {
	Code, Message string
}

// The kinds of face a generic family asks for.
const (
	kindSans  = "sans-serif"
	kindSerif = "serif"
	kindMono  = "monospace"
)

// genericFamilies are CSS's generic families, each by its kind.
var genericFamilies = map[string]string{"serif": kindSerif, "sans-serif": kindSans, "monospace": kindMono,
	"cursive": kindSerif, "fantasy": kindSans, "system-ui": kindSans, "ui-sans-serif": kindSans,
	"ui-serif": kindSerif, "ui-monospace": kindMono, "ui-rounded": kindSans, "math": kindSerif, "emoji": kindSans}

// familyList is a font-family value's families, unquoted, in order.
func familyList(v string) []string {
	var out []string
	for _, f := range strings.Split(v, ",") {
		f = strings.Trim(strings.TrimSpace(f), `"'`)
		if f = strings.TrimSpace(f); f != "" {
			out = append(out, f)
		}
	}
	return out
}

type faceKey struct {
	families string
	weight   int
	italic   bool
}

// face is the font a text's font-family list, weight and slant print
// in, what prints otherwise than asked said once (in Notes).
func (s *svgPlayer) face(families string, weight int, italic bool) fontSpec {
	k := faceKey{families, weight, italic}
	if f, ok := s.faces[k]; ok {
		return f
	}
	f := s.findFace(familyList(families), weight, italic)
	s.faces[k] = f
	return f
}

func (s *svgPlayer) findFace(list []string, weight int, italic bool) fontSpec {
	spec := fontSpec{Weight: weight, Italic: italic}
	var missing []string
	for _, name := range list {
		if kind, ok := genericFamilies[strings.ToLower(name)]; ok {
			spec.Family = name
			spec.File = s.kindFace(kind, weight, italic, missing)
			return spec
		}
		if s.fonts != nil {
			if fc, ok := s.fonts(name, weight, italic); ok && fc.File != nil {
				spec.Family, spec.File = name, fc.File
				s.found(name, fc, weight, italic)
				return spec
			}
		}
		missing = append(missing, name)
	}
	spec.Family = kindSans
	if len(list) > 0 {
		spec.Family = list[0]
	}
	spec.File = s.kindFace(spec.kind(), weight, italic, missing)
	return spec
}

// kindFace is the face of a kind printing for a generic family, or in
// place of the families missing (said): the document's own face of
// the kind (Fonts asked for the generic family), else kindFace's.
func (s *svgPlayer) kindFace(kind string, weight int, italic bool, missing []string) *pdfw.FontFile {
	var face Face
	ok := false
	if s.fonts != nil {
		face, ok = s.fonts(kind, weight, italic)
		ok = ok && face.File != nil
	}
	if !ok {
		face = kindFace(kind, weight, italic)
	}
	s.missing(missing, face.Family)
	return face.File
}

// missing says the families asked for that no face was found for, and
// the family printing instead.
func (s *svgPlayer) missing(names []string, instead string) {
	if len(names) == 0 {
		return
	}
	q := make([]string, len(names))
	for i, n := range names {
		q[i] = fmt.Sprintf("%q", n)
	}
	what, its := "font "+q[0]+" is", "its"
	if len(q) > 1 {
		what, its = "fonts "+joinAnd(q)+" are", "their"
	}
	s.note("font_substituted", fmt.Sprintf("%s not on this computer: %s text prints in %s", what, its, cmp.Or(instead, "another face")))
}

// found says a face found that is not the one asked: a stand-in, or
// another weight or slant.
func (s *svgPlayer) found(name string, fc Face, weight int, italic bool) {
	if fc.StandIn {
		s.note("font_stand_in", fmt.Sprintf("font %q is not on this computer: its text prints in %s, drawn to its widths",
			name, fc.Family))
		return
	}
	if fc.Weight != 0 && fc.Weight != weight || fc.Italic != italic {
		s.note("font_face", fmt.Sprintf("%s at %s is not on this computer: its text prints in %s %s (%s)",
			name, weightWords(weight, italic), fc.Family, fc.Sub, weightWords(fc.Weight, fc.Italic)))
	}
}

// weightWords is a weight and slant in words: "weight 700 italic".
func weightWords(w int, italic bool) string {
	s := fmt.Sprintf("weight %d", w)
	if italic {
		s += " italic"
	}
	return s
}

// note says something once.
func (s *svgPlayer) note(code, msg string) {
	if s.said[code+"\x00"+msg] {
		return
	}
	s.said[code+"\x00"+msg] = true
	s.pic.Notes = append(s.pic.Notes, Note{code, msg})
}
