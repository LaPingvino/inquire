// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package typeset

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/canvas"
)

// A paragraph with a hanging indent (a bibliography's entry: its look's
// negative first-line indent) has its lines after the first further in.
func TestHangingParagraph(t *testing.T) {
	long := strings.Repeat("word ", 60)
	d := FromMarkdown("Plain " + long + "\n\n" + entryMark + "*Title* Hanging " + long + "\n")
	if len(d.Blocks) != 2 || d.Blocks[0].Look != nil || d.Blocks[1].Look == nil || d.Blocks[1].Look.IndentFirst >= 0 {
		t.Fatalf("blocks %+v", d.Blocks)
	}
	if s := d.Blocks[1].Spans[0]; !s.Italic || s.Text != "Title" {
		t.Errorf("the mark left a span: %+v", d.Blocks[1].Spans)
	}
	_, drawing := written(t, d)
	// the x of each line's first word, per line (y)
	starts := map[float64]float64{}
	var ys []float64
	for _, m := range drawing.Pages[0].Marks {
		if tx, ok := m.(canvas.Text); ok && strings.TrimSpace(tx.Text) != "" {
			if x, ok := starts[tx.Y]; !ok || tx.X < x {
				if !ok {
					ys = append(ys, tx.Y)
				}
				starts[tx.Y] = tx.X
			}
		}
	}
	_, hy := textAt(drawing, "Title")
	var plainRest, hangFirst, hangRest float64
	for i, y := range ys {
		switch {
		case y < hy && i > 0:
			plainRest = starts[y]
		case y == hy:
			hangFirst = starts[y]
		case y > hy:
			hangRest = starts[y]
		}
	}
	if hangFirst != starts[ys[0]] || plainRest != hangFirst || hangRest <= hangFirst+30 {
		t.Errorf("indents: plain %v/%v, hanging %v/%v", starts[ys[0]], plainRest, hangFirst, hangRest)
	}
}
