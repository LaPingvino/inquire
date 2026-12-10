package corpus

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

// viaFormat writes src (a .dj document) as format name and reads it back.
func viaFormat(t *testing.T, src, name string) *bundle.Bundle {
	t.Helper()
	b, err := bundle.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(Formats(), func(f Format) bool { return f.Name == name })
	if i < 0 {
		t.Fatalf("no format %s", name)
	}
	f := Formats()[i]
	p := filepath.Join(t.TempDir(), "out"+f.Ext)
	if err := f.Write(b, p); err != nil {
		t.Fatal(err)
	}
	back, err := f.Read(p)
	if err != nil {
		t.Fatal(err)
	}
	return back
}

// TestRawForOtherFormatsLeftOut: raw content for another format (```=html,
// ```=latex, `x`{=html}), at the top, in a list and in a quote, is never
// written as visible text.
func TestRawForOtherFormatsLeftOut(t *testing.T) {
	src := "Before.\n\n``` =html\n<div>HTMLSOURCE</div>\n```\n\n``` =latex\n\\begin{LATEXSOURCE}\n```\n\n" +
		"- item\n\n  ``` =html\n  <p>LISTSOURCE</p>\n  ```\n\n> quoted\n>\n> ``` =latex\n> \\QUOTESOURCE\n> ```\n\n" +
		"Inline `<b>INLINESOURCE</b>`{=html} here.\n\nAfter.\n"
	for _, name := range []string{"docx", "odt", "rtf", "fb2"} {
		t.Run(name, func(t *testing.T) {
			back := viaFormat(t, src, name)
			text := Text(back)
			for _, w := range []string{"HTMLSOURCE", "LATEXSOURCE", "LISTSOURCE", "QUOTESOURCE", "INLINESOURCE", "<div>", "begin"} {
				if strings.Contains(text, w) {
					t.Errorf("%s shows raw source %q:\n%s", name, w, text)
				}
			}
			for _, w := range []string{"Before.", "item", "quoted", "here.", "After."} {
				if !strings.Contains(text, w) {
					t.Errorf("%s lost %q:\n%s", name, w, text)
				}
			}
		})
	}
}


// A picture named by its address is never dropped: DOCX, ODT and RTF
// link it (r:link, xlink:href, INCLUDEPICTURE) and read it back as that
// picture; FB2, whose pictures are binaries, links to it with its
// description.
func TestPictureByAddressKept(t *testing.T) {
	src := "Before ![a remote picture](https://example.org/p.png) after.\n"
	for _, name := range []string{"docx", "odt", "rtf", "fb2"} {
		t.Run(name, func(t *testing.T) {
			back := viaFormat(t, src, name)
			want := "![a remote picture](https://example.org/p.png)"
			if name == "fb2" {
				want = "[a remote picture](https://example.org/p.png)"
			}
			if !strings.Contains(back.Content, want) {
				t.Errorf("%s:\n%s", name, back.Content)
			}
		})
	}
}
