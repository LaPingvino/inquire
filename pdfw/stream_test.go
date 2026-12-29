// SPDX-License-Identifier: MIT

package pdfw_test

import (
	"bytes"
	"testing"

	"github.com/LaPingvino/inquire/internal/pdftree"
	"github.com/LaPingvino/inquire/pdfw"
)

// streamDoc makes the same document either way: tagged, linked,
// outlined, a picture, a transparency and a shading, three pages.
func streamDoc(t *testing.T, stream bool) []byte {
	t.Helper()
	ff, err := pdfw.CachedFont(mustRead(t, "../typeset/notosans/NotoSans-Regular.ttf"), 0)
	if err != nil {
		t.Fatal(err)
	}
	d := pdfw.New()
	d.Info.Title = "Streamed"
	d.Lang = "en"
	root := d.Tag()
	f := d.AddFont(ff)
	im, err := d.AddImageData(onePixelPNG())
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if stream {
		if err := d.BeginStream(&buf); err != nil {
			t.Fatal(err)
		}
	}
	var first *pdfw.Page
	for i := range 3 {
		p := d.AddPage(300, 400)
		if i == 0 {
			first = p
		}
		e := root.Add("P")
		p.BeginContent(e)
		p.ShowGlyphs(f, 10, 20, 40, f.Glyphs("Page text"), pdfw.TextOptions{})
		p.EndMarked()
		p.SetAlpha(0.5, 0.5, "Multiply")
		p.SetFillRGB(200, 0, 0)
		p.Rect(20, 60, 50, 20, pdfw.Fill)
		p.DrawImage(im, 20, 100, 20, 20)
		p.Save()
		p.ClipRect(20, 140, 100, 20)
		p.AxialShading("DeviceRGB", 20, 140, 120, 140, []float64{0, 1},
			[][]float64{{1, 0, 0}, {0, 0, 1}})
		p.Restore()
		link := root.Add("Link")
		p.BeginContent(link)
		p.ShowGlyphs(f, 10, 20, 200, f.Glyphs("home"), pdfw.TextOptions{})
		p.EndMarked()
		p.LinkDest(20, 190, 30, 12, &pdfw.Dest{Page: first, Y: 10}).SetStruct(link)
		p.LinkURI(20, 220, 30, 12, "https://example.org")
		d.AddOutline("Page", 0, &pdfw.Dest{Page: p, Y: 0})
		d.SetPageLabel(pdfw.PageLabel{Page: p, Style: "D", First: i + 1})
		if stream {
			before := buf.Len()
			if err := d.FlushPage(p); err != nil {
				t.Fatal(err)
			}
			if buf.Len() <= before {
				t.Fatal("FlushPage wrote nothing")
			}
			if !p.Flushed() {
				t.Fatal("page not flushed")
			}
		}
	}
	if stream {
		if err := d.Write(&buf); err == nil {
			t.Fatal("Write(out) on a streaming document: no error")
		}
		if err := d.Write(nil); err != nil {
			t.Fatal(err)
		}
		if err := d.Write(nil); err == nil {
			t.Fatal("written twice: no error")
		}
	} else if err := d.Write(&buf); err != nil {
		t.Fatal(err)
	}
	if err := pdftree.Check(buf.Bytes()); err != nil {
		t.Fatalf("page tree: %v", err)
	}
	return buf.Bytes()
}

// One serializer, two retention modes: flushing each page as it is
// finished makes the resident document's bytes.
func TestStreamByteIdentical(t *testing.T) {
	resident, streamed := streamDoc(t, false), streamDoc(t, true)
	if !bytes.Equal(resident, streamed) {
		at := 0
		for at < min(len(resident), len(streamed)) && resident[at] == streamed[at] {
			at++
		}
		t.Fatalf("differ at byte %d of %d/%d", at, len(resident), len(streamed))
	}
}

// A flushed page is finished: drawing on it, or taking it out, is a
// programming error said at once.
func TestStreamFlushedPageIsFinished(t *testing.T) {
	d := pdfw.New()
	var buf bytes.Buffer
	p := d.AddPage(300, 400)
	if err := d.FlushPage(p); err == nil {
		t.Fatal("FlushPage before BeginStream: no error")
	}
	if err := d.BeginStream(&buf); err != nil {
		t.Fatal(err)
	}
	if err := d.BeginStream(&buf); err == nil {
		t.Fatal("BeginStream twice: no error")
	}
	if err := d.FlushPage(p); err != nil {
		t.Fatal(err)
	}
	if err := d.FlushPage(p); err == nil {
		t.Fatal("FlushPage twice: no error")
	}
	mustPanic := func(what string, f func()) {
		t.Helper()
		defer func() {
			if recover() == nil {
				t.Errorf("%s: no panic", what)
			}
		}()
		f()
	}
	mustPanic("drawing on a flushed page", func() { p.Rect(0, 0, 10, 10, pdfw.Fill) })
	mustPanic("taking a flushed page out", func() { d.RemovePages(func(int) bool { return false }) })
	if err := d.Write(nil); err != nil {
		t.Fatal(err)
	}
}
