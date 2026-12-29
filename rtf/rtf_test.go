package rtf

import (
	"bytes"
	le "encoding/binary"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"os/exec"
	"strconv"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/metafile/metafiletest"
)

func read(t *testing.T, src string) *bundle.Bundle {
	t.Helper()
	b, err := Read(strings.NewReader(src), int64(len(src)))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func write(t *testing.T, b *bundle.Bundle, opt Options) string {
	t.Helper()
	var buf bytes.Buffer
	if err := Write(b, &buf, opt); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

// doc has every kind of block and inline RTF carries.
const doc = `# Heading one

Some _emph_, *strong*, {-struck-}, ` + "`code`" + `, H~2~O, x^2^, [under]{.underline}, a [link](https://example.org) and a note.[^1]

## Second: Unicode ĉ € 𝄞 “quoted”

- one
- two
  - nested
- three

3. third
4. fourth

> A quote.

{.Remark}
A paragraph in a style of its own, with [a span]{.Term}.

` + "```" + `
code line 1

code line 3
` + "```" + `

| A | B |
|---|---|
| 1 | 2 |
| ü | € |

* * *

[^1]: The note text.
`

func TestRoundTrip(t *testing.T) {
	b, err := bundle.Parse(doc)
	if err != nil {
		t.Fatal(err)
	}
	src := write(t, b, Options{})
	back := read(t, src)
	if back.Content != b.Content {
		t.Errorf("round trip:\n--- in\n%s\n--- out\n%s\n--- rtf\n%s", b.Content, back.Content, src)
	}
	for _, want := range []string{"[paragraph.Remark]", "[character.Term]"} {
		if !strings.Contains(back.StylesTOML, want) {
			t.Errorf("styles lack %s:\n%s", want, back.StylesTOML)
		}
	}
}

func TestNotRTF(t *testing.T) {
	if _, err := Read(strings.NewReader("hello"), 5); err == nil {
		t.Error("read plain text as RTF")
	}
}

// Encodings: \'hh in the document's code page and in a font's charset,
// \uN with its fallback skipped (\uc0, \uc1, \uc2, the count scoped to
// its group), negative \u and surrogate pairs.
func TestEncodings(t *testing.T) {
	src := `{\rtf1\ansi\ansicpg1250\deff0{\fonttbl{\f0 Times;}{\f1\fcharset204 Arial;}}
\pard Kon\'e8no {\f1 \'cf\'f0\'e8\'e2\'e5\'f2} caf\u233?{\uc2 na\u239\'3f\'3fve} \uc0\u8364 x {\u-10179\u-8694}\par
\pard a\u8212?\'97b\par}`
	b := read(t, src)
	// \uc0 is still in force in the second paragraph: the ? is text
	if want := "Končno Привет cafénaïve €x 😊\n\na—?—b\n"; b.Content != want {
		t.Errorf("got %q", b.Content)
	}
}

// Hand-written RTF as WordPad and Word write it: a style sheet whose
// direct formatting repeats the style, \pn numbering, \listtable lists,
// a table with a header row, fields, hidden text, a \bin picture.
func TestReadWordStyle(t *testing.T) {
	src := `{\rtf1\ansi\ansicpg1252\deff0{\fonttbl{\f0\froman Times New Roman;}{\f1\fmodern Courier New;}}
{\stylesheet{\s0 Normal;}{\s1\sbasedon0\b\fs32 heading 1;}{\s2\sbasedon0\i\li720 Block Text;}{\*\cs10\additive\i Emphasis;}{\*\cs11\b Key Word;}}
{\*\listtable{\list{\listlevel\levelnfc0\levelstartat5}{\listlevel\levelnfc23}\listid7}}
{\*\listoverridetable{\listoverride\listid7\ls1}}
{\info{\title A t\'eftle}{\author Someone}}
\pard\plain\s1\b\fs32 Title {\b again}\par
\pard\plain\s0 Plain {\cs10\i emphasised} and {\cs11\b key} and {\v hidden}and {\field{\*\fldinst PAGE}{\fldrslt 7}} and {\field{\*\fldinst HYPERLINK \\l "sec"}{\fldrslt{\cs12 there}}}.\par
\pard\plain\s2\i Quoted, {\i not emphasised}.\par
\pard\plain{\pntext\f0 1.\tab}{\*\pn\pnlvlbody\pndec\pnstart1{\pntxta .}}Old one\par
\pard\plain{\pntext\f0 2.\tab}{\*\pn\pnlvlbody\pndec\pnstart1{\pntxta .}}Old two\par
\pard\plain\ls1\ilvl0{\listtext 5.\tab}Fifth\par
\pard\plain\ls1\ilvl1{\listtext \'b7\tab}Dot\par
\pard\plain\ls1\ilvl0{\listtext 6.\tab}Sixth\par
\trowd\trhdr\cellx1000\cellx2000\pard\intbl H1\cell\pard\intbl H2\cell\row
\trowd\cellx1000\cellx2000\pard\intbl a\par b\cell\pard\intbl {\b c}\cell\row
\pard\plain After{\*\unknown skipped}.\par
\pard {\f1 mono line}\par
}`
	b := read(t, src)
	want := `# Title again

Plain _emphasised_ and [key]{.KeyWord} and and 7 and [there](#sec).

> Quoted, not emphasised.

1. Old one
2. Old two

5. Fifth
   - Dot
6. Sixth

| H1 | H2 |
|---|---|
| a b | *c* |

After.

` + "```" + `
mono line
` + "```" + `
`
	if b.Content != want {
		t.Errorf("got:\n%s\nwant:\n%s", b.Content, want)
	}
	if b.Meta.Title != "A tïtle" || b.Meta.Author != "Someone" {
		t.Errorf("meta %+v", b.Meta)
	}
	if !strings.Contains(b.StylesTOML, "[character.KeyWord]") {
		t.Errorf("styles:\n%s", b.StylesTOML)
	}
}

func tinyPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 3, 2))
	img.Set(1, 1, color.RGBA{255, 0, 0, 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestPictures(t *testing.T) {
	b, err := bundle.Parse("A ![pic](assets/p.png) and ![gone](assets/none.svg).\n")
	if err != nil {
		t.Fatal(err)
	}
	pic := tinyPNG(t)
	b.Files["assets/p.png"] = pic
	src := write(t, b, Options{})
	if !strings.Contains(src, `\pngblip\picw3\pich2\picwgoal45\pichgoal30`) {
		t.Errorf("no picture:\n%s", src)
	}
	back := read(t, src)
	if back.Content != "A ![](assets/image1.png) and gone.\n" || !bytes.Equal(back.Files["assets/image1.png"], pic) {
		t.Errorf("back: %q %v", back.Content, back.Files)
	}
	// \bin data, as some writers give it
	bin := "{\\rtf1 {\\pict\\pngblip\\bin" + strconv.Itoa(len(pic)) + " " + string(pic) + "}\\par}"
	if b2 := read(t, bin); !bytes.Equal(b2.Files["assets/image1.png"], pic) {
		t.Errorf("bin: %q", b2.Content)
	}
}

func TestChanges(t *testing.T) {
	b, err := bundle.Parse("Keep {++added++}{--gone--} text{>>a remark<<}.\n")
	if err != nil {
		t.Fatal(err)
	}
	if got := read(t, write(t, b, Options{})).Content; got != "Keep added text.\n" {
		t.Errorf("accepted: %q", got)
	}
	src := write(t, b, Options{ShowChanges: true})
	if got := read(t, src).Content; got != "Keep {++added++}{--gone--} text{_[a remark]_}.\n" {
		t.Errorf("shown: %q\n%s", got, src)
	}
}

func pandoc(t *testing.T) string {
	t.Helper()
	p, err := exec.LookPath("pandoc")
	if err != nil {
		t.Skip("pandoc not installed")
	}
	return p
}

// pandoc reads what Write makes with the structure it has.
func TestPandocReads(t *testing.T) {
	p := pandoc(t)
	b, err := bundle.Parse(doc)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(p, "-f", "rtf", "-t", "markdown")
	cmd.Stdin = strings.NewReader(write(t, b, Options{}))
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	md := string(out)
	for _, want := range []string{"# Heading one", "*emph*", "**strong**", "~~struck~~", "[link](https://example.org)",
		"Unicode ĉ €", "quoted", "-   one", "-   nested", "-   three", // pandoc pads bullet markers to four columns
		"3.  third", "[^1]", "The note text.", "code line 1", "ü"} {
		if !strings.Contains(md, want) {
			t.Errorf("pandoc's reading lacks %q:\n%s", want, md)
		}
	}
}

// mdDoc is doc in pandoc's Markdown.
const mdDoc = `# Heading one

Some *emph*, **strong**, ~~struck~~, ` + "`code`" + `, H~2~O, x^2^, a [link](https://example.org) and a note.[^1]

## Second: Unicode ĉ € 𝄞 “quoted”

- one
- two
    - nested
- three

3. third
4. fourth

` + "```" + `
code line 1

code line 3
` + "```" + `

| A | B |
|---|---|
| 1 | 2 |
| ü | € |

[^1]: The note text.
`

// A list with no list structure — pandoc's RTF writer emits a hanging
// indent and the marker as literal text before a tab — reads as a list,
// nesting by indent, an ordered list after a bullet one its own list.
func TestReadFakeList(t *testing.T) {
	src := `{\rtf1\ansi\deff0{\fonttbl{\f0 \fswiss Helvetica;}}` + "\n" +
		`{\pard \ql \f0 \sa0 \li360 \fi-360 \bullet \tx360\tab one\par}` + "\n" +
		`{\pard \ql \f0 \sa0 \li360 \fi-360 \bullet \tx360\tab two\par}` + "\n" +
		`{\pard \ql \f0 \sa0 \li720 \fi-360 \endash \tx360\tab nested\sa180\par}` + "\n" +
		`{\pard \ql \f0 \sa0 \li360 \fi-360 \bullet \tx360\tab three\sa180\par}` + "\n" +
		`{\pard \ql \f0 \sa0 \li360 \fi-360 3.\tx360\tab third\par}` + "\n" +
		`{\pard \ql \f0 \sa0 \li360 \fi-360 4.\tx360\tab fourth\sa180\par}` + "\n" +
		// No marker, and a marker with no hanging indent: paragraphs.
		`{\pard \ql \f0 \li360 \fi-360 Just hanging text\par}` + "\n" +
		`{\pard \ql \f0 \bullet\tab Not a list\par}` + "\n}"
	b := read(t, src)
	for _, want := range []string{"- one\n- two\n  - nested\n- three", "3. third\n4. fourth",
		"Just hanging text", "•\tNot a list"} {
		if !strings.Contains(b.Content, want) {
			t.Errorf("lacks %q:\n%s", want, b.Content)
		}
	}
}

// Read takes pandoc's RTF.
func TestReadPandoc(t *testing.T) {
	p := pandoc(t)
	cmd := exec.Command(p, "-f", "markdown", "-t", "rtf", "-s")
	cmd.Stdin = strings.NewReader(mdDoc)
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	b := read(t, string(out))
	for _, want := range []string{"# Heading one", "_emph_", "*strong*", "{-struck-}", "`code`", "H~2~O", "[link](https://example.org)",
		"## Second: Unicode ĉ € 𝄞", "- one\n- two\n  - nested\n- three", "3. third\n4. fourth", "[^1]: The note text.",
		"```\ncode line 1\n\ncode line 3\n```", "| ü | € |"} {
		if !strings.Contains(b.Content, want) {
			t.Errorf("lacks %q:\n%s", want, b.Content)
		}
	}
}

// A broken file reads as far as it goes, never panics.
func TestTruncated(t *testing.T) {
	b, err := bundle.Parse(doc)
	if err != nil {
		t.Fatal(err)
	}
	src := write(t, b, Options{})
	for n := 6; n < len(src); n += 7 {
		if _, err := Read(strings.NewReader(src[:n]), int64(n)); err != nil {
			t.Fatalf("at %d: %v", n, err)
		}
	}
	deep := `{\rtf1 ` + strings.Repeat("{", 5000) + "x" + `\bin99999 ab`
	if _, err := Read(strings.NewReader(deep), int64(len(deep))); err != nil {
		t.Fatal(err)
	}
}

func TestClassName(t *testing.T) {
	for in, want := range map[string]string{"Body Text": "BodyText", "Normal": "", "überschrift x": "ÜberschriftX", "a.b(c)": "AB_c_"} {
		if got := className(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

// Pictures RTF has no keyword for are carried: a GIF and an SVG drawn as
// PNGs, an EMF and a placeable WMF as metafiles (the WMF read back with
// its placeable header), one named by its address as an INCLUDEPICTURE
// field; none comes back as its description in the text.
func TestPictureKinds(t *testing.T) {
	b, err := bundle.Parse("![g](assets/a.gif) ![s](assets/d.svg) ![e](assets/m.emf) ![w](assets/m.wmf) ![remote one](https://example.org/x.png)\n")
	if err != nil {
		t.Fatal(err)
	}
	var gifBuf bytes.Buffer
	if err := gif.Encode(&gifBuf, image.NewPaletted(image.Rect(0, 0, 4, 3), color.Palette{color.White, color.Black}), nil); err != nil {
		t.Fatal(err)
	}
	b.Files["assets/a.gif"] = gifBuf.Bytes()
	b.Files["assets/d.svg"] = []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="20" height="10"><rect width="20" height="10" fill="red"/></svg>`)
	emf := make([]byte, 108)
	le.LittleEndian.PutUint32(emf, 1)
	le.LittleEndian.PutUint32(emf[32:], 1000) // rclFrame: 10 × 5 mm
	le.LittleEndian.PutUint32(emf[36:], 500)
	copy(emf[40:], " EMF")
	b.Files["assets/m.emf"] = emf
	records := []byte{1, 0, 9, 0, 0, 3, 3, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 3, 0, 0, 0, 0, 0} // a header and EOF
	b.Files["assets/m.wmf"] = placeable(records, 1440, 720)
	src := write(t, b, Options{})
	for _, want := range []string{`\pngblip\picw4\pich3`, `\pngblip\picw20\pich10`, `\emfblip\picw1000\pich500\picwgoal566\pichgoal283`,
		`\wmetafile8\picw2540\pich1270\picwgoal1440\pichgoal720`, `{\field{\*\fldinst{INCLUDEPICTURE "https://example.org/x.png" \\d}}{\fldrslt{remote one}}}`} {
		if !strings.Contains(src, want) {
			t.Errorf("missing %s in\n%s", want, src)
		}
	}
	back := read(t, src)
	if want := "![](assets/image1.png) ![](assets/image2.png) ![](assets/image3.emf) ![](assets/image4.wmf) ![remote one](https://example.org/x.png)\n"; back.Content != want {
		t.Errorf("back:\n%s\nwant\n%s", back.Content, want)
	}
	if !bytes.Equal(back.Files["assets/image3.emf"], emf) || !bytes.Equal(back.Files["assets/image4.wmf"], b.Files["assets/m.wmf"]) {
		t.Error("metafiles changed")
	}
}

// An SVM, which RTF has no keyword for, goes in as its PNG drawing at
// its own size (20 by 10 mm: 1134 by 567 twips) and comes back as a
// picture; an SVM that draws nothing is still its description.
func TestPictureSVM(t *testing.T) {
	b, err := bundle.Parse("![v](assets/o.svm) ![dead](assets/x.svm)\n")
	if err != nil {
		t.Fatal(err)
	}
	b.Files["assets/o.svm"] = metafiletest.SVM()
	b.Files["assets/x.svm"] = []byte("VCLMTF\x01\x00")
	src := write(t, b, Options{})
	if !strings.Contains(src, `\pngblip\picw`) || !strings.Contains(src, `\picwgoal1134\pichgoal567`) {
		t.Errorf("no PNG drawing of the SVM:\n%.400s", src)
	}
	back := read(t, src)
	if want := "![](assets/image1.png) dead\n"; back.Content != want {
		t.Errorf("back:\n%s\nwant\n%s", back.Content, want)
	}
}
