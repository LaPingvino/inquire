// SPDX-License-Identifier: MIT

package pdfw_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/pdfread"
	"github.com/LaPingvino/inquire/pdfw"
)

// Characters a font lacks are all its glyph 0 (.notdef), and two
// characters can be one glyph: each must still be read back as itself,
// not as the first text the glyph was shown for (a computer without a
// font for Han, Thai or Hangul shows them all as .notdef; its PDF read
// "这这这这").
func TestOneGlyphManyTexts(t *testing.T) {
	fonts := []string{"../typeset/notosans/NotoSans-Regular.ttf"} // TrueType, in the repository
	// a CFF one, if the computer has one
	for _, p := range []string{
		"/usr/share/fonts/adobe-source-code-pro/SourceCodePro-Regular.otf",
		"/usr/share/fonts/gsfonts/NimbusMonoPS-Regular.otf",
		"/usr/share/fonts/opentype/urw-base35/NimbusMonoPS-Regular.otf",
	} {
		if _, err := os.Stat(p); err == nil {
			fonts = append(fonts, p)
			break
		}
	}
	lines := []string{
		"Han 这是一个简体中文段落 end",
		"Kana これは日本語 end",
		"Hangul 이것은 한국어 end",
		"Thai นี่คือย่อหน้า end",
	}
	for _, path := range fonts {
		t.Run(filepath.Base(path), func(t *testing.T) {
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			ff, err := pdfw.ParseFont(data, 0)
			if err != nil {
				t.Fatal(err)
			}
			if g, _ := ff.GlyphIndex('这'); g != 0 {
				t.Skipf("%s has Han glyphs", path)
			}
			d := pdfw.New()
			p := d.AddPage(595, 842)
			f := d.AddFont(ff)
			for i, l := range lines {
				p.ShowGlyphs(f, 12, 72, 72+20*float64(i), f.Glyphs(l), pdfw.TextOptions{})
			}
			// one glyph shown for two texts, on purpose: a and b both
			// drawn as the glyph of x
			x, _ := ff.GlyphIndex('x')
			p.ShowGlyphs(f, 12, 72, 72+20*float64(len(lines)), []pdfw.Glyph{
				{ID: x, Text: "a", Advance: ff.Width(x)},
				{ID: x, Text: "b", Advance: ff.Width(x)},
				{ID: x, Text: "x", Advance: ff.Width(x)},
			}, pdfw.TextOptions{})
			var out bytes.Buffer
			if err = d.Write(&out); err != nil {
				t.Fatal(err)
			}
			file := filepath.Join(t.TempDir(), "codes.pdf")
			if err = os.WriteFile(file, out.Bytes(), 0o644); err != nil {
				t.Fatal(err)
			}
			want := append(append([]string(nil), lines...), "abx")
			pages, err := pdfread.Pages(file)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, pg := range pages {
				for _, l := range pg {
					got = append(got, l.Text)
				}
			}
			if strings.Join(got, "\n") != strings.Join(want, "\n") {
				t.Errorf("read back:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
			}
			if _, lerr := exec.LookPath("pdftotext"); lerr != nil {
				return
			}
			txt, err := exec.Command("pdftotext", "-enc", "UTF-8", file, "-").CombinedOutput()
			if err != nil {
				t.Fatalf("pdftotext: %v %s", err, txt)
			}
			for _, w := range want {
				if !strings.Contains(string(txt), w) {
					t.Errorf("pdftotext: %q not in\n%s", w, txt)
				}
			}
			if q, lerr := exec.LookPath("qpdf"); lerr == nil {
				if o, qerr := exec.Command(q, "--check", file).CombinedOutput(); qerr != nil {
					t.Errorf("qpdf --check: %v\n%s", qerr, o)
				}
			}
		})
	}
}
