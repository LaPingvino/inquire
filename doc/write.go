package doc

import (
	"io"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/internal/metaview"
	"github.com/LaPingvino/inquire/layout"
	"github.com/LaPingvino/inquire/metafile"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/style"
	"github.com/LaPingvino/inquire/units"
)

// Writing a Word 97–2003 document ([MS-DOC], nFib 0x00C1, as Word 97
// writes it): the text as one Unicode piece, the main text, then the
// footnotes, then the headers and footers; the paragraphs' and runs'
// properties in FKP pages after the text; the style sheet with
// InQuire's styles (Word's built-in ones by number where they are one);
// the page as one section; lists, tables, footnotes, hyperlinks and the
// page number as fields, and PNG and JPEG pictures in the Data stream.

// Options change how a document is written.
type Options struct {
	// ShowChanges keeps tracked deletions (struck through) and comments
	// (in brackets) in the text instead of accepting the changes and
	// leaving comments out.
	ShowChanges bool
}

// Lossy are what a .doc written by Write does not carry.
var Lossy = []string{"layout frames other than headers and footers", "tracked changes and comments", "endnotes (written as footnotes)",
	"metafiles (drawn as PNG)", "table styles", "nested tables (their text joins the cell)"}

// The stories, in the order of the text.
const (
	storyMain = iota
	storyFtn
	storyHdr
)

const (
	textStart = 1024 // the text after the FIB, in the WordDocument stream
	monoFont  = "Courier New"
)

// wpara is a written paragraph: its mark's CP + 1, its style and
// properties.
type wpara struct {
	end  int
	istd int
	g    []byte
}

// wrun is a run of characters with the same properties, from start.
type wrun struct {
	start int
	g     string
}

// fldMark is a field character: its CP in its story, and its FLD.
type fldMark struct {
	cp      int
	ch, flt byte
}

type writer struct {
	b     *bundle.Bundle
	sheet *style.Sheet
	opt   Options
	// nums are the document's named lists, defOf each top-level list's
	// definition (a continued one shares its list's)
	nums  *model.Numbers
	defOf map[*model.Block]*listDef

	text  []uint16
	paras []wpara
	runs  []wrun

	story      int
	storyStart int
	fields     [3][]fldMark

	styles *outStyles
	fonts  []string

	notes     map[string]*model.Block
	noteOrder []string
	noteRefs  []int // CPs of the references in the main text
	ftnStarts []int // the footnote story's notes' CPs

	regions map[string]*model.Block // header and footer frames by "header/first" …
	lists   []*listDef
	data    []byte // the Data stream
	pics    int
	textW   int // twips between the margins
}

// Write writes the document as a Word 97–2003 .doc.
func Write(b *bundle.Bundle, out io.Writer, opt Options) error {
	b = metaview.View(b, func(metafile.Kind) bool { return true }) // metafiles as their PNG drawings
	w := &writer{b: b, sheet: b.Styles, opt: opt, notes: map[string]*model.Block{}, regions: map[string]*model.Block{}}
	if w.sheet == nil {
		w.sheet = style.Default()
	}
	w.styles = newOutStyles(w)
	w.fonts = []string{w.fontOf("Normal")}
	pw, _, m := w.page()
	w.textW = max(tw(pw-m[1]-m[3]), 1440)
	model.Walk(b.Doc.Blocks, func(bl, _ *model.Block) bool {
		if bl.Kind == model.Footnote {
			w.notes[bl.Label] = bl
		}
		return true
	})
	w.collectRegions()
	w.blocks(b.Doc.Blocks, ctx{})
	if len(w.text) == 0 || w.text[len(w.text)-1] != chPara {
		w.mark(chPara, 0, nil)
	}
	ccpText := len(w.text)
	w.ftnStarts = w.footnotes()
	ccpFtn := len(w.text) - ccpText
	hdd := w.headers()
	ccpHdd := len(w.text) - ccpText - ccpFtn
	if ccpFtn+ccpHdd > 0 {
		w.story, w.storyStart = storyMain, len(w.text)
		w.mark(chPara, 0, nil) // the last paragraph mark, after all stories
	}
	data, err := w.file(ccpText, ccpFtn, ccpHdd, hdd)
	if err != nil {
		return err
	}
	_, err = out.Write(data)
	return err
}

// page is the page's size and margins (top, right, bottom, left), in
// points: styles.toml's [page], else layout.toml's, else the document's
// paper, else A4 with 2.54cm margins.
func (w *writer) page() (pw, ph float64, m units.Box) {
	paper, _ := w.sheet.Page["paper"].(string)
	if paper == "" && w.b.Layout != nil {
		paper = w.b.Layout.Page.Paper
	}
	if paper == "" {
		paper = w.b.Meta.Paper
	}
	pw, ph, err := units.Paper(paper)
	if err != nil {
		pw, ph, _ = units.Paper("a4")
	}
	m = units.Box{72, 72, 72, 72}
	var mv any
	if w.b.Layout != nil && w.b.Layout.Page.Margins != nil {
		mv = w.b.Layout.Page.Margins
	}
	if v, ok := w.sheet.Page["margins"]; ok {
		mv = v
	}
	if mv != nil {
		if bx, err := units.ParseBox(mv); err == nil {
			m = bx
		}
	}
	return pw, ph, m
}

func (w *writer) fontOf(name string) string {
	p := w.sheet.Resolve(style.Paragraph, name)
	if p.Font != nil && *p.Font != "" {
		return *p.Font
	}
	return "Times New Roman"
}

// font is a font's index in the font table, added when new.
func (w *writer) font(name string) int {
	for i, f := range w.fonts {
		if strings.EqualFold(f, name) {
			return i
		}
	}
	w.fonts = append(w.fonts, name)
	return len(w.fonts) - 1
}

// cp is the CP of the next character, in the current story.
func (w *writer) cp() int { return len(w.text) - w.storyStart }

// put adds characters with the run properties g.
func (w *writer) put(us []uint16, g []byte) {
	if len(us) == 0 {
		return
	}
	if n := len(w.runs); n == 0 || w.runs[n-1].g != string(g) {
		if n > 0 && w.runs[n-1].start == len(w.text) {
			w.runs[n-1].g = string(g)
		} else {
			w.runs = append(w.runs, wrun{len(w.text), string(g)})
		}
	}
	w.text = append(w.text, us...)
}

// mark ends a paragraph with a paragraph or cell mark.
func (w *writer) mark(ch uint16, istd int, g []byte) {
	w.put([]uint16{ch}, nil)
	w.paras = append(w.paras, wpara{len(w.text), istd, g})
}

// special adds a special character (fSpec) with run properties g.
func (w *writer) special(ch uint16, g []byte) {
	sg := grpprl(append([]byte(nil), g...))
	sg.flag(sprmCFSpec, true)
	w.put([]uint16{ch}, sg)
}

// str adds text: tabs kept, line ends as line breaks, other control
// characters as spaces.
func (w *writer) str(s string, g []byte) {
	us := utf16.Encode([]rune(s))
	for i, u := range us {
		switch {
		case u == '\n':
			us[i] = chLineBreak
		case u < 0x20 && u != '\t':
			us[i] = ' '
		}
	}
	w.put(us, g)
}

// field adds a field: its code and its result (written by result).
func (w *writer) field(code string, flt byte, g []byte, result func()) {
	w.fields[w.story] = append(w.fields[w.story], fldMark{w.cp(), chFieldBeg, flt})
	w.special(chFieldBeg, g)
	w.str(" "+code+" ", g)
	w.fields[w.story] = append(w.fields[w.story], fldMark{w.cp(), chFieldSep, 0xFF})
	w.special(chFieldSep, g)
	result()
	w.fields[w.story] = append(w.fields[w.story], fldMark{w.cp(), chFieldEnd, 0x80}) // fHasSep
	w.special(chFieldEnd, g)
}

// collectRegions finds the header and footer frames (layout.toml's
// frames with a region): the first page's and the other pages'.
func (w *writer) collectRegions() {
	if w.b.Layout == nil {
		return
	}
	for _, bl := range w.b.Doc.Blocks {
		name := layout.FrameOf(bl)
		if name == "" {
			continue
		}
		f, ok := w.b.Layout.Anchored(name)
		if !ok || f.Region != layout.RegionHeader && f.Region != layout.RegionFooter { // (a margin frame: one of the page's)
			continue
		}
		switch {
		case f.Pages == "all":
			w.regions[f.Region+"/rest"] = bl
			if w.regions[f.Region+"/first"] == nil {
				w.regions[f.Region+"/first"] = bl
			}
		case f.Pages == "after":
			w.regions[f.Region+"/rest"] = bl
		case f.Page <= 1:
			w.regions[f.Region+"/first"] = bl
		}
	}
}

// isRegion reports whether a block is a header's or footer's frame.
func (w *writer) isRegion(bl *model.Block) bool {
	for _, r := range w.regions {
		if r == bl {
			return true
		}
	}
	return false
}

// footnotes writes the footnote story: each note's paragraphs, the
// first starting with its mark, and a closing paragraph mark.
func (w *writer) footnotes() []int {
	if len(w.noteOrder) == 0 {
		return nil
	}
	w.story, w.storyStart = storyFtn, len(w.text)
	ref := w.styles.char("FootnoteReference")
	refG := grpprl{}
	refG.w(sprmCIstd, ref)
	refG.b(sprmCIss, 1)
	text := w.styles.para("FootnoteText")
	var starts []int
	for _, label := range w.noteOrder {
		starts = append(starts, w.cp())
		bl := w.notes[label]
		first := true
		var kids []*model.Block
		if bl != nil {
			kids = bl.Children
		}
		if len(kids) == 0 || kids[0].Kind != model.Para {
			w.special(chNoteRef, refG)
			w.mark(chPara, text, nil)
			first = false
		}
		for _, k := range kids {
			if first {
				first = false
				w.special(chNoteRef, refG)
				w.str(" ", nil)
				w.inlines(k.Inlines, cstate{})
				w.mark(chPara, w.paraStyle(k, ctx{plain: "FootnoteText"}), w.direct(k))
				continue
			}
			w.blocks([]*model.Block{k}, ctx{plain: "FootnoteText"})
		}
	}
	starts = append(starts, w.cp())
	w.mark(chPara, text, nil)
	return append(starts, w.cp())
}

// headers writes the header story: six empty separator stories, then
// the section's even and odd header, even and odd footer, first page
// header and footer, then a closing paragraph mark; hdd are their CPs.
func (w *writer) headers() (hdd []int) {
	if len(w.regions) == 0 {
		return nil
	}
	w.story, w.storyStart = storyHdr, len(w.text)
	for range 6 {
		hdd = append(hdd, 0)
	}
	for _, key := range []string{"", "header/rest", "", "footer/rest", "header/first", "footer/first"} {
		hdd = append(hdd, w.cp())
		if bl := w.regions[key]; bl != nil {
			start := len(w.text)
			w.blocks(bl.Children, ctx{})
			if n := len(w.text); n == start || w.text[n-1] != chPara {
				w.mark(chPara, 0, nil)
			}
		}
	}
	hdd = append(hdd, w.cp())
	w.mark(chPara, 0, nil)
	return append(hdd, w.cp())
}

// titlePage reports whether the first page has headers of its own.
func (w *writer) titlePage() bool {
	return w.regions["header/first"] != w.regions["header/rest"] || w.regions["footer/first"] != w.regions["footer/rest"]
}

// sepx is the section's properties: the page, its margins, its columns,
// its headers.
func (w *writer) sepx() []byte {
	pw, ph, m := w.page()
	var g grpprl
	g.b(sprmSBkc, 2)
	if pw > ph {
		g.b(sprmSBOrient, 2)
	}
	g.w(sprmSXaPage, tw(pw))
	g.w(sprmSYaPage, tw(ph))
	g.w(sprmSDxaLeft, tw(m[3]))
	g.w(sprmSDxaRight, tw(m[1]))
	g.w(sprmSDyaTop, tw(m[0]))
	g.w(sprmSDyaBottom, tw(m[2]))
	g.w(sprmSDyaHdrTop, min(720, tw(m[0]/2)))
	g.w(sprmSDyaHdrBottom, min(720, tw(m[2]/2)))
	if lay := w.b.Layout; lay != nil && lay.Page.Columns > 1 {
		g.w(sprmSCcolumns, lay.Page.Columns-1)
		gap := lay.Page.ColumnGap.Pt()
		if gap == 0 {
			gap = 36
		}
		g.w(sprmSDxaColumns, tw(gap))
	}
	if len(w.regions) > 0 && w.titlePage() {
		g.b(sprmSFTitlePage, 1)
	}
	n, ok := firstNumber(w.sheet.Page["first-number"]) // styles' [page], as before layout had it
	if lay := w.b.Layout; lay != nil && lay.Page.FirstNumber != nil {
		n, ok = *lay.Page.FirstNumber, true
	}
	if ok {
		g.b(sprmSFPgnRestart, 1)
		g.w(sprmSPgnStart97, n)
	}
	return g
}

// firstNumber is [page] first-number: the number of the first page.
func firstNumber(v any) (int, bool) {
	switch x := v.(type) {
	case int64:
		return int(x), true
	case int:
		return x, true
	case float64:
		return int(x), true
	case string:
		n, err := strconv.Atoi(strings.TrimSpace(x))
		return n, err == nil
	}
	return 0, false
}
