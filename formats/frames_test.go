package formats

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/internal/office/officetest"
	"github.com/LaPingvino/inquire/layout"
	"github.com/LaPingvino/inquire/model"
)

// A page frame's padding of four lengths (CSS order) comes back from
// every format that has a frame's insets.
func TestFramePaddingBoxCarried(t *testing.T) {
	src := "+++\n[[layout.frames]]\nname = \"Box\"\nanchor = \"page\"\npage = 1\nx = \"2cm\"\ny = \"3cm\"\nw = \"8cm\"\nh = \"3cm\"\n" +
		"padding = \"0.1cm 0.3cm 0.2cm 0.4cm\"\nwrap = \"none\"\n+++\n::: {#Box frame=Box}\nPadded text.\n:::\n\nThe body.\n"
	for _, name := range []string{"odt", "docx", "sla", "sile"} {
		b, err := bundle.Parse(src)
		if err != nil {
			t.Fatal(err)
		}
		if got := layout.CmBox(b.Layout.AnchoredFrames[0].Padding); got != "0.1cm 0.3cm 0.2cm 0.4cm" {
			t.Fatalf("parsed padding %q", got)
		}
		back := roundTrip(t, name, b)
		f, ok := back.Layout.Anchored("Box")
		if !ok {
			t.Errorf("%s: no frame Box in\n%s", name, back.Layout.Encode())
			continue
		}
		if got := layout.CmBox(f.Padding); got != "0.1cm 0.3cm 0.2cm 0.4cm" {
			t.Errorf("%s: padding %q", name, got)
		}
	}
}

// A frame whose block holds just a picture (a div around a paragraph
// with one picture) is a picture frame in every format: it reads back as
// the picture frame it is (a paragraph holding the picture), not as a
// text box holding it (SLA, which keeps the document's own text, as the
// div it was).
func TestPictureOnlyFrameCarried(t *testing.T) {
	src := "+++\n[[layout.frames]]\nname = \"Bar\"\nanchor = \"page\"\npage = 1\nx = \"1.8cm\"\ny = \"5.87cm\"\nw = \"17.31cm\"\nh = \"0.68cm\"\nwrap = \"none\"\n+++\n" +
		"::: {#Bar frame=Bar}\n{.Photo}\n![](assets/bar.png){width=17.31cm}\n:::\n\nThe body.\n"
	for _, name := range []string{"odt", "docx", "sla"} {
		b, err := bundle.Parse(src)
		if err != nil {
			t.Fatal(err)
		}
		b.Files["assets/bar.png"] = officetest.PNG(40, 2)
		back := roundTrip(t, name, b)
		var got *model.Block
		model.Walk(back.Doc.Blocks, func(bl, _ *model.Block) bool {
			if layout.FrameOf(bl) == "Bar" {
				got = bl
			}
			return got == nil
		})
		if got == nil || layout.FramePicture(got) == nil || name != "sla" && got.Kind != model.Para {
			t.Errorf("%s: the bar is not a picture frame:\n%s", name, back.Content)
		}
		if f, ok := back.Layout.Anchored("Bar"); !ok || layout.Cm(f.W) != "17.31cm" || layout.Cm(f.H) != "0.68cm" {
			t.Errorf("%s: the bar's frame: %+v", name, f)
		}
	}
}

// A rounded text frame keeps its corners, look and text (a table in it
// too) through ODT (a custom shape holding the text: LibreOffice's text
// frames cannot round) and DOCX (a rounded rectangle).
func TestRoundedFrameCarried(t *testing.T) {
	src := "+++\n[[layout.frames]]\nname = \"Colophon\"\nanchor = \"page\"\npage = 1\nx = \"2cm\"\ny = \"26.5cm\"\nw = \"17cm\"\nh = \"1cm\"\n" +
		"wrap = \"none\"\nbackground = \"#ddef4a\"\nborder = \"0.035cm #469fbe\"\nradius = \"0.15cm\"\npadding = \"0.1cm 0.3cm\"\n+++\n" +
		"::: {#Colophon frame=Colophon}\n::: {table=grid columns=\"2.5cm 14cm\"}\n::: {table=row}\n::: {table=cell}\nLabel:\n:::\n\n" +
		"::: {table=cell}\nAddress text\n:::\n:::\n:::\n:::\n\nThe body.\n"
	for _, name := range []string{"odt", "docx"} {
		b, err := bundle.Parse(src)
		if err != nil {
			t.Fatal(err)
		}
		back := roundTrip(t, name, b)
		f, ok := back.Layout.Anchored("Colophon")
		if !ok {
			t.Errorf("%s: no frame Colophon in\n%s\n%s", name, back.Layout.Encode(), back.Content)
			continue
		}
		if layout.Cm(f.Radius) != "0.15cm" || f.Background == "" || f.Border == "" || layout.CmBox(f.Padding) != "0.1cm 0.3cm" ||
			layout.Cm(f.W) != "17cm" || layout.Cm(f.Y) != "26.5cm" {
			t.Errorf("%s: %+v", name, f)
		}
		var frame *model.Block
		model.Walk(back.Doc.Blocks, func(bl, _ *model.Block) bool {
			if layout.FrameOf(bl) == "Colophon" {
				frame = bl
			}
			return frame == nil
		})
		if frame == nil || len(frame.Children) != 1 || !strings.Contains(model.BlockText(frame), "Address text") {
			t.Errorf("%s: the frame's text:\n%s", name, back.Content)
		}
	}
}

// Region frames of a fresh ODT are its master pages' header and footer
// (page 1's own on a master page of its own), placed and drawn as the
// frames are, and read back as the same frames: their names, pages,
// places, look; a rounded one through a shape in its footer.
func TestRegionFramesODT(t *testing.T) {
	src := "+++\n[layout.page]\nmargins = \"2cm\"\n\n[[layout.frames]]\nname = \"Masthead\"\nanchor = \"page\"\npage = 1\npages = \"all\"\nregion = \"header\"\n" +
		"x = \"2cm\"\ny = \"1cm\"\nw = \"17cm\"\nh = \"1.5cm\"\nwrap = \"none\"\nbackground = \"#e4f2f4\"\npadding = \"0.1cm 0.2cm\"\n\n" +
		"[[layout.frames]]\nname = \"Colophon\"\nanchor = \"page\"\npage = 1\nregion = \"footer\"\nx = \"2cm\"\ny = \"26.5cm\"\nw = \"17cm\"\nh = \"1cm\"\n" +
		"wrap = \"none\"\nbackground = \"#ddef4a\"\nborder = \"0.035cm #469fbe\"\nradius = \"0.15cm\"\npadding = \"0.12cm\"\n+++\n" +
		"::: {#Masthead frame=Masthead}\nThe masthead\n:::\n\n::: {#Colophon frame=Colophon}\nThe colophon\n:::\n\nThe body.\n"
	b, err := bundle.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	back := roundTrip(t, "odt", b)
	m, ok := back.Layout.Anchored("Masthead")
	if !ok || m.Region != layout.RegionHeader || m.Pages != "all" || layout.Cm(m.Y) != "1cm" || layout.Cm(m.H) != "1.5cm" ||
		layout.Cm(m.X) != "2cm" || layout.Cm(m.W) != "17cm" || m.Background != "#e4f2f4" || layout.CmBox(m.Padding) != "0.1cm 0.2cm" {
		t.Errorf("Masthead: %+v\n%s", m, back.Layout.Encode())
	}
	c, ok := back.Layout.Anchored("Colophon")
	if !ok || c.Region != layout.RegionFooter || c.Pages != "" || c.Page != 1 || layout.Cm(c.Y) != "26.5cm" || layout.Cm(c.H) != "1cm" || layout.Cm(c.Radius) != "0.15cm" ||
		c.Background != "#ddef4a" || c.Border == "" || layout.CmBox(c.Padding) != "0.12cm" {
		t.Errorf("Colophon: %+v\n%s", c, back.Layout.Encode())
	}
	if len(back.Layout.AnchoredFrames) != 2 {
		t.Errorf("frames:\n%s", back.Layout.Encode())
	}
	for _, want := range []string{"{#Masthead frame=Masthead}\nThe masthead", "{#Colophon frame=Colophon}\nThe colophon"} {
		if !strings.Contains(back.Content, want) {
			t.Errorf("no %q in:\n%s", want, back.Content)
		}
	}
}

// A frame's picture behind its text (image =) is kept by the ODT, as
// the frame's background picture.
func TestFrameImageODT(t *testing.T) {
	src := "+++\n[[layout.frames]]\nname = \"Bar\"\nanchor = \"page\"\npage = 1\nx = \"2cm\"\ny = \"3cm\"\nw = \"17cm\"\nh = \"0.7cm\"\nimage = \"assets/bar.png\"\nwrap = \"none\"\n+++\n" +
		"::: {#Bar frame=Bar}\nOn the bar.\n:::\n\nThe body.\n"
	b, err := bundle.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	b.Files["assets/bar.png"] = officetest.PNG(40, 2)
	back := roundTrip(t, "odt", b)
	f, ok := back.Layout.Anchored("Bar")
	if !ok || f.Image == "" || back.Files[f.Image] == nil {
		t.Errorf("frame %+v, files %d", f, len(back.Files))
	}
}
