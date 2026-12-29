// SPDX-License-Identifier: MIT

package pdfw_test

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/internal/pdftree"
	"github.com/LaPingvino/inquire/pdfw"
)

// The page tree holds pages only, each linked back to it, and whatever
// names a page names one in it: with a structure tree, links and an
// outline to pages taken out (RemovePages), and written twice (handover
// 103: mutool clean found a non-page object in a page tree).
func TestPageTreeWalks(t *testing.T) {
	ff, err := pdfw.CachedFont(mustRead(t, "../typeset/notosans/NotoSans-Regular.ttf"), 0)
	if err != nil {
		t.Fatal(err)
	}
	d := pdfw.New()
	d.Info.Title = "Tree"
	root := d.Tag()
	f := d.AddFont(ff)
	var pages []*pdfw.Page
	for i := range 5 {
		p := d.AddPage(300, 400)
		pages = append(pages, p)
		e := root.Add("P")
		p.BeginContent(e)
		p.ShowGlyphs(f, 10, 20, 40, f.Glyphs("Page text"), pdfw.TextOptions{})
		p.EndMarked()
		link := root.Add("Link")
		p.BeginContent(link)
		p.ShowGlyphs(f, 10, 20, 80, f.Glyphs("next"), pdfw.TextOptions{})
		p.EndMarked()
		if i > 0 {
			p.LinkDest(20, 70, 30, 12, &pdfw.Dest{Page: pages[0], Y: 10}).SetStruct(link)
		}
		p.LinkURI(20, 100, 30, 12, "https://example.org")
		d.AddOutline("Page", 0, &pdfw.Dest{Page: p, Y: 0})
	}
	pages[4].LinkDest(20, 120, 30, 12, &pdfw.Dest{Page: pages[2]})
	im, err := d.AddImageData(onePixelPNG())
	if err != nil {
		t.Fatal(err)
	}
	pages[3].DrawImage(im, 10, 10, 20, 20)
	check := func(what string) {
		t.Helper()
		var last []byte
		for range 2 { // written again, the same bytes
			var b bytes.Buffer
			if err := d.Write(&b); err != nil {
				t.Fatal(err)
			}
			if err := pdftree.Check(b.Bytes()); err != nil {
				t.Errorf("%s: %v", what, err)
			}
			if last != nil && !bytes.Equal(last, b.Bytes()) {
				t.Errorf("%s: written again, it differs", what)
			}
			last = b.Bytes()
		}
	}
	check("five pages")
	d.RemovePages(func(i int) bool { return i != 0 && i != 2 }) // the link target and a linked page gone
	check("pages 1 and 3 taken out")
}

// The check finds what a strict reader trips on: the catalog in /Kids, a
// /Count off by one, a reference to an object not written.
func TestPageTreeCheckFinds(t *testing.T) {
	d := pdfw.New()
	d.Compress = false // plain objects, so the faults below can be spelled in
	d.AddPage(300, 400)
	d.AddPage(300, 400)
	var b bytes.Buffer
	if err := d.Write(&b); err != nil {
		t.Fatal(err)
	}
	good := b.String()
	if err := pdftree.Check([]byte(good)); err != nil {
		t.Fatalf("a plain PDF: %v", err)
	}
	for _, c := range []struct{ from, to, want string }{
		{"/Count 2", "/Count 3", "/Count"},
		{"/Parent 5 0 R", "/Parent 1 0 R", "/Parent"},
		{"/Kids [3 0 R", "/Kids [6 0 R", "non-page object"}, // the catalog, not a page
		{"/Kids [3 0 R", "/Kids [0 0 R", "not written"},
	} {
		bad := strings.Replace(good, c.from, c.to, 1)
		if bad == good {
			t.Fatalf("no %q in\n%s", c.from, good)
		}
		if err := pdftree.Check([]byte(bad)); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s → %s: %v, want %q", c.from, c.to, err, c.want)
		}
	}
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func onePixelPNG() []byte {
	var b bytes.Buffer
	img := image.NewGray(image.Rect(0, 0, 1, 1))
	_ = png.Encode(&b, img)
	return b.Bytes()
}
