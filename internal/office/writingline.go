// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package office

import (
	"strings"

	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/units"
)

// WritingLinesIn drops the negative letter spacing of a writing line (a
// paragraph of three or more underscores only) read from an office file:
// the spacing render.FitWritingLines gave it to set it in one line, worked
// out anew from the text and the page each time it is written.
func WritingLinesIn(bs []*model.Block) {
	model.Walk(bs, func(x, _ *model.Block) bool {
		if x.Kind != model.Para {
			return true
		}
		t := strings.TrimSpace(model.PlainText(x.Inlines))
		if len(t) < 3 || strings.Trim(t, "_") != "" {
			return true
		}
		if v := x.Attr.Get("letter-spacing"); v != "" {
			if l, err := units.ParseLength(v); err == nil && l < 0 {
				x.Attr.Delete("letter-spacing")
			}
		}
		return true
	})
}
