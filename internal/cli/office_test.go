package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/LaPingvino/inquire/internal/office/officetest"
)

// A client's file through a bundle folder and back: unedited it is the
// same file; one set changes only the body part.
func TestConvertOffice(t *testing.T) {
	for _, ext := range []string{".docx", ".odt"} {
		src := filepath.Join("..", "office", "testdata", "client"+ext)
		orig, err := os.ReadFile(src)
		if err != nil {
			t.Fatal(err)
		}
		dir := t.TempDir()
		folder := filepath.Join(dir, "client")
		if _, e, code := run(t, "", "convert", src, folder); code != 0 {
			t.Fatalf("convert in: %s", e)
		}
		same := filepath.Join(dir, "same"+ext)
		if _, e, code := run(t, "", "convert", folder, same); code != 0 {
			t.Fatalf("convert out: %s", e)
		}
		back, _ := os.ReadFile(same)
		officetest.SameParts(t, orig, back)
		if _, e, code := run(t, "Edited text.", "set", folder, "#p4"); code != 0 {
			t.Fatalf("set: %s", e)
		}
		edited := filepath.Join(dir, "edited"+ext)
		if _, e, code := run(t, "", "convert", folder, edited); code != 0 {
			t.Fatalf("convert edited: %s", e)
		}
		data, _ := os.ReadFile(edited)
		_, a := officetest.Parts(t, orig)
		_, b := officetest.Parts(t, data)
		for n := range a {
			changed := !bytes.Equal(a[n], b[n])
			if changed != (n == "word/document.xml" || n == "content.xml") {
				t.Errorf("%s: changed %v", n, changed)
			}
		}
	}
}

// convert keeps an office package only where it serves: the same format
// out, or a bundle that keeps it for a later export.
func TestKeepsPackage(t *testing.T) {
	for _, c := range []struct {
		in, out string
		want    bool
	}{
		{"a.docx", "b.docx", true}, {"a.odt", "b.ODT", true}, {"a.pptx", "deck.pptx", true},
		{"a.docx", "b.inq", true}, {"a.docx", "folder", true},
		{"a.docx", "b.md", false}, {"a.docx", "b.dj", false}, {"a.docx", "b.odt", false}, {"a.odp", "b.pptx", false},
	} {
		if got := keepsPackage(c.in, c.out); got != c.want {
			t.Errorf("%s → %s: %v", c.in, c.out, got)
		}
	}
}
