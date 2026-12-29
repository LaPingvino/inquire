package canvas

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/go-text/typesetting/di"
	gofont "github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/language"
	"github.com/go-text/typesetting/shaping"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"

	font "github.com/LaPingvino/inquire/hostfonts/courierbadi"
)

// TestArabicShapedAsHarfBuzz is the proof of the shaping: for every line
// of Hekaya's own samples, in each of Courier Badi's faces, the glyphs the
// PDF prints (the characters compose gives, through the font's cmap, as
// gofpdf maps them) are the glyphs HarfBuzz shapes the line into with the
// font's own features, in logical order (joiners, which print nothing,
// left out).
func TestArabicShapedAsHarfBuzz(t *testing.T) {
	files, _ := filepath.Glob("testdata/hekaya/*.hekaya")
	if len(files) == 0 {
		t.Fatal("no samples")
	}
	var lines []string
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range strings.Split(string(b), "\n") {
			if HasArabic(l) {
				lines = append(lines, strings.TrimSpace(l))
			}
		}
	}
	lines = append(lines, "لا إله إلا الله", "سَمِيرٌ يَمْشِي", "يا سمير!", "(بهدوء) مش عايز؟", "مي\u200cخواهم")
	for _, style := range []string{"", "B", "I", "BI"} {
		data := font.GetFont(font.CourierPrimeName, style)
		s := newShaper(data)
		face, _ := gofont.ParseTTF(bytes.NewReader(data))
		sf, _ := sfnt.Parse(data)
		var buf sfnt.Buffer
		var sh shaping.HarfbuzzShaper
		checked := 0
		for _, l := range lines {
			got, n := s.Shape(l)
			if n != 0 {
				t.Errorf("%s %q: %d letters not shaped", style, l, n)
			}
			var printed []gofont.GID
			for _, r := range got {
				if r == 0x200C || r == 0x200D {
					continue
				}
				g, _ := sf.GlyphIndex(&buf, r)
				printed = append(printed, gofont.GID(g))
			}
			// HarfBuzz over each Arabic run, the rest as is
			var want []gofont.GID
			rs := []rune(l)
			for i := 0; i < len(rs); {
				if !arabicRune(rs[i]) {
					g, _ := sf.GlyphIndex(&buf, rs[i])
					want = append(want, gofont.GID(g))
					i++
					continue
				}
				j := arabicRunEnd(rs, i)
				out := sh.Shape(shaping.Input{Text: rs[i:j], RunEnd: j - i, Direction: di.DirectionRTL, Face: face,
					Size: fixed.I(12), Script: language.Arabic, Language: arabicLanguage})
				for k := len(out.Glyphs) - 1; k >= 0; k-- {
					if g := out.Glyphs[k]; rs[i+g.TextIndex()] != 0x200C && rs[i+g.TextIndex()] != 0x200D {
						want = append(want, g.GlyphID)
					}
				}
				i = j
			}
			if !equalGIDs(printed, want) {
				t.Errorf("%s %q:\nprinted %v\nshaped  %v", style, l, printed, want)
			}
			checked++
		}
		if checked < 100 {
			t.Errorf("only %d lines", checked)
		}
	}
}

func equalGIDs(a, b []gofont.GID) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestArabicForms(t *testing.T) {
	s := ShaperOf(font.GetFont(font.CourierPrimeName, ""))
	for in, want := range map[string]string{
		"قهوة":     "\uFED7\uFEEC\uFEEE\u0629", // initial, medial, final waw, ta marbuta alone (waw does not join on)
		"لا":       "\uFEFB",                   // lam-alef
		"لَا":      "\uFEFB\u064E",             // with a vowel on the lam (Courier Badi 1.109)
		"لـا":      "\uFEDF\u0640\uFE8E",       // a tatweel between: joined to it, no ligature
		"ل\u200dا": "\uFEDF\uFE8E",             // a ZWJ between: joined forms, the joiner printing nothing
		"سمير ١٢":  "\uFEB3\uFEE4\uFEF4\uFEAE ١٢",
		"Hello":    "Hello",
		// vowelled: the marks stay after their letters, the letters joined
		"سِمْسِمْ": "\uFEB3\u0650\uFEE4\u0652\uFEB4\u0650\uFEE2\u0652",
	} {
		if got, _ := s.Shape(in); got != want {
			t.Errorf("%q: %+q, want %+q", in, got, want)
		}
	}
}

// A lam-alef takes one cell as the PDF prints it, also with vowel marks on
// the lam (Courier Badi 1.109's ligature over them); a tatweel or a joiner
// between keeps the two apart: in each style, the shaped text's CellWidth
// is its Lekhan width (lekhan.Width of the text as written, as Accolade
// counts it) and the shaper's advance.
func TestLamAlefCells(t *testing.T) {
	words := []string{"لا", "لَا", "لّا", "لٰا", "لّٰا", "لاَ", "لأ", "لِإ", "لَآ", "فَلَّا", "السَّلَامُ", "إلا",
		"لَـا", "لـا", "ل\u200dا", "ل\u200cا", "ل\u200dَا", "لٱ"}
	for _, style := range []string{"", "B", "I", "BI"} {
		data := font.GetFont(font.CourierPrimeName, style)
		pdf := NewDoc("P", "in", "Letter")
		AddFont(pdf, "CourierPrime", style, data)
		pdf.SetFont("CourierPrime", style, 12)
		space := pdf.GetStringWidth(" ")
		sh := newShaper(data)
		for _, w := range words {
			want := cells(w)
			shaped, n := sh.Shape(w)
			if n > 0 {
				t.Errorf("%s %q: %d letters unshaped", style, w, n)
			}
			if got := CellWidth(pdf, shaped, false); abs(got-float64(want)*space) > 1e-6 {
				t.Errorf("%s %q: printed as %+q, %.2f cells, want %d", style, w, shaped, got/space, want)
			}
			rs := []rune(w)
			out := sh.sh.Shape(shaping.Input{Text: rs, RunEnd: len(rs), Direction: di.DirectionRTL, Face: sh.face,
				Size: fixed.I(int(sh.face.Upem())), Script: language.Arabic, Language: arabicLanguage})
			if got := float64(out.Advance) / 64 / float64(sh.face.Upem()) * 12 / 72; abs(got-float64(want)*space) > 1e-3 {
				t.Errorf("%s %q: the font draws %.2f cells, want %d", style, w, got/space, want)
			}
		}
	}
	for w, want := range map[string]int{"لا": 1, "لَا": 1, "لّٰا": 1, "فَلَّا": 2, "لَـا": 3, "ل\u200dا": 2} {
		if cells(w) != want {
			t.Errorf("Lekhan width of %q: %d, want %d", w, cells(w), want)
		}
	}
}

// A vowel on the lam of a lam-alef sits on the lam's half of the
// ligature, one on the alef on the alef's, in each style: its place
// comes from the shaping of the text as written (fonts.marks), as both
// print as U+FEFB U+064E, and the printed form reshaped puts the fatha on
// the alef.
// TestShaperLamAlefMarkOnItsStroke: a program printing through Shaper
// (Accolade's prose PDF) places a vowel on a lam-alef as the text as
// written does, by ComposeMarks and the run CellRTLMarks prints
// (rtlPiece; Accolade's prose test draws it), in all four styles,
// also when it cuts the composed text into runs; CellRTL, given the
// composed text only, places both on the alef's half, as before.
func TestShaperLamAlefMarkOnItsStroke(t *testing.T) {
	fatha := func(p Piece) []PlacedMark {
		var out []PlacedMark
		for _, m := range p.Marks {
			if m.Mark == "َ" {
				if r := []rune(p.Text); m.At >= len(r) || r[m.At] != 0xFEFB && r[m.At] != 0xFEFC {
					t.Errorf("the fatha on %+q, want the lam-alef", p.Text)
				}
				out = append(out, m)
			}
		}
		return out
	}
	for _, style := range []string{"", "B", "I", "BI"} {
		sh := ShaperOf(font.GetFont("CourierPrime", style))
		if sh == nil {
			t.Fatalf("%s: no shaper", style)
		}
		for _, c := range []struct {
			text  string
			onLam bool
		}{{"لَا", true}, {"لاَ", false}, {"سلَام", true}} {
			text, marks := sh.ComposeMarks(c.text)
			if len([]rune(text)) != len(marks) {
				t.Fatalf("%s %s: %d places for %d characters", style, c.text, len(marks), len([]rune(text)))
			}
			// whole, and cut: the run from the lam-alef on
			rs := []rune(text)
			from := slices.Index(rs, 0xFEFB)
			if from < 0 {
				from = slices.Index(rs, 0xFEFC)
			}
			for _, cut := range []int{0, from} {
				fs := fatha(rtlPiece(sh, string(rs[cut:]), marks[cut:]))
				if len(fs) != 1 {
					t.Fatalf("%s %s from %d: fathas PlacedMark: %+v", style, c.text, cut, fs)
				}
				if dx := fs[0].DX; c.onLam && dx < 0.05 || !c.onLam && dx > -0.05 {
					t.Errorf("%s %s from %d: the fatha at %.3f em, want the %s half", style, c.text, cut, dx,
						map[bool]string{true: "lam's (> 0.05)", false: "alef's (< -0.05)"}[c.onLam])
				}
			}
			// without the places (CellRTL): the printed form reshaped, on the alef
			if c.text == "لَا" {
				if fs := fatha(rtlPiece(sh, text, nil)); len(fs) != 1 || fs[0].DX > -0.05 {
					t.Errorf("%s: without places the fatha at %+v, want the alef's half as before", style, fs)
				}
			}
			// places not one for each character: as CellRTL
			if fs := fatha(rtlPiece(sh, text, marks[1:])); len(fs) != 1 {
				t.Errorf("%s %s: with too few places: %+v", style, c.text, fs)
			}
		}
	}
}
