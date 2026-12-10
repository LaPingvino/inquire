package doc

import (
	"unicode/utf16"

	"golang.org/x/text/encoding/charmap"

	"github.com/LaPingvino/inquire/internal/cfb"
)

// fkpEntry is a run of the WordDocument stream an FKP's entry covers.
type fkpEntry struct {
	start, end int // FCs
	istd       int
	g          []byte
}

// chpxPages packs CHPX entries into FKP pages ([MS-DOC] 2.9.44): the
// FCs and the offsets from the start, the CHPXs (one each, shared by
// equal entries) from the end.
func chpxPages(es []fkpEntry) [][]byte {
	var pages [][]byte
	for i := 0; i < len(es); {
		page := make([]byte, 512)
		top := 511
		placed := map[string]int{}
		first := i
		for ; i < len(es); i++ {
			n := i - first
			g := es[i].g
			_, ok := placed[string(g)]
			newTop := top
			if len(g) > 0 && !ok {
				newTop = (top - 1 - len(g)) &^ 1
			}
			if (n+2)*4+(n+1) > newTop || n == 0x65 {
				break
			}
			if len(g) > 0 && !ok {
				page[newTop] = byte(len(g))
				copy(page[newTop+1:], g)
				placed[string(g)], top = newTop, newTop
			}
		}
		n := i - first
		for k := 0; k < n; k++ {
			e := es[first+k]
			le.PutUint32(page[k*4:], uint32(e.start))
			if len(e.g) > 0 {
				page[(n+1)*4+k] = byte(placed[string(e.g)] / 2)
			}
		}
		le.PutUint32(page[n*4:], uint32(es[first+n-1].end))
		page[511] = byte(n)
		pages = append(pages, page)
	}
	return pages
}

// papxPages packs PAPX entries into FKP pages ([MS-DOC] 2.9.175).
func papxPages(es []fkpEntry) [][]byte {
	var pages [][]byte
	for i := 0; i < len(es); {
		page := make([]byte, 512)
		top := 511
		first := i
		var offs []int
		for ; i < len(es); i++ {
			e := es[i]
			body := le.AppendUint16(nil, uint16(e.istd))
			body = append(body, e.g...)
			var papx []byte
			if len(body)%2 == 1 {
				papx = append([]byte{byte((len(body) + 1) / 2)}, body...)
			} else {
				papx = append([]byte{0, byte(len(body) / 2)}, body...)
			}
			newTop := (top - len(papx)) &^ 1
			n := len(offs)
			if (n+2)*4+(n+1)*13 > newTop || n == 0x1D {
				break
			}
			copy(page[newTop:], papx)
			top = newTop
			offs = append(offs, newTop)
		}
		n := len(offs)
		for k := 0; k < n; k++ {
			le.PutUint32(page[k*4:], uint32(es[first+k].start))
			bx := page[(n+1)*4+k*13:]
			bx[0] = byte(offs[k] / 2)
			bx[1] = 0x02 // PHE: fUnk, the height unknown
		}
		le.PutUint32(page[n*4:], uint32(es[first+n-1].end))
		page[511] = byte(n)
		pages = append(pages, page)
	}
	return pages
}

// tableStream collects the parts of the table stream with the FIB's fc
// and lcb of each.
type tableStream struct {
	data  []byte
	fcLcb [2 * 93]uint32
}

func (t *tableStream) put(i int, b []byte) {
	if len(b) == 0 {
		return
	}
	t.fcLcb[2*i], t.fcLcb[2*i+1] = uint32(len(t.data)), uint32(len(b))
	t.data = append(t.data, b...)
}

// plc is a PLC: CPs, then data elements.
func plc(cps []int, data ...[]byte) []byte {
	var b []byte
	for _, cp := range cps {
		b = le.AppendUint32(b, uint32(cp))
	}
	for _, d := range data {
		b = append(b, d...)
	}
	return b
}

// fieldPlc is a story's PlcFld: each field character's CP and FLD.
func fieldPlc(ms []fldMark, end int) []byte {
	if len(ms) == 0 {
		return nil
	}
	var cps []int
	var flds [][]byte
	for _, m := range ms {
		cps = append(cps, m.cp)
		flds = append(flds, []byte{m.ch, m.flt})
	}
	return plc(append(cps, end), flds...)
}

// file assembles the streams.
//
//nolint:funlen // the parts in their order
func (w *writer) file(ccpText, ccpFtn, ccpHdd int, hdd []int) ([]byte, error) {
	n := len(w.text)
	fc := func(cp int) int { return textStart + 2*cp }
	wd := make([]byte, textStart, textStart+2*n+4096)
	for _, u := range w.text {
		wd = le.AppendUint16(wd, u)
	}
	pad := func() {
		if r := len(wd) % 512; r != 0 {
			wd = append(wd, make([]byte, 512-r)...)
		}
	}
	pad()
	// the runs' and paragraphs' properties
	var ces []fkpEntry
	for i, r := range w.runs {
		end := n
		if i+1 < len(w.runs) {
			end = w.runs[i+1].start
		}
		ces = append(ces, fkpEntry{start: fc(r.start), end: fc(end), g: []byte(r.g)})
	}
	var pes []fkpEntry
	prev := 0
	for _, p := range w.paras {
		g := p.g
		if len(g) > 300 { // too large for a page: in the Data stream
			at := len(w.data)
			w.data = le.AppendUint16(w.data, uint16(len(g)))
			w.data = append(w.data, g...)
			var h grpprl
			h.l(sprmPHugePapx, uint32(at))
			g = h
		}
		pes = append(pes, fkpEntry{start: fc(prev), end: fc(p.end), istd: p.istd, g: g})
		prev = p.end
	}
	var t tableStream
	bte := func(es []fkpEntry, pages [][]byte) (b []byte, first, count int) {
		first = len(wd) / 512
		var fcs []int
		pns := []byte{}
		for k, pg := range pages {
			pn := len(wd) / 512
			fcs = append(fcs, int(le.Uint32(pg[0:])))
			pns = le.AppendUint32(pns, uint32(pn))
			wd = append(wd, pg...)
			_ = k
		}
		fcs = append(fcs, es[len(es)-1].end)
		return plc(fcs, pns), first, len(pages)
	}
	chpxBte, chpFirst, chpN := bte(ces, chpxPages(ces))
	papxBte, papFirst, papN := bte(pes, papxPages(pes))
	sepxAt := len(wd)
	sepx := w.sepx()
	wd = le.AppendUint16(wd, uint16(len(sepx)))
	wd = append(wd, sepx...)

	// the table stream
	t.put(fcStshf, w.styles.stsh())
	t.fcLcb[0], t.fcLcb[1] = t.fcLcb[2*fcStshf], t.fcLcb[2*fcStshf+1] // fcStshfOrig
	if len(w.noteRefs) > 0 {
		frds := make([][]byte, len(w.noteRefs))
		for i := range frds {
			frds[i] = []byte{1, 0}
		}
		t.put(fcPlcffndRef, plc(append(append([]int(nil), w.noteRefs...), ccpText), frds...))
		t.put(fcPlcffndTxt, plc(w.ftnStarts))
	}
	sed := le.AppendUint16(nil, 0)
	sed = le.AppendUint32(sed, uint32(sepxAt))
	sed = le.AppendUint16(sed, 0)
	sed = le.AppendUint32(sed, 0xFFFFFFFF)
	t.put(fcPlcfSed, plc([]int{0, ccpText}, sed))
	if len(hdd) > 0 {
		t.put(11, plc(hdd))
	}
	t.put(fcPlcfBteChpx, chpxBte)
	t.put(fcPlcfBtePapx, papxBte)
	t.put(16, fieldPlc(w.fields[storyMain], ccpText))
	t.put(17, fieldPlc(w.fields[storyHdr], ccpHdd))
	t.put(18, fieldPlc(w.fields[storyFtn], ccpFtn))
	t.put(31, dop())
	clx := []byte{0x02}
	pcd := []byte{0, 0}
	pcd = le.AppendUint32(pcd, textStart)
	pcd = append(pcd, 0, 0)
	pt := plc([]int{0, n}, pcd)
	clx = le.AppendUint32(clx, uint32(len(pt)))
	t.put(fcClx, append(clx, pt...))
	if len(w.lists) > 0 {
		lst, lvls := w.listTables()
		t.put(fcPlfLst, lst)
		t.data = append(t.data, lvls...)
		t.put(fcPlfLfo, w.lfoTable())
	}
	t.put(fcSttbfFfn, w.fontTable()) // last: the styles may add fonts

	// the FIB
	lw := make([]int32, 22)
	lw[0] = int32(len(wd))
	lw[3], lw[4], lw[5] = int32(ccpText), int32(ccpFtn), int32(ccpHdd)
	lw[11], lw[12], lw[13] = 0xFFFFF, int32(chpFirst), int32(chpN)
	lw[14], lw[15], lw[16] = 0xFFFFF, int32(papFirst), int32(papN)
	lw[17] = 0xFFFFF
	f := wd[:0:0]
	f = le.AppendUint16(f, wIdent)
	f = le.AppendUint16(f, 0x00C1)
	f = le.AppendUint16(f, 0)
	f = le.AppendUint16(f, 0x0409)
	f = le.AppendUint16(f, 0)
	f = le.AppendUint16(f, fWhichTblStm|0x1000) // the 1Table stream; fExtChar
	f = le.AppendUint16(f, 0x00BF)
	f = le.AppendUint32(f, 0)
	f = append(f, 0, 0)
	f = le.AppendUint16(f, 0)
	f = le.AppendUint16(f, 0)
	f = le.AppendUint32(f, textStart) // fcMin, fcMac: what Word 97 still writes here
	f = le.AppendUint32(f, uint32(textStart+2*n))
	f = le.AppendUint16(f, 14)
	f = append(f, make([]byte, 28)...)
	f = le.AppendUint16(f, 22)
	for _, v := range lw {
		f = le.AppendUint32(f, uint32(v))
	}
	f = le.AppendUint16(f, 93)
	for _, v := range t.fcLcb {
		f = le.AppendUint32(f, v)
	}
	f = le.AppendUint16(f, 0)
	copy(wd, f)

	var c cfb.Writer
	c.CLSID = [16]byte{0x06, 0x09, 0x02, 0, 0, 0, 0, 0, 0xC0, 0, 0, 0, 0, 0, 0, 0x46}
	c.Add("WordDocument", wd)
	c.Add("1Table", t.data)
	if len(w.data) > 0 {
		c.Add("Data", w.data)
	}
	c.Add("\x05SummaryInformation", summaryStream(w.b.Meta.Title, w.b.Meta.Author))
	return c.Bytes(), nil
}

// dop is the document's properties (Dop97, 500 bytes): footnotes at the
// foot of the page numbered from 1, a default tab every half inch,
// widow control.
func dop() []byte {
	d := make([]byte, 500)
	d[0] = 0x20            // fpc: footnotes at the bottom of the page
	le.PutUint16(d[2:], 4) // nFtn 1
	d[4] = 0x01            // fWidowControl
	le.PutUint16(d[10:], 720)
	le.PutUint16(d[14:], 360)
	le.PutUint16(d[52:], 4) // nEdn 1
	d[54] = 0x03            // epc: endnotes at the end of the document
	return d
}

// listTables are the PlfLst (each list's LSTF) and the LVLs after it.
func (w *writer) listTables() (lst, lvls []byte) {
	lst = le.AppendUint16(nil, uint16(len(w.lists)))
	for i, l := range w.lists {
		lst = le.AppendUint32(lst, uint32(0x1F000000+i))
		lst = le.AppendUint32(lst, 0)
		for range 9 {
			lst = le.AppendUint16(lst, istdNil)
		}
		lst = append(lst, 0, 0)
		for d := 0; d < 9; d++ {
			lvls = append(lvls, lvl(l, d)...)
		}
	}
	return lst, lvls
}

// lvl is one level of a list: "1." or a bullet, indented by half an
// inch a level with a hanging number.
func lvl(l *listDef, d int) []byte {
	start := max(l.start[d], 1)
	var xst []uint16
	var nums [9]byte
	nfc := byte(nfcBullet)
	if l.ordered[d] {
		nfc = map[string]byte{"I": 1, "i": 2, "A": 3, "a": 4}[l.number[d]]
		switch l.marker[d] {
		case ")":
			xst = []uint16{uint16(d), ')'}
			nums[0] = 1
		case "()":
			xst = []uint16{'(', uint16(d), ')'}
			nums[0] = 2
		default:
			xst = []uint16{uint16(d), '.'}
			nums[0] = 1
		}
	} else {
		xst = []uint16{0x2022}
		if c := l.bullet[d]; c != 0 {
			xst = []uint16{uint16(c)}
		}
	}
	var pg grpprl
	pg.w(sprmPDxaLeft80, 720*(d+1))
	pg.w(sprmPDxaLeft180, -360)
	b := le.AppendUint32(nil, uint32(start))
	b = append(b, nfc, 0)
	b = append(b, nums[:]...)
	b = append(b, 0) // ixchFollow: a tab
	b = le.AppendUint32(b, 0)
	b = le.AppendUint32(b, 0)
	b = append(b, 0, byte(len(pg)), 0, 0)
	b = append(b, pg...)
	b = le.AppendUint16(b, uint16(len(xst)))
	for _, u := range xst {
		b = le.AppendUint16(b, u)
	}
	return b
}

// lfoTable is the PlfLfo: a list format override per list, none
// overriding anything.
func (w *writer) lfoTable() []byte {
	b := le.AppendUint32(nil, uint32(len(w.lists)))
	for i := range w.lists {
		b = le.AppendUint32(b, uint32(0x1F000000+i))
		b = append(b, make([]byte, 12)...)
	}
	for range w.lists {
		b = le.AppendUint32(b, 0xFFFFFFFF)
	}
	return b
}

// summaryStream is the summary information property set: the title and
// the author, in Windows-1252 when they fit, else UTF-16 (code page 1200).
func summaryStream(title, author string) []byte {
	cp := 1252
	enc := charmap.Windows1252.NewEncoder()
	for _, s := range []string{title, author} {
		if _, err := enc.String(s); err != nil {
			cp = 1200
		}
	}
	str := func(s string) []byte {
		var raw []byte
		if cp == 1200 {
			for _, u := range utf16.Encode([]rune(s)) {
				raw = le.AppendUint16(raw, u)
			}
			raw = append(raw, 0, 0)
		} else {
			e, _ := charmap.Windows1252.NewEncoder().String(s)
			raw = append([]byte(e), 0)
		}
		b := le.AppendUint32(nil, vtLPSTR)
		b = le.AppendUint32(b, uint32(len(raw)))
		b = append(b, raw...)
		for len(b)%4 != 0 {
			b = append(b, 0)
		}
		return b
	}
	type prop struct {
		id   int
		data []byte
	}
	cpv := le.AppendUint32(nil, vtI2)
	cpv = le.AppendUint16(cpv, uint16(cp))
	cpv = append(cpv, 0, 0)
	props := []prop{{pidCodepage, cpv}}
	if title != "" {
		props = append(props, prop{pidTitle, str(title)})
	}
	if author != "" {
		props = append(props, prop{pidAuthor, str(author)})
	}
	head := 8 + 8*len(props)
	var body []byte
	sec := make([]byte, head)
	for i, p := range props {
		le.PutUint32(sec[8+i*8:], uint32(p.id))
		le.PutUint32(sec[12+i*8:], uint32(head+len(body)))
		body = append(body, p.data...)
	}
	sec = append(sec, body...)
	le.PutUint32(sec, uint32(len(sec)))
	le.PutUint32(sec[4:], uint32(len(props)))
	b := []byte{0xFE, 0xFF, 0, 0}
	b = le.AppendUint32(b, 0x00020006) // the OS: Windows NT, as Word writes
	b = append(b, make([]byte, 16)...)
	b = le.AppendUint32(b, 1)
	fmtid := []byte{0xE0, 0x85, 0x9F, 0xF2, 0xF9, 0x4F, 0x68, 0x10, 0xAB, 0x91, 0x08, 0x00, 0x2B, 0x27, 0xB3, 0xD9}
	b = append(b, fmtid...)
	b = le.AppendUint32(b, 48)
	return append(b, sec...)
}
