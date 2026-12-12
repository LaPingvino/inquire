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

// Named lists and counters (docs/DESIGN.md §3.9): a name used once, an
// undefined counter used once, a continued list written from another
// number than it goes on with.
func TestNumberingWarnings(t *testing.T) {
	for _, c := range []struct {
		src   string
		codes []string
	}{
		{"{list=steps}\n1. a\n2. b\n\nText.\n\n{list=steps}\n3. c\n", nil},
		{"{list=steps}\n1. a\n2. b\n\nText.\n\n{list=step}\n3. c\n", []string{"list_name_once", "list_name_once"}},
		{"{list=steps}\n1. a\n2. b\n\nText.\n\n{list=steps}\n1. c\n", []string{"list_continues"}},
		{"{numbering=figur}\nA cat.\n", []string{"counter_once"}},
		{"+++\n[styles.numbering.figur]\nformat = [\"Fig. %1\"]\n+++\n{numbering=figur}\nA cat.\n", nil},
		{"{numbering=figure}\nA cat.\n\n{numbering=figure}\nA dog.\n", nil},
	} {
		b, err := bundle.ParseAs(c.src, bundle.Djot)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, p := range Run(b) {
			switch p.Code {
			case "list_name_once", "counter_once", "list_continues":
				got = append(got, p.Code)
			}
		}
		if strings.Join(got, " ") != strings.Join(c.codes, " ") {
			t.Errorf("%q: %v, want %v", c.src, got, c.codes)
		}
	}
}

// A book spelling bold the Markdown way throughout gets one warning a
// kind, at its first block, with the count and the first few blocks.
func TestDialectSpellingOnce(t *testing.T) {
	var src strings.Builder
	for range 40 {
		src.WriteString("Some **bold** here.\n\n")
	}
	src.WriteString("And ~~gone~~.\n")
	b, err := bundle.ParseAs(src.String(), bundle.Djot)
	if err != nil {
		t.Fatal(err)
	}
	var got []Problem
	for _, p := range Run(b) {
		if p.Code == "dialect_spelling" {
			got = append(got, p)
		}
	}
	if len(got) != 2 {
		t.Fatalf("%d warnings: %v", len(got), got)
	}
	if !strings.Contains(got[0].Message, "(in 40 blocks: ") || !strings.HasSuffix(got[0].Message, ", …)") ||
		!strings.HasPrefix(got[0].Message, "**x**") || strings.Count(got[0].Message, ",") != 5 {
		t.Errorf("bold: %s at %s", got[0].Message, got[0].Address)
	}
	if strings.Contains(got[1].Message, "blocks") {
		t.Errorf("strike once: %s", got[1].Message)
	}
}
