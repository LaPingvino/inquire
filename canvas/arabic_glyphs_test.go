package canvas

import (
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	gofont "github.com/go-text/typesetting/font"
)

// arabicFontFile is a family's regular face's file as fontconfig
// matches it; nil if there is none.
func arabicFontFile(family string) []byte {
	if _, err := exec.LookPath("fc-match"); err != nil {
		return nil
	}
	out, err := exec.Command("fc-match", "-f", "%{file}|%{family}", family+":weight=regular:slant=roman:width=normal").Output()
	if err != nil {
		return nil
	}
	path, families, _ := strings.Cut(string(out), "|")
	if !slices.Contains(strings.Split(families, ","), family) || strings.HasSuffix(path, ".ttc") {
		return nil // (another family: fontconfig's nearest)
	}
	data, _ := os.ReadFile(path)
	return data
}

// glyphsOf are a shaped run's glyphs, left to right.
func glyphsOf(r shapedArabic) []arabicGlyph {
	var out []arabicGlyph
	for _, c := range r.clusters {
		out = append(out, c.glyphs...)
	}
	return out
}

// A proportional Arabic face of the computer's shapes Arabic by its own
// features into glyphs it prints: lam-alef its ligature (other glyphs
// than a lam and an alef joined through a tatweel), the fatha of لَا on
// the lam's side (right), of لاَ on the alef's, Persian's letters, each
// cluster's text as written, the run as wide as its clusters.
func TestArabicGlyphs(t *testing.T) {
	ran := false
	for _, family := range []string{"Noto Sans Arabic", "Noto Naskh Arabic", "Amiri", "DejaVu Sans"} {
		data := arabicFontFile(family)
		if data == nil {
			continue
		}
		ran = true
		t.Run(strings.ReplaceAll(family, " ", ""), func(t *testing.T) {
			s := newShaper(data)
			for _, text := range []string{"سلا", "لَا", "بِسْمِ اللَّهِ", "می\u200cخواهم پچژگیک"} {
				if !s.ArabicGlyphs(text) {
					t.Errorf("%q is not shaped as glyphs", text)
				}
				r := s.shapeArabic(text)
				cs := slices.Clone(r.clusters)
				slices.SortFunc(cs, func(a, b arabicCluster) int { return a.start - b.start })
				var read strings.Builder
				var right float64
				for _, c := range cs {
					read.WriteString(c.text)
					right = max(right, c.x1)
				}
				if read.String() != text {
					t.Errorf("%q: its clusters read %q", text, read.String())
				}
				if right-r.width > 1e-9 || r.width-right > 1e-9 {
					t.Errorf("%q: clusters to %.3f em, the run %.3f", text, right, r.width)
				}
			}
			// lam-alef: its ligature, not a lam and an alef as they join
			// other letters
			tatweel, _ := s.face.NominalGlyph(0x0640)
			lig, joined := map[gofont.GID]bool{}, map[gofont.GID]bool{}
			for _, g := range glyphsOf(s.shapeArabic("لا")) {
				lig[g.gid] = true
			}
			for _, g := range glyphsOf(s.shapeArabic("لـا")) {
				if g.gid != tatweel {
					joined[g.gid] = true
				}
			}
			same := len(lig) == len(joined)
			for g := range lig {
				same = same && joined[g]
			}
			if same {
				t.Error("لا is shaped as a lam and an alef joined, not as their ligature")
			}
			// the fatha: on the lam (right) in لَا, on the alef (left) in لاَ
			fatha, _ := s.face.NominalGlyph(0x064E)
			at := func(text string) float64 {
				for _, g := range glyphsOf(s.shapeArabic(text)) {
					if g.gid == fatha {
						return g.x
					}
				}
				t.Fatalf("%q: no fatha", text)
				return 0
			}
			if onLam, onAlef := at("لَا"), at("لاَ"); onLam-onAlef < 0.05 {
				t.Errorf("the fatha of لَا at %.3f em, of لاَ at %.3f: want the lam's (right) further right", onLam, onAlef)
			}
		})
	}
	if !ran {
		t.Skip("no proportional Arabic face on this computer")
	}
}

// Courier Badi composes Arabic (Lexington's screenplays): its GSUB joins
// it, so it could be printed as glyphs too, but Compose and CellRTL,
// which Lexington prints through, are as they were: presentation forms.
func TestComposeUnchanged(t *testing.T) {
	data, err := os.ReadFile("../hostfonts/courierbadi/CourierBadi-Regular.ttf")
	if err != nil {
		t.Fatal(err)
	}
	s := ShaperOf(data)
	if got := s.Compose("سلا"); got != "ﺳﻼ" {
		t.Errorf("Compose(سلا) = %+q, want seen, lam-alef as presentation forms", got)
	}
}

// A face of a collection (Geeza Pro's .ttc on a Mac) is a font file of
// its own: its glyphs and their shaping as in the collection.
func TestCollectionFace(t *testing.T) {
	var data []byte
	if out, err := exec.Command("fc-list", "-f", "%{file}\n", ":lang=ja").Output(); err == nil {
		for _, path := range strings.Fields(string(out)) {
			if strings.HasSuffix(path, ".ttc") {
				data, _ = os.ReadFile(path)
				break
			}
		}
	}
	if data == nil {
		t.Skip("no font collection on this computer")
	}
	if CollectionFace(data, 99999) != nil {
		t.Error("a face the collection has not got")
	}
	face := CollectionFace(data, 1)
	if face == nil || string(face[:4]) == "ttcf" {
		t.Fatal("the collection's second face is not a font file")
	}
	if has := GlyphTest(face); has == nil || !has('日') {
		t.Error("the face has no 日")
	}
	if ShaperOf(face) == nil {
		t.Error("the face cannot be shaped")
	}
	if plain := []byte("\x00\x01\x00\x00rest"); &CollectionFace(plain, 0)[0] != &plain[0] {
		t.Error("a font file is not itself")
	}
}
