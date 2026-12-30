// Package houses is the registry of editing-house and country-norm
// print requirements: KDP, IngramSpark and Lulu (print on demand),
// and the Portuguese academic and trade norms. Each entry carries
// its source and the date it was checked; a field no source
// confirmed is listed in Unverified rather than guessed. Check
// profiles and test-spec presets derive from this registry, so a
// house's numbers live in one place.
package houses

import (
	"math"
	"sort"
)

// Trim is a trim size in inches. A Custom trim is one the house
// prints but does not distribute as widely: Distribution says the
// trade-off ("Amazon only, no Expanded Distribution"), so a check
// can surface it rather than a bare supported/unsupported.
type Trim struct {
	W, H         float64
	Custom       bool
	Distribution string
}

// GutterBand is the least inside margin (inches) for books of at
// most MaxPages pages (0: any count, the last band).
type GutterBand struct {
	MaxPages int
	Inside   float64
}

// SpineFactor is a spine width formula: pages × PerPage + Plus
// inches, for a paper. A house with no factor for a paper gives the
// spine by its own template/calculator.
type SpineFactor struct {
	Paper         string
	PerPage, Plus float64
}

// House is one editing house's or norm's print requirements.
type House struct {
	Name  string // "kdp", as profiles and specs name it
	Label string
	// Source is where the numbers were read; Checked when.
	Source  string
	Checked string
	// Trims are the common trim sizes (inches); the house's full
	// matrix is its own to confirm.
	Trims []Trim
	// Bleed is the bleed on a side (inches); BleedSides which sides
	// an interior page carries it on.
	Bleed      float64
	BleedSides string
	// SafeMargin is the least distance of ink from the trim
	// (outside/top/bottom), CoverSafe the cover's.
	SafeMargin, CoverSafe float64
	// Gutter is the inside margin by page count (nil: no table,
	// the safe margin inside too).
	Gutter []GutterBand
	// MinPages, MaxPages bound the page count (0: no bound known).
	MinPages, MaxPages int
	// Colour is what the house takes: "rgb" (RGB welcome, it
	// converts), "cmyk" (CMYK only), "srgb" (sRGB preferred).
	Colour string
	// PressProfile is the press condition to separate for
	// ("fogra39"), "" where the house converts or names none.
	PressProfile string
	// InkLimit is the most total ink, in percent (0: none stated).
	InkLimit float64
	Spine    []SpineFactor
	// SpineTextMin is the fewest pages for spine text (0: unstated).
	SpineTextMin int
	// Barcode is the barcode area kept clear or placed.
	Barcode string
	// File is the file requirement in a line.
	File  string
	Notes []string
	// Unverified names the fields no current source confirmed:
	// confirm with the house before relying on them.
	Unverified []string
}

var commonTrims = []Trim{{W: 5, H: 8}, {W: 5.5, H: 8.5}, {W: 6, H: 9}, {W: 7, H: 10}, {W: 8.5, H: 11}}

// KDP is Amazon Kindle Direct Publishing (paperback).
var KDP = House{
	Name: "kdp", Label: "Amazon KDP (paperback)",
	Source:  "KDP Help (trim, bleed, margins; cover calculator), via the InQuire KDP guide's verification",
	Checked: "2026-12-29",
	Trims: append(append([]Trim{}, commonTrims...),
		// the Portuguese academic trim, as a KDP custom size
		Trim{W: 16.0 / 2.54, H: 23.0 / 2.54, Custom: true,
			Distribution: "Amazon only: custom trims are not eligible for Expanded Distribution"}),
	Bleed: 0.125, BleedSides: "top, bottom and outside (page = trim +0.125 × +0.25in)",
	SafeMargin: 0.25, CoverSafe: 0.25,
	Gutter:   []GutterBand{{150, 0.375}, {300, 0.5}, {500, 0.625}, {700, 0.75}, {0, 0.875}},
	MinPages: 24, MaxPages: 828,
	Colour: "rgb", InkLimit: 0,
	Spine: []SpineFactor{
		{Paper: "white", PerPage: 0.002252},
		{Paper: "cream", PerPage: 0.0025},
		{Paper: "groundwood", PerPage: 0.00235},
		{Paper: "premium colour", PerPage: 0.002347},
	},
	SpineTextMin: 79,
	Barcode:      "2 × 1.2in lower-right of the back cover, 0.25in clear; KDP places it if absent",
	File:         "single-page PDF, fonts embedded, images 300 dpi, ≤650 MB; PDF/X-1a preferred, not required",
	Notes: []string{
		"safe margin is 0.375in with bleed",
		"max pages 828 white, 776 cream; odd counts rounded up",
		"spine text from 79 pages (some KDP pages say 80)",
		"custom trim sizes print, but only standard trims are eligible for Expanded Distribution: a custom trim (16×23cm, say) sells on Amazon only",
	},
}

// Ingram is IngramSpark / Lightning Source (paperback).
var Ingram = House{
	Name: "ingram", Label: "IngramSpark (paperback)",
	Source:  "IngramSpark File Creation Guide and Cover Creation Guide, via summaries checked against them",
	Checked: "2026-12-30",
	Trims:   commonTrims,
	Bleed:   0.125, BleedSides: "top, bottom and outside, never the bind side; cover all four",
	SafeMargin: 0.5, CoverSafe: 0.25,
	Gutter: []GutterBand{{150, 0.375}, {300, 0.5}, {500, 0.625}, {700, 0.75}, {0, 0.875}},
	Colour: "cmyk", PressProfile: "fogra39", InkLimit: 240,
	SpineTextMin: 48,
	Barcode:      "1.75 × 1in kept clear on the back cover; supplied barcode 100% black on white",
	File:         "PDF/X-1a:2001 or PDF/X-3:2002, CMYK only, fonts embedded, transparency flattened, images 300 ppi, no crop marks; last page blank (barcode page), page count even",
	Notes: []string{
		"spine width from Ingram's cover template generator; paper thicknesses are not published",
		"body text at most 24pt in 100% black only; rich black 60/40/40/100 where wanted",
		"0.5in safety margin recommended on all interior sides, page numbers included",
	},
	Unverified: []string{"page-count limits", "spine factors (template only)", "full trim matrix"},
}

// Lulu is Lulu print on demand (paperback).
var Lulu = House{
	Name: "lulu", Label: "Lulu (paperback)",
	Source:  "Lulu Help (PDF Creation Settings; Interior Formatting: The Basics) and Book Creation Guide",
	Checked: "2026-12-30",
	Trims:   commonTrims,
	Bleed:   0.125, BleedSides: "all four sides (page = trim +0.25 × +0.25in)",
	SafeMargin: 0.5, CoverSafe: 0.25,
	Gutter:   []GutterBand{{60, 0.5}, {150, 0.625}, {400, 1.0}, {600, 1.125}, {0, 1.25}},
	MinPages: 32,
	Colour:   "srgb", InkLimit: 270,
	Spine:        []SpineFactor{{Paper: "60# uncoated", PerPage: 1.0 / 444, Plus: 0.06}},
	SpineTextMin: 100,
	Barcode:      "2.5 × 1.7in including 0.25in white padding, lower-right of the back cover",
	File:         "single-page PDF, fonts embedded, images 300 ppi (cover at most 600), no trim/bleed marks; sRGB preferred, CMYK kept if made so",
	Notes: []string{
		"gutter figures are recommendations (whole inside margin; +0.125in for full-bleed files)",
		"total area coverage never over 270%; avoid colour builds under 20%",
		"cover from Lulu's template after interior upload",
	},
	Unverified: []string{"maximum page count", "full trim matrix"},
}

// PTAcademic is the Portuguese university-press norm (the AAFDL
// shape): 16×23cm, CMYK for a FOGRA39 press, legal deposit.
var PTAcademic = House{
	Name: "pt-academic", Label: "Portuguese academic press (16×23cm)",
	Source:  "house norm as briefed for AAFDL-shaped work; legal deposit: Biblioteca Nacional de Portugal",
	Checked: "2026-12-30",
	Trims:   []Trim{{W: 16.0 / 2.54, H: 23.0 / 2.54}, {W: 176.0 / 25.4, H: 250.0 / 25.4}},
	Bleed:   3.0 / 25.4, BleedSides: "all sides where art reaches the trim (3mm, the PT print habit)",
	SafeMargin: 15.0 / 25.4, CoverSafe: 10.0 / 25.4,
	Colour: "cmyk", PressProfile: "fogra39", InkLimit: 300,
	Barcode: "ISBN barcode on the back cover (EAN-13, black on white)",
	File:    "print PDF, CMYK (FOGRA39), fonts embedded, images 300 dpi",
	Notes: []string{
		"16×23cm is the academic trim; B5 (176×250mm) also seen (UTAD editorial norms)",
		"legal deposit (depósito legal): the printer requests the registration number (free, a week ahead); 11 copies deposited, 1 for editions of 100 or fewer (Biblioteca Nacional de Portugal)",
		"interior colour on uncoated stock separates for FOGRA47 instead",
	},
	Unverified: []string{"AAFDL's own current file spec (profile, bleed, margins)", "spine factors (printer's)", "page-count limits"},
}

// PTEditora is the generic Portuguese trade editora norm.
var PTEditora = House{
	Name: "pt-editora", Label: "Portuguese trade editora (generic)",
	Source:  "PT trade practice as briefed; legal deposit: Biblioteca Nacional de Portugal",
	Checked: "2026-12-30",
	Trims:   []Trim{{W: 14.0 / 2.54, H: 21.0 / 2.54}, {W: 15.0 / 2.54, H: 23.0 / 2.54}, {W: 16.0 / 2.54, H: 23.0 / 2.54}},
	Bleed:   3.0 / 25.4, BleedSides: "all sides where art reaches the trim (3mm)",
	SafeMargin: 12.0 / 25.4, CoverSafe: 10.0 / 25.4,
	Colour: "cmyk", PressProfile: "fogra39", InkLimit: 300,
	Barcode: "ISBN barcode on the back cover (EAN-13, black on white)",
	File:    "print PDF, CMYK (FOGRA39 cover; FOGRA47 uncoated interior), fonts embedded, images 300 dpi",
	Notes: []string{
		"14×21cm is the common trade trim",
		"legal deposit as pt-academic: printer requests the number, 11 copies (1 for small editions)",
		"each editora's gráfica confirms its own profile and bleed; ask before separating",
	},
	Unverified: []string{"any one editora's file spec", "spine factors (printer's)", "page-count limits", "gutter table"},
}

// All are the houses by name.
var All = map[string]House{
	KDP.Name: KDP, Ingram.Name: Ingram, Lulu.Name: Lulu,
	PTAcademic.Name: PTAcademic, PTEditora.Name: PTEditora,
}

// Names are the house names, sorted.
func Names() []string {
	var out []string
	for name := range All {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// Of reads a house by name.
func Of(name string) (House, bool) {
	h, ok := All[name]
	return h, ok
}

// TrimOf reads the registry trim a size (inches) is, standard or
// custom; ok false when the house lists no such trim.
func (h House) TrimOf(w, ht float64) (Trim, bool) {
	for _, tr := range h.Trims {
		if math.Abs(tr.W-w) < 0.02 && math.Abs(tr.H-ht) < 0.02 {
			return tr, true
		}
	}
	return Trim{}, false
}

// GutterFor is the least inside margin (inches) for a book of n
// pages; ok false when the house publishes no table.
func (h House) GutterFor(n int) (float64, bool) {
	for _, b := range h.Gutter {
		if b.MaxPages == 0 || n <= b.MaxPages {
			return b.Inside, true
		}
	}
	return 0, false
}

// SpineFor is the spine width (inches) for a paper and page count;
// ok false when the house gives it by template only.
func (h House) SpineFor(paper string, pages int) (float64, bool) {
	for _, f := range h.Spine {
		if f.Paper == paper {
			return float64(pages)*f.PerPage + f.Plus, true
		}
	}
	if len(h.Spine) == 1 && paper == "" {
		f := h.Spine[0]
		return float64(pages)*f.PerPage + f.Plus, true
	}
	return 0, false
}

// CoverSize is the full cover wrap (back + spine + front + bleed)
// for a trim, paper and page count, in inches; ok false when the
// spine is the house template's to give.
func (h House) CoverSize(trim Trim, paper string, pages int) (w, ht float64, ok bool) {
	spine, ok := h.SpineFor(paper, pages)
	if !ok {
		return 0, 0, false
	}
	return 2*trim.W + spine + 2*h.Bleed, trim.H + 2*h.Bleed, true
}
