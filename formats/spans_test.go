package formats

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/model"
)

const spanDoc = "| a | b | c |\n|---|---|---|\n| wide | > | d |\n| ^ | ^ | f |\n"

func tableOf(t *testing.T, path string) *model.Block {
	t.Helper()
	b, err := ReadFile(path, Options{Passthrough: true})
	if err != nil {
		t.Fatal(err)
	}
	var tb *model.Block
	model.Walk(b.Doc.Blocks, func(bl, _ *model.Block) bool {
		if bl.Kind == model.Table {
			tb = bl
		}
		return true
	})
	if tb == nil {
		t.Fatalf("%s: no table read back", path)
	}
	return tb
}

// Spans are carried by the formats that have them (HTML, Word,
// OpenDocument, man) and degrade without loss of text — and with a
// warning — in the ones that do not.
func TestSpanFormats(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "s.dj")
	if err := os.WriteFile(in, []byte(spanDoc), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, out := range []string{"s.html", "s.docx", "s.odt", "s.1"} {
		p := filepath.Join(dir, out)
		if err := Convert(in, p, Options{}); err != nil {
			t.Fatalf("%s: %v", out, err)
		}
		tb := tableOf(t, p)
		if got := tb.CellSpanAt(1, 0); got != (model.CellSpan{Cols: 2, Rows: 2}) {
			t.Errorf("%s back: span = %v, want 2x2 (spans %+v)", out, got, tb.Spans)
		}
	}
	// LaTeX has no spans: the text survives once, the loss is reported.
	var warns []string
	tex := filepath.Join(dir, "s.tex")
	if err := Convert(in, tex, Options{Warn: func(s string) { warns = append(warns, s) }}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(tex)
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(data), "wide"); n != 1 {
		t.Errorf("the spanned cell's text appears %d times in the .tex, want 1", n)
	}
	joined := strings.Join(warns, " ")
	if !strings.Contains(joined, "span") {
		t.Errorf("no span loss reported for LaTeX: %v", warns)
	}
	// ...and a span-carrying format reports none.
	warns = nil
	if err := Convert(in, filepath.Join(dir, "s2.html"), Options{Warn: func(s string) { warns = append(warns, s) }}); err != nil {
		t.Fatal(err)
	}
	for _, w := range warns {
		if strings.Contains(w, "span") {
			t.Errorf("HTML reported a span loss: %s", w)
		}
	}
}
