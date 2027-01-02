package render

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"testing"
	"time"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/canvas"
)

// solidPNG is a w by h picture of one colour; splitPNG is red on its
// left half and blue on its right, so a crop's focal point shows in
// the pixels that survive it.
func solidPNG(t *testing.T, w, h int, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func splitPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := color.RGBA{200, 30, 30, 255}
			if x >= w/2 {
				c = color.RGBA{30, 30, 200, 255}
			}
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func magazineDoc(t *testing.T, src string, files map[string][]byte) (*bundle.Bundle, *Result, []byte) {
	t.Helper()
	b, err := bundle.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range files {
		b.Files[name] = data
	}
	var buf bytes.Buffer
	res, err := PDF(b, &buf, Options{Resident: true})
	if err != nil {
		t.Fatal(err)
	}
	return b, res, buf.Bytes()
}

func imagesOf(pg canvas.DrawnPage) []canvas.Image {
	var out []canvas.Image
	for _, m := range pg.Marks {
		if im, ok := m.(canvas.Image); ok {
			out = append(out, im)
		}
	}
	return out
}

func clipsOf(pg canvas.DrawnPage) []canvas.Clip {
	var out []canvas.Clip
	for _, m := range pg.Marks {
		if c, ok := m.(canvas.Clip); ok {
			out = append(out, c)
		}
	}
	return out
}

func boxesOf(pg canvas.DrawnPage) []canvas.Box {
	var out []canvas.Box
	for _, m := range pg.Marks {
		if bx, ok := m.(canvas.Box); ok {
			out = append(out, bx)
		}
	}
	return out
}

func near(t *testing.T, what string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 0.6 {
		t.Errorf("%s = %.2f, want %.2f", what, got, want)
	}
}

// magazineCover is a generic magazine cover: full-page art cropped to
// the page (fit cover, focal left), a masthead over it, and cover
// lines in a padded, rounded panel; the body starts on page 2.
const magazineCover = `+++
[layout.page]
paper = "420pt×595pt"
margins = "36pt"
page-numbers = false
[styles.paragraph.Masthead]
size = 44
bold = true
color = "#ffffff"
align = "center"
[styles.paragraph.CoverLine]
size = 16
bold = true
color = "#ffffff"
[[layout.frames]]
name = "art"
anchor = "page"
page = 1
x = "0pt"
y = "0pt"
w = "420pt"
h = "595pt"
wrap = "through"
z = -1
fit = "cover"
focal = "25% 50%"
[[layout.frames]]
name = "mast"
anchor = "page"
page = 1
x = "36pt"
y = "30pt"
w = "348pt"
h = "70pt"
wrap = "through"
z = 2
[[layout.frames]]
name = "lines"
anchor = "page"
page = 1
x = "36pt"
y = "430pt"
w = "250pt"
h = "110pt"
wrap = "through"
z = 2
background = "#224466"
padding = "10pt"
radius = "8pt"
+++
::: {frame=art}
![Cover art](assets/art.png)
:::

::: {frame=mast}
{.Masthead}
The Example
:::

::: {frame=lines}
{.CoverLine}
Big story inside

{.CoverLine}
Plus ten small ones
:::

{.PageBreak}
# Inside

Body text starts here.
`

// Text over a picture: the art covers the page cropped at its focal
// point, the masthead and cover lines are real text over it in z
// order, the panel's background, padding and radius are drawn, and
// the body is on the next page.
func TestMagazineCover(t *testing.T) {
	_, res, _ := magazineDoc(t, magazineCover, map[string][]byte{
		"assets/art.png": splitPNG(t, 800, 600),
	})
	if len(res.Drawing.Pages) != 2 {
		t.Fatalf("%d pages, want cover + body", len(res.Drawing.Pages))
	}
	pg := res.Drawing.Pages[0]
	ims := imagesOf(pg)
	if len(ims) != 1 {
		t.Fatalf("%d pictures on the cover, want 1", len(ims))
	}
	// cover: 800x600 scaled to cover 420x595 (595/600), focal 25%
	near(t, "art height", ims[0].H, 595)
	near(t, "art width", ims[0].W, 800*595.0/600)
	near(t, "art x", ims[0].X, (420-800*595.0/600)*0.25)
	near(t, "art y", ims[0].Y, 0)
	clips := clipsOf(pg)
	if len(clips) == 0 || clips[0].X != 0 || clips[0].Y != 0 || clips[0].W != 420 || clips[0].H != 595 {
		t.Errorf("the art is not clipped to the page: %+v", clips)
	}
	ts := texts(pg)
	mast := find(ts, "Example")
	if mast == nil || mast.Size != 44 || mast.Color.R != 255 {
		t.Fatalf("masthead missing or unstyled: %+v", mast)
	}
	if !inside(*mast, 36, 30, 348, 70) {
		t.Errorf("masthead at %.0f,%.0f is not in its frame", mast.X, mast.Y)
	}
	line := find(ts, "Big")
	if line == nil || !inside(*line, 46, 440, 230, 90) {
		t.Fatalf("cover line not in the panel's padding: %+v", line)
	}
	var panel *canvas.Box
	for _, bx := range boxesOf(pg) {
		if bx.Fill && bx.X == 36 && bx.Y == 430 {
			b := bx
			panel = &b
		}
	}
	if panel == nil || panel.W != 250 || panel.H != 110 || panel.Radius != 8 {
		t.Errorf("the cover-line panel is not drawn as written: %+v", panel)
	}
	// z order in the marks: art, then masthead, then the panel
	artAt, mastAt, panelAt := -1, -1, -1
	for i, m := range pg.Marks {
		switch m := m.(type) {
		case canvas.Image:
			artAt = i
		case canvas.Text:
			if m.Text == "Example" {
				mastAt = i
			}
		case canvas.Box:
			if m.Fill && m.X == 36 && m.Y == 430 {
				panelAt = i
			}
		}
	}
	if !(artAt >= 0 && artAt < mastAt && mastAt < panelAt) {
		t.Errorf("cover marks out of z order: art %d, masthead %d, panel %d", artAt, mastAt, panelAt)
	}
	if find(texts(pg), "Body") != nil {
		t.Error("body text overprints the cover")
	}
	if find(texts(res.Drawing.Pages[1]), "Body") == nil {
		t.Error("body text is not on page 2")
	}
	// focal 25% of a red-left picture: the page's left is red
	img := res.Drawing.Image(0, 1)
	if c := img.RGBAAt(10, 300); c.R < 150 || c.B > 100 {
		t.Errorf("cover pixel at the left is %+v, want the art's red half", c)
	}
}

// A picture block's mat: border, padding, background and radius from
// its paragraph style, from a class on the picture, and from the
// picture's own attributes all draw the same tight mat round the
// slot (not the column), its caption inside it.
func TestPictureMat(t *testing.T) {
	head := `+++
[layout.page]
paper = "420pt×595pt"
margins = "36pt"
page-numbers = false
[styles.paragraph.Framed]
background = "#eeeeee"
border = "2pt #224466"
padding = "12pt"
radius = "10pt"
+++
`
	files := map[string][]byte{"assets/art.png": solidPNG(t, 800, 600, color.RGBA{30, 120, 60, 255})}
	for name, src := range map[string]string{
		"paragraph style": head + "{.Framed}\n![Art](assets/art.png \"A caption\"){width=200pt}\n\nAfter.\n",
		"picture class":   head + "![Art](assets/art.png \"A caption\"){width=200pt .Framed}\n\nAfter.\n",
		"picture attrs":   head + "![Art](assets/art.png \"A caption\"){width=200pt border=\"2pt #224466\" padding=12pt background=\"#eeeeee\" radius=10pt}\n\nAfter.\n",
		"paragraph attrs": head + "{border=\"2pt #224466\" padding=12pt background=\"#eeeeee\" radius=10pt}\n![Art](assets/art.png \"A caption\"){width=200pt}\n\nAfter.\n",
	} {
		t.Run(name, func(t *testing.T) {
			_, res, _ := magazineDoc(t, src, files)
			pg := res.Drawing.Pages[0]
			ims := imagesOf(pg)
			if len(ims) != 1 {
				t.Fatalf("%d pictures, want 1", len(ims))
			}
			// slot 200x150, mat 228 wide centred in the 348 column
			near(t, "picture x", ims[0].X, 96+14)
			near(t, "picture y", ims[0].Y, 36+14)
			near(t, "picture w", ims[0].W, 200)
			near(t, "picture h", ims[0].H, 150)
			var fill, stroke *canvas.Box
			for _, bx := range boxesOf(pg) {
				b := bx
				if bx.Fill {
					fill = &b
				}
				if bx.Stroke {
					stroke = &b
				}
			}
			if fill == nil || stroke == nil {
				t.Fatalf("mat fill/border missing: %+v", boxesOf(pg))
			}
			near(t, "mat x", fill.X, 96)
			near(t, "mat y", fill.Y, 36)
			near(t, "mat w", fill.W, 228)
			if fill.Radius != 10 || stroke.LineWidth != 2 {
				t.Errorf("mat radius/border = %v/%v, want 10/2", fill.Radius, stroke.LineWidth)
			}
			// the caption stands inside the mat, under the picture
			cap := find(texts(pg), "caption")
			if cap == nil || cap.Y < 36+14+150 || cap.Y > fill.Y+fill.H {
				t.Errorf("caption not inside the mat: %+v (mat %.0f–%.0f)", cap, fill.Y, fill.Y+fill.H)
			}
			if after := find(texts(pg), "After."); after == nil || after.Y < fill.Y+fill.H {
				t.Errorf("text after the picture is not under the mat: %+v", after)
			}
		})
	}
}

// A radius alone clips the picture's corners: the recorded clip is
// rounded and the corner pixels are paper, not picture.
func TestPictureRadiusClips(t *testing.T) {
	src := `+++
[layout.page]
paper = "420pt×595pt"
margins = "36pt"
page-numbers = false
+++
![Art](assets/art.png){width=200pt height=150pt radius=30pt}

After.
`
	_, res, _ := magazineDoc(t, src, map[string][]byte{
		"assets/art.png": solidPNG(t, 800, 600, color.RGBA{200, 30, 30, 255}),
	})
	pg := res.Drawing.Pages[0]
	clips := clipsOf(pg)
	if len(clips) != 1 || clips[0].Radius != 30 {
		t.Fatalf("clips = %+v, want one rounded 30pt", clips)
	}
	img := res.Drawing.Image(0, 1)
	ims := imagesOf(pg)
	x, y := int(ims[0].X), int(ims[0].Y)
	if c := img.RGBAAt(x+2, y+2); c.R > 150 && c.G < 100 {
		t.Errorf("corner pixel is picture-red %+v: the radius does not clip", c)
	}
	if c := img.RGBAAt(x+100, y+75); c.R < 150 {
		t.Errorf("centre pixel is %+v, want the picture", c)
	}
}

// Image fit on a block picture: cover crops at the focal point,
// contain letterboxes on the mat, a height alone takes the column's
// width as its slot, and no fit still stretches.
func TestPictureFit(t *testing.T) {
	head := `+++
[layout.page]
paper = "420pt×595pt"
margins = "36pt"
page-numbers = false
[styles.paragraph.Matted]
background = "#224466"
padding = "10pt"
+++
`
	files := map[string][]byte{"assets/art.png": splitPNG(t, 800, 600)}
	t.Run("cover focal right", func(t *testing.T) {
		_, res, _ := magazineDoc(t, head+"![Art](assets/art.png){width=200pt height=200pt fit=cover focal=\"100% 50%\"}\n", files)
		pg := res.Drawing.Pages[0]
		ims := imagesOf(pg)
		// 800x600 covering 200x200: drawn 266.7x200, focal right
		near(t, "drawn w", ims[0].W, 800.0/3)
		near(t, "drawn h", ims[0].H, 200)
		near(t, "drawn x", ims[0].X, 110+(200-800.0/3))
		clips := clipsOf(pg)
		if len(clips) != 1 || clips[0].W != 200 || clips[0].H != 200 {
			t.Fatalf("clips = %+v, want the 200x200 slot", clips)
		}
		img := res.Drawing.Image(0, 1)
		// the red/blue boundary sits at 177 (focal right), not 210
		// (centred) or 243 (focal left)
		if c := img.RGBAAt(200, 100); c.B < 150 {
			t.Errorf("pixel past the boundary %+v, want blue (focal right)", c)
		}
		if c := img.RGBAAt(150, 100); c.R < 150 {
			t.Errorf("pixel before the boundary %+v, want red", c)
		}
	})
	t.Run("contain letterboxes on the mat", func(t *testing.T) {
		_, res, _ := magazineDoc(t, head+"{.Matted}\n![Art](assets/art.png){width=200pt height=200pt fit=contain}\n", files)
		pg := res.Drawing.Pages[0]
		ims := imagesOf(pg)
		// slot 200x200 in a 220 mat centred at x=100; picture 200x150
		near(t, "drawn w", ims[0].W, 200)
		near(t, "drawn h", ims[0].H, 150)
		near(t, "drawn x", ims[0].X, 110)
		near(t, "drawn y", ims[0].Y, 36+10+25)
		img := res.Drawing.Image(0, 1)
		if c := img.RGBAAt(210, 46); c.R != 34 || c.G != 68 || c.B != 102 {
			t.Errorf("letterbox pixel %+v, want the mat's #224466", c)
		}
	})
	t.Run("height alone is the slot", func(t *testing.T) {
		_, res, _ := magazineDoc(t, head+"![Art](assets/art.png){height=100pt fit=cover}\n", files)
		ims := imagesOf(res.Drawing.Pages[0])
		clips := clipsOf(res.Drawing.Pages[0])
		if len(clips) != 1 || clips[0].W != 348 || clips[0].H != 100 {
			t.Fatalf("clips = %+v, want the column-wide 348x100 slot", clips)
		}
		near(t, "drawn h", ims[0].H, 348*600.0/800)
	})
	t.Run("no fit stretches", func(t *testing.T) {
		_, res, _ := magazineDoc(t, head+"![Art](assets/art.png){width=200pt height=100pt}\n", files)
		ims := imagesOf(res.Drawing.Pages[0])
		near(t, "drawn w", ims[0].W, 200)
		near(t, "drawn h", ims[0].H, 100)
		if clips := clipsOf(res.Drawing.Pages[0]); len(clips) != 0 {
			t.Errorf("clips = %+v, want none without fit or radius", clips)
		}
	})
	t.Run("fit from the style", func(t *testing.T) {
		src := `+++
[layout.page]
paper = "420pt×595pt"
margins = "36pt"
page-numbers = false
[styles.paragraph.Cropped]
fit = "cover"
focal = "0% 50%"
+++
{.Cropped}
![Art](assets/art.png){width=200pt height=200pt}
`
		_, res, _ := magazineDoc(t, src, files)
		ims := imagesOf(res.Drawing.Pages[0])
		near(t, "drawn x", ims[0].X, 110) // focal left: no shift
		img := res.Drawing.Image(0, 1)
		if c := img.RGBAAt(230, 100); c.R < 150 {
			t.Errorf("pixel before the boundary %+v, want red (focal left)", c)
		}
	})
}

// A picture frame's mat and fit: padding and background are the mat,
// the picture is fitted inside them and clipped to the rounded
// corners inside the border.
func TestPictureFrameMatFit(t *testing.T) {
	src := `+++
[layout.page]
paper = "420pt×595pt"
margins = "36pt"
page-numbers = false
[[layout.frames]]
name = "photo"
anchor = "page"
page = 1
x = "60pt"
y = "60pt"
w = "300pt"
h = "240pt"
wrap = "through"
background = "#eeeeee"
border = "2pt #224466"
padding = "14pt"
radius = "16pt"
fit = "contain"
+++
::: {frame=photo}
![Art](assets/art.png)
:::

Text.
`
	_, res, _ := magazineDoc(t, src, map[string][]byte{
		"assets/art.png": solidPNG(t, 400, 400, color.RGBA{30, 120, 60, 255}),
	})
	pg := res.Drawing.Pages[0]
	ims := imagesOf(pg)
	if len(ims) != 1 {
		t.Fatalf("%d pictures, want 1", len(ims))
	}
	// slot inside border+padding: 268x208 at 76,76; square picture
	// contained: 208x208 centred
	near(t, "drawn w", ims[0].W, 208)
	near(t, "drawn h", ims[0].H, 208)
	near(t, "drawn x", ims[0].X, 76+30)
	near(t, "drawn y", ims[0].Y, 76)
	img := res.Drawing.Image(0, 1)
	if c := img.RGBAAt(80, 160); c.R != 238 || c.G != 238 {
		t.Errorf("mat pixel %+v, want #eeeeee", c)
	}
	if c := img.RGBAAt(62, 62); c.R == 238 && c.G == 238 {
		t.Errorf("corner pixel %+v is mat fill: the radius does not clip the frame", c)
	}
}

// The magazine fixture writes the same PDF streamed and resident.
func TestMagazineStreamingIdentical(t *testing.T) {
	b, err := bundle.Parse(magazineCover)
	if err != nil {
		t.Fatal(err)
	}
	b.Files["assets/art.png"] = splitPNG(t, 800, 600)
	created := time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)
	var resident, streamed bytes.Buffer
	if _, err := PDF(b, &resident, Options{Resident: true, Created: created}); err != nil {
		t.Fatal(err)
	}
	if _, err := PDF(b, &streamed, Options{Stream: true, Created: created}); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(resident.Bytes(), streamed.Bytes()) {
		t.Errorf("streamed cover differs from resident (%d vs %d bytes)", streamed.Len(), resident.Len())
	}
}
