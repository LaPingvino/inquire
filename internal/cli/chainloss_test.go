package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// convert says what a frame chain loses in a word processor: the boxes
// fixed to InQuire's pages; in a DOCX whose text has notes, no chain.
func TestConvertSaysChainLosses(t *testing.T) {
	dir := t.TempDir()
	src := `+++
[[layout.master.Default.frames]]
name = "col"
x = "2cm"
y = "2cm"
w = "8cm"
h = "25cm"
flow = "main"
+++

Text with a note.[^n]

[^n]: The note.
`
	dj := filepath.Join(dir, "a.dj")
	if err := os.WriteFile(dj, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	for out, want := range map[string]string{"a.odt": "stays hidden in the last box", "a.docx": "Word allows in no text box"} {
		if _, e, code := run(t, "", "convert", dj, filepath.Join(dir, out)); code != 0 || !strings.Contains(e, want) {
			t.Errorf("%s: %d, %q", out, code, e)
		}
	}
}
