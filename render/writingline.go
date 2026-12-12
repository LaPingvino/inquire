// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package render

import (
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"sync"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/style"
	"github.com/LaPingvino/inquire/typeset"
	"github.com/LaPingvino/inquire/units"
)

// A writing line is a paragraph of underscores only (typeset.WritingLine):
// the line a form or a planner leaves to write on. It is literal text,
// not a thematic break, so it keeps its length and its paragraph's
// alignment; one longer than its line is set in one line, exactly as
// wide, its underscores closer together, none dropped (docs/DESIGN.md
// §3.2). An office file has no such fitting, and no font metrics of its
// own to work it out by: FitWritingLines gives it the letter spacing
// InQuire's own laying out found.

// writingLines are the writing-line paragraphs of blocks, in model.Walk
// order, each with its place in that order.
func writingLines(bs []*model.Block) map[*model.Block]int {
	var out map[*model.Block]int
	model.Walk(bs, func(b, _ *model.Block) bool {
		if b.Kind == model.Para && typeset.WritingLine(model.PlainText(b.Inlines)) {
			if out == nil {
				out = map[*model.Block]int{}
			}
			out[b] = len(out)
		}
		return true
	})
	return out
}

// fit is a writing line fitted to its line: its underscores, their
// natural width and the width they were fitted to.
type fit struct {
	n                   int
	natural, wide, size float64
}

// fitMemo keeps the fits of the documents laid out last, by what they
// hold (tocKey): writing one document to ODT and DOCX lays it out once.
var fitMemo = struct {
	sync.Mutex
	fits map[[32]byte]map[int]fit
}{fits: map[[32]byte]map[int]fit{}}

// FitWritingLines is b with each writing line that InQuire's PDF fits to
// its line (one longer than the measure) given the letter spacing that
// sets it in one line in a word processor (b itself when there is none):
// its own letter spacing, if any, less what fits it, a little short of
// the measure (another program's metrics round otherwise) and rounded
// down to a twentieth of a point (DOCX's unit). Reading back, a writing
// line's negative letter spacing is dropped again (office.WritingLinesIn): it is
// worked out anew each time it is written.
func FitWritingLines(b *bundle.Bundle) *bundle.Bundle {
	lines, fits := fitsOf(b)
	if len(fits) == 0 {
		return b
	}
	nb, doc := *b, *b.Doc
	doc.Blocks = fitted(b.Doc.Blocks, lines, fits)
	nb.Doc = &doc
	return &nb
}

// fitsOf are b's writing lines and those of them its PDF fits to their
// line, by their place among them.
func fitsOf(b *bundle.Bundle) (map[*model.Block]int, map[int]fit) {
	if b == nil || b.Doc == nil || b.Meta.Slides() {
		return nil, nil
	}
	lines := writingLines(b.Doc.Blocks)
	if len(lines) == 0 {
		return nil, nil
	}
	key := tocKey(b)
	fitMemo.Lock()
	fits, ok := fitMemo.fits[key]
	fitMemo.Unlock()
	if !ok {
		res, err := PDF(b, io.Discard, Options{})
		if err != nil {
			return nil, nil
		}
		fits = res.fits
		fitMemo.Lock()
		if len(fitMemo.fits) >= 16 {
			clear(fitMemo.fits)
		}
		fitMemo.fits[key] = fits
		fitMemo.Unlock()
	}
	return lines, fits
}

// fitted are blocks with the fitted writing lines copied, their letter
// spacing set (the containers on the way to them copied too).
func fitted(bs []*model.Block, lines map[*model.Block]int, fits map[int]fit) []*model.Block {
	out := make([]*model.Block, len(bs))
	for i, x := range bs {
		out[i] = x
		if k, ok := lines[x]; ok {
			if f, ok := fits[k]; ok {
				c := *x
				c.Attr.KV = slices.Clone(x.Attr.KV) // (Set writes into it)
				c.Attr.Set("letter-spacing", officeSpacing(x.Attr, f))
				out[i] = &c
			}
			continue
		}
		if len(x.Children) > 0 {
			c := *x
			c.Children = fitted(x.Children, lines, fits)
			out[i] = &c
		}
	}
	return out
}

// officeSpacing is the letter spacing that sets a fitted writing line in
// a word processor: there every underscore's spacing counts, the last's
// too, and the line is aimed half a percent short of its width.
// LibreOffice draws no letter spacing tighter than a sixth of the size
// (a line more than about one and a half times the measure: Word sets
// it in one line, LibreOffice breaks it, WriteLosses says so).
func officeSpacing(a model.Attr, f fit) string {
	own := 0.0
	if d, ok := style.Direct(a, false); ok && d.LetterSpacing != nil {
		own = d.LetterSpacing.Pt()
	}
	ls := own + (f.wide*0.995-f.natural)/float64(f.n)
	ls = math.Floor(ls*20) / 20
	return strconv.FormatFloat(ls, 'f', -1, 64) + "pt"
}

// loTightest is the tightest letter spacing LibreOffice draws, in a size's
// share (measured: -2pt at 12pt, -4pt at 24pt).
const loTightest = -1.0 / 6

// WritingLineLosses are the writing lines an office file sets in one
// line in Word but LibreOffice breaks (their letter spacing tighter than
// it draws), to be said.
func WritingLineLosses(b *bundle.Bundle) []string {
	lines, fits := fitsOf(b)
	var out []string
	model.Walk(b.Doc.Blocks, func(x, _ *model.Block) bool {
		f, ok := fits[lines[x]]
		if _, line := lines[x]; !line || !ok {
			return true
		}
		if ls, _ := units.ParseLength(officeSpacing(x.Attr, f)); ls < loTightest*f.size {
			out = append(out, fmt.Sprintf("a writing line of %d underscores is set in one line with letter spacing %.2fpt; "+
				"LibreOffice draws none tighter than a sixth of the size and breaks it over two lines (Word keeps it in one)",
				f.n, ls))
		}
		return true
	})
	return out
}
