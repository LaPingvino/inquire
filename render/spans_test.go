package render

import (
	"io"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

// A spanned cell is set across its columns: a word too wide for one
// column but not for the two together is set whole, where the same
// word in one column alone is broken.
func TestSpannedCellSetAcrossColumns(t *testing.T) {
	word := strings.Repeat("w", 20)
	spanned := "{columns=\"4cm 4cm\"}\n| a | b |\n|---|---|\n| " + word + " | > |\n"
	plain := "{columns=\"4cm 4cm\"}\n| a | b |\n|---|---|\n| " + word + " | x |\n"
	overflow := func(src string) bool {
		b, err := bundle.Parse(src)
		if err != nil {
			t.Fatal(err)
		}
		res, err := PDF(b, io.Discard, Options{})
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range res.Lines {
			if l.Kind == "overflow" && strings.Contains(l.Note, word[:20]) {
				return true
			}
		}
		return false
	}
	if !overflow(plain) {
		t.Fatal("the word fits one column: the test would prove nothing")
	}
	if overflow(spanned) {
		t.Error("the spanned cell's word was broken: it was not set across its columns")
	}
}
