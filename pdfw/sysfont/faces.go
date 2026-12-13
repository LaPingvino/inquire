package sysfont

import "strings"

// Found is the face Face found for a family at a weight and slant: the
// face ("path#index"), the family it is of (a stand-in's when the
// computer lacks the family asked), its weight (100–900), whether it is
// italic, and whether it is the family's metric-compatible stand-in.
type Found struct {
	Face    string
	Family  string
	Sub     string // its style's name ("Light Italic")
	Weight  int
	Italic  bool
	StandIn bool
	// Axes, for a variable font's face, are its coordinates (design
	// units, by axis tag: wght, ital, slnt, opsz): the instance its
	// reader makes of it (canvas.SystemFace); nil for a static face.
	Axes map[string]float64
	// Problem, when the face's reader could not use it, says why (a
	// variable font it could not instance, a Type 1 font it could not
	// read): the face is on the computer but its text prints in another.
	Problem string
}

// ColourFont is a colour font that has a character (ColourFonts): its
// family and the table of its pictures (sbix, CBDT, COLR, SVG).
type ColourFont struct {
	Family, Table string
}

// FaceDesc is a face of a family as Face chooses among them.
type FaceDesc struct {
	Face   string
	Family string
	Sub    string
	Weight int
	Italic bool
	Axes   map[string]float64 // a variable font's instance (Found.Axes)
}

// styleWords are the weights a face's name may end in ("Lato Light",
// "Inter Semi Bold"), as OS/2's usWeightClass has them.
var styleWords = map[string]int{
	"thin": 100, "hairline": 100, "extralight": 200, "ultralight": 200, "light": 300, "regular": 400, "normal": 400,
	"book": 400, "roman": 400, "medium": 500, "semibold": 600, "demibold": 600, "bold": 700, "extrabold": 800,
	"ultrabold": 800, "heavy": 800, "black": 900, "ultrablack": 950, "extrablack": 950,
}

// SplitStyle splits the style words off a family name: "Lato Light
// Italic" is Lato at weight 300, italic; "Inter Semi Bold" Inter at 600.
// weight is 0 when the name gives none.
func SplitStyle(name string) (family string, weight int, italic bool) {
	ws := strings.Fields(name)
	for len(ws) > 1 {
		last := strings.ToLower(ws[len(ws)-1])
		switch {
		case last == "italic" || last == "oblique":
			italic = true
			ws = ws[:len(ws)-1]
			continue
		case weight == 0 && styleWords[last] > 0:
			w := styleWords[last]
			ws = ws[:len(ws)-1]
			// a two-word weight: "Semi Bold", "Extra Light"
			if len(ws) > 1 {
				if two, ok := styleWords[strings.ToLower(ws[len(ws)-1])+last]; ok {
					w = two
					ws = ws[:len(ws)-1]
				}
			}
			weight = w
			continue
		}
		break
	}
	return strings.Join(ws, " "), weight, italic
}

// Choose is the face of faces nearest a weight and slant: the slant
// first (an italic over a roman when italic is asked), then the weight
// nearest (a tie: the lighter under 500, the heavier from it, as CSS);
// false if there are none.
func Choose(faces []FaceDesc, weight int, italic bool) (FaceDesc, bool) {
	best, bestScore := FaceDesc{}, -1
	for _, f := range faces {
		score := abs(f.Weight - weight)
		if f.Italic != italic {
			score += 10000
		}
		// ties: lighter under 500, heavier from it
		score *= 2
		if weight < 500 && f.Weight > weight || weight >= 500 && f.Weight < weight {
			score++
		}
		if bestScore < 0 || score < bestScore {
			best, bestScore = f, score
		}
	}
	return best, bestScore >= 0
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
