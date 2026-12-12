// SPDX-License-Identifier: MIT

package metafile

import (
	"fmt"
	"strings"

	"github.com/LaPingvino/inquire/canvas"
	"github.com/LaPingvino/inquire/pdfw"
)

// An SVG's text prints in the faces its font-family names, found as the
// document finds a family (Fonts): the first family of the list that is
// found prints, embedded and subset as the document's own text is; a
// generic family (sans-serif, serif, monospace…) is the PDF's standard
// font of its kind. What prints otherwise than asked is said (Notes):
// a list none of whose families is found, a family's stand-in, a face
// of another weight or slant.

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
// false when there is none of the family.
type Fonts func(family string, weight int, italic bool) (Face, bool)

// SystemFonts finds a family among the computer's fonts (or its
// metric-compatible stand-in), as the PDF's text does with no fonts of
// its own (canvas.SystemFace).
func SystemFonts(family string, weight int, italic bool) (Face, bool) {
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

// genericFamilies are CSS's generic families, each the standard font
// of its kind.
var genericFamilies = map[string]string{"serif": "Times", "sans-serif": "Helvetica", "monospace": "Courier",
	"cursive": "Times", "fantasy": "Helvetica", "system-ui": "Helvetica", "ui-sans-serif": "Helvetica",
	"ui-serif": "Times", "ui-monospace": "Courier", "ui-rounded": "Helvetica", "math": "Times", "emoji": "Helvetica"}

// stdFamilies are families the PDF's standard fonts print as they are
// (metric for metric): one the computer lacks prints in its standard
// font without a word.
var stdFamilies = map[string]bool{"helvetica": true, "arial": true, "times": true, "times new roman": true,
	"times-roman": true, "courier": true, "courier new": true}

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
		if std, ok := genericFamilies[strings.ToLower(name)]; ok {
			spec.Family = name
			s.missing(missing, std)
			return spec
		}
		if s.fonts != nil {
			if fc, ok := s.fonts(name, weight, italic); ok && fc.File != nil {
				spec.Family, spec.File = name, fc.File
				s.found(name, fc, weight, italic)
				return spec
			}
		}
		if stdFamilies[strings.ToLower(name)] {
			spec.Family = name
			s.missing(missing, spec.std())
			return spec
		}
		missing = append(missing, name)
	}
	if len(list) == 0 {
		spec.Family = "sans-serif"
		return spec
	}
	spec.Family = list[0]
	s.missing(missing, spec.std())
	return spec
}

// missing says the families asked for that no face was found for, and
// the standard family printing instead.
func (s *svgPlayer) missing(names []string, std string) {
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
	s.note("font_substituted", fmt.Sprintf("%s not on this computer: %s text prints in %s", what, its, std))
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
