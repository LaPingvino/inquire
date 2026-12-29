package pdfread

import (
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// inkImage is a white page with one black bar of "ink" on it: enough
// for the model-less baseline to find its bounding box.
func inkImage() image.Image {
	img := image.NewGray(image.Rect(0, 0, 400, 100))
	for y := range 100 {
		for x := range 400 {
			img.SetGray(x, y, color.Gray{Y: 255})
		}
	}
	for y := 40; y < 60; y++ {
		for x := 50; x < 350; x++ {
			img.SetGray(x, y, color.Gray{Y: 0})
		}
	}
	return img
}

// fakeTesseract is a tesseract program that only answers --list-langs,
// with eng and fas data.
func fakeTesseract(t *testing.T) *Tesseract {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell script fake")
	}
	path := filepath.Join(t.TempDir(), "tesseract")
	script := "#!/bin/sh\necho 'List of available languages in \"/fake\" (2):'\necho eng\necho fas\n"
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return &Tesseract{Path: path}
}

func TestPreferredOCR(t *testing.T) {
	model := []byte("not really a model")
	installed := func(tess *Tesseract) func() (*Tesseract, bool) {
		return func() (*Tesseract, bool) { return tess, tess != nil }
	}
	cases := []struct {
		name     string
		tess     *Tesseract
		model    []byte
		language string
		want     string // "tesseract", "builtin", "none"
	}{
		{"installed, no language", fakeTesseract(t), model, "", "tesseract"},
		{"installed, has the language", fakeTesseract(t), model, "fa", "tesseract"},
		{"installed, lacks the language, model supplied", fakeTesseract(t), model, "he", "builtin"},
		{"installed, lacks the language, no model", fakeTesseract(t), nil, "he", "tesseract"},
		{"not installed, model supplied", nil, model, "en", "builtin"},
		{"not installed, no model", nil, nil, "en", "none"},
	}
	for _, c := range cases {
		ocr, ok := preferredOCR(installed(c.tess), c.model, c.language)
		switch c.want {
		case "none":
			if ok || ocr != nil {
				t.Errorf("%s: got %v, %v; want none", c.name, ocr, ok)
			}
		case "tesseract":
			if !ok {
				t.Errorf("%s: got none, want tesseract", c.name)
			} else if _, is := ocr.(*Tesseract); !is {
				t.Errorf("%s: got %T, want *Tesseract", c.name, ocr)
			}
		case "builtin":
			if !ok {
				t.Errorf("%s: got none, want builtin", c.name)
			} else if _, is := ocr.(StructuredOCR); !is {
				t.Errorf("%s: got %T, want a StructuredOCR (BuiltinOCR)", c.name, ocr)
			}
		}
		if ok {
			if _, is := ocr.(ResolutionOCR); !is {
				t.Errorf("%s: %T is no ResolutionOCR", c.name, ocr)
			}
		}
	}
}

// Without a model the built-in engine is tompouce's honest baseline:
// it says so in the warnings, and its hOCR still parses through the
// same HOCRLines the Tesseract output goes through.
func TestBuiltinOCRNoModel(t *testing.T) {
	b := NewBuiltinOCR(nil, "en")
	ctx := context.Background()

	page, err := b.ReadPage(ctx, inkImage(), 300)
	if err != nil {
		t.Fatal(err)
	}
	if page.DPI != 300 {
		t.Errorf("DPI = %v, want 300", page.DPI)
	}
	if len(page.Warnings) == 0 {
		t.Error("no warnings: the model-less baseline must say it read nothing real")
	}

	hocr, err := b.HOCRAt(ctx, inkImage(), 300)
	if err != nil {
		t.Fatal(err)
	}
	lines := HOCRLines(1, hocr, 300)
	if len(lines) == 0 || !strings.Contains(lines[0].Runs[0].Text, "tompouce") {
		t.Errorf("HOCRLines of baseline hOCR = %+v, want the baseline word", lines)
	}

	if info := b.Info(); info.Name != "tompouce" || info.Language != "en" || info.ModelHash != "" {
		t.Errorf("Info = %+v, want tompouce/en/no model hash", info)
	}
	if err := b.Close(ctx); err != nil {
		t.Fatal(err)
	}
}

// A supplied model that is not a runnable LSTM model is an error,
// never a silent fall back to the baseline.
func TestBuiltinOCRBadModel(t *testing.T) {
	b := NewBuiltinOCR([]byte("garbage, not traineddata"), "en")
	if _, err := b.HOCR(context.Background(), inkImage()); err == nil {
		t.Error("garbage model: got no error")
	}
	if info := b.Info(); info.ModelHash == "" {
		t.Error("Info.ModelHash empty with a model supplied")
	}
}

// The real-model read, against a caller-supplied model and page: the
// library embeds no model and the test suite carries no 4.11 MB
// fixture, so this runs only where INQUIRE_OCR_TRAINEDDATA and
// INQUIRE_OCR_PAGE name them (tompouce's own testdata/eng.traineddata
// and testdata/page.png are the pair this was proven with; the page
// is a screenplay fixture whose speakers are ANNA and BRAM).
func TestBuiltinOCRRealModel(t *testing.T) {
	modelPath, pagePath := os.Getenv("INQUIRE_OCR_TRAINEDDATA"), os.Getenv("INQUIRE_OCR_PAGE")
	if modelPath == "" || pagePath == "" {
		t.Skip("INQUIRE_OCR_TRAINEDDATA / INQUIRE_OCR_PAGE not set")
	}
	model, err := os.ReadFile(modelPath)
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(pagePath)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}

	b := NewBuiltinOCR(model, "en")
	hocr, err := b.HOCRAt(context.Background(), img, 300)
	if err != nil {
		t.Fatal(err)
	}
	var text strings.Builder
	for _, l := range HOCRLines(1, hocr, 300) {
		for _, r := range l.Runs {
			text.WriteString(r.Text)
			text.WriteByte(' ')
		}
	}
	if !strings.Contains(text.String(), "ANNA") && !strings.Contains(text.String(), "BRAM") {
		t.Errorf("read %q, want a speaker name from the fixture page", text.String())
	}
	if info := b.Info(); info.ModelHash == "" || info.ModelVersion == "" {
		t.Errorf("Info = %+v, want model hash and version", info)
	}

	// The structured path on the same page: confidence and
	// alternatives survive into Lines (the hOCR border drops both).
	page, err := b.ReadPage(context.Background(), img, 300)
	if err != nil {
		t.Fatal(err)
	}
	lines := StructuredLines(1, page)
	conf, alts := 0, 0
	for _, l := range lines {
		if l.Confidence > 0 {
			conf++
		}
		for _, r := range l.Runs {
			for _, s := range r.Spans {
				alts += len(s.Alternatives)
			}
		}
	}
	if len(lines) == 0 || conf == 0 {
		t.Errorf("structured lines = %d, %d with confidence; want both > 0", len(lines), conf)
	}
	if alts == 0 {
		t.Error("no alternatives on any span: Alternatives=2 not reaching the decoder")
	}
}
