//go:build !js

package sysfont

import (
	"strings"

	"golang.org/x/image/font/sfnt"
)

// Metric-compatible stand-ins: a family a document names that the
// computer lacks is printed in one drawn to the same widths, so that its
// lines break where the author's did.
var standIns = map[string][]string{
	"arial":            {"Liberation Sans", "Arimo"},
	"helvetica":        {"Liberation Sans", "Arimo"},
	"arial unicode ms": {"Liberation Sans", "Arimo"},
	"times new roman":  {"Liberation Serif", "Tinos"},
	"times":            {"Liberation Serif", "Tinos"},
	"courier new":      {"Liberation Mono", "Cousine"},
	"courier":          {"Liberation Mono", "Cousine"},
	"calibri":          {"Carlito"},
	"cambria":          {"Caladea"},
	"arial narrow":     {"Liberation Sans Narrow"},
}

// StandIns are the families printed for a family the computer lacks,
// in order.
func StandIns(name string) []string { return standIns[strings.ToLower(strings.TrimSpace(name))] }

// Family is the computer's face ("path#index") of a family in a style,
// else of its metric-compatible stand-in (StandIns); "" if it has none.
// A family is found by its name in the font folders (or by the name its
// style words split off: "Lato Light"), its face by weight and slant
// (Face): regular is the face nearest 400, never the family's first
// (Lato Black), bold the one nearest 700.
func Family(name string, bold, italic bool) string {
	w := 400
	if bold {
		w = 700
	}
	if _, named, _ := SplitStyle(name); named > 0 && !bold {
		w = named
	}
	f, ok := Face(name, w, italic)
	if !ok {
		return ""
	}
	return f.Face
}

// winFamily is a face's family name as Windows has it (name ID 1).
func winFamily(face string, buf *sfnt.Buffer) string {
	f := openFont(face)
	if f == nil {
		return ""
	}
	n, _ := f.Name(buf, sfnt.NameIDFamily)
	return n
}

// subStyle reads a subfamily's name: bold, italic.
func subStyle(sub string) (bold, italic bool) {
	s := strings.ToLower(sub)
	return strings.Contains(s, "bold"), strings.Contains(s, "italic") || strings.Contains(s, "oblique")
}
