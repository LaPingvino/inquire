package typeset

import (
	"bytes"
	"image"
	"image/draw"
	"image/png"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/canvas"
)

// inkBox is the box of img's dark pixels between x0 and x1, and whether
// there are any.
func inkBox(img *image.RGBA, x0, x1 int) (image.Rectangle, bool) {
	var box image.Rectangle
	found := false
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := max(x0, b.Min.X); x < min(x1, b.Max.X); x++ {
			if c := img.RGBAAt(x, y); int(c.R)+int(c.G)+int(c.B) < 3*128 {
				if p := image.Rect(x, y, x+1, y+1); found {
					box = box.Union(p)
				} else {
					box, found = p, true
				}
			}
		}
	}
	return box, found
}

// arabicFace is an Arabic face prose may print in: the computer's own
// choice (systemArabic), or a family's files found by fontconfig.
type arabicFace struct {
	name          string
	regular, bold []byte
}

// arabicFamilies are the faces the Arabic tests print in, each where the
// computer has it: those an Arabic text is likely to get (Noto Sans
// Arabic builds its letters from dotless ones and their dots, glyphs no
// character names; Noto Naskh and Amiri are calligraphic, with ligatures
// and stacked marks; DejaVu Sans maps its forms to presentation forms).
var arabicFamilies = []string{"Noto Sans Arabic", "Noto Naskh Arabic", "Amiri", "DejaVu Sans"}

// familyFile is the file of a family's face, regular or bold, as
// fontconfig matches it; nil if it has none (or no fontconfig).
func familyFile(family string, bold bool) []byte {
	if _, err := exec.LookPath("fc-match"); err != nil {
		return nil
	}
	weight := "regular"
	if bold {
		weight = "bold"
	}
	out, err := exec.Command("fc-match", "-f", "%{file}|%{family}",
		family+":weight="+weight+":slant=roman:width=normal").Output()
	if err != nil {
		return nil
	}
	path, families, _ := strings.Cut(string(out), "|")
	if !slices.Contains(strings.Split(families, ","), family) ||
		!strings.HasSuffix(strings.ToLower(path), ".ttf") && !strings.HasSuffix(strings.ToLower(path), ".otf") {
		return nil // (another family: fontconfig's nearest)
	}
	data, _ := os.ReadFile(path)
	return data
}

// arabicFaces are the faces the computer has of arabicFamilies, after
// its own choice ("system").
func arabicFaces() []arabicFace {
	var out []arabicFace
	if r, b := systemArabic(""); r != nil {
		out = append(out, arabicFace{"system", r, b})
	}
	for _, fam := range arabicFamilies {
		if r := familyFile(fam, false); r != nil {
			out = append(out, arabicFace{fam, r, familyFile(fam, true)})
		}
	}
	return out
}

// forEachArabicFace runs test in each face the computer has; Noto Sans
// Arabic must be among them where fontconfig lists it.
func forEachArabicFace(t *testing.T, test func(t *testing.T, f PDFFonts)) {
	faces := arabicFaces()
	if len(faces) == 0 {
		t.Skip("no Arabic face on this computer: Arabic is in Courier Badi")
	}
	for _, af := range faces {
		t.Run(strings.ReplaceAll(af.name, " ", ""), func(t *testing.T) {
			test(t, PDFFonts{arabic: [2][]byte{af.regular, af.bold}})
		})
	}
}

// pdfPage is the top of a PDF's first page rendered by Poppler (pdftoppm) at scale
// pixels a point; nil if it has no pdftoppm.
func pdfPage(t *testing.T, pdf []byte, scale int) *image.RGBA {
	t.Helper()
	if _, err := exec.LookPath("pdftoppm"); err != nil {
		return nil
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "page.pdf")
	if err := os.WriteFile(file, pdf, 0o644); err != nil {
		t.Fatal(err)
	}
	// (the page's top, where the text starts)
	out, err := exec.Command("pdftoppm", "-png", "-r", strconv.Itoa(72*scale), "-f", "1", "-l", "1", "-singlefile",
		"-x", "0", "-y", "0", "-W", strconv.Itoa(600*scale), "-H", strconv.Itoa(160*scale), file,
		filepath.Join(dir, "page")).CombinedOutput()
	if err != nil {
		t.Fatalf("pdftoppm: %v %s", err, out)
	}
	data, err := os.ReadFile(filepath.Join(dir, "page.png"))
	if err != nil {
		t.Fatal(err)
	}
	src, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(src.Bounds())
	draw.Draw(img, img.Bounds(), src, src.Bounds().Min, draw.Src)
	return img
}

// Arabic beside Latin is as large as it and on its baseline, in each
// proportional Arabic face of the computer's: printed as the face's own
// shaping gives its glyphs (canvas.Shaper.CellArabic), not in Courier
// Badi, whose Arabic is drawn for a monospaced cell (its lam-alef 0.53
// em high where the text's H is 0.7, its foot 0.11 em above the
// baseline). The letters seen are lam-alef (سلا), which have no
// descender: their ink's foot is the baseline. Measured on the page as
// drawn (what render --png shows) and on the PDF as Poppler renders it.
func TestPDFArabicBesideLatin(t *testing.T) {
	forEachArabicFace(t, func(t *testing.T, f PDFFonts) {
		var b bytes.Buffer
		drawing, err := FromMarkdown("Hxx سلا Hxx").WritePDF(&b, f)
		if err != nil {
			t.Fatal(err)
		}
		const scale = 8
		var latin *canvas.Text
		ax0, ax1 := math.Inf(1), math.Inf(-1)
		for _, m := range drawing.Pages[0].Marks {
			tx, ok := m.(canvas.Text)
			if !ok {
				continue
			}
			switch {
			case latin == nil && strings.HasPrefix(tx.Text, "H"):
				latin = &tx
			case strings.HasPrefix(tx.Font, faceArabic):
				ax0, ax1 = math.Min(ax0, tx.X), math.Max(ax1, tx.X+tx.Width)
			case strings.IndexFunc(tx.Text, rtlLetter) >= 0:
				t.Errorf("%q is in %q, not the computer's Arabic face", tx.Text, tx.Font)
			}
		}
		if latin == nil || ax1 < ax0 {
			t.Fatal("no Latin or no Arabic drawn")
		}
		pages := map[string]*image.RGBA{"drawn": drawing.Image(0, scale)}
		if img := pdfPage(t, b.Bytes(), scale); img != nil {
			pages["PDF"] = img
		}
		for name, img := range pages {
			hBox, ok := inkBox(img, int(latin.X*scale), int(math.Ceil((latin.X+latin.Width)*scale)))
			// (the Arabic's glyph runs start at their glyphs: the word's
			// cell is from its first run to its last's end, give or take
			// a mark)
			aBox, ok2 := inkBox(img, int((ax0-1)*scale), int(math.Ceil((ax1+1)*scale)))
			if !ok || !ok2 {
				t.Fatalf("%s: no ink for the Latin or the Arabic", name)
			}
			em := latin.Size * scale
			base := float64(hBox.Max.Y) // the Latin's foot: its baseline
			capH, arH := base-float64(hBox.Min.Y), base-float64(aBox.Min.Y)
			t.Logf("%s: H %.3f em, the Arabic %.3f em high, its foot %+.3f em from the baseline",
				name, capH/em, arH/em, (float64(aBox.Max.Y)-base)/em)
			if arH < 0.85*capH || arH > 1.35*capH {
				t.Errorf("%s: the Arabic is %.2f em high beside an H of %.2f em", name, arH/em, capH/em)
			}
			if d := float64(aBox.Max.Y) - base; math.Abs(d) > 0.08*em {
				t.Errorf("%s: the Arabic's foot is %.2f em from the Latin's baseline (down: positive)", name, d/em)
			}
		}
	})
}

// Arabic printed as glyphs reads back as written (pdftotext): letters
// joined, a lam-alef ligature's letters in their order, vowels after
// their letters (the fatha of لَا after the lam, of لاَ after the alef),
// Persian's own letters (پ چ ژ گ, its yeh U+06CC and keheh U+06A9, not
// Arabic's yeh, alef maksura or kaf) and its ZWNJ.
func TestPDFArabicReadBack(t *testing.T) {
	if _, err := exec.LookPath("pdftotext"); err != nil {
		t.Skip("no pdftotext")
	}
	if runtime.GOOS == "windows" {
		t.Skip("Windows' pdftotext splits pointed words at their marks") // (as TestPDFRightToLeft)
	}
	lines := []string{"Hxx سلا Hxx", "لَا لاَ", "بِسْمِ اللَّهِ", "می\u200cخواهم بروم پچژگیک"}
	forEachArabicFace(t, func(t *testing.T, f PDFFonts) {
		var b bytes.Buffer
		if _, err := FromMarkdown(strings.Join(lines, "\n\n")).WritePDF(&b, f); err != nil {
			t.Fatal(err)
		}
		file := filepath.Join(t.TempDir(), "arabic.pdf")
		if err := os.WriteFile(file, b.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := exec.Command("pdftotext", "-enc", "UTF-8", file, "-").Output()
		if err != nil {
			t.Fatal(err)
		}
		read := strings.Map(func(r rune) rune {
			if r >= 0x202A && r <= 0x202E { // pdftotext's embedding controls
				return -1
			}
			return r
		}, string(out))
		for _, want := range lines[1:] {
			if !strings.Contains(read, want) {
				t.Errorf("pdftotext reads without %q (%+q):\n%s", want, want, read)
			}
		}
		if !strings.Contains(read, "سلا") {
			t.Errorf("pdftotext reads without سلا:\n%s", read)
		}
		if strings.ContainsAny(read, "يىك") {
			t.Errorf("Persian read back in Arabic's letters (yeh, alef maksura, kaf):\n%+q", read)
		}
	})
}

// Code's Arabic stays in Courier Badi, composed (presentation forms) as
// Lexington's screenplay PDF composes it: printing Arabic as glyphs is
// for a proportional face of the computer's.
func TestPDFArabicCodeInCourierBadi(t *testing.T) {
	_, d := written(t, FromMarkdown("Code `سلا` here\n"))
	found := false
	for _, m := range d.Pages[0].Marks {
		if tx, ok := m.(canvas.Text); ok && strings.ContainsRune(tx.Text, 'ﻼ') { // lam-alef, final
			found = true
			if !strings.HasPrefix(tx.Font, faceMono) {
				t.Errorf("the code's Arabic is in %q, not Courier Badi", tx.Font)
			}
		}
	}
	if !found {
		t.Error("the code's lam-alef is not printed as its presentation form in Courier Badi")
	}
}

// Signs beside Arabic in a paragraph read left to right print at the
// line's level, not turned around with the Arabic: "(سلام)." shows its
// brackets either side of the word, the period after them. Arabic's
// digits are in the Arabic face too, not in Courier Badi.
func TestPDFArabicSignsBeside(t *testing.T) {
	forEachArabicFace(t, func(t *testing.T, f PDFFonts) {
		var b bytes.Buffer
		drawing, err := FromMarkdown("Say (سلام). here, سال ۱۴۰۳ and ٢٠٢٤.").WritePDF(&b, f)
		if err != nil {
			t.Fatal(err)
		}
		ax0, ax1 := math.Inf(1), math.Inf(-1)
		var signs []canvas.Text
		for _, m := range drawing.Pages[0].Marks {
			tx, ok := m.(canvas.Text)
			if !ok {
				continue
			}
			if strings.ContainsAny(tx.Text, "۱۴۰۳٢٠٤") && !strings.HasPrefix(tx.Font, faceArabic) {
				t.Errorf("the digits %q are in %q, not the Arabic face", tx.Text, tx.Font)
			}
			switch {
			case strings.ContainsAny(tx.Text, "().") && tx.X < 150:
				signs = append(signs, tx)
			case strings.HasPrefix(tx.Font, faceArabic) && tx.X < 150 && !strings.ContainsAny(tx.Text, "().") && ax0 == math.Inf(1):
				ax0, ax1 = tx.X, tx.X+tx.Width
			case strings.HasPrefix(tx.Font, faceArabic) && tx.X < ax1+2 && !strings.ContainsAny(tx.Text, "()."):
				ax0, ax1 = math.Min(ax0, tx.X), math.Max(ax1, tx.X+tx.Width)
			}
		}
		if len(signs) == 0 || ax1 < ax0 {
			t.Fatal("no signs or no Arabic drawn")
		}
		for _, s := range signs {
			for i, r := range s.Text {
				x := s.X + s.Width*float64(i)/float64(len(s.Text))
				switch {
				case r == '(' && x > ax0:
					t.Errorf("( at %.1f, right of the Arabic (%.1f–%.1f)", x, ax0, ax1)
				case (r == ')' || r == '.') && x < ax1-0.5:
					t.Errorf("%c at %.1f, left of the Arabic's end (%.1f)", r, x, ax1)
				}
			}
		}
	})
}
