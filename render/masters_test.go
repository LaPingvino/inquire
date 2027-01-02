package render

import (
	"bytes"
	"image/color"
	"strings"
	"testing"
	"time"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/model"
)

// magazineLayout is a generic magazine's masters: an opener (a wide
// head frame over two columns, its foot naming it) and a body page.
// The sequence says Body for every page: an opener page is one a
// block is bound to, never the sequence's doing. grow makes the head
// frame take the room it needs from the columns.
func magazineLayout(grow bool) string {
	g := ""
	if grow {
		g = ", grow = true"
	}
	return `+++
[layout.page]
paper = "a4"
page-numbers = false
[layout.master.Opener]
frames = [
  { name = "top", x = "40pt", y = "40pt", w = "515pt", h = "250pt", flow = "main"` + g + ` },
  { name = "col1", x = "40pt", y = "310pt", w = "250pt", h = "480pt", flow = "main" },
  { name = "col2", x = "305pt", y = "310pt", w = "250pt", h = "480pt", flow = "main" },
  { name = "foot", x = "40pt", y = "800pt", w = "515pt", h = "14pt", text = "OPENER" },
]
[layout.master.Body]
frames = [
  { name = "body", x = "40pt", y = "40pt", w = "515pt", h = "750pt", flow = "main" },
  { name = "foot", x = "40pt", y = "800pt", w = "515pt", h = "14pt", text = "BODY" },
]
[[layout.sequence]]
master = "Body"
[layout.parts.feature]
master = "Opener"
start = "right"
+++
`
}

// words is a paragraph of n generic words, tagged so its lines can be
// told from another paragraph's.
func fillerWords(tag string, n int) string {
	return tag + " " + strings.Repeat("word ", n) + "\n\n"
}

func renderDoc(t *testing.T, src string) (*bundle.Bundle, *Result) {
	t.Helper()
	b, err := bundle.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	res, err := PDF(b, &buf, Options{Resident: true})
	if err != nil {
		t.Fatal(err)
	}
	return b, res
}

// pageOf is the page (from 1) a text first appears on, 0 for none.
func pageOf(res *Result, s string) int {
	for i, pg := range res.Drawing.Pages {
		if find(texts(pg), s) != nil {
			return i + 1
		}
	}
	return 0
}

func masterOfPage(res *Result, n int) string {
	for _, pg := range res.Pages {
		if pg.N == n {
			return pg.Master
		}
	}
	return ""
}

// A section bound to the opener master starts on it wherever the text
// before it reflows to; the pages after it fall back to the sequence.
func TestBoundMasterOpener(t *testing.T) {
	section := func(title string) string {
		return "# " + title + " {master=Opener}\n\n" + fillerWords("Standfirst", 60) +
			"{frame-break=true}\n" + fillerWords("Columns", 500) + fillerWords("Afterwards", 400)
	}
	for _, filler := range []int{0, 900} {
		src := magazineLayout(false) + fillerWords("Intro", 400+filler) + section("First Feature") + section("Second Feature")
		_, res := renderDoc(t, src)
		for _, title := range []string{"First", "Second"} {
			n := pageOf(res, title)
			if n == 0 {
				t.Fatalf("filler %d: %s Feature not found", filler, title)
			}
			if m := masterOfPage(res, n); m != "Opener" {
				t.Errorf("filler %d: %s Feature on page %d, master %q, want Opener", filler, title, n, m)
			}
			if find(texts(res.Drawing.Pages[n-1]), "OPENER") == nil {
				t.Errorf("filler %d: page %d has no opener foot", filler, n)
			}
			// the page after an opener is the sequence's again
			if n < len(res.Pages) && masterOfPage(res, n+1) == "Opener" &&
				pageOf(res, "Second") != n+1 {
				t.Errorf("filler %d: page %d after the opener is on Opener too", filler, n+1)
			}
		}
		if n := pageOf(res, "Intro"); masterOfPage(res, n) != "Body" {
			t.Errorf("filler %d: intro page %d master %q, want Body (the sequence)", filler, n, masterOfPage(res, n))
		}
		for _, w := range res.Warnings {
			if w.Code == "frame_overflow" {
				t.Errorf("filler %d: unexpected %v", filler, w)
			}
		}
	}
}

// A bound block at the document's start, and one landing on the fresh
// page a page break left, take that page for their master instead of
// starting another.
func TestBoundMasterFreshPage(t *testing.T) {
	src := magazineLayout(false) + "# Cover Story {master=Opener}\n\n" + fillerWords("Standfirst", 40) +
		"{frame-break=true}\n" + fillerWords("Columns", 100) +
		"{.PageBreak}\n" + fillerWords("Breaker", 5) +
		"# Next Feature {master=Opener}\n\n" + fillerWords("Standfirst", 40)
	_, res := renderDoc(t, src)
	if m := masterOfPage(res, 1); m != "Opener" {
		t.Errorf("page 1 master %q, want Opener (bound first block)", m)
	}
	n := pageOf(res, "Next")
	if m := masterOfPage(res, n); m != "Opener" {
		t.Errorf("Next Feature on page %d, master %q, want Opener", n, m)
	}
	if pageOf(res, "Breaker") != n-1 {
		t.Errorf("Breaker on page %d, Next Feature on %d: a blank page between", pageOf(res, "Breaker"), n)
	}
}

// A part's master binds its first page, on the side its start asks
// for; the blank page that may need has no master's foot.
func TestPartMaster(t *testing.T) {
	src := magazineLayout(false) + fillerWords("Intro", 100) +
		"# The Feature {part=feature}\n\n" + fillerWords("Standfirst", 40) +
		"{frame-break=true}\n" + fillerWords("Columns", 100)
	_, res := renderDoc(t, src)
	n := pageOf(res, "Feature")
	if n%2 != 1 {
		t.Errorf("feature on page %d, want a recto (odd)", n)
	}
	if m := masterOfPage(res, n); m != "Opener" {
		t.Errorf("feature page %d master %q, want Opener (the part's master)", n, m)
	}
	for _, blank := range res.Blank {
		if find(texts(res.Drawing.Pages[blank-1]), "OPENER") != nil ||
			find(texts(res.Drawing.Pages[blank-1]), "BODY") != nil {
			t.Errorf("blank page %d has a master's foot", blank)
		}
	}
}

// Content before a frame break that does not fit the head frame
// spills into the columns and the break lands a frame late: said, as
// frame_overflow naming the frame, master, page and excess. With
// grow = true the head frame takes the room from the columns
// instead: no warning, the columns start below the grown head, and
// the break lands in the first column as written.
func TestFrameOverflowAndGrow(t *testing.T) {
	body := "# Feature {master=Opener}\n\n" + fillerWords("Standfirst", 400) +
		"{frame-break=true}\n" + fillerWords("Columns", 60)

	_, res := renderDoc(t, magazineLayout(false)+body)
	var said *Warning
	for i, w := range res.Warnings {
		if w.Code == "frame_overflow" {
			said = &res.Warnings[i]
		}
	}
	if said == nil {
		t.Fatalf("no frame_overflow for the spilled standfirst: %v", res.Warnings)
	}
	for _, want := range []string{"page 1", `"top"`, "Opener", "pt"} {
		if !strings.Contains(said.Message, want) {
			t.Errorf("frame_overflow %q does not name %q", said.Message, want)
		}
	}
	// the spilled lines are broken for the column they land in, not
	// set at the head frame's width over the next column
	for _, tx := range texts(res.Drawing.Pages[0]) {
		if tx.Y >= 310 && tx.Y < 790 && tx.X < 305 && tx.X+tx.Width > 291 {
			t.Errorf("text overprints the second column: %q at %.0f,%.0f w %.0f", tx.Text, tx.X, tx.Y, tx.Width)
			break
		}
	}

	_, grown := renderDoc(t, magazineLayout(true)+body)
	for _, w := range grown.Warnings {
		if w.Code == "frame_overflow" {
			t.Errorf("grown head frame still warns: %v", w)
		}
	}
	cols := find(texts(grown.Drawing.Pages[0]), "Columns")
	if cols == nil {
		t.Fatal("columns text missing")
	}
	if cols.X > 100 {
		t.Errorf("columns start at x %.0f, want the first column (the break as written)", cols.X)
	}
	if cols.Y <= 310 {
		t.Errorf("columns start at y %.0f, want below the grown head frame (310 as written)", cols.Y)
	}
}

// Furniture before the heading on a right-half opener: kicker,
// heading and byline sit in a top frame wider than a column, on the
// page's right, over two columns. When the standfirst spills past
// the top frame, the spilled lines are rebroken for the column they
// land in — the pre-branch magazine build overprinted the columns
// here and had to mirror the editorial to the left half.
func TestFrameOverflowFurnitureBeforeHeadingRightHalf(t *testing.T) {
	src := `+++
[layout.page]
paper = "a4"
page-numbers = false
[layout.master.Opener]
frames = [
  { name = "top", x = "200pt", y = "40pt", w = "355pt", h = "250pt", flow = "main" },
  { name = "col1", x = "40pt", y = "310pt", w = "250pt", h = "480pt", flow = "main" },
  { name = "col2", x = "305pt", y = "310pt", w = "250pt", h = "480pt", flow = "main" },
  { name = "foot", x = "40pt", y = "800pt", w = "515pt", h = "14pt", text = "OPENER" },
]
[[layout.sequence]]
master = "Opener"
+++
KICKER · THE DEPARTMENT

# The Feature Heading

Byline Writer Name

` + fillerWords("Standfirst", 400) + "{frame-break=true}\n" + fillerWords("Columns", 60)
	_, res := renderDoc(t, src)

	said := false
	for _, w := range res.Warnings {
		if w.Code == "frame_overflow" && strings.Contains(w.Message, `"top"`) {
			said = true
		}
	}
	if !said {
		t.Errorf("no frame_overflow naming the top frame: %v", res.Warnings)
	}
	// the furniture and heading stay on the right, in the top frame
	for _, word := range []string{"KICKER", "Feature", "Byline"} {
		tx := find(texts(res.Drawing.Pages[0]), word)
		if tx == nil {
			t.Fatalf("%s missing from page 1", word)
		}
		if tx.X < 200 || tx.Y >= 310 {
			t.Errorf("%s at %.0f,%.0f, want the right-half top frame", word, tx.X, tx.Y)
		}
	}
	// no text in the column band overprints its neighbour column:
	// every run there lies inside col1 (40–290) or col2 (305–555)
	for _, tx := range texts(res.Drawing.Pages[0]) {
		if tx.Y < 310 || tx.Y >= 790 {
			continue
		}
		if tx.X < 305 && tx.X+tx.Width > 291 {
			t.Errorf("spilled text overprints the second column: %q at %.0f,%.0f w %.0f", tx.Text, tx.X, tx.Y, tx.Width)
			break
		}
		if tx.X >= 305 && tx.X+tx.Width > 556 {
			t.Errorf("spilled text runs past the second column: %q at %.0f,%.0f w %.0f", tx.Text, tx.X, tx.Y, tx.Width)
			break
		}
	}
}

// Content taller than its frame is set past the frame's foot, over
// what follows: said as frame_overflow too.
func TestFrameOverflowPastFoot(t *testing.T) {
	src := `+++
[layout.page]
paper = "a4"
page-numbers = false
[layout.master.Single]
frames = [
  { name = "head", x = "40pt", y = "40pt", w = "515pt", h = "100pt", flow = "main" },
]
[[layout.sequence]]
master = "Single"
+++
{size=200pt}
Huge

` + fillerWords("After", 20)
	_, res := renderDoc(t, src)
	found := false
	for _, w := range res.Warnings {
		if w.Code == "frame_overflow" && strings.Contains(w.Message, `"head"`) &&
			strings.Contains(w.Message, "past the frame's foot") {
			found = true
		}
	}
	if !found {
		t.Errorf("no frame_overflow past the head frame's foot: %v", res.Warnings)
	}
}

// The binding survives the document's own forms: .dj attributes and
// the .inqs tree both carry master=, and a bound document streams
// byte-identical to its resident rendering.
func TestBoundMasterRoundTripAndStreaming(t *testing.T) {
	src := magazineLayout(false) + "# Feature {master=Opener}\n\n" + fillerWords("Standfirst", 40) +
		"{frame-break=true}\n" + fillerWords("Columns", 200)
	b, _ := renderDoc(t, src)
	if dj := djot.Write(b.Doc.Blocks); !strings.Contains(dj, "master=Opener") {
		t.Errorf("djot does not carry the binding:\n%s", dj)
	}
	back, err := bundle.ParseInqs(b.Inqs(bundle.Embedded))
	if err != nil {
		t.Fatal(err)
	}
	bound := ""
	model.Walk(back.Doc.Blocks, func(bl, _ *model.Block) bool {
		if m := bl.Attr.Get("master"); m != "" {
			bound = m
		}
		return true
	})
	if bound != "Opener" {
		t.Errorf("inqs round trip: master=%q, want Opener", bound)
	}
	if back.Layout.Parts["feature"] == nil || back.Layout.Parts["feature"].Master != "Opener" {
		t.Errorf("inqs round trip: the part's master is %+v", back.Layout.Parts["feature"])
	}

	created := time.Date(2027, 1, 2, 0, 0, 0, 0, time.UTC)
	var resident, streamed bytes.Buffer
	if _, err := PDF(b, &resident, Options{Resident: true, Created: created}); err != nil {
		t.Fatal(err)
	}
	if _, err := PDF(b, &streamed, Options{Stream: true, Created: created}); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(resident.Bytes(), streamed.Bytes()) {
		t.Error("streaming and resident bytes differ for a bound document")
	}
}

// twoColLayout is a generic two-column master: left and right flow
// frames, 252pt each on A4.
const twoColLayout = `+++
[layout.page]
paper = "a4"
margins = "0pt"
page-numbers = false
[layout.master.Two]
frames = [
  { name = "left", x = "36pt", y = "44pt", w = "252pt", h = "742pt", flow = "main" },
  { name = "right", x = "307pt", y = "44pt", w = "252pt", h = "742pt", flow = "main" },
]
[[layout.sequence]]
master = "Two"
pages = 99
[styles.paragraph.Sidebar]
size = "9.5pt"
leading = 1.42
align = "left"
hyphenation = false
background = "#EAF0FA"
border = "1.4pt #082654"
radius = "7pt"
padding = "9pt 10pt 9pt 10pt"
+++
`

// A div or heading assigned {frame=right} to a master flow frame
// starts in that frame, not silently in the first; {frame=left}
// after it goes on to the next page's left frame.
func TestFrameAssignmentToFlowFrames(t *testing.T) {
	src := twoColLayout + `
::: {frame=left}
LEFTONE alpha bravo charlie delta echo foxtrot golf hotel india juliet.
:::

::: {frame=right}
RIGHTONE alpha bravo charlie delta echo foxtrot golf hotel india juliet.
:::

# Headleft {frame=left}

AFTERHEAD alpha bravo charlie.
`
	_, res := renderDoc(t, src)
	if len(res.Drawing.Pages) != 2 {
		t.Fatalf("%d pages, want 2", len(res.Drawing.Pages))
	}
	left := find(texts(res.Drawing.Pages[0]), "LEFTONE")
	right := find(texts(res.Drawing.Pages[0]), "RIGHTONE")
	if left == nil || right == nil {
		t.Fatalf("page 1 lacks LEFTONE/RIGHTONE: %v", texts(res.Drawing.Pages[0]))
	}
	if left.X > 100 {
		t.Errorf("LEFTONE at x=%v, want in the left frame (36)", left.X)
	}
	if right.X < 300 {
		t.Errorf("RIGHTONE at x=%v, want in the right frame (307)", right.X)
	}
	head := find(texts(res.Drawing.Pages[1]), "Headleft")
	if head == nil || head.X > 100 {
		t.Errorf("Headleft on page 2 at %v, want in its left frame", head)
	}
}

// A heading assigned {frame=right} as the document's first block
// starts in the right frame; a {frame-break=true} first block
// advances likewise.
func TestFrameAssignmentFirstBlock(t *testing.T) {
	for _, head := range []string{"# Headright {frame=right}", "# Headright {frame-break=true}"} {
		_, res := renderDoc(t, twoColLayout+"\n"+head+"\n\nAFTERHEAD alpha bravo.\n")
		got := find(texts(res.Drawing.Pages[0]), "Headright")
		if got == nil || got.X < 300 {
			t.Errorf("%s: heading at %v, want in the right frame (307)", head, got)
		}
	}
}

// A boxed paragraph in a narrow flow frame keeps its text inside
// its border and padding: the width plan must not add the box's
// right inset back into every line.
func TestBoxedParagraphInNarrowFrame(t *testing.T) {
	src := twoColLayout + "\n{.Sidebar}\n" + fillerWords("SIDEBARONE", 120)
	_, res := renderDoc(t, src)
	inner := 36.0 + 252 - 10 - 1.4 // frame right edge, less padding and border
	for _, tx := range texts(res.Drawing.Pages[0]) {
		if tx.X+tx.Width > inner+0.5 {
			t.Errorf("text %q ends at %v, past the box's inner right edge %v", tx.Text, tx.X+tx.Width, inner)
		}
	}
	if find(texts(res.Drawing.Pages[0]), "SIDEBARONE") == nil {
		t.Error("sidebar text missing")
	}
}

// A small framed picture (110pt) starting an opener column paints:
// its image mark is on the page at its slot, caption under it, not
// a blank reservation. (Magazine v7's blank was a stale checkout
// without the magazine devices; this pins current main.)
func TestSmallFramedPictureInOpenerColumn(t *testing.T) {
	src := `+++
[layout.page]
paper = "a4"
margins = "0pt"
page-numbers = false
[layout.master.Opener]
frames = [
  { name = "top", x = "36pt", y = "42pt", w = "523pt", h = "178pt", flow = "main", grow = true },
  { name = "left", x = "36pt", y = "236pt", w = "252pt", h = "550pt", flow = "main" },
  { name = "right", x = "307pt", y = "236pt", w = "252pt", h = "550pt", flow = "main" },
]
[[layout.sequence]]
master = "Opener"
pages = 99
[styles.paragraph.FramedPic]
background = "#FFFFFF"
border = "1.6pt #082654"
padding = "6pt"
radius = "7pt"
align = "center"
keep-with-next = true
[styles.paragraph.Caption]
size = "8.6pt"
+++

# Headline alpha bravo

Deck alpha bravo charlie delta echo foxtrot golf hotel india juliet kilo lima mike november oscar papa quebec romeo sierra tango uniform victor whiskey xray yankee zulu alpha bravo charlie delta echo foxtrot.

{.FramedPic frame-break=true}
![Art](assets/art.png){width=110pt}

{.Caption}
Caption alpha bravo charlie.

Body alpha bravo charlie delta echo foxtrot golf hotel india juliet.
`
	files := map[string][]byte{"assets/art.png": solidPNG(t, 824, 824, color.RGBA{30, 80, 160, 255})}
	_, res, _ := magazineDoc(t, src, files)
	pg := res.Drawing.Pages[0]
	ims := imagesOf(pg)
	if len(ims) != 1 {
		t.Fatalf("%d pictures painted, want 1", len(ims))
	}
	if ims[0].W != 110 || ims[0].H != 110 || ims[0].X < 36 || ims[0].X > 288 {
		t.Errorf("picture at %+v, want 110x110 in the left column", ims[0])
	}
	if cap := find(texts(pg), "Caption"); cap == nil || cap.Y < ims[0].Y+ims[0].H {
		t.Errorf("caption not under the picture: %+v", cap)
	}
	img := res.Drawing.Image(0, 1)
	c := img.RGBAAt(int(ims[0].X+55), int(ims[0].Y+55))
	if c.B < 100 {
		t.Errorf("picture centre pixel %+v, want the art's blue", c)
	}
}

// A long paragraph begun in an opener's wide head frame and splitting
// onto a two-column continuation page breaks its later lines for the
// column they land in: broken for the head frame, they overprint both
// columns at the column tops (the magazine v9 split-paragraph bug).
func TestSplitParagraphOntoNarrowerContinuation(t *testing.T) {
	src := `+++
[layout.page]
paper = "a4"
margins = "0pt"
page-numbers = false
[layout.master.Opener]
frames = [
  { name = "top", x = "28pt", y = "46pt", w = "539pt", h = "250pt", flow = "main", grow = true },
  { name = "left", x = "28pt", y = "312pt", w = "262pt", h = "460pt", flow = "main" },
  { name = "right", x = "305pt", y = "312pt", w = "262pt", h = "460pt", flow = "main" },
]
[layout.master.Two]
frames = [
  { name = "left", x = "28pt", y = "64pt", w = "262pt", h = "726pt", flow = "main" },
  { name = "right", x = "305pt", y = "64pt", w = "262pt", h = "726pt", flow = "main" },
]
[[layout.sequence]]
master = "Two"
pages = 99
[styles.paragraph.Normal]
size = "9.8pt"
leading = 1.34
space-after = "6pt"
widows = 2
orphans = 2
+++

# Feature {#feat master=Opener}

`
	words := strings.Fields("alpha bravo charlie delta echo foxtrot golf hotel india juliet kilo lima mike november oscar papa quebec romeo sierra tango uniform victor whiskey xray yankee zulu")
	for _, n := range []int{161, 106, 229, 282, 73, 46, 280, 172, 159, 138, 280, 283, 243, 117, 158, 117, 239, 47, 72, 121, 61, 194, 55, 177} {
		var ws []string
		for i := 0; i < n; i++ {
			ws = append(ws, words[i%len(words)])
		}
		src += strings.Join(ws, " ") + ".\n\n"
	}
	_, res := renderDoc(t, src)
	if len(res.Drawing.Pages) < 3 {
		t.Fatalf("%d pages, want the feature to run past its opener", len(res.Drawing.Pages))
	}
	for pi, page := range res.Drawing.Pages[1:] {
		for _, tx := range texts(page) {
			if tx.X < 290 && tx.X+tx.Width > 300 {
				t.Errorf("page %d: text crosses the gutter: %q at %.0f,%.0f w %.0f", pi+2, tx.Text, tx.X, tx.Y, tx.Width)
			}
		}
	}
}

// {master-rest=NAME} governs a section's continuation pages instead
// of the sequence; an unbound top heading ends it. Without it, the
// sequence governs continuations as before.
func TestMasterRestGovernsContinuations(t *testing.T) {
	src := `+++
[layout.page]
paper = "a4"
margins = "0pt"
page-numbers = false
[layout.master.Opener]
frames = [ { name = "body", x = "28pt", y = "46pt", w = "539pt", h = "744pt", flow = "main" } ]
[layout.master.Wide]
frames = [ { name = "body", x = "28pt", y = "46pt", w = "539pt", h = "744pt", flow = "main" } ]
[layout.master.Two]
frames = [
  { name = "left", x = "28pt", y = "64pt", w = "262pt", h = "726pt", flow = "main" },
  { name = "right", x = "305pt", y = "64pt", w = "262pt", h = "726pt", flow = "main" },
]
[[layout.sequence]]
master = "Two"
pages = 99
+++

# Feature {#feat master=Opener master-rest=Wide}

`
	for i := 0; i < 10; i++ {
		src += fillerWords("word", 260)
	}
	src += "# Next section\n\n"
	for i := 0; i < 8; i++ {
		src += fillerWords("word", 260)
	}
	_, res := renderDoc(t, src)
	var masters []string
	for _, pg := range res.Pages {
		masters = append(masters, pg.Master)
	}
	if len(masters) < 4 || masters[0] != "Opener" || masters[1] != "Wide" {
		t.Fatalf("page masters %v, want Opener then Wide continuations", masters)
	}
	if masters[len(masters)-1] != "Two" {
		t.Errorf("page masters %v, want the unbound section back on the sequence (Two)", masters)
	}
}

// A page frame with anchor-to stands on the page its block starts
// on, wherever reflow put it: no manual page number to go stale when
// pagination shifts.
func TestAnchorToBlockFollowsReflow(t *testing.T) {
	layout := `+++
[layout.page]
paper = "a4"
margins = "0pt"
page-numbers = false
[layout.master.Two]
frames = [
  { name = "left", x = "28pt", y = "64pt", w = "262pt", h = "726pt", flow = "main" },
  { name = "right", x = "305pt", y = "64pt", w = "262pt", h = "726pt", flow = "main" },
]
[[layout.sequence]]
master = "Two"
pages = 99
[[layout.frames]]
name = "furniture"
anchor = "page"
anchor-to = "feat"
x = "28pt"
y = "800pt"
w = "262pt"
h = "30pt"
wrap = "through"
z = 2
+++

`
	for _, intro := range []int{60, 900} {
		src := layout + "# Intro\n\n" + fillerWords("word", intro) +
			"# Feature {#feat}\n\n" + fillerWords("word", 200) +
			"::: {frame=furniture}\nFURNITUREMARK\n:::\n"
		_, res := renderDoc(t, src)
		feat, furn := 0, 0
		for i, page := range res.Drawing.Pages {
			if find(texts(page), "Feature") != nil {
				feat = i + 1
			}
			if find(texts(page), "FURNITUREMARK") != nil {
				furn = i + 1
			}
		}
		if feat == 0 || furn != feat {
			t.Errorf("intro %d words: furniture on page %d, feature on page %d", intro, furn, feat)
		}
	}
}

// A grow top frame over three side-by-side columns takes only the
// room the columns hold together (their tops to their feet, once):
// a paragraph splitting across the frame's foot flows on to the next
// page instead of growing past the columns' feet over the footer.
func TestGrowTopFrameNeverPastColumnsFoot(t *testing.T) {
	src := `+++
[layout.page]
paper = "a4"
page-numbers = false
[layout.master.Three]
frames = [
  { name = "top", x = "28pt", y = "46pt", w = "539pt", h = "210pt", flow = "main", grow = true },
  { name = "c1", x = "28pt", y = "272pt", w = "168pt", h = "500pt", flow = "main" },
  { name = "c2", x = "214pt", y = "272pt", w = "168pt", h = "500pt", flow = "main" },
  { name = "c3", x = "399pt", y = "272pt", w = "168pt", h = "500pt", flow = "main" },
  { name = "foot", x = "28pt", y = "802pt", w = "539pt", h = "18pt", text = "FOOTER" },
]
[[layout.sequence]]
master = "Three"
+++
# Head

` + fillerWords("Longpara", 2500) + fillerWords("Afterwards", 200)
	_, res := renderDoc(t, src)
	if len(res.Drawing.Pages) < 2 {
		t.Fatalf("%d pages, want the long paragraph to flow on", len(res.Drawing.Pages))
	}
	for i, pg := range res.Drawing.Pages {
		if find(texts(pg), "FOOTER") == nil {
			t.Errorf("page %d has no footer", i+1)
		}
		for _, tx := range texts(pg) {
			if tx.Text != "FOOTER" && tx.Y > 772 {
				t.Errorf("page %d: body text %q at y %.0f, past the columns' foot (772) toward the footer (802)",
					i+1, tx.Text, tx.Y)
				break
			}
		}
	}
	if pageOf(res, "Afterwards") == 0 {
		t.Error("the paragraph after the long one never lands")
	}
}
