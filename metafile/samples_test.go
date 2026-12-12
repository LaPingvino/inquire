package metafile

import (
	"os"

	"path/filepath"
	"testing"

	"github.com/LaPingvino/inquire/canvas"
)

// TestSamples paints every metafile in $METAFILE_SAMPLES to PNGs in
// $METAFILE_OUT (a look at real files; skipped without them).
func TestSamples(t *testing.T) {
	dir, out := os.Getenv("METAFILE_SAMPLES"), os.Getenv("METAFILE_OUT")
	if dir == "" || out == "" {
		t.Skip("METAFILE_SAMPLES and METAFILE_OUT not set")
	}
	files, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		data, err := os.ReadFile(filepath.Join(dir, f.Name()))
		if err != nil {
			t.Fatal(err)
		}
		pic, err := Decode(data)
		if err != nil {
			t.Logf("%s: %v", f.Name(), err)
			continue
		}
		png, err := pic.PNG(96)
		if err != nil {
			t.Logf("%s: %v", f.Name(), err)
			continue
		}
		t.Logf("%s: %s %.0fx%.0fpt, %d ops, skipped %v", f.Name(), pic.Kind, pic.W, pic.H, len(pic.ops), pic.Skipped)
		if err := os.WriteFile(filepath.Join(out, f.Name()+".png"), png, 0o644); err != nil {
			t.Fatal(err)
		}
		doc := canvas.NewDocSize(pic.W, pic.H)
		doc.AddPage()
		pic.Draw(doc, 0, 0, pic.W, pic.H)
		pf, err := os.Create(filepath.Join(out, f.Name()+".pdf"))
		if err != nil {
			t.Fatal(err)
		}
		if err := doc.Output(pf); err != nil {
			t.Errorf("%s: pdf: %v", f.Name(), err)
		}
		pf.Close()
	}
}
