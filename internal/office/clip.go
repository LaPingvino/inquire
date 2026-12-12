// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package office

import "github.com/LaPingvino/inquire/layout"

// ClipLosses say the anchored frames whose text runs past their edges in
// the PDF (clip = false) that a word processor cuts at them all the
// same: where says how the format keeps it.
func ClipLosses(l *layout.Layout, where string) []string {
	if l == nil {
		return nil
	}
	var out []string
	for _, f := range l.AnchoredFrames {
		if f.Clip != nil && !*f.Clip {
			out = append(out, "frame "+f.Name+": clip = false (its text past its edges printed): "+where)
		}
	}
	return out
}
