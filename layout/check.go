package layout

import "github.com/LaPingvino/inquire/units"

// Check is layout.toml's [check]: how `inquire check` checks the
// document, kept with it (docs/CHECKS.md). The command's flags override
// each setting they give.
type Check struct {
	// Profile names heavier checks to run: "layout", "print", "kdp"
	// ("" none)
	Profile string `toml:"profile,omitempty"`
	// Strict: a warning fails check too (exit 1)
	Strict bool `toml:"strict,omitempty"`
	// Error are codes raised to errors, Ignore codes left out
	Error  []string `toml:"error,omitempty"`
	Ignore []string `toml:"ignore,omitempty"`
	// Bleed is the room the page has past the trim on each side (the
	// PDF's page is the trim and its bleed); Safe is how far inside the
	// trim ink must stay (0: the profile's: 0.125in for print, KDP's
	// 0.25in, 0.375in with bleed); DPI is the least resolution of a
	// picture at its placed size (0: 300)
	Bleed units.Length `toml:"bleed,omitempty"`
	Safe  units.Length `toml:"safe,omitempty"`
	DPI   int          `toml:"dpi,omitempty"`
	// MinFill is how full a page's text area must be not to be a sparse
	// page (0–1; 0: 0.3), SparsePages the pages that may be (a page
	// before a chapter that ends short, a picture's page): the layout
	// profile's sparse_page
	MinFill     float64 `toml:"min-fill,omitempty"`
	SparsePages []int   `toml:"sparse-pages,omitempty"`
	// InvisibleStyles are paragraph and character styles whose text is
	// meant not to be seen (white 1pt text anchoring a page break):
	// low_contrast leaves them
	InvisibleStyles []string `toml:"invisible-styles,omitempty"`
}
