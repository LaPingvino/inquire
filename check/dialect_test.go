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

// An ordered item whose written number Djot does not read (a list goes
// on across a blank line) is said; the "1. 1. 1." way of writing, a
// list with the right numbers and lists kept apart are not.
func TestListNumberIgnored(t *testing.T) {
	for _, c := range []struct {
		src   string
		wants int
	}{
		{"1. one\n2. two\n\n4. four\n5. five\n", 1},
		{"a. alpha\nb. beta\n\ni. roman\nii. roman\n", 1},
		{"1. one\n\n2. two\n\n3. three\n", 0},
		{"1. one\n\n1. two\n\n1. three\n", 0},
		{"1. one\n2. two\n\n{% a new list %}\n4. four\n", 0},
		{"1. one\n\n   5. sub\n   6. sub\n2. two\n", 0},
		{"- a\n- b\n\n- c\n", 0},
	} {
		b, err := bundle.ParseAs(c.src, bundle.Djot)
		if err != nil {
			t.Fatal(err)
		}
		got := 0
		for _, p := range Run(b) {
			if p.Code == "list_number" {
				got++
			}
		}
		if got != c.wants {
			t.Errorf("%q: %d warnings, want %d", c.src, got, c.wants)
		}
	}
}
