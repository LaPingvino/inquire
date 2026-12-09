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
