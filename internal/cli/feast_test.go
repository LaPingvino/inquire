package cli

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/canvas"
	"github.com/LaPingvino/inquire/formats"
	"github.com/LaPingvino/inquire/internal/office/officetest"
	"github.com/LaPingvino/inquire/render"
)

const star = "🟙" // U+1F7D9, outside the BMP: the regression Muĉjo found

// drawnText is what a rendered document draws, page by page.
func drawnText(res *render.Result) []string {
	var pages []string
	for _, p := range res.Drawing.Pages {
		var b strings.Builder
		for _, m := range p.Marks {
			if tx, ok := m.(canvas.Text); ok {
				b.WriteString(tx.Text + " ")
			}
		}
		pages = append(pages, b.String())
	}
	return pages
}

func readFile(t *testing.T, p string) string {
	t.Helper()
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// haveStar reports whether this computer has a font with 🟙 (the PDF
// takes it from the system's fonts: never bundled).
func haveStar(t *testing.T) bool {
	t.Helper()
	if canvas.SystemFont('🟙', false, "en") == nil {
		t.Log("no font of this computer's has 🟙: its drawing is not checked")
		return false
	}
	return true
}

// The feast program (testdata/feast): a real document a community
// prints, made up for the test: Portuguese headings and text, English
// quotations with their sources, date, time and place from data, two
// pages. check passes, the sources stand under their quotes, the
// quotes are tagged English in a Portuguese PDF, the last section goes
// to page 2 whole and render --fit says by how much it misses one page.
func TestFeastProgram(t *testing.T) {
	glyph := haveStar(t)
	doc := filepath.Join("..", "..", "testdata", "feast", "feast.dj")
	if out, _, code := run(t, "", "check", doc); code != 0 || out != "ok\n" {
		t.Errorf("check: %s", out)
	}
	// through a bundle and back: the same bytes
	folder, back := filepath.Join(t.TempDir(), "feast"), filepath.Join(t.TempDir(), "feast.dj")
	if _, e, code := run(t, "", "convert", doc, folder); code != 0 {
		t.Fatal(e)
	}
	if _, e, code := run(t, "", "convert", folder, back); code != 0 {
		t.Fatal(e)
	}
	if a, b := readFile(t, doc), readFile(t, back); a != b {
		t.Errorf(".dj → bundle → .dj changed it:\n%s", b)
	}
	b, err := bundle.Load(doc)
	if err != nil {
		t.Fatal(err)
	}
	var pdf bytes.Buffer
	res, err := render.PDF(b, &pdf, render.Options{})
	if err != nil {
		t.Fatal(err)
	}
	pages := drawnText(res)
	for i := range pages {
		pages[i] = strings.Join(strings.Fields(pages[i]), " ")
	}
	if len(pages) != 2 {
		t.Fatalf("%d pages", len(pages))
	}
	title := "Festa da Luz"
	if glyph {
		title += " " + star
	}
	for _, want := range []string{title, "12 de dezembro de 2026 · 18:00 · Sala do Jardim, Setúbal",
		"— Ines Varela, The Lamp and the Road, ch. 2", "— Tomas Reis, Sayings of the Harbour, no. 14"} {
		if !strings.Contains(pages[0], want) {
			t.Errorf("page 1 has no %q", want)
		}
	}
	if glyph && !strings.Contains(pages[1], star) || !strings.Contains(pages[1], "Parte de convívio") {
		t.Errorf("page 2: %s", pages[1])
	}
	if p := res.Pages[1]; p.First != "#social" || p.Continues != "" {
		t.Errorf("page 2 starts with %q (continues %q)", p.First, p.Continues)
	}
	// /Lang entries live in dictionary objects, packed into object
	// streams: search the inflated streams too.
	haystack := pdf.Bytes()
	for rest := haystack; ; {
		i := bytes.Index(rest, []byte("stream\n"))
		if i < 0 {
			break
		}
		rest = rest[i+len("stream\n"):]
		if zr, err := zlib.NewReader(bytes.NewReader(rest)); err == nil {
			if data, err := io.ReadAll(zr); err == nil {
				haystack = append(haystack, data...)
			}
			zr.Close()
		}
	}
	for _, want := range []string{"/Lang (pt-PT)", "/Lang (en)"} {
		if !bytes.Contains(haystack, []byte(want)) {
			t.Errorf("the PDF has no %s", want)
		}
	}
	// a source is kept with its quote's last lines: never alone at a page's top
	for i, p := range pages[1:] {
		if strings.HasPrefix(strings.TrimSpace(p), "—") {
			t.Errorf("page %d starts with a source", i+2)
		}
	}
	out, _, code := run(t, "", "render", doc, "-o", filepath.Join(t.TempDir(), "f.pdf"), "--fit", "1")
	if code != 1 || !strings.Contains(out, "does not fit on 1 page: it takes 2") || !strings.Contains(out, "cut about") {
		t.Errorf("--fit 1: %d %s", code, out)
	}
	if _, _, code := run(t, "", "render", doc, "-o", filepath.Join(t.TempDir(), "f.pdf"), "--fit", "2"); code != 0 {
		t.Errorf("--fit 2 failed")
	}
	// DOCX and ODT: the quotes in English, the document in Portuguese
	dir := t.TempDir()
	for _, c := range []struct{ ext, part, doc, quote string }{
		{".docx", "word/document.xml", `<w:lang w:val="pt-PT"/>`, `<w:lang w:val="en"/>`},
		{".odt", "content.xml", `fo:language="pt" fo:country="PT"`, `fo:language="en"`},
	} {
		out := filepath.Join(dir, "feast"+c.ext)
		if err := formats.WriteFile(b, out, formats.Options{}); err != nil {
			t.Fatal(err)
		}
		data, _ := os.ReadFile(out)
		_, parts := officetest.Parts(t, data)
		if !strings.Contains(string(parts[c.part]), c.quote) || !strings.Contains(string(parts[c.part]), "— Ines Varela") {
			t.Errorf("%s: no %s or no source", c.ext, c.quote)
		}
		// read back: the quotes and their sources keep their styles
		rb, err := formats.ReadFile(out, formats.Options{})
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"{.Attribution", "> Let every house"} {
			if !strings.Contains(rb.Content, want) {
				t.Errorf("%s read back has no %q:\n%.1500s", c.ext, want, rb.Content)
			}
		}
		if !strings.Contains(string(parts["word/styles.xml"])+string(parts["styles.xml"]), c.doc) {
			t.Errorf("%s: the document's language is not its default", c.ext)
		}
	}
}

// 🟙 in a slide PDF, and in a DOCX paragraph edited through InQuire
// (read back from the DOCX written).
func TestStarSlidesAndEditedDOCX(t *testing.T) {
	glyph := haveStar(t)
	deck := writeDJ(t, "deck.dj", "+++\n[meta]\nkind = \"slides\"\n+++\n# Deck "+star+"\n\n## A slide\n\n- a star "+star+" here\n")
	b, err := bundle.Load(deck)
	if err != nil {
		t.Fatal(err)
	}
	var pdf bytes.Buffer
	res, err := render.PDF(b, &pdf, render.Options{})
	if err != nil {
		t.Fatal(err)
	}
	pages := drawnText(res)
	for i := range pages {
		pages[i] = strings.Join(strings.Fields(pages[i]), " ")
	}
	if len(pages) != 2 || glyph && (!strings.Contains(pages[0], star) || !strings.Contains(pages[1], "a star "+star)) {
		t.Errorf("slides: %q", pages)
	}
	dir := t.TempDir()
	folder := filepath.Join(dir, "client")
	if _, e, code := run(t, "", "convert", filepath.Join("..", "office", "testdata", "client.docx"), folder); code != 0 {
		t.Fatal(e)
	}
	if _, e, code := run(t, "Edited with a star "+star+" in it.", "set", folder, "#p4"); code != 0 {
		t.Fatal(e)
	}
	out := filepath.Join(dir, "edited.docx")
	if _, e, code := run(t, "", "convert", folder, out); code != 0 {
		t.Fatal(e)
	}
	back, err := formats.ReadFile(out, formats.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(back.Content, "Edited with a star "+star+" in it.") {
		t.Errorf("the star is not read back from the edited DOCX:\n%s", back.Content)
	}
}

// Wherever a page break falls in a long quote, its source is never alone
// at the top of a page: the quote's last lines go with it.
func TestSourceKeptWithQuote(t *testing.T) {
	for _, sentences := range []int{0, 2, 3, 9} { // quotes of 1 to 7 lines
		sourceKept(t, "{source=\"The Source\"}\n> "+strings.Repeat("A long quoted sentence that fills its line well enough. ", sentences)+"alpha omega.\n")
	}
}

func sourceKept(t *testing.T, quote string) {
	split, alone := 0, 0                // cases where the quote breaks over the pages; where it would leave the source alone
	for gap := 0; gap < 200; gap += 3 { // the break three points further up each time
		var b strings.Builder
		fmt.Fprintf(&b, "+++\n[styles.paragraph.Gap]\nbased-on = \"Body\"\nspace-after = \"%dpt\"\n+++\n# Q\n\n{.Gap}\nFirst.\n\n", gap)
		for range 22 {
			b.WriteString("Filler line.\n\n")
		}
		b.WriteString(quote)
		bd, err := bundle.Parse(b.String())
		if err != nil {
			t.Fatal(err)
		}
		res, err := render.PDF(bd, &bytes.Buffer{}, render.Options{})
		if err != nil {
			t.Fatal(err)
		}
		pages := drawnText(res)
		for i := range pages {
			pages[i] = strings.Join(strings.Fields(pages[i]), " ")
		}
		if len(pages) == 2 && strings.Contains(pages[0], "quoted") && strings.Contains(pages[1], "quoted") {
			split++
		}
		for i, p := range pages {
			at := strings.Index(p, "— The Source")
			if at < 0 {
				continue
			}
			if i > 0 && strings.Contains(pages[i-1], "omega") {
				alone++
			}
			if !strings.Contains(p[:at], "omega") || i > 0 && strings.Count(p[:at], "quoted") < 1 && strings.Contains(pages[i-1], "quoted") {
				t.Errorf("%d quoted, space after %dpt: the source is on page %d without the quote's last lines: %q",
					strings.Count(quote, "quoted"), gap, i+1, p[:at])
			}
		}
	}
	if split == 0 && strings.Count(quote, "quoted") > 5 {
		t.Error("no case breaks the quote over two pages: the test tests nothing")
	}
	if alone > 0 {
		t.Errorf("%d cases left the source alone", alone)
	}
}
