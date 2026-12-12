package officetest

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

// rotateSource is a page frame (a spine: 30pt × 300pt at 200, 100)
// turned by an angle.
func rotateSource(angle float64) string {
	return fmt.Sprintf(`+++
[layout.page]
paper = "432pt×648pt"
page-numbers = false
[[layout.frames]]
name = "Spine"
anchor = "page"
page = 1
x = "200pt"
y = "100pt"
w = "30pt"
h = "300pt"
rotate = %v
wrap = "through"
+++
::: {#s frame=Spine}
ONE TWO
:::
`, angle)
}

// Rotated checks that turned frames come back from an office file turned
// as they were, in the box they cover, and that LibreOffice prints a
// quarter turn's text across the box (90: bottom to top; 270: top to
// bottom). Other angles are written as the format's rotation, which
// LibreOffice does not draw for a text box: only read back.
func Rotated(t *testing.T, ext string, export func(*bundle.Bundle) ([]byte, error), read func([]byte) (*bundle.Bundle, error)) {
	t.Helper()
	for _, angle := range []float64{90, 270, 30} {
		b, err := bundle.Parse(rotateSource(angle))
		if err != nil {
			t.Fatal(err)
		}
		data, err := export(b)
		if err != nil {
			t.Fatal(err)
		}
		back, err := read(data)
		if err != nil {
			t.Fatal(err)
		}
		if n := len(back.Layout.AnchoredFrames); n != 1 {
			t.Fatalf("%s %v°: %d frames read back", ext, angle, n)
		}
		f := back.Layout.AnchoredFrames[0]
		near := func(a, b float64) bool { return math.Abs(a-b) < 0.6 }
		if !near(float64(f.Rotate), angle) || !near(f.X.Pt(), 200) || !near(f.Y.Pt(), 100) || !near(f.W.Pt(), 30) || !near(f.H.Pt(), 300) {
			t.Errorf("%s %v°: read back turned %v at %.1f,%.1f %.1f×%.1f", ext, angle, f.Rotate, f.X.Pt(), f.Y.Pt(), f.W.Pt(), f.H.Pt())
		}
		if angle == 30 {
			continue
		}
		pages := PDFText(t, LibreOfficePDF(t, data, ext), "-bbox")
		box := func(w string) (x0, y0, x1, y1 float64) {
			m := regexp.MustCompile(`xMin="([\d.]+)" yMin="([\d.]+)" xMax="([\d.]+)" yMax="([\d.]+)">` + w + `<`).FindStringSubmatch(pages[0])
			if m == nil {
				t.Fatalf("%s %v°: LibreOffice printed no %s", ext, angle, w)
			}
			v := make([]float64, 4)
			for i := range v {
				v[i], _ = strconv.ParseFloat(m[i+1], 64)
			}
			return v[0], v[1], v[2], v[3]
		}
		ax0, ay0, ax1, ay1 := box("ONE")
		_, by0, _, _ := box("TWO")
		up := by0 < ay0
		if ax0 < 199 || ax1 > 231 || ay0 < 99 || ay1 > 401 || ay1-ay0 < ax1-ax0 || up != (angle == 90) {
			t.Errorf("%s %v°: LibreOffice printed ONE at %.0f,%.0f–%.0f,%.0f, TWO from y %.0f", ext, angle, ax0, ay0, ax1, ay1, by0)
		}
	}
}
