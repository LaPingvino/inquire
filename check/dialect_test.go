package check

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

func TestDialectSpelling(t *testing.T) {
	for _, c := range []struct {
		d          bundle.Dialect
		src, wants string // wants: the marks warned of, in order
	}{
		{bundle.Djot, "Some *strong* and _emph_ and `**code**`.\n", ""},
		{bundle.Djot, "Some **bold** and *meant italic*.\n\nAnd __more__, ~~gone~~ and {~~a~>b~~}.\n", "**x** *x* __x__ ~~x~~"},
		{bundle.Djot, "* * *\n\n- *a*\n", ""},
		{bundle.Markdown, "Some *emph*, **bold**, ~~gone~~ and {--del--}.\n", ""},
		{bundle.Markdown, "Djot's {-strike-} and in{_word_}.\n\n```\n{-code-}\n```\n", "{-x-} {_x_}"},
	} {
		b, err := bundle.ParseAs(c.src, c.d)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, p := range Run(b) {
			if p.Code == "dialect_spelling" {
				got = append(got, strings.Fields(p.Message)[0])
			}
		}
		if strings.Join(got, " ") != c.wants {
			t.Errorf("%s %q: %v, want %s", c.d, c.src, got, c.wants)
		}
	}
}
