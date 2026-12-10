package office

import (
	"math"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/style"
	"github.com/LaPingvino/inquire/units"
)

// Page is the page a fresh Word or OpenDocument file is written with,
// as the PDF has it: layout.toml's [page] paper and margins, else
// styles.toml's, else meta's paper; A4, and margins of an inch (¾ inch
// on paper narrower than 450pt).
func Page(b *bundle.Bundle, sheet *style.Sheet) (w, h float64, m units.Box) {
	var paper string
	var margins any
	if b.Layout != nil {
		paper, margins = b.Layout.Page.Paper, b.Layout.Page.Margins
	}
	if sheet != nil {
		if p, ok := sheet.Page["paper"].(string); ok && paper == "" {
			paper = p
		}
		if v, ok := sheet.Page["margins"]; ok && margins == nil {
			margins = v
		}
	}
	if paper == "" {
		paper = b.Meta.Paper
	}
	w, h, err := units.Paper(paper)
	if err != nil {
		w, h, _ = units.Paper("a4")
	}
	d := DefaultMargin(w)
	m = units.Box{d, d, d, d}
	if margins != nil {
		if bx, err := units.ParseBox(margins); err == nil {
			m = bx
		}
	}
	return w, h, m
}

// DefaultMargin is the margin a page of width w has unless the
// document gives one.
func DefaultMargin(w float64) float64 {
	if w < 450 {
		return 54
	}
	return 72
}

// DropDefaultPage leaves out of an import's [page] what is so without
// it: A4, and margins that are the default for the paper.
func DropDefaultPage(page map[string]any) {
	paper, _ := page["paper"].(string)
	w, _, err := units.Paper(paper)
	if err != nil {
		return
	}
	if m, ok := page["margins"]; ok {
		if bx, err := units.ParseBox(m); err == nil {
			d := DefaultMargin(w)
			if math.Abs(bx[0]-d)+math.Abs(bx[1]-d)+math.Abs(bx[2]-d)+math.Abs(bx[3]-d) < 0.2 {
				delete(page, "margins")
			}
		}
	}
	if paper == "a4" {
		delete(page, "paper")
	}
}
