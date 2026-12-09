// Package fidelity compares a page as canvas.Rasterizer paints it with
// the PDF's page as pdftoppm (poppler) paints it, for tests: the ink of
// each lies on the other's, the colours agree.
package fidelity

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// DPI is the resolution the pages are compared at.
const DPI = 100

// Pdftoppm paints a PDF's pages.
func Pdftoppm(t testing.TB, data []byte) []image.Image {
	t.Helper()
	dir := t.TempDir()
	in := filepath.Join(dir, "in.pdf")
	if err := os.WriteFile(in, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("pdftoppm", "-r", fmt.Sprint(DPI), "-png", in, filepath.Join(dir, "p")).CombinedOutput(); err != nil {
		t.Fatalf("pdftoppm: %v %s", err, out)
	}
	files, _ := filepath.Glob(filepath.Join(dir, "p-*.png"))
	var imgs []image.Image
	for _, f := range files { // (p-1, p-2 … sort as numbers do: zero-padded)
		r, err := os.Open(f)
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(r)
		r.Close()
		if err != nil {
			t.Fatal(err)
		}
		imgs = append(imgs, img)
	}
	return imgs
}

// Match is how two pages compare: the share of each one's ink that lies
// on (a pixel from) the other's, and of the coloured pixels whose
// colours agree.
type Match struct {
	Ink, InkBack, Colour float64
	InkPixels            int
	Size                 string // the sizes, when they differ (then nothing else is compared)
}

// Score is the least of the shares.
func (m Match) Score() float64 { return min(m.Ink, m.InkBack, m.Colour) }

// OK is the tolerance: 99.5% of the ink and of the colour (a line moved
// by 0.05in, or one run left out, on a page of 5000 ink pixels is 98%).
func (m Match) OK() bool { return m.Size == "" && m.Score() >= 0.995 }

func (m Match) String() string {
	if m.Size != "" {
		return m.Size
	}
	return fmt.Sprintf("ink drawn on the PDF's %.4f, the PDF's on drawn %.4f, colour %.4f (%d ink pixels)",
		m.Ink, m.InkBack, m.Colour, m.InkPixels)
}

func rgb(img image.Image, x, y int) (int, int, int) {
	r, g, b, _ := img.At(x, y).RGBA()
	return int(r >> 8), int(g >> 8), int(b >> 8)
}

// inkOf is where a page has ink: dark pixels.
func inkOf(img image.Image) [][]bool {
	b := img.Bounds()
	ink := make([][]bool, b.Dy())
	for y := range ink {
		ink[y] = make([]bool, b.Dx())
		for x := range ink[y] {
			r, g, bl := rgb(img, b.Min.X+x, b.Min.Y+y)
			ink[y][x] = (r+g+bl)/3 < 140
		}
	}
	return ink
}

// covered is the share of a's ink with b's ink within a pixel.
func covered(a, b [][]bool) (float64, int) {
	n, hit := 0, 0
	for y := range a {
		for x := range a[y] {
			if !a[y][x] {
				continue
			}
			n++
		near:
			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					if yy, xx := y+dy, x+dx; yy >= 0 && yy < len(b) && xx >= 0 && xx < len(b[yy]) && b[yy][xx] {
						hit++
						break near
					}
				}
			}
		}
	}
	if n == 0 {
		return 1, 0
	}
	return float64(hit) / float64(n), n
}

// Compare compares a page painted (got) with the PDF's (want).
//
//nolint:gocyclo // the ink, then the colour, in one place
func Compare(got, want image.Image) Match {
	gb, wb := got.Bounds(), want.Bounds()
	if d := gb.Dx() - wb.Dx(); d < -1 || d > 1 || gb.Dy()-wb.Dy() < -1 || gb.Dy()-wb.Dy() > 1 {
		return Match{Size: fmt.Sprintf("size %v, the PDF's %v", gb.Size(), wb.Size())}
	}
	gi, wi := inkOf(got), inkOf(want)
	var m Match
	var n int
	m.Ink, n = covered(gi, wi)
	m.InkBack, m.InkPixels = covered(wi, gi)
	if n == 0 && m.InkPixels > 0 || n > 0 && m.InkPixels == 0 {
		m.Ink, m.InkBack = 0, 0
	}
	// colour: the pixels coloured (not grey) in either, away from the
	// ink's edges, agree within 40 a channel
	w, h := min(gb.Dx(), wb.Dx()), min(gb.Dy(), wb.Dy())
	coloured, agree := 0, 0
	for y := 2; y < h-2; y++ {
		for x := 2; x < w-2; x++ {
			r1, g1, b1 := rgb(got, gb.Min.X+x, gb.Min.Y+y)
			r2, g2, b2 := rgb(want, wb.Min.X+x, wb.Min.Y+y)
			if spread(r1, g1, b1) < 24 && spread(r2, g2, b2) < 24 {
				continue
			}
			if inkNear(gi, x, y) || inkNear(wi, x, y) {
				continue
			}
			coloured++
			// within the colours about it (an edge may fall a pixel away,
			// or be painted in part)
			lo, hi := [3]int{255, 255, 255}, [3]int{}
			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					r2, g2, b2 := rgb(want, wb.Min.X+x+dx, wb.Min.Y+y+dy)
					for k, v := range [3]int{r2, g2, b2} {
						lo[k], hi[k] = min(lo[k], v), max(hi[k], v)
					}
				}
			}
			in := true
			for k, v := range [3]int{r1, g1, b1} {
				in = in && v >= lo[k]-40 && v <= hi[k]+40
			}
			if in {
				agree++
			}
		}
	}
	m.Colour = 1
	if coloured > 0 {
		m.Colour = float64(agree) / float64(coloured)
	}
	return m
}

func inkNear(ink [][]bool, x, y int) bool {
	for dy := -2; dy <= 2; dy++ {
		for dx := -2; dx <= 2; dx++ {
			if ink[y+dy][x+dx] {
				return true
			}
		}
	}
	return false
}

func spread(r, g, b int) int { return max(r, g, b) - min(r, g, b) }

// SaveFailure keeps both pages of a failure (page i of name), in dir
// ("": none kept).
func SaveFailure(t testing.TB, dir, name string, i int, got, want image.Image) {
	if dir == "" {
		return
	}
	for k, img := range map[string]image.Image{"drawn": got, "pdf": want} {
		f, err := os.Create(filepath.Join(dir, fmt.Sprintf("%s-%d-%s.png", name, i+1, k)))
		if err != nil {
			t.Log(err)
			return
		}
		_ = png.Encode(f, img)
		_ = f.Close()
	}
}
