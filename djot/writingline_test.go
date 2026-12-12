package djot

import (
	"testing"

	"github.com/LaPingvino/inquire/model"
)

// A paragraph of underscores is text, a line to write on: Djot's
// thematic breaks are asterisks and hyphens only (finding 091 §7).
func TestUnderscoresAreText(t *testing.T) {
	for _, src := range []string{"___\n", "__________\n", "  ______\n"} {
		bs := Parse(src).Blocks
		if len(bs) != 1 || bs[0].Kind != model.Para || model.PlainText(bs[0].Inlines) != trimmed(src) {
			t.Errorf("%q: %+v", src, bs)
		}
	}
	for _, src := range []string{"***\n", "---\n", "* * *\n"} {
		if bs := Parse(src).Blocks; len(bs) != 1 || bs[0].Kind != model.Break {
			t.Errorf("%q not a break", src)
		}
	}
	// written back without escapes, read back the same
	b := &model.Block{Kind: model.Para, Inlines: []model.Inline{model.T("________")}}
	if got := Write([]*model.Block{b}); got != "________\n" {
		t.Errorf("written %q", got)
	}
}

func trimmed(s string) string {
	for len(s) > 0 && (s[0] == ' ' || s[len(s)-1] == '\n') {
		if s[0] == ' ' {
			s = s[1:]
		} else {
			s = s[:len(s)-1]
		}
	}
	return s
}
