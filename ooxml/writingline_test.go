package ooxml

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

// A writing line longer than the measure gets the letter spacing that
// sets it in one line, as InQuire's PDF does; read back, the spacing is
// dropped (it is worked out anew each time) and the underscores are all
// there (finding 091 §7).
func TestWritingLineFitted(t *testing.T) {
	src := "+++\n[layout.page]\npaper = \"360pt×576pt\"\nmargins = \"24pt\"\n+++\nAbove.\n\n" + strings.Repeat("_", 80) + "\n\n__________\n"
	b, err := bundle.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := Export(b, &out); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(out.Bytes()), int64(out.Len()))
	if err != nil {
		t.Fatal(err)
	}
	f, err := zr.Open("word/document.xml")
	if err != nil {
		t.Fatal(err)
	}
	x, _ := io.ReadAll(f)
	if n := strings.Count(string(x), "<w:spacing w:val=\"-"); n != 1 {
		t.Errorf("negative letter spacings written: %d, want 1 (the long line's)", n)
	}
	back, err := Read(out.Bytes(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(back.Content, "letter-spacing") {
		t.Errorf("the fitted spacing read back:\n%s", back.Content)
	}
	if !strings.Contains(back.Content, strings.Repeat("_", 80)+"\n") || !strings.Contains(back.Content, "\n__________\n") {
		t.Errorf("the writing lines not read back as they were:\n%s", back.Content)
	}
}
