package diagram

import (
	"fmt"
	"strings"
)

// FitNote says in one line how the diagram was fitted to its frame:
// InqWire's fit report (size class, box, scale, type size, printed
// size, a reflow, a growth limit, the host's shrink, what gave way, the
// names left out; for a diagram drawn at its own size and not shrunk,
// that), the frame's changes, how the document placed it (Placed), and
// the style sheet it was drawn in (or why that could not be used).
func (d *Drawn) FitNote() string {
	var b strings.Builder
	if f := d.Result.Fit; f != nil {
		b.WriteString(f.String())
	} else {
		fmt.Fprintf(&b, "drawn at the size its spec says (no target), type %s pt, prints %s × %s pt",
			num(d.Result.Size.Font), num(d.W), num(d.H))
	}
	if len(d.Frame) == 0 {
		fmt.Fprintf(&b, "; frame: %s pt wide, as given", num(d.Room.W))
	} else {
		b.WriteString("; frame: " + strings.Join(d.Frame, "; "))
	}
	if p := d.Placed.String(d); p != "" {
		b.WriteString("; placed: " + p)
	}
	if sh := d.Sheet.String(); sh != "" {
		b.WriteString("; style: " + sh)
	}
	return b.String()
}
