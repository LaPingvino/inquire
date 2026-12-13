package typeset

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/pdfw/sysfont"
)

// Characters no font has are said by their code points: those only a
// colour font has apart, naming it (its pictures are not drawn).
func TestMissingWarnings(t *testing.T) {
	colour := func(rs []rune) map[rune]sysfont.ColourFont {
		out := map[rune]sysfont.ColourFont{}
		for _, r := range rs {
			if r == '💡' || r == '📌' {
				out[r] = sysfont.ColourFont{Family: "Noto Color Emoji", Table: "CBDT"}
			}
		}
		return out
	}
	got := missingWarnings([]rune("💡\U0010FFFD📌"), colour)
	if len(got) != 2 {
		t.Fatalf("%d warnings: %q", len(got), got)
	}
	if want := "no font has \U0010FFFD (U+10FFFD), neither the text's nor any on this computer"; !strings.HasPrefix(got[0], want) {
		t.Errorf("got %q, want it to begin %q", got[0], want)
	}
	if want := "💡 (U+1F4A1), 📌 (U+1F4CC): only in Noto Color Emoji, a colour font (CBDT pictures)"; !strings.HasPrefix(got[1], want) {
		t.Errorf("got %q, want it to begin %q", got[1], want)
	}
	if missingWarnings(nil, colour) != nil {
		t.Error("warned of nothing missing")
	}
	many := missingWarnings([]rune("\U000F0001\U000F0002\U000F0003\U000F0004\U000F0005\U000F0006\U000F0007"+
		"\U000F0008\U000F0009\U000F000A\U000F000B\U000F000C\U000F000D\U000F000E"), nil)
	if len(many) != 1 || !strings.Contains(many[0], "(U+F000C), and 2 more, neither") {
		t.Errorf("fourteen missing: %q", many)
	}
}
