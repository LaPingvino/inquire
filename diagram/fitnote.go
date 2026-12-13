package diagram

import (
	"fmt"
	"strings"
)

// FitNote says in one line how the diagram was fitted to its frame:
// InqWire's fit report (size class, box, scale, type size, what gave
// way, the names left out), the size it prints at, and the frame's
// changes; for a diagram drawn at its own size (fit=content), that.
func (d *Drawn) FitNote() string {
	var b strings.Builder
	if f := d.Result.Fit; f != nil {
		b.WriteString(f.String())
	} else {
		fmt.Fprintf(&b, "drawn at the size its spec says (no target), type %s pt", num(d.Result.Size.Font))
	}
	fmt.Fprintf(&b, "; prints %s × %s pt", num(d.W), num(d.H))
	if f := d.Result.Fit; f == nil && d.Type < d.Result.Size.Font-0.01 || f != nil && d.Type < f.Font-0.01 {
		fmt.Fprintf(&b, ", type %s pt", num(d.Type))
	}
	if len(d.Frame) == 0 {
		fmt.Fprintf(&b, "; frame: %s pt wide, as given", num(d.Room.W))
	} else {
		b.WriteString("; frame: " + strings.Join(d.Frame, "; "))
	}
	return b.String()
}
