package djot

import (
	"testing"

	"github.com/LaPingvino/inquire/model"
)

// A paragraph that starts like a numbered item of any number stays a
// paragraph.
func TestNumberStart(t *testing.T) {
	for _, s := range []string{"2. not a list", "10) neither", "1. nor"} {
		out := Write([]*model.Block{{Kind: model.Para, Inlines: []model.Inline{model.T(s)}}})
		d := Parse(out)
		if len(d.Blocks) != 1 || d.Blocks[0].Kind != model.Para || model.PlainText(d.Blocks[0].Inlines) != s {
			t.Errorf("%q → %q", s, out)
		}
	}
}
