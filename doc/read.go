// Package doc reads legacy Word 97–2003 binary documents (.doc,
// [MS-DOC]) into InQuire's content model: the text through the piece
// table, paragraph and character style names, bold, italic, underline,
// strike-through, super- and subscript, hyperlinks, footnotes and
// endnotes, lists and tables. Pictures, headers and footers, comments,
// text boxes and tracked changes are left out. Reading only.
package doc

import (
	"bytes"
	"errors"
	"fmt"
	"io"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/internal/cfb"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/style"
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
	b := bundle.New("document")
	b.Meta.Kind = "document"
	b.Meta.Title, b.Meta.Author = summary(f)
	b.Content = djot.Write(blocks)
	b.Reparse()
	if d.addStyles(b.Styles) {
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
		styles: map[string]*std{}, counts: map[[2]int]int{}}
	d.chars = c.chars(wd)
	d.data, _ = f.Stream("Data")
	d.papx = readBte(fb.part(table, fcPlcfBtePapx), wd, true)
	d.chpx = readBte(fb.part(table, fcPlcfBteChpx), wd, false)
	d.ss = &styleSheet{stds: parseStsh(fb.part(table, fcStshf))}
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
		body := d.blocks(d.paragraphs(nt.start, min(nt.end, len(d.chars)), false))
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
