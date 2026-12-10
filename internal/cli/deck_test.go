package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/LaPingvino/inquire/internal/office/officetest"
)

// A deck through a bundle folder and back: unedited it is the same
// file; one set changes only the slide that holds the block.
func TestConvertDeck(t *testing.T) {
	deck := "+++\n[meta]\nkind = \"slides\"\n+++\n# Talk\n\nBy someone\n\n## One\n\n- a\n- b\n\n## Two\n\nText.\n"
	for _, c := range []struct{ ext, part string }{{".pptx", "ppt/slides/slide3.xml"}, {".odp", "content.xml"}} {
		dir := t.TempDir()
		dj := filepath.Join(dir, "talk.dj")
		if err := os.WriteFile(dj, []byte(deck), 0o644); err != nil {
			t.Fatal(err)
		}
		src := filepath.Join(dir, "talk"+c.ext)
		if _, e, code := run(t, "", "convert", dj, src); code != 0 {
			t.Fatalf("convert out: %s", e)
		}
		orig, _ := os.ReadFile(src)
		folder := filepath.Join(dir, "talk")
		if _, e, code := run(t, "", "convert", src, folder); code != 0 {
			t.Fatalf("convert in: %s", e)
		}
		same := filepath.Join(dir, "same"+c.ext)
		if _, e, code := run(t, "", "convert", folder, same); code != 0 {
			t.Fatalf("convert back: %s", e)
		}
		back, _ := os.ReadFile(same)
		officetest.SameParts(t, orig, back)
		if _, e, code := run(t, "Edited text.", "set", folder, "#s3-1"); code != 0 {
			t.Fatalf("set: %s", e)
		}
		edited := filepath.Join(dir, "edited"+c.ext)
		if _, e, code := run(t, "", "convert", folder, edited); code != 0 {
			t.Fatalf("convert edited: %s", e)
		}
		data, _ := os.ReadFile(edited)
		_, a := officetest.Parts(t, orig)
		_, b := officetest.Parts(t, data)
		for n := range a {
			if changed := !bytes.Equal(a[n], b[n]); changed != (n == c.part) {
				t.Errorf("%s %s: changed %v", c.ext, n, changed)
			}
		}
	}
}
