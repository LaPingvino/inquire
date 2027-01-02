// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package typeset

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"image/png"
	"io"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/LaPingvino/inquire/canvas"
	"github.com/LaPingvino/inquire/pdfw"
	"github.com/LaPingvino/inquire/press"
	"golang.org/x/text/unicode/norm"

	"github.com/LaPingvino/inquire/images"
	"github.com/LaPingvino/inquire/metafile"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/text/unicode/bidi"

	"github.com/LaPingvino/inquire/direction"
	"github.com/LaPingvino/inquire/hyphen"
	"github.com/LaPingvino/inquire/lekhan"
)

// The PDF of a document: its pages drawn through a drawing interface
// (canvas.Drawer), so that a Recorder keeps them as drawn and a page view
// or a PNG shows them. Headings, paragraphs with their emphasis, links,
// code and line breaks, lists with their marks, code blocks on grey, a
// break as a short rule, tables, each in its Look; the footnotes at the
// foot of the page that refers to them, under a short rule (a long one
// goes on at the next page's foot), or after each chapter, or the text
// (Doc.NotesAt); a title page if asked. Links work: an address's, a
// heading's anchor (#…), a note's number to the note and back; the
// headings are the PDF's outline. The pages, their frames and what is
// on them besides the text (running heads, page numbers) are the
// Layout's.
//
// Pictures (Image: its data): one alone in its paragraph on a line of its own,
// as wide as the text at most (never larger than it is, at 96 dpi as a
// browser shows it), kept on one page (made smaller to fit one), its
// title under it as a caption; one in a line of text as high as the
// line. A metafile (WMF, EMF, SVM) is drawn as vectors, at the width the
// document gives it, else at its own size. One that cannot be read
// (missing, on the web — never fetched —, an EMF+-only metafile) is a
// quiet placeholder: its alt text and where it is.
//
// Devanagari is shaped as Lexington's screenplay PDF shapes it
// (canvas.Shaper: conjuncts, the i-matra, reph, marks on their letters; the
// text read back as written), a run in one face, a long word broken
// between clusters. It prints in Noto Sans Devanagari, proportional as
// the text is, when the text's face has no Devanagari (PDFFonts.Scripts).
//
// Text read right to left (Hebrew, Arabic, Persian) is shaped and
// ordered as Lexington's screenplay PDF does it (canvas.Shaper): Arabic
// in the computer's face shaped as its glyphs (canvas.Shaper.CellArabic),
// else joined, and pointed Hebrew composed, before the text is wrapped; a
// paragraph's direction from its first letter, its characters' levels
// over the whole paragraph (UAX #9), each line wrapped in logical order
// and then shown in visual order, its right-to-left runs turned around
// with their marks placed by the font's GPOS as the text as written
// shapes (canvas.Shaper.ComposeMarks: the fatha of لَا on the lam's half of
// the ligature, cut with the text). A paragraph read right to
// left is set from the right: its lines right-aligned, its indents, list
// marks and note numbers on the right. Hebrew is in Noto Sans Hebrew,
// Arabic in a proportional face of the computer's (systemArabic) or else
// Courier Badi, unless the text's face has them (PDFFonts.Scripts).
//
// A character none of those has prints in a font of the computer's that
// has it (canvas.SystemSansFont, in code canvas.SystemFallback: 🟙 in
// Noto Sans Symbols 2, Han in Noto Sans CJK), glyph by glyph. Missing says what no font has, the computer's
// included; the caller prints such a document through a browser instead.
//
// The PDF is tagged: headings, paragraphs, lists, tables, figures (with
// their alt text), links and notes are its structure, in reading order
// and in the document's language (Lang), for a screen reader; page
// numbers and rules are left out of it.

// textFallback is the font for a character the face has not got: in
// code (the mono face), from the computer's fonts ranked beside a
// monospaced face (mono); in the text, beside a proportional sans serif
// (sans: a Chinese document's Han in Noto Sans CJK SC, not in Noto Sans
// Mono CJK SC), else mono's.
func textFallback(family func() string, mono, sans func(r rune, style string) *pdfw.FontFile) func(rune, string) *pdfw.FontFile {
	return func(r rune, style string) *pdfw.FontFile {
		if family() != faceMono {
			if ff := sans(r, style); ff != nil {
				return ff
			}
		}
		return mono(r, style)
	}
}

// PDFFonts are the faces a PDF prints in, the host's (fonts.go:
// core embeds none). Regular, Bold, Italic, BoldItalic are the
// proportional text face's files (TrueType); a style nil is the
// regular. Mono and its styles are the monospaced face code prints
// in, and the face for a character the text's face has not got;
// nil, code prints in the text's face. Fields left nil are filled
// from the registered host faces (RegisterHostFonts).
type PDFFonts struct {
	Regular, Bold, Italic, BoldItalic          []byte
	Mono, MonoBold, MonoItalic, MonoBoldItalic []byte

	// Scripts are faces for single scripts (Devanagari, Hebrew, …):
	// text in their characters prints in them when the text's face
	// has not got those characters.
	Scripts []ScriptFace

	// FaceForScript, if set, is asked for a face for a script
	// (ISO 15924: "Arab", "Deva", "Hans", …) in a language at a
	// weight and slant: the per-script registration a mixed-script
	// book needs (Serif for Latn, Naskh for Arab), where Face, asked
	// by family name alone, cannot tell the scripts apart. It is
	// asked for Arabic first of all, and for a character no face of
	// the PDF and no Scripts face has. ok false: none for that
	// script (the computer's fonts are asked, as before).
	FaceForScript func(script, lang string, weight int, italic bool) (found FaceFound, ok bool)

	// Family, if set, is a family's face (TrueType) in a style, nil if
	// it has none: the face a Look's or SpanLook's Font prints in (else
	// in the text's)
	Family func(name string, bold, italic bool) []byte

	// Face, if set, is used in place of Family: a family's face at a
	// weight (100–900; 0: what the name says, "Lato Light", else 400)
	// and slant, and which face it is; ok false when the computer has
	// none of the family (the text's face prints, and Doc.Warn is told).
	// Data nil with ok: the text's own face.
	Face func(name string, weight int, italic bool) (found FaceFound, ok bool)

	// arabic, if set, are the Arabic face's files (regular, bold) in
	// place of the computer's (systemArabic): a test's choice of face
	arabic [2][]byte
}

// The faces in the PDF.
const (
	faceText   = "text"
	faceMono   = "mono"
	faceArabic = "arabic" // the computer's Arabic face (systemArabic), when it has one
)

// Script faces: Noto Sans Devanagari and Hebrew (SIL Open Font License
// 1.1, fonts/OFL-*.txt), the faces for those scripts in proportional
// text when the text's face has not got them (else they would be in
// Courier Badi, monospaced, stretched beside the text). Each is subset to
// its script (its blocks and presentation forms, the joiners, the dotted
// circle), every layout feature kept, without hinting (pyftsubset
// --layout-features='*' --no-hinting), to keep the browser build small.
// They have no italic.
//
// Arabic is not bundled: it prints in the computer's proportional Arabic
// face (systemArabic: Noto Sans Arabic, Noto Naskh, DejaVu Sans, Amiri,
// Segoe UI, Geeza Pro), subset to what it prints, shaped by the face's
// own features into its glyphs (canvas.Shaper.CellArabic: its letters'
// forms, lam-alef, the marks where its GPOS puts them; read back as
// written), as Devanagari is. A face that does not join Arabic by its
// own GSUB (its forms only as presentation forms) prints them composed
// (composeArabic); without a face of the computer's, Arabic is in Courier
// Badi, composed as Lexington's screenplays are, whose Arabic is drawn
// for a monospaced cell: at the text's size it prints small and above
// the text's baseline.

// systemArabic are the computer's proportional Arabic face's files, the
// regular and the bold (the regular if it has no bold), for a language
// (DejaVu Sans, Noto Sans Arabic: SystemSansFont; a face of a
// collection as a file of its own); nil if it has none it can add (in
// the browser).
func systemArabic(lang string) (regular, bold []byte) {
	file := func(bold bool) []byte {
		ff := canvas.SystemSansFont(0x0627, bold, lang) // alef
		if ff == nil {
			return nil
		}
		data := canvas.CollectionFace(ff.Data()) // (a face of a collection: Geeza Pro's on a Mac)
		if canvas.ShaperOf(data) == nil {
			return nil
		}
		return data
	}
	if regular = file(false); regular == nil {
		return nil, nil
	}
	if bold = file(true); bold == nil {
		bold = regular
	}
	return regular, bold
}

// Sizes, in points.
const (
	textSize  = 11.0
	leading   = 1.45 // a line's height, in sizes
	codeSize  = 9.0
	noteSize  = 9.0
	indentStp = 20.0
)

var headingSizes = [7]float64{0, 20, 16, 13.5, 12, 11, 11}

// glyphs tells which characters a font has.
func glyphs(data []byte) func(rune) bool {
	f, err := sfnt.Parse(data)
	if err != nil {
		return func(rune) bool { return false }
	}
	var b sfnt.Buffer
	return func(r rune) bool {
		i, err := f.GlyphIndex(&b, r)
		return err == nil && i != 0
	}
}

// Missing says what of text a PDF in fonts f cannot print as written:
// characters no font of the PDF has, nor any of the computer's for the
// language lang ("" if it prints all of it).
func Missing(text, lang string, f PDFFonts) string {
	f = f.orHost()
	has := []func(rune) bool{glyphs(f.Regular), glyphs(f.mono(""))}
	for _, sf := range f.Scripts {
		has = append(has, glyphs(sf.Regular))
	}
	// a face the host gives per script (FaceForScript) covers its
	// script's characters it has glyphs for, asked once a script
	scriptHas := map[string]func(rune) bool{}
	byScript := func(r rune) bool {
		if f.FaceForScript == nil {
			return false
		}
		code := scriptOf(r)
		if code == "" {
			return false
		}
		h, asked := scriptHas[code]
		if !asked {
			h = func(rune) bool { return false }
			if found, ok := f.FaceForScript(code, lang, 400, false); ok && found.Data != nil {
				h = glyphs(found.Data)
			}
			scriptHas[code] = h
		}
		return h(r)
	}
	var missing []rune
	seen := map[rune]bool{}
	for _, r := range text {
		if unicode.IsSpace(r) || unicode.IsControl(r) || seen[r] ||
			slices.ContainsFunc(has, func(h func(rune) bool) bool { return h(r) }) ||
			byScript(r) ||
			canvas.SystemFont(r, false, lang) != nil {
			continue
		}
		seen[r] = true
		missing = append(missing, r)
	}
	if len(missing) == 0 {
		return ""
	}
	s := string(missing)
	if len(missing) > 12 {
		s = string(missing[:12]) + "…"
	}
	return "characters its fonts have not got (" + s + ")"
}

// PDFOptions are how WritePDFOpts writes a document.
type PDFOptions struct {
	// Stream writes each page's content stream to the output as the
	// page is finished and drops it, and records no drawing: a long
	// document is held a page at a time. The bytes are the resident
	// writing's, byte for byte (one serializer, pdfw; what is over a
	// page is drawn as it is finished in both). The Drawing given
	// back has the pages' numbers and sizes only, no marks: a PNG of
	// a page, or a check of what is drawn on it, needs the resident
	// writing.
	//
	// What stays resident streaming: the document's blocks as lowered
	// (the caller's model tree behind them), the structure index (an
	// element a paragraph, a marked-content id a page and element),
	// the fonts and pictures, the notes as laid out, the links and
	// outline, and one page's content. The bound is the largest of
	// those, not the book's pages or words drawn.
	Stream bool
	// Flushed, if set, is told each page (from 1, the title page
	// counted) as its content stream is flushed, streaming only:
	// progress on a long job, and what a test holds the streaming to.
	Flushed func(n int)
}

// WritePDF writes the document as a PDF in fonts f, resident, and
// gives its pages as drawn.
func (d *Doc) WritePDF(w io.Writer, f PDFFonts) (canvas.Drawing, error) {
	return d.WritePDFOpts(w, f, PDFOptions{})
}

// WritePDFOpts writes the document as a PDF in fonts f, as o says,
// and gives its pages as drawn (streaming: their numbers and sizes).
func (d *Doc) WritePDFOpts(w io.Writer, f PDFFonts, o PDFOptions) (canvas.Drawing, error) {
	f = f.orHost()
	if f.Regular == nil {
		return canvas.Drawing{}, ErrNoFace
	}
	if d.Layout == nil { // A4, the text an inch inside its edges
		dd := *d
		dd.Layout = &Layout{W: a4[0], H: a4[1]}
		d = &dd
	}
	doc0 := canvas.NewDocSize(d.Layout.W, d.Layout.H)
	var rec *canvas.Recorder
	var drawer canvas.Drawer = doc0
	if !o.Stream {
		rec = canvas.NewRecorder(doc0)
		drawer = rec
	}
	doc0.Fallback = textFallback(doc0.Family, canvas.SystemFallback(d.Lang), func(r rune, style string) *pdfw.FontFile {
		return canvas.SystemSansFont(r, strings.Contains(style, "B"), d.Lang)
	})
	doc0.Tag(d.Lang)
	doc0.SetDeviceCMYK(d.Layout.DeviceCMYK)
	if prof, ok := press.Of(d.Layout.PressProfile); ok {
		intent, _ := press.IntentOf(d.Layout.PressIntent)
		doc0.SetPressProfile(prof, intent)
	}
	if !d.Created.IsZero() {
		doc0.SetCreationDate(d.Created)
	}
	if o.Stream {
		if err := doc0.StreamTo(w); err != nil {
			return canvas.Drawing{}, err
		}
	}
	p := &pdfWriter{d: drawer, tag: doc0, f: f, doc: d, stream: o.Stream, flushed: o.Flushed}
	p.setup()
	p.prepare()
	if d.Title != "" {
		doc0.SetTitle(d.Title, true)
	}
	if len(d.TitlePage) > 0 {
		p.titlePage(d.TitlePage)
	}
	p.newPage()
	p.eachBlock(d.Blocks, func(i int, b *Block) {
		if c := p.chapterAt[b]; c > 0 && d.NotesAt == NotesAtChapterEnd {
			p.endnotes(c) // the chapters' before
		}
		p.block(b, 0, false, i == 0)
	})
	p.finished = true
	p.filled()
	if d.NotesAt == NotesAtPageFoot {
		for len(p.carry) > 0 { // a long note's rest, on pages of their own
			p.newPage()
		}
	} else {
		p.endnotes(len(p.chapterTitles))
	}
	if l := d.Layout; l != nil {
		for p.textPage() < l.MinPages { // pages frames are anchored to, past the text's end
			p.newPage()
		}
		for l.PadTo > 1 && p.d.PageNo()%l.PadTo != 0 { // blank pages to a multiple (a book's signatures)
			p.blankPage()
		}
	}
	p.leavePage(true)
	if p.flushErr != nil {
		return canvas.Drawing{}, p.flushErr
	}
	if d.Layout != nil && d.Layout.NotePlaced != nil {
		for _, n := range p.notes {
			if n.callPage > 0 && len(n.blocks) > 0 {
				d.Layout.NotePlaced(n.blocks[0], n.callPage, n.setPage)
			}
		}
	}
	if p.skip > 0 || d.Layout != nil && (d.Layout.FirstNumber != nil || d.Layout.Labels != nil) {
		p.pageLabels()
	}
	for _, w := range missingWarnings(doc0.Missing(), canvas.SystemColourFonts) {
		d.warn("glyph_missing", w) // (check.CodeGlyphMissing)
	}
	if o.Stream {
		if err := doc0.Output(nil); err != nil {
			return canvas.Drawing{}, err
		}
		return doc0.Drawing(), nil
	}
	if err := rec.Output(w); err != nil {
		return canvas.Drawing{}, err
	}
	return rec.Drawing(), nil
}

// pdfWriter lays a document out on pages.
type pdfWriter struct {
	// badgeSaid are the badge texts whose missing characters are said
	badgeSaid map[string]bool
	// drawn are the page floats drawn so far: one on every page (a
	// header) is the document's text on the first, an artifact after
	drawn map[*Float]bool
	d     canvas.Drawer
	tag   *canvas.Doc // its structure: what a screen reader reads
	// stream flushes each page as it is left (leavePage); flushed is
	// told, flushErr the first flush that failed
	stream   bool
	flushed  func(n int)
	flushErr error
	f        PDFFonts
	// scripts are the script faces this document prints in:
	// PDFFonts.Scripts, plus a face FaceForScript gave for a script
	// of the text that none of those covers (scriptFaces)
	scripts []ScriptFace
	// roomH is the height of the frame whose blocks are being laid out
	// (0: the column's, from top to bottom): a drawing's room. roomGrow
	// is how much wider and taller that frame may grow within its page
	// (growFloat), grewBy how much a drawing asked it to, and roomFrom
	// the drawing's room before its frame grew.
	roomH                      float64
	roomGrow, grewBy, grewFrom [2]float64
	roomFrom                   [2]float64
	// grown are frames grown for the drawings in them (their width and
	// height), grownFrom their drawings' rooms before, growTried the
	// frames whose growth was settled
	grown, grownFrom         map[*Float][2]float64
	growTried                map[*Float]bool
	doc                      *Doc
	has                      map[string]func(rune) bool
	pageW, pageH             float64
	left, right, top, bottom float64
	y                        float64
	atTop                    bool // nothing printed on the page yet
	// skip is the pages before the text's first (its title page): the
	// Layout's pages are counted from the text's (textPage)
	skip int

	// the notes, numbered in the order they are referred to (a note
	// referred to again keeps its number), by their first block's place
	notes  []*note
	noteOf map[**Block]*note
	// chapterAt is the chapter a top-level heading starts (from 1);
	// chapterTitles the chapters' headings' text (the first, "": before
	// any)
	chapterAt     map[*Block]int
	chapterTitles []string
	// anchors are the headings' internal links, by their anchor (ID), and
	// by the heading; minLevel is the top-level headings' highest level,
	// outline the last level put in the PDF's outline (-1: none yet)
	anchors   map[string]int
	anchorOf  map[*Block]int
	minLevel  int
	outline   int
	foot      []footLine // the notes at this page's foot so far
	carry     []footLine // the rest of a note too long for its page's foot
	collect   *[]footLine
	collected *[]*note                  // the notes a note being laid out refers to
	gapNext   float64                   // the gap before the next line laid out for a note
	decor     []func(float64, bool)     // drawn with the next line (a list item's mark), told its direction
	lineRTL   bool                      // the lines being emitted read right to left
	finished  bool                      // the text is all laid out: only notes are left
	pics      map[string]*pic           // the pictures read, by their Image
	shapers   map[string]*canvas.Shaper // the faces' shapers, by face and style (made when first needed)
	arabic    ScriptFace                // the Arabic face's files (FaceForScript, else systemArabic; Regular nil: none)

	// a Layout's frames on this page, and the one the text is in
	frames []Frame
	frame  int
	// pageMaster is the master a block starting this page is bound
	// to (Look.Master; "": the layout's own choice), pendingMaster
	// the next page's, set before it starts; furniturePending: the
	// page's Under and page floats are not drawn yet (they wait for
	// its first content, so a bound block landing on a fresh page
	// can still pick its master); blank: the page is left blank
	// (no furniture); frameBreaks are the frame breaks taken on
	// this page, frameUsed the height the text took in each frame
	// it has left (a frame break's spill is measured from them);
	// overflowTold are the frame overflows already told, by page,
	// frame and kind
	pageMaster, pendingMaster string
	// restMaster is the master governing continuation pages
	// (Look.MasterRest), "" for the layout's own choice
	restMaster              string
	furniturePending, blank bool
	frameBreaks             int
	frameUsed               []float64
	overflowTold            map[[3]int]bool
	// pageFresh: nothing of the flowing text is on the page yet; fixed:
	// laying out placed blocks, which never go on to another frame
	pageFresh, fixed bool
	// mark is the Mark of the block whose first line is still to come;
	// usedPage the height filled in the page's frames before this one;
	// tailKeep, for a paragraph kept with the next block, the room that
	// block's first line needs (its last two lines go with it); cutTold:
	// the page a fixed frame's overflow was told for
	mark  string
	boxes []string // the Boxes of the blocks being laid out, outer first
	// boxStack are the boxes (Box) being laid out, outer first, and inR
	// what their right insets take off the text's right edge
	boxStack           []*boxRun
	inR                float64
	lang               string // the language of the block's element, opened next
	usedPage, tailKeep float64
	cutTold            int
	// inked are the page's own frames' content (a float's box when it is
	// painted, else its text) and bands the text's height in each frame
	// before the one it is in: what the page's fill counts (filled)
	inked []Frame
	bands []textBand
	// origin is the text's left edge where the block being laid out
	// started: a line that moved on to a frame further left or right is
	// drawn shifted by the difference
	origin float64
	// the page's floats: its frames before they were cut around them
	// (baseFrames), the frame each of frames is a band of (frameBase),
	// the places the text keeps out of, the floats' blocks laid out
	baseFrames []Frame
	frameBase  []int
	excl       []exclusion
	floatLaid  map[*Float]laidLines
	fitW       map[*Float]float64 // the widths of floats fitted to their text
	lastRow    *inlineRow         // the line of floats set as characters being filled

	// families' faces (PDFFonts.Family), by family ("": none), and their
	// files by face and style; faces' ascent and descent, by face and style
	famFace   map[string]string
	famData   map[string]map[string][]byte
	faceNotes map[string]faceNote // a face slot printed otherwise than asked (weights.go)
	faceMets  map[string][2]float64
	// baseline, when set, is where drawLine puts the line's baseline (an
	// office line's); tabStart is where line i of the paragraph being
	// broken starts from its indent (tabs count from there)
	baseline float64
	tabStart func(i int) float64
	// topGap is the space before the next line at the top of a frame,
	// kept there (Layout.SpaceAtTop, keptAtTop); keepGap: the gap being
	// put is kept at a page's or column's top (keptAtTop); gapCarry is
	// such a gap put at the foot of one, put again over the line if it
	// goes on to the next; flowed: a line of the flowing text is laid out
	topGap   float64
	keepGap  bool
	gapCarry float64
	flowed   bool
	// reach is how far under the next line's top what is anchored to it
	// reaches (footLine.reach)
	reach float64
	// afterStack are the blocks after the one being laid out, at its
	// level and its containers' (keeps.go); measuring: blocks are being
	// measured, not laid out
	afterStack [][]*Block
	measuring  bool
	// margin is the block whose margin note goes with the next first
	// line laid out (margin.go); noteFoot where the last notes on a
	// page's left and right end
	margin   *Block
	noteFoot [2]notesFoot
	// begun is the block with Tell whose first line is still to come
	begun *Block
	// trace is what the next line emitted is told to the Layout's Trace
	// as (trace.go); cur the block being laid out, topMark the Mark of
	// the top-level block it is in
	trace   Trace
	cur     *Block
	topMark string
	// captioning: the lines laid out are a picture's caption
	captioning bool
	// forced: a block's break (a page, frame, recto or verso) came before
	// the next line traced
	forced bool
	// absorbBreak: the next block's break (page, frame, a master) is
	// already taken, before a block kept with it (a kicker over its
	// headline: the break goes before the kicker, not between them,
	// and two breaks in a row make one page, not a near-blank one);
	// absorbAt is the block-nesting depth it was set at, so blocks
	// inside the kept block do not spend it
	absorbBreak bool
	absorbAt    int
}

// familyFace is the PDF's face for a family ("" if PDFFonts.Family has
// none), added when first asked for.
func (p *pdfWriter) familyFace(name string, weight int) string {
	if name != "" && p.f.Face != nil {
		return p.weightedFace(name, weight)
	}
	if name == "" || p.f.Family == nil {
		return ""
	}
	if f, ok := p.famFace[name]; ok {
		return f
	}
	if p.famFace == nil {
		p.famFace, p.famData = map[string]string{}, map[string]map[string][]byte{}
	}
	reg := p.f.Family(name, false, false)
	if reg == nil || canvas.ShaperOf(reg) == nil {
		p.famFace[name] = ""
		return ""
	}
	face := "fam" + strconv.Itoa(len(p.famData)+1)
	p.famFace[name] = face
	data := map[string][]byte{"": reg}
	for _, st := range []struct {
		style        string
		bold, italic bool
	}{{"B", true, false}, {"I", false, true}, {"BI", true, true}} {
		d := p.f.Family(name, st.bold, st.italic)
		if d == nil || canvas.ShaperOf(d) == nil {
			d = data[strings.TrimSuffix(st.style, "I")] // bold italic as bold, italic as regular
			if d == nil {
				d = reg
			}
		}
		data[st.style] = d
	}
	p.famData[face] = data
	for st, d := range data {
		canvas.AddFont(p.d, face, st, d)
	}
	p.has[face] = glyphs(reg)
	return face
}

// resolved is a style with its family's face and the face's metrics.
func (p *pdfWriter) resolved(st style) style {
	st.family = p.familyFace(st.fontName, st.weight)
	if st.family == "" && st.weight >= 600 {
		// the text's own face (no family named, or none found): its bold
		// (Jost at 700 the computer lacks printed at 400, unsaid)
		st.bold = true
	}
	if st.fontName == "" && st.weight > 0 && st.weight != 400 && st.weight != 700 && !st.mono {
		p.doc.warn("font_face", fmt.Sprintf("weight %d asked of the text's own face, which has 400 and 700 only: "+
			"name a family (font) to print other weights", st.weight))
	}
	face := faceText
	if st.mono {
		face = faceMono
	} else if st.family != "" {
		face = st.family
	}
	st.asc, st.desc = p.metrics(face, st)
	return st
}

// metrics are a face's ascent and descent in a style, in sizes.
func (p *pdfWriter) metrics(face string, st style) (asc, desc float64) {
	key := face + st.fontStyle()
	if m, ok := p.faceMets[key]; ok {
		return m[0], m[1]
	}
	asc, desc = 0.9, 0.25
	if data := p.faceFile(face, st.fontStyle()); data != nil {
		if ff, err := pdfw.CachedFont(data, 0); err == nil {
			// an office line has the font's line gap too (as LibreOffice
			// and Word set it), above the letters
			asc, desc = (ff.Ascent+max(ff.LineGap, 0))/1000, -ff.Descent/1000
		}
	}
	if p.faceMets == nil {
		p.faceMets = map[string][2]float64{}
	}
	p.faceMets[key] = [2]float64{asc, desc}
	return asc, desc
}

// pic is a picture in the PDF: its name there and its size in pixels, or
// why it is not shown. A metafile (WMF, EMF, SVM) is drawn as vectors
// (vec), its size the one the document gives it, else its own, as
// pixels at 96 dpi.
type pic struct {
	name string
	w, h int
	err  error
	alt  string // what it shows, in words
	vec  *metafile.Picture
	// labels: an SVG's text that overlaps or is cut by its edges, said
	// (src: the picture's name)
	labels []string
	src    string
}

// pic is img's picture, read into the PDF once.
func (p *pdfWriter) pic(img *Image) *pic {
	key := img.Src
	if img.Data != nil {
		key = fmt.Sprintf("%p", img)
	}
	if img.Make != nil { // drawn anew for each room
		key = fmt.Sprintf("%p %d %g %g", img, len(img.Data), img.W, img.H)
	}
	if pc, ok := p.pics[key]; ok {
		return pc
	}
	if p.pics == nil {
		p.pics = map[string]*pic{}
	}
	pc := &pic{name: "pic" + strconv.Itoa(len(p.pics)+1),
		alt: cmp.Or(strings.TrimSpace(img.Alt), strings.TrimSpace(img.Title))}
	p.pics[key] = pc
	got := p.doc.picture(img)
	if v := p.svg(img, got); v != nil { // an SVG: drawn as vectors, what is not drawn said
		w := v.W
		if img.W > 0 {
			w = img.W
		}
		pc.vec, pc.err = v, nil
		pc.w, pc.h = max(1, int(math.Round(w/0.75))), max(1, int(math.Round(w*v.H/v.W/0.75)))
		pc.labels, pc.src = v.LabelFaults(), cmp.Or(img.Src, "an SVG picture")
		return pc
	}
	defer func() {
		// (one on the web is never fetched; one missing is check's missing_asset)
		if pc.err != nil && !errors.Is(pc.err, images.ErrRemote) && images.Why(pc.err) != "not found" {
			p.doc.warn("picture_unreadable", fmt.Sprintf("%s cannot be drawn (%s): a placeholder box prints instead",
				cmp.Or(img.Src, "a picture"), images.Why(pc.err)))
		}
	}()
	if pc.err = got.Err; pc.err == nil {
		data := got.Data
		if got.Image != nil && metafile.IsSVG(data) { // an SVG not drawn as vectors: the picture it rasterises to
			var buf bytes.Buffer
			if err := png.Encode(&buf, got.Image); err == nil {
				data = buf.Bytes()
			}
		}
		pc.w, pc.h, pc.err = canvas.AddImage(p.d, pc.name, data)
		canvas.SourceImage(p.d, pc.name, img.Src)
	} else if mf := metafile.Drawable(got.Data); mf != nil {
		w := mf.W
		if img.W > 0 {
			w = img.W
		}
		pc.vec, pc.err = mf, nil
		pc.w, pc.h = max(1, int(math.Round(w/0.75))), max(1, int(math.Round(w*mf.H/mf.W/0.75)))
	}
	return pc
}

// svg is an SVG picture read as vectors (nil: no SVG, or one that draws
// nothing, which then prints as the picture it rasterises to, if any),
// its text in the faces the document finds for its families (svgFonts):
// what of it is not drawn is said, and text printed in another font.
func (p *pdfWriter) svg(img *Image, got *images.Picture) *metafile.Picture {
	if got == nil || len(got.Data) == 0 || !metafile.IsSVG(got.Data) {
		return nil
	}
	name := cmp.Or(img.Src, "an SVG picture")
	v, err := metafile.DecodeSVGFonts(got.Data, p.svgFonts())
	if err != nil || v.Empty() {
		if got.Err == nil {
			p.doc.warn("svg_unsupported", name+": nothing in it is drawn as vectors; it prints as a picture of itself")
		}
		return nil
	}
	if len(v.Unsupported) > 0 {
		p.doc.warn("svg_unsupported", name+": not drawn: "+strings.Join(v.Unsupported, ", ")+"; the rest is")
	}
	for _, n := range v.Notes { // its text in another font than asked
		p.doc.warn(n.Code, name+": "+n.Message)
	}
	return v
}

// drawPic draws a picture into the rectangle x, y, w, h: a metafile as
// vectors (recorded as its picture), another picture as itself.
func (p *pdfWriter) drawPic(pc *pic, x, y, w, h float64) {
	if len(pc.labels) > 0 {
		p.tell(TraceLabels, pc.src+": "+strings.Join(pc.labels, "; "), x, y, w, h)
	}
	if pc.vec != nil {
		d := p.d
		for { // drawn on the page itself, shifted here (a frame's in a column's)
			s, ok := d.(shifted)
			if !ok {
				break
			}
			d, x = s.Drawer, x+s.dx
		}
		pc.vec.Draw(d, x, y, w, h)
		return
	}
	canvas.DrawImage(p.d, pc.name, x, y, w, h)
}

// fitted is where a picture of pc's proportions is drawn in the slot
// x, y, w, h under img's fit: cover scales it to cover the slot (the
// rectangle runs past it, to be clipped to it), contain to fit inside
// it, centred on the focal point (that share of the picture at that
// share of the slot, as CSS object-position). No fit, or a slot or
// picture without proportions: the slot itself (stretched).
func fitted(img *Image, pc *pic, x, y, w, h float64) (float64, float64, float64, float64) {
	if img == nil || img.Fit != "cover" && img.Fit != "contain" || pc.w <= 0 || pc.h <= 0 || w <= 0 || h <= 0 {
		return x, y, w, h
	}
	scale := min(w/float64(pc.w), h/float64(pc.h))
	if img.Fit == "cover" {
		scale = max(w/float64(pc.w), h/float64(pc.h))
	}
	dw, dh := float64(pc.w)*scale, float64(pc.h)*scale
	fx, fy := 0.5, 0.5
	if img.FocalSet {
		fx, fy = img.FocalX, img.FocalY
	}
	return x + (w-dw)*fx, y + (h-dh)*fy, dw, dh
}

// drawFitted draws img's picture in the slot x, y, w, h under its fit,
// clipped to the slot with its corners rounded to radius: a cover crop
// shows only the slot, a rounded mat's picture keeps inside it.
func (p *pdfWriter) drawFitted(img *Image, pc *pic, x, y, w, h, radius float64) {
	dx, dy, dw, dh := fitted(img, pc, x, y, w, h)
	if dx == x && dy == y && dw == w && dh == h && radius <= 0 {
		p.drawPic(pc, x, y, w, h)
		return
	}
	if c, shift, ok := clipper(p.d); ok {
		c.ClipRound(x+shift, y, w, h, radius)
		p.drawPic(pc, dx, dy, dw, dh)
		c.EndClip()
		return
	}
	p.drawPic(pc, dx, dy, dw, dh)
}

// note is a footnote: its number and text, the chapter of its first
// reference; its place's link and its first reference's.
type note struct {
	num     int
	blocks  []*Block
	chapter int
	dest    int // the link to it
	back    int // the link to its (first) reference
	backSet bool
	placed  bool // put at a page's foot (or carried to the next)
	printed bool // printed among the notes after a chapter or the text
	// callPage is the page the note's (first) reference is on, setPage
	// the page its first line is set on (0: not set at a foot)
	callPage, setPage int
	lines             []footLine // laid out, once
	laid              bool
	nested            []*note // the notes its text refers to
}

// footLine is a line of a note: the gap before it (none at the top of a
// page's notes), its height, and how it is drawn with its top at y.
type footLine struct {
	gap, h float64
	draw   func(y float64)
	of     *note // the note it is a line of
	// reach is how far under its top what is anchored to it reaches (a
	// picture drawn from its paragraph's corner): a box it is laid out in
	// is at least as tall
	reach float64
	// refs are the notes the line refers to (a block measured: keeps.go)
	refs []*note
	// pad marks box border/padding strips so keeps.go does not count them
	// as text lines for widow/orphan and keep-with-next measurement.
	pad bool
}

// scriptFaces are the script faces this document prints in:
// PDFFonts.Scripts, plus, for a script of the text none of those
// covers (and not Arabic, which has its own face), a face the host
// gives per script (FaceForScript: a browser host's fetched face
// for that script, regular and bold).
func (p *pdfWriter) scriptFaces() []ScriptFace {
	out := append([]ScriptFace{}, p.f.Scripts...)
	if p.f.FaceForScript == nil {
		return out
	}
	seen := map[string]bool{"Arab": true, "Latn": true, "": true}
	for _, r := range p.doc.text() {
		code := scriptOf(r)
		if seen[code] {
			continue
		}
		seen[code] = true
		covered := false
		for _, sf := range out {
			if sf.Covers != nil && sf.Covers(r) {
				covered = true
				break
			}
		}
		if covered {
			continue
		}
		found, ok := p.f.FaceForScript(code, p.doc.Lang, 400, false)
		if !ok || found.Data == nil {
			continue
		}
		sf := ScriptFace{Name: "script-" + strings.ToLower(code), Regular: found.Data, Bold: found.Data}
		if bold, ok := p.f.FaceForScript(code, p.doc.Lang, 700, false); ok && bold.Data != nil {
			sf.Bold = bold.Data
		}
		if table := scriptTable(code); table != nil {
			sf.Covers = func(r rune) bool { return unicode.Is(table, r) }
		}
		out = append(out, sf)
	}
	return out
}

func (p *pdfWriter) setup() {
	d := p.d
	p.scripts = p.scriptFaces()
	for _, s := range []struct {
		style string
		data  []byte
	}{{"", p.f.Regular}, {"B", p.f.Bold}, {"I", p.f.Italic}, {"BI", p.f.BoldItalic}} {
		// copies (canvas.AddFont): gofpdf writes into the bytes it gets,
		// and these are the host's own font files
		canvas.AddFont(d, faceText, s.style, s.data)
		canvas.AddFont(d, faceMono, s.style, p.f.mono(s.style))
		for _, sf := range p.scripts {
			canvas.AddFont(d, sf.Name, s.style, sf.font(s.style))
		}
	}
	p.has = map[string]func(rune) bool{
		faceText: glyphs(p.f.Regular),
		faceMono: glyphs(p.f.mono("")),
	}
	switch {
	case p.f.arabic[0] != nil:
		p.arabic.Regular, p.arabic.Bold = p.f.arabic[0], p.f.arabic[1]
		if p.arabic.Bold == nil {
			p.arabic.Bold = p.arabic.Regular
		}
	case canvas.HasArabic(p.doc.text()): // (else none looked up)
		// the host's per-script face first (a browser host's Naskh),
		// else a proportional Arabic face of the computer's
		if p.f.FaceForScript != nil {
			if found, ok := p.f.FaceForScript("Arab", p.doc.Lang, 400, false); ok && found.Data != nil {
				p.arabic.Regular = found.Data
				p.arabic.Bold = found.Data
				if bold, ok := p.f.FaceForScript("Arab", p.doc.Lang, 700, false); ok && bold.Data != nil {
					p.arabic.Bold = bold.Data
				}
			}
		}
		if p.arabic.Regular == nil {
			p.arabic.Regular, p.arabic.Bold = systemArabic(p.doc.Lang)
		}
	}
	if p.arabic.Regular != nil {
		for _, style := range []string{"", "B", "I", "BI"} {
			canvas.AddFont(d, faceArabic, style, p.arabic.font(style))
		}
		p.has[faceArabic] = glyphs(p.arabic.Regular)
	}
	for _, sf := range p.scripts {
		p.has[sf.Name] = glyphs(sf.Regular)
	}
	p.prefetchSystemFonts()
	d.SetAutoPageBreak(false, 0)
	d.SetCellMargin(0)
	p.pageW, p.pageH = d.GetPageSize()
	margin := 72.0
	if p.pageW < 450 { // A5
		margin = 54
	}
	p.left, p.right, p.top, p.bottom = margin, p.pageW-margin, margin, p.pageH-margin
	d.SetMargins(p.left, p.top, p.pageW-p.right)
	d.SetFont(faceText, "", textSize)
	p.origin = p.left
}

// prefetchSystemFonts asks the computer for the fonts of the characters
// none of the PDF's faces has, all at once (a script's at a time): the
// fallback (canvas.SystemFallback) asked for them one by one as the text
// was measured, a long page of Han thousands of times.
func (p *pdfWriter) prefetchSystemFonts() {
	seen := map[rune]bool{}
	var missing []rune
	for _, r := range p.doc.text() {
		if seen[r] || unicode.IsSpace(r) || unicode.IsControl(r) {
			continue
		}
		seen[r] = true
		covered := false
		for _, has := range p.has {
			if has(r) {
				covered = true
				break
			}
		}
		if !covered {
			missing = append(missing, r)
		}
	}
	if len(missing) > 0 {
		canvas.PrefetchSystemFonts(missing, p.doc.Lang)
	}
}

// chapterLevel is the level of the headings that start chapters, 0 for
// none; it sets minLevel, the highest level there is. A chapter starts at
// a top-level heading of the highest level; one such heading over
// headings of lower levels is the title, and the chapters are the next
// level's.
func (p *pdfWriter) chapterLevel() int {
	count := map[int]int{}
	for _, b := range p.doc.Blocks {
		if b.Kind == Heading {
			count[b.Level]++
		}
	}
	levels := []int{}
	for lv := 1; lv <= 6; lv++ {
		if count[lv] > 0 {
			levels = append(levels, lv)
		}
	}
	chapter := 0
	if len(levels) > 0 {
		p.minLevel = levels[0]
		if count[levels[0]] == 1 && len(levels) > 1 {
			chapter = levels[1]
		} else {
			chapter = levels[0]
		}
	}
	return chapter
}

// prepare numbers the notes, finds the chapters and the headings'
// anchors, before anything is laid out.
func (p *pdfWriter) prepare() {
	p.noteOf, p.chapterAt = map[**Block]*note{}, map[*Block]int{}
	p.anchors, p.anchorOf = map[string]int{}, map[*Block]int{}
	p.outline = -1
	chapter := p.chapterLevel()
	p.chapterTitles = []string{""}
	numbered := 0
	var walk func(bs []*Block, top bool)
	spans := func(ss []Span) {
		for i := range ss {
			if len(ss[i].Note) == 0 || p.noteOf[&ss[i].Note[0]] != nil {
				continue
			}
			numbered++
			n := &note{num: numbered, blocks: ss[i].Note, chapter: len(p.chapterTitles) - 1,
				dest: p.d.AddLink(), back: p.d.AddLink()}
			p.noteOf[&ss[i].Note[0]] = n
			p.notes = append(p.notes, n)
			walk(n.blocks, false) // the notes it refers to, after it
		}
	}
	walk = func(bs []*Block, top bool) {
		for _, b := range bs {
			if b.Kind == Heading {
				if top && b.Level == chapter {
					p.chapterTitles = append(p.chapterTitles, spansText(b.Spans))
					p.chapterAt[b] = len(p.chapterTitles) - 1
					if p.doc.NotesPerChapter {
						numbered = 0
					}
				}
				if b.ID != "" {
					if _, ok := p.anchors[b.ID]; !ok {
						p.anchors[b.ID] = p.d.AddLink()
						p.anchorOf[b] = p.anchors[b.ID]
					}
				}
			}
			spans(b.Spans)
			for _, r := range b.Rows {
				for _, c := range r {
					spans(c)
				}
			}
			walk(b.Children, false)
		}
	}
	walk(p.doc.Blocks, true)
}

// noteAt is the note a span refers to (nil: none).
func (p *pdfWriter) noteAt(s *Span) *note {
	if len(s.Note) == 0 {
		return nil
	}
	return p.noteOf[&s.Note[0]]
}

func (p *pdfWriter) newPage() {
	if p.textPage() > 0 {
		p.filled() // (before its notes go: the room left is above them)
	}
	p.leavePage(false)
	p.d.AddPage()
	p.y, p.atTop = p.top, true
	p.startPage()
	if len(p.carry) > 0 { // a note's rest first, as much as the page's share for notes
		n := 0
		for n < len(p.carry) && (n == 0 || p.footHeight(append(p.foot, p.carry[:n+1]...)) <= p.footShare()) {
			n++
		}
		for _, l := range p.carry[:n] { // a note first set here is set on this page
			if l.of != nil && l.of.setPage == 0 {
				l.of.setPage = p.textPage()
			}
		}
		p.foot = append(p.foot, p.carry[:n]...)
		p.carry = p.carry[n:]
	}
}

// footHeight is the height the lines take at a page's foot, the space
// over them with the rule included.
func (p *pdfWriter) footHeight(lines []footLine) float64 {
	if len(lines) == 0 {
		return 0
	}
	h := noteSep
	for i, l := range lines {
		if i > 0 {
			h += l.gap
		}
		h += l.h
	}
	return h
}

// noteSep is the space over a page's notes, with their rule.
const noteSep = noteSize * 1.2

// limit is where the text must end on this page: over its notes.
func (p *pdfWriter) limit() float64 { return p.bottom - p.footHeight(p.foot) }

// finishPage draws the page's notes at its foot, under a short rule.
func (p *pdfWriter) finishPage() {
	if len(p.foot) == 0 {
		return
	}
	y := p.bottom - p.footHeight(p.foot)
	p.d.SetFillColor(140, 140, 140)
	p.d.Rect(p.left, y+noteSize*0.4, (p.right-p.left)/3, 0.5, "F")
	y += noteSep
	for i, l := range p.foot {
		if i > 0 {
			y += l.gap
		}
		l.draw(y)
		y += l.h
	}
	p.foot = nil
}

// room makes room for h points, on the next page if this one has not.
func (p *pdfWriter) room(h float64) {
	if p.fixed || p.collect != nil { // collected lines are placed by their collector
		return
	}
	// a band too short for the line (beside or under a float) is passed
	// over, to the next band, column or page, even at its top; only a
	// page's first band takes a line too tall for it (else none would)
	for range 64 {
		short := p.bottom-p.top < h && (p.frame+1 < len(p.frames) || p.frame > 0)
		if p.y+h <= p.limit()+0.01 || p.atTop && !short {
			return
		}
		if p.growFrame(h) {
			continue
		}
		p.advance(false)
	}
}

// growRoom is how far frame i of a chain may still grow: the
// vertical room the frames after it hold together, from the highest
// of their tops to the lowest of their feet (side-by-side columns
// hold that room once, not once each — summing their heights let a
// three-column opener's head frame grow past the columns' feet and
// over the footer), and never past that lowest foot itself.
func growRoom(frames []Frame, i int) float64 {
	if i+1 >= len(frames) {
		return 0
	}
	top, foot := frames[i+1].Y, 0.0
	for _, f := range frames[i+1:] {
		top = min(top, f.Y)
		foot = max(foot, f.Y+f.H)
	}
	return max(min(foot-top, foot-(frames[i].Y+frames[i].H)), 0)
}

// growShift is how far a frame after a grown one moves down (and
// shrinks, its foot staying) when the grown frame takes delta: a
// frame at the first row below moves the whole delta, one stacked
// under another moves only what the growth reaches past the room
// over it, and none moves more than its height.
func growShift(frames []Frame, i, j int, delta float64) float64 {
	top := frames[i+1].Y
	for _, f := range frames[i+1:] {
		top = min(top, f.Y)
	}
	return min(max(delta-(frames[j].Y-top), 0), frames[j].H)
}

// growFrame grows the frame the text is in (Frame.Grow) by what h
// needs past its foot, taking the room from the frames after it on
// the page (growRoom): they move down and shrink, their feet
// staying, so the grown frame never sets text past the lowest foot
// below it — over the footer, say. It reports whether the frame
// grew enough for h. A page anchored frames cut the chain on (bands
// beside floats) does not grow: their places are the page's, and
// moving the frames under them would set the text through them; the
// spill is then told (frameBreak) instead of silent.
func (p *pdfWriter) growFrame(h float64) bool {
	if p.frame+1 >= len(p.frames) || !p.frames[p.frame].Grow || len(p.excl) > 0 ||
		len(p.frames) != len(p.baseFrames) {
		return false
	}
	for i, base := range p.frameBase {
		if base != i {
			return false
		}
	}
	need := p.y + h - p.limit()
	if need <= 0 {
		return false
	}
	delta := min(need, growRoom(p.frames, p.frame))
	if delta <= 0 {
		return false
	}
	shifts := make([]float64, len(p.frames))
	for j := p.frame + 1; j < len(p.frames); j++ {
		shifts[j] = growShift(p.frames, p.frame, j, delta)
	}
	for _, fs := range [][]Frame{p.frames, p.baseFrames} {
		fs[p.frame].H += delta
		for i := p.frame + 1; i < len(fs); i++ {
			s := min(shifts[i], fs[i].H)
			fs[i].Y += s
			fs[i].H -= s
		}
	}
	p.bottom += delta
	return delta >= need-0.01
}

// keep keeps h points together (a heading with what follows it).
func (p *pdfWriter) keep(h float64) {
	if p.collect == nil {
		p.room(h)
	}
}

// gap is space before a block (none at a page's top).
func (p *pdfWriter) gap(h float64) {
	if p.collect != nil {
		if len(*p.collect) > 0 || p.gapNext > 0 {
			p.gapNext += h
		}
		return
	}
	switch {
	case !p.atTop:
		p.y += h
		if p.keepGap && !p.fixed {
			p.gapCarry += h
		}
	case (p.doc.Layout.SpaceAtTop || p.keepGap) && !p.fixed:
		p.topGap += h // put over the first line, wherever the frame's top turns out to be
	}
}

// gapTop puts the gap before a block: none at a page's or column's top
// (nor a container's first block's), unless the layout keeps space there
// (Layout.SpaceAtTop) or the block asks for it (keptAtTop).
func (p *pdfWriter) gapTop(look *Look, def float64, first bool) {
	keep := p.keptAtTop(look)
	if first && !keep && !p.spaceAtTop() {
		return
	}
	p.keepGap = keep
	p.gap(gapBefore(look, def))
	p.keepGap = false
}

// keptAtTop reports whether the flowing text keeps a block's space before
// it at the top of a page or column, as print layout and word processors
// do: at the document's start and after a break the document asks for
// (Look.Break: page-break-before, a {.PageBreak}, frame-break), and,
// wherever the block lands, when the space is set on the block itself
// (Look.KeepSpace). A block a page break of the flow's own pushes over
// loses it: the collapse of ordinary flow (docs/DESIGN.md §4).
func (p *pdfWriter) keptAtTop(look *Look) bool {
	if p.fixed || p.collect != nil || p.measuring || look == nil || look.SpaceBefore == nil || *look.SpaceBefore <= 0 {
		return false
	}
	return look.KeepSpace || look.Break != BreakNone || !p.flowed
}

// emit lays out a line h high where the text has got to, on the next
// page if it has not room for it and the notes it refers to (refs: those
// at the page's foot first appear here); draw draws it with its top at
// y. A note being laid out keeps its lines instead (collect).
func (p *pdfWriter) emit(h float64, refs []*note, draw func(y float64)) {
	decor, rtl := p.decor, p.lineRTL
	p.decor = nil
	el := p.tag.Struct() // drawn into the element it is laid out in
	runs := slices.Clone(p.boxStack)
	line := func(y float64) {
		was := p.tag.SetStruct(el)
		for _, r := range runs { // the boxes it is in reach down to it
			r.line(p, y, h)
		}
		for _, d := range decor {
			d(y, rtl)
		}
		draw(y)
		p.tag.SetStruct(was)
	}
	if l := p.doc.Layout; l != nil && l.Trace != nil && !p.fixed && !p.measuring { // traced where it is drawn
		t, x, w, drawn := p.trace, p.origin, p.right-p.left, line
		if t.Block == nil {
			t.Block = p.cur
		}
		t.Mark, t.Collected = p.topMark, p.collect != nil
		if p.collect == nil {
			t.Forced, p.forced = p.forced, false
		}
		line = func(y float64) {
			drawn(y)
			p.traced(t, x, y, w, h)
		}
	}
	p.trace = Trace{}
	if l := p.doc.Layout; len(p.boxes) > 0 && l != nil && l.Placed != nil { // told where it is drawn
		boxes, x, w, drawn := slices.Clone(p.boxes), p.origin, p.right-p.left, line
		line = func(y float64) {
			drawn(y)
			p.placed(boxes, x, y, w, h)
		}
	}
	if p.collect != nil {
		*p.collect = append(*p.collect, footLine{gap: p.gapNext, h: h, draw: line, reach: p.reach, refs: refs})
		p.reach = 0
		p.gapNext = 0
		*p.collected = append(*p.collected, refs...)
		return
	}
	news := p.newNotes(refs, nil)
	p.makeRoom(h, news)
	if !p.fixed {
		p.furniture() // makeRoom may have gone on to a fresh page: its background under this line
		if p.y+h > p.bottom+0.01 {
			p.frameOverflow(p.frame, p.y+h-p.bottom, false)
		}
	}
	if p.atTop && !p.fixed && len(p.boxStack) > 0 {
		p.contBoxes()
	}
	if l := p.doc.Layout; l != nil {
		if p.fixed && p.y+h > p.bottom+0.01 && l.Cut != nil && p.cutTold != p.d.PageNo() {
			p.cutTold = p.d.PageNo()
			l.Cut(p.cutTold - p.skip)
		}
		if p.mark != "" && !p.fixed && l.Started != nil {
			l.Started(p.mark, p.textPage(), p.atTop && p.frame == 0)
			p.mark = ""
		}
		if p.begun != nil && !p.fixed && l.Begun != nil {
			l.Begun(p.begun, p.textPage(), p.atTop && p.frame == 0)
			p.begun = nil
		}
	}
	if dx := p.left - p.origin; dx != 0 && !p.fixed {
		d := p.d
		p.d = shifted{d, dx}
		line(p.y)
		p.d = d
	} else {
		line(p.y)
	}
	p.y += h
	p.atTop = false
	if !p.fixed {
		p.pageFresh, p.flowed = false, true
	}
	p.placeNotes(news)
}

// makeRoom goes on to the next page or column if a line h high and the
// notes it brings (news) have not room where the text has got to; at the
// top of one it puts the space kept there (topGap) first.
func (p *pdfWriter) makeRoom(h float64, news []*note) {
	top := 0.0
	if p.atTop && !p.fixed {
		top = p.topGap
	}
	if len(news) == 0 {
		p.room(h + top)
	} else if p.y+h+top+p.notesRoom(news) > p.limit()+0.01 && !p.atTop && !p.fixed {
		p.advance(false)
	}
	if p.atTop && !p.fixed {
		p.y += p.topGap + p.gapCarry
	}
	p.topGap, p.gapCarry = 0, 0
}

// markStart sets the mark told with the next line laid out; a mark not
// told yet (its block had no lines) is told on the page it is on.
func (p *pdfWriter) markStart(m string) {
	if l := p.doc.Layout; p.mark != "" && l != nil && l.Started != nil {
		l.Started(p.mark, p.textPage(), p.pageFresh)
	}
	p.mark = m
}

// newNotes are the notes of refs to put at the page's foot, not put yet,
// each with the notes it refers to after it.
func (p *pdfWriter) newNotes(refs []*note, out []*note) []*note {
	if p.doc.NotesAt != NotesAtPageFoot {
		return nil
	}
	for _, n := range refs {
		if n.placed || slices.Contains(out, n) {
			continue
		}
		out = append(out, n)
		out = p.newNotes(p.noteLines(n).nested, out)
	}
	return out
}

// notesRoom is the room notes need at the page's foot: the rule's if
// there are none yet, the notes whole, the last's first line only (it
// may go on at the next page's foot); none while a note is being carried
// on (they follow it).
func (p *pdfWriter) notesRoom(ns []*note) float64 {
	if len(p.carry) > 0 {
		return 0
	}
	var lines []footLine
	for i, n := range ns {
		ls := p.noteLines(n).lines
		if i == len(ns)-1 && len(ls) > 0 {
			ls = ls[:1]
		}
		lines = append(lines, ls...)
	}
	return p.footHeight(append(slices.Clone(p.foot), lines...)) - p.footHeight(p.foot)
}

// placeNotes puts notes at the page's foot, as much of them as there is
// room for under the text, and no more than half the page's (a note's
// first line always, with its reference); the rest is carried to the
// next page's.
func (p *pdfWriter) placeNotes(ns []*note) {
	for _, n := range ns {
		n.placed = true
		if n.callPage == 0 {
			n.callPage = p.textPage()
		}
		for i, l := range n.lines {
			h := p.footHeight(append(slices.Clone(p.foot), l))
			if len(p.carry) == 0 && p.y+h <= p.bottom+0.01 && (i == 0 || h <= p.footShare()) {
				p.foot = append(p.foot, l)
				if n.setPage == 0 {
					n.setPage = p.textPage()
				}
				continue
			}
			p.carry = append(p.carry, l)
		}
	}
}

// footShare is the most of a page its notes take while text is to come
// (all of it when only notes are left).
func (p *pdfWriter) footShare() float64 {
	if p.finished {
		return p.bottom - p.top
	}
	return (p.bottom - p.top) / 2
}

// noteLines lays a note out in lines, once: its number, then its text.
func (p *pdfWriter) noteLines(n *note) *note {
	if n.laid {
		return n
	}
	n.laid = true
	var lines []footLine
	var refs []*note
	saved, savedRefs, savedGap, savedDecor := p.collect, p.collected, p.gapNext, p.decor
	defer p.asideBoxes()()
	p.collect, p.collected, p.gapNext = &lines, &refs, noteSize*0.3
	closeNote := p.open("Note")
	lbl := p.tag.OpenStruct("Lbl") // its number, a link back to its reference
	p.tag.CloseStruct()
	p.decor = []func(float64, bool){p.noteMark(n, lbl)}
	p.noteBlocks(n.blocks, indentStp)
	if len(lines) == 0 || len(p.decor) > 0 {
		p.emit(noteSize*leading, nil, func(float64) {})
	}
	closeNote()
	p.collect, p.collected, p.gapNext, p.decor = saved, savedRefs, savedGap, savedDecor
	lines[0].gap = noteSize * 0.3
	for i := range lines {
		lines[i].of = n
	}
	n.lines = lines
	for _, r := range refs {
		if r != n && !slices.Contains(n.nested, r) {
			n.nested = append(n.nested, r)
		}
	}
	return n
}

// noteMark draws a note's number before its first line (on its right,
// ".1", when it reads right to left), a link back to its reference, and
// is where the references link to.
func (p *pdfWriter) noteMark(n *note, lbl *pdfw.StructElem) func(y float64, rtl bool) {
	return func(y float64, rtl bool) {
		was := p.tag.SetStruct(lbl)
		defer p.tag.SetStruct(was)
		if n.backSet {
			defer p.open("Link")()
		}
		st := style{size: noteSize}
		mark := strconv.Itoa(n.num) + "."
		if rtl {
			mark = "." + strconv.Itoa(n.num)
		}
		p.setFont(faceText, st)
		mw := p.d.GetStringWidth(mark)
		x := p.left + indentStp - 6 - mw
		if rtl {
			x = p.right - indentStp + 6
		}
		p.draw(piece{text: mark, face: faceText, st: st, w: mw}, x, y, noteSize*leading)
		p.d.SetLink(n.dest, y, -1)
		if n.backSet {
			p.d.Link(x, y, mw, noteSize*leading, n.back)
		}
	}
}

// endnotes prints the notes of the chapters before chapter not printed
// yet, under a rule: after a chapter, or the text. Numbered again in each
// chapter, the notes after the text have their chapter's heading over
// them.
func (p *pdfWriter) endnotes(chapter int) {
	var list []*note
	for _, n := range p.notes {
		if !n.printed && n.chapter < chapter {
			n.printed = true
			list = append(list, n)
		}
	}
	if len(list) == 0 {
		return
	}
	p.gap(textSize)
	p.keep(3 * noteSize * leading)
	p.emit(noteSize, nil, func(y float64) {
		p.d.SetFillColor(140, 140, 140)
		p.d.Rect(p.left, y, (p.right-p.left)/3, 0.75, "F")
	})
	heads := p.doc.NotesPerChapter && list[0].chapter != list[len(list)-1].chapter
	at := -1
	for i, n := range list {
		if heads && n.chapter != at {
			at = n.chapter
			if t := p.chapterTitles[at]; t != "" {
				if i > 0 {
					p.gap(noteSize * 0.8)
				}
				p.keep(3 * noteSize * leading)
				p.flow([]Span{{Text: t}}, style{size: noteSize, bold: true}, p.left, p.right, alignLeft, nil)
			}
		}
		for j, l := range p.noteLines(n).lines {
			if i > 0 || j > 0 {
				p.gap(l.gap)
			}
			p.emit(l.h, nil, l.draw)
		}
	}
}

func (p *pdfWriter) titlePage(lines []string) {
	p.d.AddPage() // a page of its own, without the Layout's frames
	p.skip = p.d.PageNo()
	y := p.pageH * 0.3
	for i, l := range lines {
		st := style{size: 14}
		kind := "P"
		if i == 0 {
			st, kind = style{size: 26, bold: true}, "H1"
		}
		closeLine := p.open(kind)
		for _, line := range p.lines(p.pieces([]Span{{Text: l}}, st), p.right-p.left) {
			p.drawLine(line, p.left+p.centred(line, p.right-p.left), y, st.size*leading)
			y += st.size * leading
		}
		closeLine()
		y += st.size * 0.8
	}
}

// centred is how far in a line starts to be centred in width.
func (p *pdfWriter) centred(line []piece, width float64) float64 {
	total := 0.0
	for _, pc := range line {
		total += pc.w
	}
	return (width - total) / 2
}

// style is how inline text prints.
type style struct {
	size                       float64
	bold, italic, mono, strike bool
	smallCaps                  bool
	href                       string // where it links to ("": nowhere)
	color                      canvas.Ink
	rise                       float64 // raised by, in points (a note's number)
	lead                       float64 // a line's height in sizes (0: leading)
	underline                  bool
	plainLink                  bool // its link not underlined
	// fontName is the family asked for ("": the text's face), family its
	// face in the PDF once found ("": the text's)
	fontName, family string
	// lh is an office line height; asc and desc are the face's ascent
	// and descent, in sizes (resolved)
	lh        LineSpacing
	asc, desc float64
	tabs      *tabSet // the paragraph's tab stops (nil: every 1.25cm)
	// track is the room added after each character, in points (letter
	// spacing; not in Arabic, whose letters join)
	track float64
	// weight is the family's weight asked (100–900; 0: what its name
	// says, else 400): its regular face's, bold the heavier one
	weight int
	// widows and orphans are a paragraph's least lines at a page's top
	// and foot (keeps.go)
	widows, orphans int
	// hl is a span's background box (SpanLook.Background)
	hl highlight
	// hyph hyphenates the paragraph's words (Look.Hyphenate; nil: not)
	hyph *hyphen.Hyphenator
	// dropCap is how many lines the paragraph's initial spans
	// (Look.DropCap; under 2: none)
	dropCap int
}

// highlight is a span's background box: its colour, its padding (top,
// right, bottom, left) and its corners' radius.
type highlight struct {
	on     bool
	color  canvas.Ink
	pad    [4]float64
	radius float64
}

// tabSet is a paragraph's tab stops and the default stops' distance.
type tabSet struct {
	stops []TabStop
	dist  float64
}

// lineHeight is a line's height in the style.
func (s style) lineHeight() float64 {
	if s.lh.set() {
		h, _ := s.officeLine(s.asc*s.size, s.desc*s.size)
		return h
	}
	if s.lead > 0 {
		return s.size * s.lead
	}
	return s.size * leading
}

// officeLine is an office line's height and its baseline's place under
// its top, for the tallest ascent and descent on it: proportional
// spacing adds its room under the letters, an exact or least height
// over them.
func (s style) officeLine(asc, desc float64) (h, base float64) {
	if asc+desc <= 0 {
		asc, desc = 0.9*s.size, 0.25*s.size
	}
	nat := asc + desc
	switch {
	case s.lh.Exact > 0:
		return s.lh.Exact, s.lh.Exact - desc
	case s.lh.AtLeast > 0:
		h = max(nat, s.lh.AtLeast)
		return h, h - desc
	case s.lh.Pct < 1:
		return nat * s.lh.Pct, asc * s.lh.Pct
	}
	return nat * s.lh.Pct, asc
}

func (s style) fontStyle() string {
	st := ""
	if s.bold {
		st += "B"
	}
	if s.italic {
		st += "I"
	}
	return st
}

type align int

const (
	alignLeft align = iota
	alignCenter
	alignRight
	alignJustify
)

// piece is a run of text in one style and font, a space, or a break; a
// note's number is the note's.
type piece struct {
	text  string
	face  string
	st    style
	space bool
	brk   bool
	// hardEnd: the line this piece is in ends at a hard break (a line
	// justify leaves as it is, as a paragraph's last)
	hardEnd bool
	// actual: the text as written where text is shown otherwise (small
	// caps print lower-case letters as capitals), one character for
	// each of text's; "": text itself
	actual string
	w      float64
	note   *note
	pic    *pic    // a picture in the line, ph high
	img    *Image  // its picture (its fit in the slot w by ph)
	ph     float64 //
	off    int     // where its text starts in its paragraph's (in characters: hangingLines)
	rtl    bool    // printed right to left (a line's run at an odd level)
	// where its composed marks go (canvas.Shaper.ComposeMarks: the fatha of
	// لَا on the lam), one for each character of text; nil: not known
	marks []canvas.MarkPlace
	// glyphs: Arabic as written, printed as its face's own shaping gives
	// its glyphs (canvas.Shaper.CellArabic), not composed
	glyphs bool
	// tab: a tab, as wide as it takes to its stop (linesAt sets w),
	// filled with leader
	tab    bool
	leader string
	// box: a frame set as a character, up over the baseline and down
	// under it; anchored: a picture drawn from the paragraph's corner
	box      *Float
	up, down float64
	anchored *Image
	// figure: the piece is (part of) a picture's stand-in, its
	// description in brackets: tagged as a Figure with it as its Alt
	figure string
	source string // its picture's address
	// figureRest: a stand-in's piece after its first, drawn as an
	// artifact (its Figure is the first's)
	figureRest bool
	// broken: the line ends inside its word (one too long for a line):
	// read with a soft hyphen after it, the word going on
	broken bool
	// pad: room inside a span's background box (its padding), w wide,
	// nothing drawn; padEnd: the box's end's (its right in text read
	// left to right), else its start's
	pad, padEnd bool
	// hyphen: the line ends inside its word, at a hyphenation point: its
	// text ends with the hyphen drawn, read as a soft hyphen
	hyphen bool
}

// cut is the piece's characters a..b (of its text), its marks' places
// with them.
func (pc piece) cut(a, b int) piece {
	rs := []rune(pc.text)
	pc.text = string(rs[a:b])
	if as := []rune(pc.actual); len(as) == len(rs) {
		pc.actual = string(as[a:b])
	} else {
		pc.actual = ""
	}
	if len(pc.marks) == len(rs) {
		pc.marks = pc.marks[a:b:b]
	} else {
		pc.marks = nil
	}
	// (a part without Arabic, a bracket or a period beside it at the
	// line's level, prints as text: shaped right to left it would turn
	// around)
	pc.glyphs = pc.glyphs && canvas.HasArabic(pc.text)
	return pc
}

// join is the piece with next's text after its own, the marks' places
// of both (a new slice: neither's is written to).
func (pc piece) join(next piece) piece {
	a, b := utf8.RuneCountInString(pc.text), utf8.RuneCountInString(next.text)
	var marks []canvas.MarkPlace
	if pc.marks != nil || next.marks != nil {
		marks = make([]canvas.MarkPlace, a+b) // (a piece's not known: its zero places)
		if len(pc.marks) == a {
			copy(marks, pc.marks)
		}
		if len(next.marks) == b {
			copy(marks[a:], next.marks)
		}
	}
	if pc.actual != "" || next.actual != "" {
		pc.actual = cmp.Or(pc.actual, pc.text) + cmp.Or(next.actual, next.text)
	}
	pc.text, pc.marks = pc.text+next.text, marks
	pc.glyphs = pc.glyphs || next.glyphs
	return pc
}

// wordRuns is a word's pieces: as runs, but small caps sets its
// lower-case letters as capitals at 0.8 of the size (a true capital
// stays full size), synthesized where the face's own small caps are
// not reached.
func (p *pdfWriter) wordRuns(word string, st style) []piece {
	if !st.smallCaps {
		return p.runs(word, st)
	}
	var out []piece
	var seg strings.Builder
	lower := false
	flush := func() {
		if seg.Len() == 0 {
			return
		}
		s := st
		text := seg.String()
		if !lower {
			out = append(out, p.runs(text, s)...)
			seg.Reset()
			return
		}
		s.size *= 0.8
		upper := strings.ToUpper(text)
		rs := p.runs(upper, s)
		// each run read as the letters it stands for (ActualText),
		// where capitals and letters pair one for one (ß → SS does not)
		if as := []rune(text); len(as) == utf8.RuneCountInString(upper) {
			at := 0
			for i := range rs {
				n := utf8.RuneCountInString(rs[i].text)
				if at+n <= len(as) {
					rs[i].actual = string(as[at : at+n])
				}
				at += n
			}
		}
		out = append(out, rs...)
		seg.Reset()
	}
	for _, r := range word {
		if unicode.IsLower(r) != lower && seg.Len() > 0 {
			flush()
		}
		lower = unicode.IsLower(r)
		seg.WriteRune(r)
	}
	flush()
	return out
}

// pieces are spans as runs: words and spaces, each in the face that has
// its characters, a note as its number raised.
//
//nolint:gocyclo,funlen // one walk over the spans, kind by kind
func (p *pdfWriter) pieces(spans []Span, base style) []piece {
	var out []piece
	for i := range spans {
		s := spans[i]
		st := base
		st.bold = st.bold || s.Bold
		st.italic = st.italic || s.Italic
		st.strike = s.Strike
		st.mono = s.Code
		if s.Link != "" {
			st.href, st.plainLink = s.Link, s.PlainLink
			if !s.PlainLink {
				st.color = canvas.RGBInk(26, 13, 171)
			}
		}
		st = spanLooked(st, s.Look)
		if s.Look != nil && (s.Look.Font != "" || s.Look.Weight > 0) || st.mono != base.mono {
			st = p.resolved(st)
		}
		if s.Break {
			out = append(out, piece{brk: true, st: st})
			continue
		}
		if s.Box != nil {
			f := s.Box
			h := p.floatHeight(f)
			up, down := h, 0.0
			if f.Y < 0 {
				up, down = -f.Y, max(h+f.Y, 0)
			}
			out = append(out, piece{box: f, st: st, w: p.floatWidth(f), up: up, down: down, ph: h})
			continue
		}
		if s.Image != nil && s.Image.Anchored {
			out = append(out, piece{anchored: s.Image, st: st})
			continue
		}
		if s.Image != nil {
			if pc := p.pic(s.Image); pc.err == nil {
				h := st.size * 1.15 // as high as the line's letters, or as the document sizes it
				w := h * float64(pc.w) / float64(pc.h)
				switch img := s.Image; {
				case img.W > 0 && img.H > 0:
					w, h = img.W, img.H
				case img.W > 0:
					w, h = img.W, img.W*float64(pc.h)/float64(pc.w)
				case img.H > 0:
					w, h = img.H*float64(pc.w)/float64(pc.h), img.H
				}
				out = append(out, piece{pic: pc, img: s.Image, st: st, ph: h, w: w})
				continue
			}
			// its alt text in grey, [in brackets]
			alt := st
			alt.color = canvas.RGBInk(110, 110, 110)
			if st.href != "" {
				alt.color = canvas.RGBInk(26, 13, 171)
			}
			desc := cmp.Or(strings.TrimSpace(s.Image.Alt), "picture")
			text := "[" + desc + "]"
			for k, word := range strings.Fields(text) {
				if k > 0 {
					out = append(out, piece{text: " ", face: p.face(' ', alt), st: alt, space: true})
				}
				for j, r := range p.runs(word, alt) {
					r.figure, r.source, r.figureRest = desc, s.Image.Src, k > 0 || j > 0
					out = append(out, r)
				}
			}
			continue
		}
		if s.Note != nil {
			n := p.noteAt(&spans[i])
			if n == nil {
				continue
			}
			ns := st
			ns.size, ns.rise = st.size*0.7, st.size*0.35
			for _, r := range p.runs(strconv.Itoa(n.num), ns) {
				r.note = n
				out = append(out, r)
			}
			continue
		}
		text := strings.ReplaceAll(s.Text, "\n", " ")
		hl := st.hl.on && i > 0 && spanHighlight(spans[i-1], base) == st.hl // a box going on from the span before
		if st.hl.on && st.hl.pad[3] > 0 && !hl {
			out = append(out, piece{pad: true, st: st, w: st.hl.pad[3]})
		}
		var word strings.Builder
		flush := func() {
			if word.Len() > 0 {
				out = append(out, p.wordRuns(word.String(), st)...)
				word.Reset()
			}
		}
		for _, r := range text {
			switch {
			case r == ' ' || r == '\t' && s.Code:
				flush()
				out = append(out, piece{text: " ", face: p.face(' ', st), st: st, space: true})
				continue
			case r == '\t':
				flush()
				out = append(out, piece{face: p.face(' ', st), st: st, tab: true})
				continue
			}
			word.WriteRune(r)
		}
		flush()
		if st.hl.on && st.hl.pad[1] > 0 && (i+1 == len(spans) || spanHighlight(spans[i+1], base) != st.hl) {
			out = append(out, piece{pad: true, padEnd: true, st: st, w: st.hl.pad[1]})
		}
	}
	// a space between words read right to left in their face (a cell of
	// Courier Badi's, as wide as its letters' spacing wants)
	for i := 1; i+1 < len(out); i++ {
		a, b := out[i-1], out[i+1]
		has := p.has[a.face] // nil for a picture or other box between the spaces
		if out[i].space && a.face == b.face && a.face != out[i].face && has != nil && has(' ') &&
			strings.IndexFunc(a.text, rtlLetter) >= 0 && strings.IndexFunc(b.text, rtlLetter) >= 0 {
			out[i].face = a.face
		}
	}
	for i := range out {
		if !out[i].brk && out[i].pic == nil && !out[i].tab && out[i].box == nil && out[i].anchored == nil && !out[i].pad {
			out[i].w = p.width(out[i])
		}
	}
	return out
}

// spanHighlight is the background box a span prints with over base
// (off: none).
func spanHighlight(s Span, base style) highlight {
	if s.Look == nil || s.Look.Background == nil {
		return highlight{}
	}
	return spanLooked(base, s.Look).hl
}

// defaultTab is the distance between default tab stops (1.25cm).
const defaultTab = 1.25 / 2.54 * 72

// tabWidth is how wide a tab at pos (from the paragraph's indent) is:
// to its stop, the text after it (seg wide, dec up to its decimal
// character) set as the stop aligns it; ok false when no stop is left
// before end.
func tabWidth(ts *tabSet, pos, seg, dec, end float64) (w float64, leader string, ok bool) {
	stop := TabStop{Align: "left"}
	found := false
	last := 0.0
	dist := defaultTab
	if ts != nil {
		for _, t := range ts.stops {
			if t.Pos > pos+0.01 {
				stop, found = t, true
				break
			}
			last = max(last, t.Pos)
		}
		if ts.dist > 0 {
			dist = ts.dist
		}
	}
	if !found {
		stop.Pos = (math.Floor(max(pos, last)/dist) + 1) * dist
	}
	if stop.Pos > end+0.01 && stop.Align == "left" {
		return 0, "", false
	}
	switch stop.Align {
	case "right":
		w = stop.Pos - pos - seg
	case "center":
		w = stop.Pos - pos - seg/2
	case "decimal":
		w = stop.Pos - pos - dec
	default:
		w = stop.Pos - pos
	}
	return max(w, 0), stop.Leader, true
}

// tabSegment is the width of the text after a tab up to the next tab or
// break, and up to the first decimal character in it.
func tabSegment(ps []piece, i int, char string) (seg, dec float64) {
	if char == "" {
		char = "."
	}
	dec = -1
	for k := i + 1; k < len(ps) && !ps[k].tab && !ps[k].brk; k++ {
		if dec < 0 {
			if j := strings.Index(ps[k].text, char); j >= 0 {
				dec = seg + ps[k].w*float64(utf8.RuneCountInString(ps[k].text[:j]))/float64(max(utf8.RuneCountInString(ps[k].text), 1))
			}
		}
		seg += ps[k].w
	}
	if dec < 0 {
		dec = seg
	}
	return seg, dec
}

// refs are the notes a line refers to.
func refs(line []piece) []*note {
	var out []*note
	for _, pc := range line {
		if pc.note != nil && !slices.Contains(out, pc.note) {
			out = append(out, pc.note)
		}
	}
	return out
}

// face is the face a character prints in: the text's or code's, else a
// script's face that has it (Arabic's, its digits and signs too, in the
// computer's Arabic face), else the other.
func (p *pdfWriter) face(r rune, st style) string {
	if st.family != "" && !st.mono && p.has[st.family](r) {
		return st.family
	}
	first, other := faceText, faceMono
	if st.mono {
		first, other = faceMono, faceText
	}
	if p.has[first](r) {
		return first
	}
	if !st.mono { // a script's face: proportional, as the text is
		for _, sf := range p.scripts {
			if sf.Covers != nil && sf.Covers(r) && p.has[sf.Name](r) {
				return sf.Name
			}
		}
		if has := p.has[faceArabic]; has != nil && (canvas.HasArabic(string(r)) || unicode.Is(unicode.Arabic, r)) && has(r) {
			return faceArabic
		}
	}
	if p.has[other](r) {
		return other
	}
	return first
}

// rtlLetter tells whether a character is a letter read right to left
// (Hebrew, Arabic, Syriac, Thaana…: bidi class R or AL).
func rtlLetter(r rune) bool {
	c, _ := bidi.LookupRune(r)
	return c.Class() == bidi.R || c.Class() == bidi.AL
}

// rtlRunEnd is where the run of right-to-left letters starting at rs[i]
// ends: over its letters, the marks on them and the joiners (a Persian
// word's ZWNJ), so that it is in one face, composed whole.
func rtlRunEnd(rs []rune, i int) int {
	j := i
	for j < len(rs) && (rtlLetter(rs[j]) || unicode.Is(unicode.Mn, rs[j]) || rs[j] == 0x200C || rs[j] == 0x200D) {
		j++
	}
	return j
}

// runs is a word in runs of one face each. A Devanagari run (its
// letters, signs, joiners and marks) is shaped whole, so it is in one
// face, its first letter's: the text face has the joiners, not the
// letters, and क्‍ष split there would print unjoined. So is a run of
// right-to-left letters (with their marks and joiners), composed
// (canvas.Shaper.Compose: Arabic joined, pointed Hebrew as its forms); a
// mark goes with its letter.
//
//nolint:gocyclo // one walk over the runes, each to its face
func (p *pdfWriter) runs(word string, st style) []piece {
	var out []piece
	rs := []rune(word)
	for i := 0; i < len(rs); {
		j := i + 1
		switch {
		case canvas.DevanagariRune(rs[i]):
			j = max(canvas.DevanagariRunEnd(rs, i), j)
		case rtlLetter(rs[i]):
			j = max(rtlRunEnd(rs, i), j)
		}
		for j < len(rs) && unicode.Is(unicode.Mn, rs[j]) {
			j++
		}
		f := p.face(p.letter(rs[i:j]), st)
		if n := len(out); n > 0 && out[n-1].face == f {
			out[n-1].text += string(rs[i:j])
		} else {
			out = append(out, piece{text: string(rs[i:j]), face: f, st: st})
		}
		i = j
	}
	// signs at a right-to-left run's ends (its word's period, comma,
	// brackets) in its face when it has them: one face with the letters,
	// as a reader takes it for one word, turned around with them
	for k := range out {
		if strings.IndexFunc(out[k].text, unicode.IsLetter) >= 0 || strings.IndexFunc(out[k].text, unicode.IsDigit) >= 0 {
			continue
		}
		for _, n := range []int{k - 1, k + 1} {
			if n < 0 || n >= len(out) || strings.IndexFunc(out[n].text, rtlLetter) < 0 {
				continue
			}
			if !strings.ContainsFunc(out[k].text, func(r rune) bool { return !p.has[out[n].face](r) }) {
				out[k].face = out[n].face
				break
			}
		}
	}
	for k := 1; k < len(out); k++ { // (runs of one face again)
		if out[k].face == out[k-1].face {
			out[k-1].text += out[k].text
			out = slices.Delete(out, k, k+1)
			k--
		}
	}
	for k := range out {
		if strings.IndexFunc(out[k].text, rtlLetter) < 0 {
			continue
		}
		if out[k].face == faceArabic {
			if p.shaper(faceArabic, st).ArabicGlyphs(out[k].text) {
				out[k].glyphs = true
				continue
			}
			if text, marks, ok := p.composeArabic(out[k].text, st); ok {
				out[k].text, out[k].marks = text, marks
				continue
			}
			out[k].face = faceMono
		}
		out[k].text, out[k].marks = p.shaper(out[k].face, st).ComposeMarks(out[k].text)
	}
	return out
}

// composeArabic is an Arabic run the computer's Arabic face cannot shape
// as its glyphs (canvas.Shaper.ArabicGlyphs: its GSUB does not join
// Arabic) composed by it (its letters' contextual forms as their
// presentation forms, lam-alef as its ligature), where its GPOS puts the
// marks as written (the fatha of لَا on the lam's half, of لاَ on the
// alef's), and whether the face composes it whole and has the forms
// (else the run stays in Courier Badi, whole).
func (p *pdfWriter) composeArabic(text string, st style) (string, []canvas.MarkPlace, bool) {
	has := p.has[faceArabic]
	out, marks, unshaped := p.shaper(faceArabic, st).ShapeMarks(text)
	if unshaped > 0 || strings.ContainsFunc(out, func(r rune) bool {
		return !unicode.IsSpace(r) && !unicode.IsControl(r) && !unicode.Is(unicode.Cf, r) && !has(r)
	}) {
		return "", nil, false
	}
	return out, marks, true
}

// letter is the character whose face a Devanagari run (or a single
// character) prints in: its first that is not a joiner.
func (p *pdfWriter) letter(run []rune) rune {
	for _, r := range run {
		if r != 0x200C && r != 0x200D {
			return r
		}
	}
	return run[0]
}

// shaper is the shaper of a face in a style: the file given to AddFont.
func (p *pdfWriter) shaper(face string, st style) *canvas.Shaper {
	key := face + st.fontStyle()
	if s, ok := p.shapers[key]; ok {
		return s
	}
	if p.shapers == nil {
		p.shapers = map[string]*canvas.Shaper{}
	}
	s := canvas.ShaperOf(p.faceFile(face, st.fontStyle()))
	p.shapers[key] = s
	return s
}

// faceFile is a face's file in a style ("", "B", "I", "BI").
func (p *pdfWriter) faceFile(face, style string) []byte {
	switch face {
	case faceMono:
		return p.f.mono(style)
	case faceArabic:
		return p.arabic.font(style)
	case faceText:
		return map[string][]byte{"": p.f.Regular, "B": p.f.Bold, "I": p.f.Italic, "BI": p.f.BoldItalic}[style]
	}
	if d, ok := p.famData[face]; ok {
		return d[style]
	}
	for _, sf := range p.scripts {
		if sf.Name == face {
			return sf.font(style)
		}
	}
	return nil
}

func (p *pdfWriter) setFont(face string, st style) {
	p.d.SetFont(face, st.fontStyle(), st.size)
}

// width is a piece's width as draw prints it: its Devanagari shaped,
// without what takes no room (marks, joiners, direction controls); its
// Arabic as its face's shaping gives its glyphs.
func (p *pdfWriter) width(pc piece) float64 {
	p.setFont(pc.face, pc.st)
	if pc.glyphs {
		return p.shaper(pc.face, pc.st).ArabicWidth(p.d, pc.text)
	}
	w := p.shaper(pc.face, pc.st).Width(p.d, pc.text)
	if pc.st.track != 0 {
		w += pc.st.track * float64(utf8.RuneCountInString(pc.text))
	}
	return w
}

// tracked sets the drawer's letter spacing to the piece's (Arabic,
// which joins, none), and gives back what puts it back.
func (p *pdfWriter) tracked(pc piece) func() {
	if pc.st.track == 0 || pc.glyphs {
		return func() {}
	}
	d := p.d
	for {
		s, ok := d.(shifted)
		if !ok {
			break
		}
		d = s.Drawer
	}
	doc := canvas.DocOf(d)
	if doc == nil {
		return func() {}
	}
	doc.SetCharSpacing(pc.st.track)
	return func() { doc.SetCharSpacing(0) }
}

// lines breaks pieces into lines width wide: at spaces, a word longer
// than the line broken where it must.
func (p *pdfWriter) lines(ps []piece, width float64) [][]piece {
	return p.hangingLines(ps, width, width)
}

// fits is how far past a line's width text still fits it: the rounding
// of a width worked out from the text's own (a table's column's).
const fits = 1e-6

// hangingLines are lines of ps, the first width wide, the others rest:
// wrapped in logical order, each shown in visual order (visual).
func (p *pdfWriter) hangingLines(ps []piece, first, rest float64) [][]piece {
	return p.linesAt(ps, func(i int) float64 {
		if i == 0 {
			return first
		}
		return rest
	})
}

// linesAt are lines of ps, line i widthAt(i) wide.
//
//nolint:gocyclo,funlen // one walk filling the lines, piece by piece
func (p *pdfWriter) linesAt(ps []piece, widthAt func(i int) float64) [][]piece {
	ps = slices.Clone(ps)
	text := paraText(ps)
	var lv []canvas.Level
	if needsBidi(text) {
		lv = canvas.Levels(text, direction.LineRTL(string(text), false))
	}
	var lines [][]piece
	var line []piece
	w := 0.0
	width := widthAt(0)
	// a span's background box broken over lines closes on each with its
	// padding and rounded ends (CSS's box-decoration-break: clone, as a
	// word processor draws a character background line by line): the
	// line's end gets the box's end padding, the next line's start, if
	// the box goes on there, its start padding (carry)
	var carry *highlight
	end := func() {
		for len(line) > 0 && line[len(line)-1].space {
			line = line[:len(line)-1]
		}
		carry = nil
		if n := len(line); n > 0 && clonesEnd(line[n-1]) {
			last := line[n-1]
			line = append(line, piece{pad: true, padEnd: true, st: last.st, w: last.st.hl.pad[1], off: last.off + pieceSize(last)})
			carry = &last.st.hl
		}
		if lv != nil {
			line = p.visual(line, lv)
		}
		lines = append(lines, line)
		line, w = nil, 0
		width = widthAt(len(lines))
	}
	for i := 0; i < len(ps); {
		if carry != nil && !ps[i].space { // the box going on from the line before: its start padding
			if pc := ps[i]; !pc.brk && !pc.pad && pc.st.hl == *carry && carry.pad[3] > 0 {
				line = append(line, piece{pad: true, st: pc.st, w: carry.pad[3], off: pc.off})
				w += carry.pad[3]
			}
			carry = nil
		}
		if ps[i].brk {
			end()
			if last := lines[len(lines)-1]; len(last) > 0 {
				last[0].hardEnd = true
			}
			i++
			continue
		}
		if ps[i].tab {
			start := 0.0
			if p.tabStart != nil {
				start = p.tabStart(len(lines))
			}
			char := ""
			if ts := ps[i].st.tabs; ts != nil {
				for _, t := range ts.stops {
					if t.Pos > start+w && t.Align == "decimal" {
						char = t.Char
						break
					}
				}
			}
			seg, dec := tabSegment(ps, i, char)
			tw, leader, ok := tabWidth(ps[i].st.tabs, start+w, seg, dec, start+width)
			if !ok && len(line) > 0 {
				end()
				continue
			}
			ps[i].w, ps[i].leader = tw, leader
			line = append(line, ps[i])
			w += tw
			i++
			continue
		}
		if ps[i].space {
			if len(line) > 0 {
				line = append(line, ps[i])
				w += ps[i].w
			}
			i++
			continue
		}
		j, ww := i, 0.0 // the word: the pieces up to the next space or break
		for ; j < len(ps) && !ps[j].space && !ps[j].brk && !ps[j].tab; j++ {
			ww += ps[j].w
		}
		// a line ending in a box's text closes the box: its end padding
		// is kept room for
		if w+ww+cloneRoom(ps[j-1]) <= width+fits || len(line) == 0 && ww <= width+fits {
			line = append(line, ps[i:j]...)
			w += ww
			i = j
			continue
		}
		if len(line) > 0 {
			if head, tail, ok := p.hyphenated(ps[i:j], width+fits-w-cloneRoom(ps[i])); ok { // as much of the word as fits, hyphenated
				line = append(line, head...)
				end()
				ps = slices.Concat(ps[:i], tail, ps[j:])
				continue
			}
			end()
			continue
		}
		if head, tail, ok := p.hyphenated(ps[i:j], width+fits-cloneRoom(ps[i])); ok { // a word longer than the line, hyphenated
			line = append(line, head...)
			end()
			ps = slices.Concat(ps[:i], tail, ps[j:])
			continue
		}
		// a word longer than the line: as much of it as fits, broken
		// between clusters (a conjunct, a letter and its marks are one),
		// each part measured whole (shaped, its clusters' widths add up
		// to no more than it)
		for k := i; k < j; k++ {
			pc := ps[k]
			if pc.pic != nil {
				if w+pc.w > width+fits && len(line) > 0 {
					end()
				}
				line = append(line, pc)
				w += pc.w
				continue
			}
			off, at := pc.off, 0
			for _, cluster := range clusters(pc.text) {
				size := utf8.RuneCountInString(cluster)
				c := pc.cut(at, at+size)
				c.off = off
				off, at = off+size, at+size
				c.w = p.width(c)
				n := len(line)
				joins := n > 0 && line[n-1].face == c.face && line[n-1].st == c.st && line[n-1].note == c.note && !line[n-1].space
				if joins {
					merged := line[n-1].join(c)
					merged.w = p.width(merged)
					if w-line[n-1].w+merged.w <= width+fits {
						w += merged.w - line[n-1].w
						line[n-1] = merged
						continue
					}
				}
				if w+c.w+cloneRoom(c) > width+fits && len(line) > 0 {
					line[len(line)-1].broken = true
					end()
				}
				line = append(line, c)
				w += c.w
			}
		}
		i = j
	}
	if len(line) > 0 {
		end()
	}
	return lines
}

// clonesEnd reports whether a line ending in pc closes a background box
// there that its text goes on from: a box's text, not its own end.
func clonesEnd(pc piece) bool {
	return pc.st.hl.on && !pc.pad && pc.st.hl.pad[1] > 0 && !pc.brk && pc.box == nil && pc.anchored == nil
}

// cloneRoom is the room a line ending in pc keeps for its box's end
// padding (clonesEnd).
func cloneRoom(pc piece) float64 {
	if clonesEnd(pc) {
		return pc.st.hl.pad[1]
	}
	return 0
}

// pieceSize is how many characters of its paragraph a piece holds (a
// picture one, a padding none).
func pieceSize(pc piece) int {
	if pc.pic != nil {
		return 1
	}
	return utf8.RuneCountInString(pc.text)
}

// paraText is the text of a paragraph's pieces, each piece's offset in
// it set: a picture is one neutral character, a break a space.
func paraText(ps []piece) []rune {
	var text []rune
	for i := range ps {
		ps[i].off = len(text)
		switch {
		case ps[i].pic != nil, ps[i].box != nil, ps[i].anchored != nil:
			text = append(text, 0xFFFC)
		case ps[i].brk, ps[i].tab:
			text = append(text, ' ')
		default:
			text = append(text, []rune(ps[i].text)...)
		}
	}
	return text
}

// needsBidi tells whether a paragraph has to be ordered: it has letters
// read right to left, or direction controls.
func needsBidi(text []rune) bool {
	return slices.ContainsFunc(text, func(r rune) bool {
		return rtlLetter(r) || r == 0x200E || r == 0x200F || r == 0x061C ||
			r >= 0x202A && r <= 0x202E || r >= 0x2066 && r <= 0x2069
	})
}

// rtlPieces tells whether a paragraph's pieces read right to left: by its
// first letter (or direction mark).
func rtlPieces(ps []piece) bool {
	var b strings.Builder
	for _, pc := range ps {
		b.WriteString(pc.text)
	}
	return direction.LineRTL(b.String(), false)
}

// visual is a line of a paragraph (its pieces in logical order) in the
// order it is shown, left to right, by the paragraph's levels lv
// (canvas.VisualRuns): a piece split where its levels change, each part of
// a right-to-left run marked to print so (canvas.Shaper.CellRTL).
func (p *pdfWriter) visual(line []piece, lv []canvas.Level) []piece {
	if len(line) == 0 {
		return line
	}
	size := pieceSize
	from, last := line[0].off, line[len(line)-1]
	to := last.off + size(last)
	var out []piece
	for _, r := range canvas.VisualRuns(lv, from, to) {
		var parts []piece
		for _, pc := range line {
			n := size(pc)
			if pc.pad { // a box's padding goes with the character it is beside: its end's with the one before
				at := pc.off
				if pc.padEnd {
					at--
				}
				before := at < r.Start && (at >= from || r.Start != from) // (one before the line: the first run's)
				after := at >= r.End && (at < to || r.End != to)          // (one past it: the last run's)
				if before || after {
					continue
				}
				pc.rtl = r.RTL
				parts = append(parts, pc)
				continue
			}
			a, b := max(r.Start, pc.off), min(r.End, pc.off+n)
			if a >= b {
				continue
			}
			part := pc
			if pc.pic == nil && (a > pc.off || b < pc.off+n) {
				part = pc.cut(a-pc.off, b-pc.off)
				part.off = a
				part.w = p.width(part)
			}
			part.rtl = r.RTL && pc.pic == nil
			parts = append(parts, part)
		}
		if r.RTL {
			slices.Reverse(parts)
		}
		out = append(out, parts...)
	}
	return out
}

// justify stretches every line but the last, and any ending in a hard
// break, to its measure by widening its spaces evenly (handover 116: a
// dictionary's narrow columns). A line with no space, or one already
// full, is left. A space grows to at most maxSpaceStretch times its own
// width: a line that would need more (one long word after a few short
// ones) stretches that far and falls short rather than open into
// rivers.
func justify(lines [][]piece, room func(i int) float64) {
	for i, line := range lines {
		if i == len(lines)-1 {
			return
		}
		spaces, natural := 0, 0.0
		for _, pc := range line {
			if pc.space {
				spaces++
				natural += pc.w
			}
		}
		if spaces == 0 || natural <= 0 || line[0].hardEnd {
			continue
		}
		extra := room(i) - lineWidth(line)
		if extra <= 0 {
			continue
		}
		// every space grows in proportion to its width (a wider face's
		// space takes more), up to the cap
		grow := min(extra/natural, maxSpaceStretch-1)
		for j := range line {
			if line[j].space {
				line[j].w += line[j].w * grow
			}
		}
	}
}

// maxSpaceStretch is how many times its own width a justified space may
// grow to.
const maxSpaceStretch = 4.0

// lineWidth is a line's width.
func lineWidth(line []piece) float64 {
	w := 0.0
	for _, pc := range line {
		w += pc.w
	}
	return w
}

// clusters are text's clusters: a character with the marks and joiners
// on it, a Devanagari conjunct (canvas.JoinsBefore), where a word too long
// for its line may break.
func clusters(text string) []string {
	var out []string
	var prev rune
	for i, r := range text {
		if len(out) > 0 && lekhan.Joins(prev, r) {
			out[len(out)-1] += text[i : i+utf8.RuneLen(r)]
		} else {
			out = append(out, string(r))
		}
		prev = r
	}
	return out
}

// paragraph prints spans from left to right where the text has got to,
// wrapping, on as many pages as it takes.
func (p *pdfWriter) paragraph(spans []Span, base style, left, right float64, a align) {
	p.flow(spans, base, left, right, a, nil)
}

// flow lays spans out from left to right where the text has got to,
// wrapping, a line at a time (emit); first, if set, is told where the
// first line's top is, on its page.
func (p *pdfWriter) flow(spans []Span, base style, left, right float64, a align, first func(y float64)) {
	p.flowHanging(spans, base, left, right, 0, a, first)
}

// flowHanging is flow with the lines after the first indented by hang.
// A paragraph read right to left is set from the right: its indents
// (left of the text column's) on the right, its lines right-aligned.
func (p *pdfWriter) flowHanging(spans []Span, base style, left, right, hang float64, a align, first func(y float64)) {
	lh := base.lineHeight()
	ps, anchored, text := p.pullAnchored(p.pieces(spans, base), base)
	if text && p.textUnder(anchored, left, right, hang, rtlPieces(ps)) {
		anchored = nil
	}
	defer func(was func(int) float64) { p.tabStart = was }(p.tabStart)
	p.tabStart = func(i int) float64 { // a line's start from the paragraph's indent
		if i == 0 {
			return -hang
		}
		return 0
	}
	rtl := rtlPieces(ps)
	if rtl {
		left, right = p.left+p.right-right, p.left+p.right-left
	}
	defer func(was bool) { p.lineRTL = was }(p.lineRTL)
	var cap *dropCap
	whole := ps
	if !rtl {
		ps, cap = p.takeDropCap(ps, base, lh, right-left)
	}
	plan := p.widthPlan(lh)
	room := func(i int) float64 { // line i's width
		w := right - left + plan(i)
		if i > 0 {
			w -= hang
		}
		if cap != nil && i < cap.lines { // beside the initial
			w -= cap.w
		}
		return w
	}
	p.fitWritingLine(ps, room(0))
	lines := p.linesAt(ps, room)
	if cap != nil && len(lines) < cap.lines { // too short to stand beside it: set plain
		ps, cap = whole, nil
		lines = p.linesAt(ps, room)
	}
	if a == alignJustify {
		justify(lines, room)
	}
	tail := p.tailKeep
	p.tailKeep = 0
	withNote := p.margin
	p.margin = nil
	hs, lineRefs := make([]float64, len(lines)), make([][]*note, len(lines))
	for i, line := range lines {
		hs[i] = lineHeight(line, lh)
		if base.lh.set() {
			hs[i], _ = p.officeLineOf(line, base)
		}
		lineRefs[i] = refs(line)
	}
	orphans := max(base.orphans, 1)
	if cap != nil && p.collect == nil && !p.fixed && float64(cap.lines)*lh <= p.frameRoom()+0.01 {
		orphans = max(orphans, min(cap.lines, len(lines))) // the initial with the lines it spans
	}
	for i, line := range lines {
		// no fewer than its orphans at a page's foot, its widows at the
		// next one's top (with what it is kept with: tail)
		p.keepLines(i, hs, lineRefs, orphans, max(base.widows, 1), tail)
		wide := right + plan(i) // the line's right edge in the band it is planned in
		off := 0.0
		if cap != nil && i < cap.lines {
			off = cap.w
		}
		x := p.lineX(line, i, left+off, wide, hang, a, rtl)
		p.lineRTL = rtl // (set again: a note laid out by the line before sets its own)
		tall := lineHeight(line, lh)
		baseAt := 0.0
		if base.lh.set() {
			tall, baseAt = p.officeLineOf(line, base)
		}
		if i == 0 {
			p.reach = p.anchoredReach(anchored)
		}
		kind := TraceLine
		if p.captioning {
			kind = TraceCaption
		}
		broken := ""
		hyph := false
		if n := len(line); n > 0 {
			broken = line[n-1].text
			if !line[n-1].broken {
				broken = ""
			}
			hyph = line[n-1].hyphen
		}
		p.traceHere(Trace{Kind: kind, Line: i, Lines: len(lines), Widows: max(base.widows, 1), Orphans: max(base.orphans, 1),
			Past: max(lineWidth(line)-room(i), 0), Broken: broken, Hyphen: hyph})
		p.emit(tall, refs(line), func(y float64) {
			if i == 0 && first != nil {
				first(y)
			}
			if i == 0 && withNote != nil { // its margin note, on its first baseline
				b := y + tall - lh/2 + 0.3*base.size
				if baseAt > 0 {
					b = y + baseAt
				}
				p.marginNote(withNote, b)
			}
			if i == 0 {
				p.drawAnchored(anchored, left+hang, y)
			}
			if i == 0 && cap != nil { // its baseline the last spanned line's
				baseAtCap := lh/2 + 0.3*base.size
				if baseAt > 0 {
					baseAtCap = baseAt
				}
				was := p.baseline
				p.baseline = y + float64(cap.lines-1)*lh + baseAtCap
				p.draw(cap.pc, left, y, lh)
				p.baseline = was
			}
			if baseAt > 0 {
				was := p.baseline
				p.baseline = y + baseAt
				p.drawLine(line, x, y, tall)
				p.baseline = was
				return
			}
			p.drawLine(line, x, y+tall-lh, lh)
		})
	}
}

// WritingLine reports whether a paragraph's text is a writing line: only
// underscores, three or more (spaces around them aside), the line a form
// leaves to write on. It is text, not a rule: as long as its underscores
// (or the measure), aligned as its paragraph is (docs/DESIGN.md §3.2).
func WritingLine(text string) bool {
	t := strings.TrimSpace(text)
	return len(t) >= 3 && strings.Trim(t, "_") == ""
}

// fitWritingLine sets a writing line (WritingLine) longer than the line's
// width w in one line exactly w wide: its underscores drawn closer
// together (a negative letter spacing), every one kept, instead of broken
// over two lines.
func (p *pdfWriter) fitWritingLine(ps []piece, w float64) {
	n, natural, size := 0, 0.0, 0.0
	for _, pc := range ps {
		switch {
		case pc.space:
		case pc.brk || pc.tab || pc.pic != nil || pc.box != nil || pc.note != nil || pc.anchored != nil ||
			pc.text == "" || strings.Trim(pc.text, "_") != "":
			return
		default:
			n += utf8.RuneCountInString(pc.text)
			natural += pc.w
			size = max(size, pc.st.size)
		}
	}
	if n < 3 || natural <= w {
		return
	}
	if l := p.doc.Layout; l != nil && l.Fitted != nil && p.cur != nil && !p.measuring {
		l.Fitted(p.cur, n, natural, w, size)
	}
	// the last underscore's spacing is past its ink: n-1 gaps take it all
	squeeze := (w - natural) / float64(n-1) * (1 - 1e-9)
	last := -1
	for i := range ps {
		if ps[i].space {
			continue
		}
		ps[i].st.track += squeeze
		ps[i].w = p.width(ps[i])
		last = i
	}
	ps[last].w -= squeeze // (its width to its ink's end: aligned right, it ends at the margin)
}

// pullAnchored takes the pictures anchored to the paragraph out of its
// pieces, drawn from its corner; text reports whether it has text
// besides them. A paragraph with nothing else is an empty line.
func (p *pdfWriter) pullAnchored(ps []piece, base style) (rest []piece, anchored []*Image, text bool) {
	ps = slices.DeleteFunc(ps, func(pc piece) bool {
		if pc.anchored != nil {
			anchored = append(anchored, pc.anchored)
		}
		return pc.anchored != nil
	})
	if len(anchored) > 0 && len(ps) == 0 {
		return p.pieces([]Span{{Text: "\u00a0"}}, base), anchored, false
	}
	return ps, anchored, len(anchored) > 0
}

// textUnder puts a paragraph's text under the pictures anchored to it
// that it does not run over, drawing them in the room it leaves; false
// when there is none to leave.
func (p *pdfWriter) textUnder(anchored []*Image, left, right, hang float64, rtl bool) bool {
	var under []*Image
	for _, img := range anchored {
		if !img.Through {
			under = append(under, img)
		}
	}
	r := p.anchoredReach(under)
	if r <= 0 {
		return false
	}
	at := left + hang
	if rtl {
		at = p.left + p.right - right + hang
	}
	p.emit(r, nil, func(y float64) { p.drawAnchored(anchored, at, y) })
	return true
}

// lineX is where line i of a paragraph starts: after its indents (the
// lines after the first by hang), set to its alignment in the band
// from left to wide.
func (p *pdfWriter) lineX(line []piece, i int, left, wide, hang float64, a align, rtl bool) float64 {
	x := left
	if i > 0 && !rtl {
		x += hang
	}
	switch {
	case a == alignCenter:
		x += p.centred(line, wide-left)
	case a == alignRight && !rtl:
		x = wide - lineWidth(line)
	case rtl:
		x = wide - lineWidth(line)
		if i > 0 {
			x -= hang
		}
	}
	return x
}

// anchoredReach is how far under a paragraph's top its anchored
// pictures reach.
func (p *pdfWriter) anchoredReach(imgs []*Image) float64 {
	r := 0.0
	for _, img := range imgs {
		if pc := p.pic(img); pc.err == nil {
			_, h := anchoredSize(img, pc)
			r = max(r, img.Y+h)
		}
	}
	return r
}

// anchoredSize is an anchored picture's size: as given, the other side
// by its proportions, else its own at 96 dpi.
func anchoredSize(img *Image, pc *pic) (w, h float64) {
	w, h = img.W, img.H
	switch {
	case w > 0 && h == 0:
		h = w * float64(pc.h) / float64(pc.w)
	case h > 0 && w == 0:
		w = h * float64(pc.w) / float64(pc.h)
	case w == 0:
		w, h = float64(pc.w)*0.75, float64(pc.h)*0.75
	}
	return w, h
}

// drawAnchored draws pictures anchored to a paragraph from its corner
// (left, top).
func (p *pdfWriter) drawAnchored(imgs []*Image, left, top float64) {
	for _, img := range imgs {
		pc := p.pic(img)
		if pc.err != nil {
			continue
		}
		w, h := anchoredSize(img, pc)
		fig := p.tag.OpenStruct("Figure")
		if fig != nil {
			fig.Alt = cmp.Or(pc.alt, "Picture")
		}
		p.drawFitted(img, pc, left+img.X, top+img.Y, w, h, 0)
		p.tag.CloseStruct()
	}
}

// officeLineOf is an office line's height and where its baseline is
// under its top: by the tallest letters and pictures on it (the
// paragraph's font on an empty line).
func (p *pdfWriter) officeLineOf(line []piece, base style) (h, baseAt float64) {
	asc, desc := 0.0, 0.0
	for _, pc := range line {
		switch {
		case pc.pic != nil:
			asc = max(asc, pc.ph)
		case pc.box != nil:
			asc, desc = max(asc, pc.up), max(desc, pc.down)
		case pc.brk, pc.space, pc.anchored != nil:
		default:
			a, d := p.metrics(pc.face, pc.st)
			asc, desc = max(asc, a*pc.st.size+pc.st.rise), max(desc, d*pc.st.size-pc.st.rise)
		}
	}
	if asc == 0 && desc == 0 {
		asc, desc = base.asc*base.size, base.desc*base.size
	}
	return base.officeLine(asc, desc)
}

// drawLine draws a line's pieces from x on the line at y, lh high, and
// links them: a link's text where it is on the line, a note's number to
// the note (the note's number back to its first reference).
func (p *pdfWriter) drawLine(line []piece, x, y, lh float64) {
	p.highlights(line, x, y, lh)
	if p.tag.Tagged() && slices.ContainsFunc(line, func(pc piece) bool { return pc.rtl }) {
		p.drawLogical(line, x, y, lh)
		return
	}
	for i := 0; i < len(line); {
		pc := line[i]
		if pc.note != nil {
			closeLink := p.open("Link")
			p.draw(pc, x, y, lh)
			p.d.Link(x, y-pc.st.rise, pc.w, lh, pc.note.dest)
			closeLink()
			if !pc.note.backSet {
				pc.note.backSet = true
				p.d.SetLink(pc.note.back, y, -1)
			}
			x += pc.w
			i++
			continue
		}
		at, w, j := x, 0.0, i
		closeLink := func() {}
		if p.linkable(pc.st.href) {
			closeLink = p.open("Link")
		}
		for ; j < len(line) && line[j].note == nil && line[j].st.href == pc.st.href; j++ {
			p.draw(line[j], x, y, lh)
			x += line[j].w
			w += line[j].w
		}
		p.link(pc.st.href, at, y, w, lh)
		closeLink()
		i = j
	}
}

// highlights paints the background boxes of a line's spans (pills)
// under their text: one box a run of pieces in one box, from its
// padding's left to its right, as tall as the run's letters and its
// padding over and under them.
func (p *pdfWriter) highlights(line []piece, x, y, lh float64) {
	for i := 0; i < len(line); {
		hl := line[i].st.hl
		if !hl.on {
			x += line[i].w
			i++
			continue
		}
		at, size, w := x, 0.0, 0.0
		for ; i < len(line) && line[i].st.hl == hl; i++ {
			size = max(size, line[i].st.size)
			w += line[i].w
		}
		x += w
		base := y + lh/2 + 0.3*size // as draw puts the text's baseline
		if p.baseline > 0 {
			base = p.baseline
		}
		top, foot := base-0.78*size-hl.pad[0], base+0.24*size+hl.pad[2]
		p.d.SetFillInk(hl.color)
		if r := min(hl.radius, (foot-top)/2, w/2); r > 0 {
			p.d.RoundRect(at, top, w, foot-top, r, "F")
		} else {
			p.d.Rect(at, top, w, foot-top, "F")
		}
	}
}

// drawLogical draws a line that reads right to left where it is, as
// drawLine, but in the order it is read (its pieces' in their paragraph),
// so that a screen reader reads it so: each piece on its own, a link
// over each linked one.
func (p *pdfWriter) drawLogical(line []piece, x, y, lh float64) {
	xs := make([]float64, len(line))
	for i, pc := range line {
		xs[i] = x
		x += pc.w
	}
	order := make([]int, len(line))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return line[a].off - line[b].off })
	for _, i := range order {
		pc := line[i]
		switch {
		case pc.note != nil:
			closeLink := p.open("Link")
			p.draw(pc, xs[i], y, lh)
			p.d.Link(xs[i], y-pc.st.rise, pc.w, lh, pc.note.dest)
			closeLink()
			if !pc.note.backSet {
				pc.note.backSet = true
				p.d.SetLink(pc.note.back, y, -1)
			}
		case p.linkable(pc.st.href) && !pc.space:
			closeLink := p.open("Link")
			p.draw(pc, xs[i], y, lh)
			p.link(pc.st.href, xs[i], y, pc.w, lh)
			closeLink()
		default:
			p.draw(pc, xs[i], y, lh)
		}
	}
}

// link links a rectangle to href: a heading's anchor (#…) in the
// document, or a web or mail address (http, https, mailto); nothing for an
// anchor no heading has, nor for any other scheme (javascript:, file:, …),
// which a PDF reader might act on.
func (p *pdfWriter) link(href string, x, y, w, h float64) {
	switch {
	case href == "" || w <= 0:
	case strings.HasPrefix(href, "#"):
		if id, ok := p.anchors[href[1:]]; ok {
			p.d.Link(x, y, w, h, id)
		}
	case safeAddress(href):
		p.d.LinkString(x, y, w, h, href)
	}
}

// linkable reports whether link makes a link of href.
func (p *pdfWriter) linkable(href string) bool {
	if strings.HasPrefix(href, "#") {
		_, ok := p.anchors[href[1:]]
		return ok
	}
	return href != "" && safeAddress(href)
}

// standIn tags a piece of a picture's stand-in: its first as a Figure,
// the picture described (and where it is, on the web), the rest as
// artifacts; the func ends it.
func (p *pdfWriter) standIn(pc piece) func() {
	switch {
	case pc.figureRest:
		was, art := p.tag.SetStruct(nil), p.tag.Artifacts(true)
		return func() { p.tag.Artifacts(art); p.tag.SetStruct(was) }
	case pc.figure != "":
		if fig := p.tag.OpenStruct("Figure"); fig != nil {
			fig.Alt = pc.figure
			if safeAddress(pc.source) {
				fig.Source = pc.source
			}
			return p.tag.CloseStruct
		}
	}
	return func() {}
}

// readAs marks a piece's text as what is read where what is shown is
// not the text as written (right to left, shaped), or with a soft
// hyphen after it where it ends a line inside its word, read as one with
// what the next line starts with; the func ends it.
func (p *pdfWriter) readAs(pc piece) func() {
	if pc.rtl || complexText(pc.text) {
		if span := p.tag.OpenStruct("Span"); span != nil {
			span.ActualText = asWritten(pc.text)
			return p.tag.CloseStruct
		}
	} else if raw, ok := rawWriter(p.d); ok && (pc.broken || pc.hyphen) && p.tag != nil {
		raw.RawWriteStr("/Span <</ActualText " + pdfw.TextString(hyphenless(pc)+"\u00ad") + ">> BDC")
		return func() { raw.RawWriteStr("EMC") }
	} else if raw, ok := rawWriter(p.d); ok && pc.actual != "" {
		// small caps: read as written, not as the capitals shown
		raw.RawWriteStr("/Span <</ActualText " + pdfw.TextString(pc.actual) + ">> BDC")
		return func() { raw.RawWriteStr("EMC") }
	}
	return func() {}
}

// rawWriter is what writes d's content as it is, under its shifts.
func rawWriter(d canvas.Drawer) (interface{ RawWriteStr(string) }, bool) {
	for {
		switch x := d.(type) {
		case shifted:
			d = x.Drawer
		case interface{ RawWriteStr(string) }:
			return x, true
		default:
			return nil, false
		}
	}
}

// safeAddress reports whether href is a web or mail address.
func safeAddress(href string) bool {
	u, err := url.Parse(strings.TrimSpace(href))
	if err != nil {
		return false
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
		return u.Host != ""
	case "mailto":
		return u.Opaque != "" || u.Path != ""
	}
	return false
}

// draw prints a piece at x on the line at y, lh high.
func (p *pdfWriter) draw(pc piece, x, y, lh float64) {
	d := p.d
	if p.baseline > 0 { // an office line's baseline: the cell that puts the text's there
		y = p.baseline - lh/2 - 0.3*pc.st.size
	}
	if pc.pic != nil { // on the line's baseline, a little below
		if fig := p.tag.OpenStruct("Figure"); fig != nil {
			fig.Alt = cmp.Or(pc.pic.alt, "Picture")
			defer p.tag.CloseStruct()
		}
		base := y + lh/2 + 0.3*pc.st.size
		if p.baseline > 0 {
			p.drawFitted(pc.img, pc.pic, x, p.baseline-pc.ph, pc.w, pc.ph, 0)
			return
		}
		p.drawFitted(pc.img, pc.pic, x, base+0.15*pc.st.size-pc.ph, pc.w, pc.ph, 0)
		return
	}
	if pc.tab {
		p.drawLeader(pc, x, y, lh)
		return
	}
	if pc.box != nil { // its foot on the baseline, or its top Y over it
		base := y + lh/2 + 0.3*pc.st.size
		if p.baseline > 0 {
			base = p.baseline
		}
		p.drawFloat(pc.box, x, base-pc.up, pc.w, pc.ph)
		return
	}
	if pc.anchored != nil || pc.pad {
		return // drawn with its paragraph's first line (flowHanging); a padding is room
	}
	defer p.standIn(pc)()
	defer p.readAs(pc)()
	defer p.tracked(pc)()
	p.setFont(pc.face, pc.st)
	p.faceUsed(pc.face, pc.st.fontStyle())
	d.SetTextInk(pc.st.color)
	d.SetXY(x, y-pc.st.rise)
	// shaped, its text read back as written; right to left turned around
	switch sh := p.shaper(pc.face, pc.st); {
	case pc.glyphs:
		sh.CellArabic(d, pc.face, pc.st.fontStyle(), pc.st.size, pc.w, lh, pc.text, "L")
	case pc.rtl:
		sh.CellRTLMarks(d, pc.face, pc.st.fontStyle(), pc.st.size, pc.w, lh, pc.text, pc.marks, "L")
	default:
		sh.Cell(d, pc.face, pc.st.fontStyle(), pc.st.size, pc.w, lh, pc.text, "L")
	}
	base := y + lh/2 + 0.3*pc.st.size // gofpdf's baseline in a cell
	if pc.st.href != "" && !pc.st.plainLink || pc.st.strike || pc.st.underline {
		d.SetFillInk(pc.st.color)
		if pc.st.href != "" && !pc.st.plainLink || pc.st.underline {
			d.Rect(x, base+pc.st.size*0.12, pc.w, pc.st.size*0.06, "F")
		}
		if pc.st.strike {
			d.Rect(x, base-pc.st.size*0.3, pc.w, pc.st.size*0.06, "F")
		}
	}
	d.SetTextColor(0, 0, 0)
}

// drawLeader fills a tab with its leader, the characters set flush
// with its stop.
func (p *pdfWriter) drawLeader(pc piece, x, y, lh float64) {
	if pc.leader == "" || pc.w <= 0 {
		return
	}
	lp := piece{text: pc.leader, face: p.face([]rune(pc.leader)[0], pc.st), st: pc.st}
	lw := p.width(lp)
	if lw <= 0 {
		return
	}
	n := int(pc.w / lw)
	if n < 1 {
		return
	}
	lp.text = strings.Repeat(pc.leader, n)
	lp.w = lw * float64(n)
	p.draw(lp, x+pc.w-lp.w, y, lh)
}

// asWritten is text with Arabic's presentation forms (the shapes the
// PDF's font prints) as the letters they are.
func asWritten(text string) string {
	var b strings.Builder
	for _, r := range text {
		if r >= 0xFB50 && r <= 0xFDFF || r >= 0xFE70 && r <= 0xFEFF {
			b.WriteString(norm.NFKC.String(string(r)))
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// complexText tells whether text is shown other than as its characters
// one by one: it has marks set on letters, or letters that combine
// (Indic scripts).
func complexText(text string) bool {
	for _, r := range text {
		if unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Mc, r) || r >= 0x0900 && r <= 0x0DFF {
			return true
		}
	}
	return false
}

// blocks prints blocks indent points in; quoted text is in italic.
func (p *pdfWriter) blocks(bs []*Block, indent float64, quoted bool) {
	p.eachBlock(bs, func(i int, b *Block) { p.block(b, indent, quoted, i == 0) })
}

//nolint:gocyclo,funlen // one case a kind of block
func (p *pdfWriter) block(b *Block, indent float64, quoted, first bool) {
	body := style{size: textSize, italic: quoted}
	look := b.Look
	p.breakBefore(look)
	p.pullBreak(b)
	if p.absorbBreak && p.collect == nil && !p.fixed && !p.measuring && len(p.afterStack) <= p.absorbAt &&
		!look.breaks() && !keptWithNext(b) {
		p.absorbBreak = false // the kept row ended without the break it was for:
		// a block that neither breaks nor keeps with the next one (a
		// chapter's text after its heading) ends the chain, and the
		// next chapter's break is its own again
	}
	defer func() {
		if p.collect == nil && !p.fixed && !p.measuring && look.breaks() && keptWithNext(b) {
			p.absorbBreak, p.absorbAt = true, len(p.afterStack)
		}
	}()
	if p.collect == nil && !p.fixed && !p.measuring {
		p.furniture() // the page's background and floats, before its first block measures itself against them
	}
	p.lang = b.Lang
	if b.Tell && p.collect == nil && !p.fixed {
		p.begun = b
	}
	defer func(was *Block) { p.cur = was }(p.cur)
	p.cur = b
	if b.Mark != "" && !p.fixed && !p.measuring {
		p.topMark = b.Mark
	}
	if b.Mark != "" && p.collect == nil && !p.fixed {
		p.markStart(b.Mark)
		defer p.markStart("") // a block without lines (a picture) starts where it was
	}
	if len(b.Boxes) > 0 {
		defer func(was []string) { p.boxes = was }(p.boxes)
		p.boxes = append(slices.Clip(p.boxes), b.Boxes...)
	}
	if b.Float != nil {
		if !p.measuring { // (a float measures as nothing)
			p.blockFloat(b.Float)
		}
		return
	}
	left := p.left + indent // (after the break: it may move it)
	defer func(was float64) { p.origin = was }(p.origin)
	p.origin = p.left
	// moved is left and the origin again after keepAhead: keeping a
	// block with what follows may go on to the next column or page,
	// and a left from the frame before with the right of the frame
	// after is a width of less than nothing (a heading at a right
	// column's foot, kept with its text, measured against the next
	// page's left column: every letter past its column, broken).
	moved := func() { left, p.origin = p.left+indent, p.left }
	defer p.gapAfter(look)
	switch b.Kind {
	case Para:
		p.gapTop(look, textSize*0.6, first)
		bx := boxOf(look)
		if img := b.Picture(); img != nil {
			if img.Mat == nil {
				img.Mat = bx // its paragraph's box is its mat, tight round it
			}
			p.keepAhead(b, indent, quoted) // keep-with-next: its caption paragraph with it
			moved()
			l, r, _ := indents(look, left, p.right)
			p.picture(img, b.Spans, l, r)
			return
		}
		defer p.open(cmp.Or(b.Tag, "P"))()
		st := p.looked(body, look)
		p.keepAhead(b, indent, quoted)
		moved()
		l, r, firstLine := indents(look, left, p.right)
		defer func() { p.tailKeep = 0 }()
		p.noteWith(b)
		if bx != nil {
			run, l, r := p.openBox(bx, l, r, st.lineHeight()*float64(min(st.orphans, 2)))
			p.flowHanging(b.Spans, st, l+bx.inset(3)+firstLine, r-bx.inset(1), -firstLine, alignOf(look), nil)
			p.closeBox(run)
			return
		}
		p.flowHanging(b.Spans, st, l+firstLine, r, -firstLine, alignOf(look), nil)
	case Heading:
		lv := min(max(b.Level, 1), 6)
		st := p.looked(style{size: headingSizes[lv], bold: true, italic: quoted || lv == 6}, look)
		p.gapTop(look, st.size*0.9, first)
		defer p.open("H" + strconv.Itoa(lv))()
		p.keepAhead(b, indent, quoted) // (by default with what follows on its page)
		moved()
		defer func() { p.tailKeep = 0 }()
		l, r, firstLine := indents(look, left, p.right)
		p.noteWith(b)
		var run *boxRun
		if bx := boxOf(look); bx != nil {
			run, l, r = p.openBox(bx, l, r, st.lineHeight())
			l, r = l+bx.inset(3), r-bx.inset(1)
		}
		p.flowHanging(b.Spans, st, l+firstLine, r, -firstLine, alignOf(look),
			p.headingPlace(b, indent == 0 && !quoted && p.collect == nil && !p.fixed))
		if run != nil {
			p.closeBox(run)
		}
		if look == nil || look.SpaceAfter == nil {
			p.gap(st.size * 0.2)
		}
	case Group:
		defer p.open(cmp.Or(b.Tag, "Div"))()
		if bx := boxOf(look); bx != nil {
			p.boxGroup(b, bx, left, quoted, first)
			return
		}
		p.keepAhead(b, indent, quoted)
		p.tailKeep = 0 // (a group's own lines are its children's)
		p.eachBlock(b.Children, func(i int, c *Block) { p.block(c, indent, quoted, first && i == 0) })
	case Quote:
		p.gapTop(look, textSize*0.6, first)
		defer p.open("BlockQuote")()
		p.blocks(b.Children, indent+indentStp, true)
	case List:
		p.gapTop(look, textSize*0.6, first)
		n := b.Start
		if n == 0 {
			n = 1
		}
		defer p.open("L")()
		for i, it := range b.Children {
			num := strconv.Itoa(n + i)
			if i > 0 {
				p.gap(textSize * 0.25)
			}
			p.keep(textSize * leading)
			closeItem := p.open("LI")
			lbl := p.tag.OpenStruct("Lbl") // the mark's, drawn with the item's first line
			p.tag.CloseStruct()
			closeBody := p.open("LBody")
			// the mark with the item's first line, wherever it lands: on its
			// right when it reads right to left (".1")
			mst := body
			if len(it.Children) > 0 && it.Children[0].Kind == Para {
				mst = p.looked(body, it.Children[0].Look)
			}
			p.decor = append(p.decor, func(y float64, rtl bool) {
				mark := "•"
				switch {
				case i < len(b.Marks) && rtl:
					mark = mirrorMark(b.Marks[i])
				case i < len(b.Marks):
					mark = b.Marks[i]
				case b.Ordered && rtl:
					mark = "." + num
				case b.Ordered:
					mark = num + "."
				}
				p.setFont(faceText, mst)
				mw := p.d.GetStringWidth(mark)
				x := p.origin + indent + indentStp - 6 - mw
				if rtl {
					x = p.right - (left - p.left) - indentStp + 6
				}
				was := p.tag.SetStruct(lbl)
				p.draw(piece{text: mark, face: faceText, st: mst, w: mw}, x, y, mst.lineHeight())
				p.tag.SetStruct(was)
			})
			if len(it.Children) == 0 {
				p.emit(textSize*leading, nil, func(float64) {})
			}
			p.blocks(it.Children, indent+indentStp, quoted)
			closeBody()
			closeItem()
		}
	case Code:
		p.gapTop(look, textSize*0.6, first)
		st := style{size: codeSize, mono: true}
		if look != nil && look.Size > 0 {
			st.size = look.Size
		}
		lh := st.size * leading
		defer p.open("Code")()
		for _, l := range strings.Split(strings.TrimRight(b.Text, "\n"), "\n") {
			l = strings.ReplaceAll(l, "\t", "    ")
			ps := p.runs(l, st)
			for k := range ps {
				ps[k].w = p.width(ps[k])
			}
			lines := p.lines(ps, p.right-left-8)
			if len(lines) == 0 {
				lines = [][]piece{nil}
			}
			for _, line := range lines {
				p.emit(lh, nil, func(y float64) {
					p.d.SetFillColor(242, 242, 242)
					p.d.Rect(left, y, p.right-left, lh, "F")
					p.drawLine(line, left+4, y, lh)
				})
			}
		}
	case Rule:
		p.gap(gapBefore(look, textSize*0.6))
		was := p.tag.SetStruct(nil) // a rule is not read
		defer p.tag.SetStruct(was)
		p.emit(textSize*leading, nil, func(y float64) {
			w := (p.right - left) / 3
			p.d.SetFillColor(140, 140, 140)
			p.d.Rect(left+(p.right-left-w)/2, y+textSize*leading/2, w, 0.75, "F")
		})
	case Table:
		p.gapTop(look, textSize*0.6, first)
		defer p.open("Table")()
		p.keepAhead(b, indent, quoted)
		moved()
		p.table(b, left)
	case CellTable:
		p.gapTop(look, 0, first)
		defer p.open("Table")()
		p.keepAhead(b, indent, quoted)
		moved()
		p.grid(b, left)
	}
}

// open opens an element of the PDF's structure (what a screen reader
// reads), and is what closes it.
func (p *pdfWriter) open(typ string) func() {
	e := p.tag.OpenStruct(typ)
	if e != nil && p.lang != "" && p.lang != p.doc.Lang {
		e.Lang = p.lang
	}
	p.lang = "" // the block's own element only
	return p.tag.CloseStruct
}

// picture prints a picture on a line of its own, between left and
// right: as wide as that at most and never larger than it is (at 96
// dpi), on one page, its caption under it. A mat (img.Mat, its
// paragraph's box) is drawn tight round its slot and caption: the
// padding is the mat's width, the fill shows in a contain letterbox,
// the picture is clipped to the mat's rounded corners. Its slot is
// the width and height given (a fit with only a height given takes
// the column's width); fit cover crops to the slot, contain
// letterboxes in it, neither stretches. One that cannot be read is a
// grey box with its alt text and where it is (a link, for one on the
// web).
func (p *pdfWriter) picture(img *Image, spans []Span, left, right float64) {
	width := right - left
	caption := img.Title
	capSt := style{size: noteSize, italic: true, color: canvas.RGBInk(90, 90, 90)}
	href := ""
	for _, s := range spans {
		if s.Image == img {
			href = s.Link
		}
	}
	if img.Make != nil { // drawn for its room: the column's width, its height under the caption
		left, width = p.made(img, caption, capSt, left, width)
		right = left + width
	}
	mat := img.Mat
	var in [4]float64 // the mat's insets: top, right, bottom, left
	if mat != nil {
		for i := range in {
			in[i] = mat.inset(i)
		}
	}
	avail := max(width-in[1]-in[3], 1) // the slot's most width
	pc := p.pic(img)
	if pc.err != nil { // its alt text and where it is, a figure described
		lh := noteSize * leading
		label := cmp.Or(strings.TrimSpace(img.Alt), "Picture")
		if fig := p.tag.OpenStruct("Figure"); fig != nil {
			// its description, and where it is: a reader names the
			// picture again
			fig.Alt = label
			if safeAddress(img.Src) {
				fig.Source = img.Src
			}
			defer p.tag.CloseStruct()
		}
		where := img.Src
		if strings.HasPrefix(strings.ToLower(where), "data:") {
			where = "an embedded picture"
		}
		if len(where) > 120 {
			where = where[:117] + "…"
		}
		st := style{size: noteSize, color: canvas.RGBInk(110, 110, 110)}
		lines := p.lines(p.pieces([]Span{{Text: label, Italic: true}}, st), avail-16)
		srcSt := st
		if images.IsRemote(img.Src) && safeAddress(img.Src) {
			srcSt.href, srcSt.color = img.Src, canvas.RGBInk(26, 13, 171)
		}
		lines = append(lines, p.lines(p.pieces([]Span{{Text: where + " (" + images.Why(pc.err) + ")"}}, srcSt), avail-16)...)
		h := float64(len(lines))*lh + 12
		totalW, totalH := avail+in[1]+in[3], h+in[0]+in[2]
		x := left + (width-totalW)/2
		p.emit(totalH, nil, func(y float64) {
			paintMat(p, mat, x, y, totalW, totalH)
			p.d.SetDrawColor(190, 190, 190)
			p.d.SetLineWidth(0.5)
			p.d.Rect(x+in[3], y+in[0]+1, avail, h-2, "D")
			ly := y + in[0] + 6
			for _, l := range lines {
				p.drawLine(l, x+in[3]+8, ly, lh)
				ly += lh
			}
			borderMat(p, mat, x, y, totalW, totalH)
		})
		return
	}
	w := math.Min(avail, float64(pc.w)*0.75)
	shrunk := ""
	if img.W > 0 {
		w = math.Min(avail, img.W)
		if img.W > avail+0.5 {
			shrunk = fmt.Sprintf("asked %.0fpt wide, its column is %.0fpt: set %.0f%% of its size", img.W, avail, avail/img.W*100)
		}
	}
	h := w * float64(pc.h) / float64(pc.w)
	switch {
	case img.H > 0 && img.W > 0:
		h = img.H * w / img.W
	case img.H > 0 && img.Fit != "": // a slot's height alone: its width is the column's
		w, h = avail, img.H
	}
	capW := width
	if mat != nil {
		capW = w // the caption stands in the mat, under the picture
	}
	capLines := [][]piece(nil)
	if caption != "" {
		capLines = p.lines(p.pieces([]Span{{Text: caption}}, capSt), capW)
	}
	capH := float64(len(capLines)) * noteSize * leading
	capGap := 0.0      // the room over a caption: none when there is none, so a
	if caption != "" { // picture exactly a page tall fits its page exactly
		capGap = 4
	}
	if most := p.limit() - p.top - capH - capGap - in[0] - in[2]; h > most && most > 0 { // a page's height at most
		if most/h < 0.995 { // a shrink under half a percent is exact fit, not news
			shrunk = fmt.Sprintf("%.0fpt tall, the page holds %.0fpt: set %.0f%% of its size", h, most, most/h*100)
		}
		w, h = w*most/h, most
		if mat != nil && caption != "" {
			capLines = p.lines(p.pieces([]Span{{Text: caption}}, capSt), w)
			capH = float64(len(capLines)) * noteSize * leading
		}
	}
	totalW := w + in[1] + in[3]
	totalH := in[0] + h + in[2]
	if caption != "" && mat != nil {
		totalH += 4 + capH
	}
	if mat != nil {
		p.room(totalH)
	} else {
		p.room(h + capH + capGap)
	}
	x := left + (width-totalW)/2 // the mat's left; the slot's is in[3] in
	fig := p.tag.OpenStruct("Figure")
	defer p.tag.CloseStruct()
	if fig != nil {
		fig.Alt = cmp.Or(pc.alt, caption, "Picture")
	}
	p.traceHere(Trace{Kind: TracePicture, Note: img.Alt})
	inner := 0.0
	if mat != nil {
		inner = max(mat.Radius-min(in[0], in[1], in[2], in[3]), 0)
	}
	p.emit(totalH, nil, func(y float64) {
		paintMat(p, mat, x, y, totalW, totalH)
		p.drawFitted(img, pc, x+in[3], y+in[0], w, h, inner)
		p.link(href, x+in[3], y+in[0], w, h)
		if shrunk != "" {
			p.tell(TraceShrunk, shrunk, x+in[3], y+in[0], w, h)
		}
		borderMat(p, mat, x, y, totalW, totalH)
		if mat != nil && caption != "" {
			closeCaption := p.open("Caption")
			ly := y + in[0] + h + 4
			for _, l := range capLines {
				p.drawLine(l, x+in[3]+(w-lineWidth(l))/2, ly, noteSize*leading)
				ly += noteSize * leading
			}
			closeCaption()
		}
	})
	if caption != "" && mat == nil {
		p.gap(4)
		defer p.open("Caption")()
		p.captioning = true
		p.flow([]Span{{Text: caption}}, capSt, left, right, alignCenter, nil)
		p.captioning = false
	}
}

// paintMat fills a picture's mat (nil: nothing) under its picture.
func paintMat(p *pdfWriter, mat *Box, x, y, w, h float64) {
	if mat != nil && mat.Fill != nil {
		p.d.SetFillInk(*mat.Fill)
		canvas.RoundedRect(p.d, x, y, w, h, mat.Radius, "F")
	}
}

// borderMat draws a picture's mat's border and badge over its picture.
func borderMat(p *pdfWriter, mat *Box, x, y, w, h float64) {
	if mat == nil {
		return
	}
	run := &boxRun{box: mat, w: w}
	if mat.even() {
		l := mat.Lines[0]
		p.d.SetDrawInk(l.Color)
		p.d.SetLineWidth(l.W)
		canvas.RoundedRect(p.d, x+l.W/2, y+l.W/2, w-l.W, h-l.W, max(mat.Radius-l.W/2, 0), "D")
	} else {
		run.bars(p.d, x, y, w, h, false, false)
	}
	if mat.Badge != nil {
		run.badge(p, p.d, x, y, h)
	}
}

// made has a picture drawn for its room (Image.Make) give its drawing,
// offering it the room where it stands and what the layout can give
// instead: in the text's flow, below the top of its column, the next
// column or page (it moves there, caption and all, when it asks); in a
// frame that may grow (growFloat), room up to its page's edge (the
// frame grows by what it asks, laid out again). The left edge and
// width it is then laid out in.
func (p *pdfWriter) made(img *Image, caption string, capSt style, left, width float64) (float64, float64) {
	capH := func(width float64) float64 {
		if caption == "" {
			return 0
		}
		return float64(len(p.lines(p.pieces([]Span{{Text: caption}}, capSt), width))) * noteSize * leading
	}
	ch := capH(width)
	if caption != "" {
		ch += 4 // the room over the caption (none without one: picture)
	}
	room := Room{W: width, H: max(0, p.limit()-p.top-ch), Page: p.textPage()} // (what a picture is shrunk to below)
	switch {
	case p.roomH > 0: // in a frame of a fixed height
		room.H = max(0, p.roomH-ch)
		if p.roomGrow[0] > 0.5 || p.roomGrow[1] > 0.5 {
			room.GrowW, room.GrowH = room.W+p.roomGrow[0], room.H+p.roomGrow[1]
		}
		room.GrownW, room.GrownH = p.roomFrom[0], p.roomFrom[1]
	case p.collect == nil && !p.fixed && !p.measuring && !p.atTop:
		if here := max(0, p.limit()-p.y-ch); here < room.H-0.01 {
			room.H, room.Fresh = here, room.H
		}
	}
	m := img.Make(p.svgFonts(), room)
	switch {
	case m.Next && room.Fresh > 0:
		indent := left - p.left
		p.advance(false)
		left = p.left + indent
		width = p.right - left
		ch = capH(width)
		room = Room{W: width, H: max(0, p.limit()-p.top-ch), Page: p.textPage(), From: room.Page, Left: room.H}
		m = img.Make(p.svgFonts(), room)
	case (m.GrowW > room.W+0.5 || m.GrowH > room.H+0.5) && (room.GrowW > 0 || room.GrowH > 0):
		gw, gh := min(max(m.GrowW, room.W), room.GrowW), min(max(m.GrowH, room.H), room.GrowH)
		if gw-room.W > p.grewBy[0] || gh-room.H > p.grewBy[1] { // (the most any drawing in the frame asks)
			p.grewBy = [2]float64{max(p.grewBy[0], gw-room.W), max(p.grewBy[1], gh-room.H)}
			p.grewFrom = [2]float64{room.W, room.H}
		}
		m = img.Make(p.svgFonts(), Room{W: gw, H: gh, Page: room.Page, GrownW: room.W, GrownH: room.H})
	}
	img.Data, img.W, img.H = m.Data, m.W, m.H
	return left, width
}

// growFloat lets a frame of a fixed height grow within bound (its page's
// text area, its own box included) for a drawing in it laid out for its
// room (Image.Make) that asks for more: x and y are where it is placed
// at its own size. The frame grows right and down from there (as wide
// or tall as bound when it is aligned by HPos or VPos), once.
func (p *pdfWriter) growFloat(f *Float, x, y float64, bound Frame) {
	if f.Grow || f.H <= 0 || math.Mod(f.Rotate, 360) != 0 || p.growTried[f] || !makesPicture(f.Blocks) {
		return
	}
	if p.growTried == nil {
		p.growTried = map[*Float]bool{}
	}
	p.growTried[f] = true
	w, h := p.floatWidth(f), f.H
	bound = bound.union(Frame{X: x, Y: y, W: w, H: h})
	slack := [2]float64{bound.X + bound.W - x - w, bound.Y + bound.H - y - h}
	if f.HPos != "" {
		slack[0] = bound.W - w
	}
	if f.VPos != "" {
		slack[1] = bound.H - h
	}
	slack = [2]float64{max(0, slack[0]), max(0, slack[1])}
	if slack[0] < 0.5 && slack[1] < 0.5 {
		return
	}
	p.roomGrow, p.grewBy = slack, [2]float64{}
	delete(p.floatLaid, f)
	p.floatLines(f)
	by, from := p.grewBy, p.grewFrom
	p.roomGrow, p.grewBy = [2]float64{}, [2]float64{}
	if by[0] < 0.5 && by[1] < 0.5 {
		return
	}
	if p.grown == nil {
		p.grown, p.grownFrom = map[*Float][2]float64{}, map[*Float][2]float64{}
	}
	p.grown[f] = [2]float64{w + by[0], h + by[1]}
	p.grownFrom[f] = from
	delete(p.floatLaid, f) // laid out again in its new size
}

// makesPicture reports whether blocks hold a picture drawn for its room.
func makesPicture(bs []*Block) bool {
	for _, b := range bs {
		if img := b.Picture(); img != nil && img.Make != nil {
			return true
		}
	}
	return false
}

// union is the frame that holds both.
func (f Frame) union(g Frame) Frame {
	if f.W <= 0 || f.H <= 0 {
		return g
	}
	x, y := min(f.X, g.X), min(f.Y, g.Y)
	return Frame{X: x, Y: y, W: max(f.X+f.W, g.X+g.W) - x, H: max(f.Y+f.H, g.Y+g.H) - y}
}

// headingPlace is told where a heading's first line is: the place its
// anchor's links go to, and (outline) its entry in the PDF's outline.
func (p *pdfWriter) headingPlace(b *Block, outline bool) func(y float64) {
	id, linked := p.anchorOf[b]
	if !linked && !outline {
		return nil
	}
	return func(y float64) {
		if linked {
			p.d.SetLink(id, y, -1)
		}
		if outline {
			// a level under the one before at most (the outline has no gaps)
			lv := min(max(b.Level-p.minLevel, 0), p.outline+1)
			p.outline = lv
			p.d.Bookmark(spansText(b.Spans), lv, y)
		}
	}
}

// noteBlocks prints a note's blocks in the notes' size.
func (p *pdfWriter) noteBlocks(bs []*Block, indent float64) {
	for i, b := range bs {
		if b.Kind == Para || b.Kind == Heading {
			if i > 0 {
				p.gap(noteSize * 0.5)
			}
			p.paragraph(b.Spans, style{size: noteSize}, p.left+indent, p.right, alignLeft)
			continue
		}
		p.block(b, indent, false, i == 0)
	}
}

// pageLabels number the pages in a reader as they are printed: a title
// page "Title", the text's pages from its first number (Layout's
// FirstNumber, else 1); a number under 1 (a cover counted 0), which page
// labels cannot count from, as its own label.
func (p *pdfWriter) pageLabels() {
	pages := p.tag.PDF().Pages()
	if len(pages) == 0 {
		return
	}
	if p.skip > 0 {
		p.tag.PDF().SetPageLabel(pdfw.PageLabel{Page: pages[0], Prefix: "Title"})
		pages = pages[1:]
	}
	first := 1
	if l := p.doc.Layout; l != nil && l.Labels != nil {
		for _, lb := range l.Labels(len(pages)) {
			if lb.Page >= 1 && lb.Page <= len(pages) {
				p.tag.PDF().SetPageLabel(pdfw.PageLabel{Page: pages[lb.Page-1], Style: lb.Style, First: lb.First, Prefix: lb.Prefix})
			}
		}
		return
	}
	if l := p.doc.Layout; l != nil && l.FirstNumber != nil {
		first = *l.FirstNumber
	}
	for ; len(pages) > 0 && first < 1; first++ {
		p.tag.PDF().SetPageLabel(pdfw.PageLabel{Page: pages[0], Prefix: strconv.Itoa(first)})
		pages = pages[1:]
	}
	if len(pages) > 0 {
		p.tag.PDF().SetPageLabel(pdfw.PageLabel{Page: pages[0], Style: "D", First: first})
	}
}

// mirrorMark is a list mark as it reads right to left: its closing
// punctuation before the number (".1", ")c").
func mirrorMark(m string) string {
	if strings.HasPrefix(m, "(") && strings.HasSuffix(m, ")") || len(m) < 2 {
		return m
	}
	if last := m[len(m)-1]; last == '.' || last == ')' {
		return string(last) + m[:len(m)-1]
	}
	return m
}
