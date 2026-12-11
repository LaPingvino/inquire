// Package doc reads and writes legacy Word 97–2003 binary documents
// (.doc, [MS-DOC]). Read: the text through the piece table, paragraph
// and character styles with their formatting, bold, italic, underline,
// strike-through, super- and subscript, hyperlinks and page fields,
// footnotes and endnotes, lists, tables, pictures, headers and footers
// and the page. Comments, text boxes and tracked changes are left out.
// Write (write.go): the same, as Word 97 writes it.
package doc

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf16"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/internal/cfb"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/layout"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/style"
	"github.com/LaPingvino/inquire/units"
)

// ErrRTF is the error for a .doc file that is RTF inside (Word saves
// RTF under .doc when asked to); read it as RTF.
var ErrRTF = errors.New("doc: the file is RTF, not a Word binary document")

// ErrDOCX is the error for a .doc file that is a DOCX (a zip) inside;
// read it as DOCX.
var ErrDOCX = errors.New("doc: the file is DOCX, not a Word binary document")

// reader is the state of one import.
type reader struct {
	wd, table  []byte
	data       []byte // the Data stream (nil if none)
	fib        *fib
	clx        *clx
	chars      []char
	papx, chpx []fkpRun
	ss         *styleSheet
	lists      *lists
	chpCache   map[[2]int]chp
	notes      map[int]string  // CP of a note reference → its label
	styles     map[string]*std // used styles by family/id
	underline  bool
	counts     map[[2]int]int // list items so far by list and level
	// listsBy are the top-level numbered lists by their ilfo: two or
	// more of one go on from each other, and are named alike
	listsBy  map[int][]*model.Block
	lfoOrder []int
	plain    string // the style of the paragraphs being read that needs no class (the notes')
	pictures int
	files    map[string][]byte
}

// Read reads a Word 97–2003 document.
func Read(r io.ReaderAt, size int64) (*bundle.Bundle, error) {
	head := make([]byte, 5)
	n, _ := r.ReadAt(head, 0)
	switch {
	case n == 5 && bytes.Equal(head, []byte(`{\rtf`)):
		return nil, ErrRTF
	case n >= 4 && bytes.Equal(head[:4], []byte("PK\x03\x04")):
		return nil, ErrDOCX
	}
	f, err := cfb.Open(r, size)
	if err != nil {
		return nil, fmt.Errorf("doc: %w", err)
	}
	d, err := open(f)
	if err != nil {
		return nil, err
	}
	blocks := d.document()
	d.nameLists()
	lay := &layout.Layout{}
	blocks = append(blocks, d.regions(lay)...)
	restart := false
	for _, sp := range d.sectionSprms() { // the page numbers' restart: the first page's number
		switch sp.op {
		case sprmSFPgnRestart:
			restart = sp.val() != 0
		case sprmSPgnStart97:
			n := sp.val()
			lay.Page.FirstNumber = &n
		}
	}
	if !restart {
		lay.Page.FirstNumber = nil
	}
	b := bundle.New("document")
	b.Meta.Kind = "document"
	b.Meta.Title, b.Meta.Author = summary(f)
	b.SetBlocks(blocks)
	for name, data := range d.files {
		b.Files[name] = data
	}
	if len(lay.AnchoredFrames) > 0 || lay.Page.FirstNumber != nil {
		b.LayoutTOML = lay.Encode()
		if b.Layout, err = layout.Parse(b.LayoutTOML); err != nil {
			return nil, err
		}
	}
	paged := d.readPage(b.Styles)
	if d.addStyles(b.Styles) || paged {
		if b.StylesTOML, err = b.Styles.Encode(); err != nil {
			return nil, err
		}
	}
	return b, nil
}

func open(f *cfb.File) (*reader, error) {
	wd, err := f.Stream("WordDocument")
	if err != nil {
		return nil, errors.New("doc: no WordDocument stream (not a Word file)")
	}
	fb, err := parseFIB(wd)
	if err != nil {
		return nil, err
	}
	table, err := f.Stream(fb.tableStream())
	if err != nil {
		return nil, fmt.Errorf("doc: %w", err)
	}
	c, err := parseClx(fb.part(table, fcClx))
	if err != nil {
		return nil, err
	}
	d := &reader{wd: wd, table: table, fib: fb, clx: c, chpCache: map[[2]int]chp{}, notes: map[int]string{},
		styles: map[string]*std{}, counts: map[[2]int]int{}, files: map[string][]byte{}}
	d.chars = c.chars(wd)
	d.data, _ = f.Stream("Data")
	d.papx = readBte(fb.part(table, fcPlcfBtePapx), wd, true)
	d.chpx = readBte(fb.part(table, fcPlcfBteChpx), wd, false)
	d.ss = &styleSheet{stds: parseStsh(fb.part(table, fcStshf)), fonts: parseFonts(fb.part(table, fcSttbfFfn))}
	d.lists = parseLists(table, fb)
	return d, nil
}

// document is the main text's blocks, then the notes.
func (d *reader) document() []*model.Block {
	main := d.fib.count(lwCcpText)
	ftn := main + d.fib.count(lwCcpFtn)
	edn := ftn + d.fib.count(lwCcpHdd) + d.fib.count(lwCcpMcr) + d.fib.count(lwCcpAtn)
	refs := []struct{ ref, txt, start int }{{fcPlcffndRef, fcPlcffndTxt, main}, {fcPlcfendRef, fcPlcfendTxt, edn}}
	n := 0
	type note struct {
		label      string
		start, end int
	}
	var notes []note
	for _, rf := range refs {
		cps := plcCPs(d.fib.part(d.table, rf.ref), 2)
		txt := plcCPs(d.fib.part(d.table, rf.txt), 0)
		for i, cp := range cps {
			n++
			label := fmt.Sprint(n)
			d.notes[cp] = label
			if i+1 < len(txt) {
				notes = append(notes, note{label, rf.start + txt[i], rf.start + txt[i+1]})
			}
		}
	}
	blocks := d.blocks(d.paragraphs(0, min(main, len(d.chars)), true))
	for _, nt := range notes {
		d.plain = "FootnoteText"
		body := d.blocks(d.paragraphs(nt.start, min(nt.end, len(d.chars)), false))
		d.plain = ""
		blocks = append(blocks, &model.Block{Kind: model.Footnote, Label: nt.label, Children: body})
	}
	return blocks
}

// plcCPs are a PLC's CPs but the last (the one after the final
// element), given the size of its data elements; cbData 0 is a PLC of
// CPs alone, where every CP but the last starts an element.
func plcCPs(plc []byte, cbData int) []int {
	if len(plc) < 4 {
		return nil
	}
	n := (len(plc) - 4) / (4 + cbData)
	if cbData == 0 {
		n = len(plc)/4 - 1
	}
	out := make([]int, 0, n+1)
	for i := 0; i <= n; i++ {
		out = append(out, int(le.Uint32(plc[i*4:])))
	}
	if cbData > 0 {
		return out[:n]
	}
	return out
}

// addStyles puts the styles the text uses, and those they are based on,
// into the sheet; it reports whether there were any.
func (d *reader) addStyles(sheet *style.Sheet) bool {
	queue := make([]*std, 0, len(d.styles))
	for _, s := range d.styles {
		queue = append(queue, s)
	}
	done := map[string]bool{}
	for len(queue) > 0 {
		s := queue[0]
		queue = queue[1:]
		fam := style.Paragraph
		if s.stk == stkChar {
			fam = style.Character
		}
		key := fam + "/" + s.id()
		if done[key] {
			continue
		}
		done[key] = true
		p := d.ss.props(s)
		if old := sheet.Get(fam, s.id()); old != nil {
			np := style.Over(*old, *p)
			p = &np
			if p.BasedOn == "" {
				p.BasedOn = old.BasedOn
			}
		}
		sheet.Set(fam, s.id(), p)
		if b := d.ss.get(s.base); b != nil && s.base != istdNil {
			queue = append(queue, b)
		}
	}
	if d.underline {
		sheet.Set(style.Character, underlineStyle, &style.Props{Underline: boolp(true)})
	}
	return len(done) > 0 || d.underline
}

// parseFonts reads the font table's names (SttbfFfn: each FFN's name
// after its 39 bytes).
func parseFonts(b []byte) []string {
	if len(b) < 4 {
		return nil
	}
	n := int(le.Uint16(b))
	var out []string
	at := 4
	for i := 0; i < n && at < len(b); i++ {
		cb := int(b[at])
		at++
		if at+cb > len(b) {
			break
		}
		ffn := b[at : at+cb]
		at += cb
		var u []uint16
		for k := 39; k+2 <= len(ffn); k += 2 {
			c := le.Uint16(ffn[k:])
			if c == 0 {
				break
			}
			u = append(u, c)
		}
		out = append(out, string(utf16.Decode(u)))
	}
	return out
}

// readPage puts the first section's page size and margins into the
// styles' [page]; false when the file has no section.
func (d *reader) readPage(sheet *style.Sheet) bool {
	if len(d.fib.part(d.table, fcPlcfSed)) < 16 {
		return false
	}
	w, h, m := d.pageBox(d.sectionSprms())
	if sheet.Page == nil {
		sheet.Page = map[string]any{}
	}
	sheet.Page["paper"] = office.PaperName(w, h)
	sheet.Page["margins"] = office.Margins(m[0], m[1], m[2], m[3])
	return true
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// regions are the first section's headers and footers as frames on the
// page (docs/DESIGN.md §5.0): the other pages' on every page, or after
// the first when the first page has its own (and that one on page 1);
// their blocks in the frames' divs, at the end of the text.
func (d *reader) regions(lay *layout.Layout) []*model.Block {
	hdd := plcCPs(d.fib.part(d.table, fcPlcfHdd), 0)
	if len(hdd) < 13 {
		return nil
	}
	start := d.fib.count(lwCcpText) + d.fib.count(lwCcpFtn)
	end := start + d.fib.count(lwCcpHdd)
	sect := d.sectionSprms()
	titlePg := false
	for _, sp := range sect {
		if sp.op == sprmSFTitlePage {
			titlePg = sp.val() != 0
		}
	}
	pw, _, m := d.pageBox(sect)
	story := func(i int) []*model.Block {
		if i+1 >= len(hdd) {
			return nil
		}
		a, b := start+hdd[i], start+hdd[i+1]
		if a >= b || b > end || b > len(d.chars) {
			return nil
		}
		return d.blocks(d.paragraphs(a, b, false))
	}
	var out []*model.Block
	add := func(region string, i, page int, pages string) {
		bs := story(i)
		if len(bs) == 0 {
			return
		}
		name := strings.ToUpper(region[:1]) + region[1:]
		if pages == "" {
			name = "First " + region
		}
		name = layout.FrameName(name)
		f := layout.Frame{Name: name, Anchor: layout.AnchorPage, Page: page, Pages: pages, Region: region,
			X: units.Length(m[3]), W: units.Length(pw - m[1] - m[3]), Grow: true, Wrap: layout.WrapNone}
		if region == layout.RegionHeader {
			f.Y = units.Length(m[0])
		} else {
			f.VPos, f.VRel = "bottom", "margin"
		}
		lay.AnchoredFrames = append(lay.AnchoredFrames, f)
		div := &model.Block{Kind: model.Div, Children: bs}
		div.Attr.ID = name
		div.Attr.Set("frame", name)
		out = append(out, div)
	}
	rest := "all"
	if titlePg {
		rest = "after"
		add(layout.RegionHeader, 10, 1, "")
		add(layout.RegionFooter, 11, 1, "")
	}
	add(layout.RegionHeader, 7, 1, rest)
	add(layout.RegionFooter, 9, 1, rest)
	return out
}

// sectionSprms are the first section's properties.
func (d *reader) sectionSprms() []sprm {
	sed := d.fib.part(d.table, fcPlcfSed)
	if len(sed) < 16 {
		return nil
	}
	fc := int(le.Uint32(sed[8+2:]))
	if fc+2 > len(d.wd) {
		return nil
	}
	n := int(le.Uint16(d.wd[fc:]))
	if fc+2+n > len(d.wd) {
		return nil
	}
	return sprms(d.wd[fc+2 : fc+2+n])
}

// pageBox is a section's page width, height and margins (top, right,
// bottom, left) in points, Word's defaults where it sets none.
func (d *reader) pageBox(sect []sprm) (w, h float64, m units.Box) {
	pw, ph, top, bottom, left, right := 12240, 15840, 1440, 1440, 1800, 1800
	for _, sp := range sect {
		if len(sp.arg) != 2 {
			continue
		}
		v := int(le.Uint16(sp.arg))
		switch sp.op {
		case sprmSXaPage:
			pw = v
		case sprmSYaPage:
			ph = v
		case sprmSDxaLeft:
			left = v
		case sprmSDxaRight:
			right = v
		case sprmSDyaTop:
			top = abs(int(int16(v)))
		case sprmSDyaBottom:
			bottom = abs(int(int16(v)))
		}
	}
	pt := func(t int) float64 { return float64(t) / 20 }
	return pt(pw), pt(ph), units.Box{pt(top), pt(right), pt(bottom), pt(left)}
}
