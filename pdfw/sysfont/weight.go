//go:build !js

package sysfont

import (
	"maps"
	"math"
	"os"
	"runtime"
	"strconv"
	"strings"
)

// Face is the computer's face of a family at a weight (100–900; 0:
// what the name says, "Lato Light", else 400) and slant: a face of the
// family itself, else of the family its name names with its style words
// split off ("Lato Regular" is Lato at 400), else the family with its
// foundry's name before it ("Charter": Bitstream Charter), else of its
// metric-compatible stand-in (StandIns). ok is false when the computer
// has none of them. A variable font's face is one of its named
// instances, at the weight asked where its wght axis reaches it
// (Found.Axes: the coordinates its reader instances it at).
func Face(name string, weight int, italic bool) (Found, bool) {
	sys.mu.Lock()
	defer sys.mu.Unlock()
	if sys.walk == nil {
		sys.walk = folderFonts(fontDirs(runtime.GOOS, "", homeDir(), os.Getenv))
	}
	return faceIn(sys.walk, name, weight, italic)
}

// faceIn is Face among faces (sys.mu held).
func faceIn(faces []string, name string, weight int, italic bool) (Found, bool) {
	base, w, it := SplitStyle(name)
	if weight == 0 {
		weight = w
	}
	if weight == 0 {
		weight = 400
	}
	italic = italic || it
	try := []string{name}
	if base != name {
		try = append(try, base)
	}
	for _, fam := range try {
		for _, foundry := range foundries {
			try = append(try, foundry+" "+fam)
		}
	}
	for i, fam := range append(try, StandIns(base)...) {
		descs := familyFaces(faces, fam)
		if f, ok := Choose(descs, weight, italic); ok {
			f = atWeight(f, weight)
			return Found{Face: f.Face, Family: f.Family, Sub: f.Sub, Weight: f.Weight, Italic: f.Italic,
				StandIn: i >= len(try), Axes: f.Axes}, true
		}
	}
	return Found{}, false
}

// foundries are the names a family's may begin with on the computer
// though a document leaves them out: Bitstream Charter for Charter.
var foundries = []string{"Bitstream", "URW", "Adobe", "ITC"}

// familyFaces are the faces whose family (typographic, or Windows's) is
// fam, with their weights and slants: a variable font's named instances
// each, and if it has an italic or slant axis but no italic instance,
// each again as italic (sys.mu held).
func familyFaces(faces []string, fam string) []FaceDesc {
	want := strings.TrimSpace(fam)
	if want == "" {
		return nil
	}
	var out []FaceDesc
	for _, face := range faces {
		m, ok := metaOf(face)
		if !ok || !strings.EqualFold(m.family, want) && !strings.EqualFold(m.winFamily, want) {
			continue
		}
		w := m.weight
		if w == 0 { // no OS/2 table: by the style's name
			w = 400
			if _, sw, _ := SplitStyle("x " + m.sub); sw > 0 {
				w = sw
			}
		}
		if len(m.axes) == 0 {
			out = append(out, FaceDesc{Face: face, Family: m.family, Sub: m.sub, Weight: w, Italic: m.italic})
			continue
		}
		out = append(out, varFaces(face, m, w)...)
	}
	return out
}

// varFaces are a variable face's named instances as faces (its default
// one if it names none), each with its coordinates.
func varFaces(face string, m faceMeta, w int) []FaceDesc {
	insts := m.instances
	if len(insts) == 0 {
		insts = []varInstance{{sub: m.sub, coords: map[string]float64{}}}
	}
	var out []FaceDesc
	anyItalic := false
	for _, in := range insts {
		d := FaceDesc{Face: face, Family: m.family, Sub: in.sub, Weight: w, Italic: m.italic, Axes: map[string]float64{}}
		for _, a := range m.axes {
			v, ok := in.coords[a.tag]
			if !ok {
				v = a.def
			}
			d.Axes[a.tag] = v
			switch a.tag {
			case "wght":
				d.Weight = int(math.Round(v))
			case "ital":
				d.Italic = d.Italic || v >= 0.5
			case "slnt":
				d.Italic = d.Italic || v <= -1
			}
		}
		if s := strings.ToLower(in.sub); strings.Contains(s, "italic") || strings.Contains(s, "oblique") {
			d.Italic = true
		}
		anyItalic = anyItalic || d.Italic
		out = append(out, d)
	}
	if anyItalic {
		return out
	}
	// an italic axis (1: italic) or a slant one (negative: leaning right)
	for _, a := range m.axes {
		var at float64
		switch {
		case a.tag == "ital" && a.max >= 1:
			at = 1
		case a.tag == "slnt" && a.min < 0:
			at = a.min
		default:
			continue
		}
		for _, d := range out[:len(insts)] {
			it := d
			it.Axes = maps.Clone(d.Axes)
			it.Axes[a.tag] = at
			it.Italic = true
			it.Sub = strings.TrimPrefix(strings.TrimSpace(d.Sub+" Italic"), "Regular ")
			out = append(out, it)
		}
		break
	}
	return out
}

// atWeight is a variable face at the weight asked, where its wght axis
// reaches it (a named instance is chosen nearest: Cantarell at 600 is
// its Bold's file at wght 600, not at 700).
func atWeight(f FaceDesc, weight int) FaceDesc {
	if f.Axes == nil || f.Weight == weight {
		return f
	}
	if _, ok := f.Axes["wght"]; !ok {
		return f
	}
	m := sys.meta[f.Face]
	for _, a := range m.axes {
		if a.tag == "wght" && float64(weight) >= a.min && float64(weight) <= a.max {
			f.Axes = maps.Clone(f.Axes)
			f.Axes["wght"] = float64(weight)
			f.Weight = weight
			f.Sub = weightSub(weight, f.Italic)
		}
	}
	return f
}

// weightSub is a style's name for a weight and slant ("SemiBold Italic").
func weightSub(w int, italic bool) string {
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
