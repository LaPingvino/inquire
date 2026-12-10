package doc

import (
	"bytes"
	"encoding/binary"
	"unicode/utf16"
)

// A test-only writer of minimal Word 97 files: a compound file with a
// WordDocument stream (FIB, text in an 8-bit and a 16-bit piece, one
// CHPX and one PAPX FKP page) and a 1Table stream (style sheet, piece
// table, bin tables, lists, footnotes). It follows [MS-DOC] as the
// reader does, so real files are checked separately (real_test.go).

type tRun struct {
	text   string
	grpprl []byte // CHPX
}

type tPara struct {
	runs   []tRun
	end    uint16 // 0x0D, or 0x07 for a cell
	istd   uint16
	grpprl []byte // PAPX
}

type tStyle struct {
	istd       int
	sti, stk   int
	base       int
	name       string
	papx, chpx []byte
}

type tDoc struct {
	paras   []tPara
	notes   []tPara // footnote text (each starts with 0x02)
	split   int     // paragraphs before this go into the 8-bit piece
	styles  []tStyle
	nFib    uint16
	flags   uint16
	noLists bool
}

func u16(b *bytes.Buffer, v int) { _ = binary.Write(b, binary.LittleEndian, uint16(v)) }
func u32(b *bytes.Buffer, v int) { _ = binary.Write(b, binary.LittleEndian, uint32(v)) }

func sp(op uint16, arg ...byte) []byte { return append([]byte{byte(op), byte(op >> 8)}, arg...) }

func cat(bs ...[]byte) []byte { return bytes.Join(bs, nil) }

// fcRun is a stretch of the WordDocument stream with its properties.
type fcRun struct {
	start, end int
	istd       uint16
	grpprl     []byte
}

// units are a paragraph's characters, its mark last.
func (p tPara) units() []uint16 {
	var u []uint16
	for _, r := range p.runs {
		u = append(u, utf16.Encode([]rune(r.text))...)
	}
	return append(u, p.end)
}

//nolint:funlen // one file laid out
func (d tDoc) build() []byte {
	if d.nFib == 0 {
		d.nFib = 0xC1
	}
	wd := make([]byte, 1024) // the FIB, filled in at the end
	var chpx, papx []fcRun
	cp := 0
	var ccpText int
	var pieces []tPiece
	write := func(ps []tPara, compressed bool) {
		if len(ps) == 0 {
			return
		}
		for len(wd)%2 == 1 {
			wd = append(wd, 0)
		}
		pieces = append(pieces, tPiece{cp, len(wd), compressed})
		for _, p := range ps {
			pstart := len(wd)
			for ri, r := range p.runs {
				rs := len(wd)
				for _, u := range utf16.Encode([]rune(r.text)) {
					wd = appendUnit(wd, u, compressed)
					cp++
				}
				if ri == len(p.runs)-1 {
					wd = appendUnit(wd, p.end, compressed)
					cp++
				}
				chpx = append(chpx, fcRun{start: rs, end: len(wd), grpprl: r.grpprl})
			}
			if len(p.runs) == 0 {
				rs := len(wd)
				wd = appendUnit(wd, p.end, compressed)
				cp++
				chpx = append(chpx, fcRun{start: rs, end: len(wd)})
			}
			papx = append(papx, fcRun{start: pstart, end: len(wd), istd: p.istd, grpprl: p.grpprl})
		}
	}
	write(d.paras[:d.split], true)
	write(d.paras[d.split:], false)
	ccpText = cp
	write(d.notes, false)
	ccpFtn := cp - ccpText
	if len(d.notes) > 0 { // the subdocument's extra paragraph mark
		write([]tPara{{end: 0x0D}}, false)
		ccpFtn = cp - ccpText
	}
	pieces = append(pieces, tPiece{cp: cp})
	for len(wd)%512 != 0 {
		wd = append(wd, 0)
	}
	pnChpx := len(wd) / 512
	wd = append(wd, chpxPage(fill(chpx))...)
	pnPapx := len(wd) / 512
	wd = append(wd, papxPage(fill(papx))...)

	// the table stream
	var tb bytes.Buffer
	fcs := make([][2]int, 93)
	put := func(i int, data []byte) {
		fcs[i] = [2]int{tb.Len(), len(data)}
		tb.Write(data)
	}
	put(fcStshf, d.stsh())
	put(fcClx, clxOf(pieces))
	put(fcPlcfBteChpx, bte(chpx[0].start, chpx[len(chpx)-1].end, pnChpx))
	put(fcPlcfBtePapx, bte(papx[0].start, papx[len(papx)-1].end, pnPapx))
	if !d.noLists {
		lst, lvls := listsOf()
		put(fcPlfLst, lst)
		tb.Write(lvls) // the LVLs follow the PlfLst
		put(fcPlfLfo, lfosOf())
	}
	if len(d.notes) > 0 {
		put(fcPlcffndRef, d.noteRefs())
		var txt bytes.Buffer
		at := 0
		for _, n := range d.notes {
			u32(&txt, at)
			at += len(n.units())
		}
		u32(&txt, at)
		u32(&txt, at+1)
		put(fcPlcffndTxt, txt.Bytes())
	}
	for tb.Len() < 4096 {
		tb.WriteByte(0)
	}
	fibInto(wd, d, ccpText, ccpFtn, fcs)
	for len(wd) < 4096 {
		wd = append(wd, 0)
	}
	return compound(map[string][]byte{"WordDocument": wd, "1Table": tb.Bytes()})
}

func appendUnit(wd []byte, u uint16, compressed bool) []byte {
	if compressed {
		return append(wd, byte(u))
	}
	return append(wd, byte(u), byte(u>>8))
}

// fill closes the gaps between runs with runs without properties.
func fill(rs []fcRun) []fcRun {
	var out []fcRun
	for i, r := range rs {
		if i > 0 && out[len(out)-1].end < r.start {
			out = append(out, fcRun{start: out[len(out)-1].end, end: r.start})
		}
		out = append(out, r)
	}
	return out
}

func chpxPage(rs []fcRun) []byte {
	page := make([]byte, 512)
	crun := len(rs)
	for i, r := range rs {
		binary.LittleEndian.PutUint32(page[i*4:], uint32(r.start))
	}
	binary.LittleEndian.PutUint32(page[crun*4:], uint32(rs[crun-1].end))
	at := 511
	for i, r := range rs {
		if len(r.grpprl) == 0 {
			continue
		}
		at -= 1 + len(r.grpprl)
		at &^= 1
		page[at] = byte(len(r.grpprl))
		copy(page[at+1:], r.grpprl)
		page[(crun+1)*4+i] = byte(at / 2)
	}
	page[511] = byte(crun)
	return page
}

func papxPage(rs []fcRun) []byte {
	page := make([]byte, 512)
	crun := len(rs)
	for i, r := range rs {
		binary.LittleEndian.PutUint32(page[i*4:], uint32(r.start))
	}
	binary.LittleEndian.PutUint32(page[crun*4:], uint32(rs[crun-1].end))
	at := 511
	for i, r := range rs {
		g := cat([]byte{byte(r.istd), byte(r.istd >> 8)}, r.grpprl)
		if len(g)%2 == 1 {
			g = append(g, 0)
		}
		at -= 2 + len(g)
		at &^= 1
		page[at], page[at+1] = 0, byte(len(g)/2)
		copy(page[at+2:], g)
		page[(crun+1)*4+i*13] = byte(at / 2)
	}
	page[511] = byte(crun)
	return page
}

func bte(first, last, pn int) []byte {
	var b bytes.Buffer
	u32(&b, first)
	u32(&b, last)
	u32(&b, pn)
	return b.Bytes()
}

// tPiece is where a piece starts; the last only ends the table.
type tPiece struct {
	cp, fc     int
	compressed bool
}

func clxOf(pieces []tPiece) []byte {
	var cps, pcds bytes.Buffer
	for _, p := range pieces[:len(pieces)-1] {
		u32(&cps, p.cp)
		u16(&pcds, 0)
		if p.compressed {
			u32(&pcds, p.fc*2|0x40000000)
		} else {
			u32(&pcds, p.fc)
		}
		u16(&pcds, 0)
	}
	u32(&cps, pieces[len(pieces)-1].cp)
	plc := cat(cps.Bytes(), pcds.Bytes())
	var b bytes.Buffer
	b.Write([]byte{0x01})
	u16(&b, 2)
	b.Write([]byte{0, 0}) // an empty Prc first, as Word writes some
	b.WriteByte(0x02)
	u32(&b, len(plc))
	b.Write(plc)
	return b.Bytes()
}

func (d tDoc) stsh() []byte {
	n := 0
	for _, s := range d.styles {
		n = max(n, s.istd+1)
	}
	var b bytes.Buffer
	u16(&b, 18)
	u16(&b, n)  // cstd
	u16(&b, 10) // cbSTDBaseInFile
	for i := 0; i < 7; i++ {
		u16(&b, 0)
	}
	byIstd := map[int]tStyle{}
	for _, s := range d.styles {
		byIstd[s.istd] = s
	}
	for i := 0; i < n; i++ {
		s, ok := byIstd[i]
		if !ok {
			u16(&b, 0)
			continue
		}
		var st bytes.Buffer
		u16(&st, s.sti)
		u16(&st, s.stk|s.base<<4)
		cupx := 1
		if s.stk == stkPara {
			cupx = 2
		}
		u16(&st, cupx|istdNil<<4)
		u16(&st, 0)
		u16(&st, 0)
		name := utf16.Encode([]rune(s.name))
		u16(&st, len(name))
		for _, c := range name {
			u16(&st, int(c))
		}
		u16(&st, 0)
		upx := func(g []byte) {
			if st.Len()%2 == 1 {
				st.WriteByte(0)
			}
			u16(&st, len(g))
			st.Write(g)
		}
		if s.stk == stkPara {
			upx(cat([]byte{byte(i), byte(i >> 8)}, s.papx))
		}
		upx(s.chpx)
		if st.Len()%2 == 1 {
			st.WriteByte(0)
		}
		u16(&b, st.Len())
		b.Write(st.Bytes())
	}
	return b.Bytes()
}

// listsOf are two simple lists: lsid 100 numbered, 200 bulleted.
func listsOf() (lst, lvls []byte) {
	var b, l bytes.Buffer
	u16(&b, 2)
	for _, id := range []int{100, 200} {
		u32(&b, id)
		u32(&b, 0)
		for i := 0; i < 9; i++ {
			u16(&b, istdNil)
		}
		b.WriteByte(1) // fSimpleList
		b.WriteByte(0)
	}
	for _, nfc := range []byte{0, nfcBullet} {
		lvl := make([]byte, 28)
		binary.LittleEndian.PutUint32(lvl, 1)
		lvl[4] = nfc
		l.Write(lvl)
		u16(&l, 2)
		u16(&l, 0)
		u16(&l, '.')
	}
	return b.Bytes(), l.Bytes()
}

func lfosOf() []byte {
	var b bytes.Buffer
	u32(&b, 2)
	for _, id := range []int{100, 200} {
		u32(&b, id)
		b.Write(make([]byte, 12))
	}
	return b.Bytes()
}

// noteRefs is PlcffndRef: the CPs of the 0x02 marks in the main text.
func (d tDoc) noteRefs() []byte {
	var cps []int
	cp := 0
	for _, p := range d.paras {
		for _, u := range p.units() {
			if u == chNoteRef {
				cps = append(cps, cp)
			}
			cp++
		}
	}
	var b bytes.Buffer
	for _, c := range cps {
		u32(&b, c)
	}
	u32(&b, cp)
	for range cps {
		u16(&b, 1)
	}
	return b.Bytes()
}

func fibInto(wd []byte, d tDoc, ccpText, ccpFtn int, fcs [][2]int) {
	var b bytes.Buffer
	u16(&b, wIdent)
	u16(&b, int(d.nFib))
	u16(&b, 0)
	u16(&b, 0x0409)
	u16(&b, 0)
	u16(&b, int(d.flags|fWhichTblStm))
	b.Write(make([]byte, 32-b.Len()))
	u16(&b, 14)
	b.Write(make([]byte, 28))
	u16(&b, 22)
	lw := make([]int, 22)
	lw[lwCcpText], lw[lwCcpFtn] = ccpText, ccpFtn
	for _, v := range lw {
		u32(&b, v)
	}
	u16(&b, len(fcs))
	for _, p := range fcs {
		u32(&b, p[0])
		u32(&b, p[1])
	}
	copy(wd, b.Bytes())
}

// compound is a version 3 compound file of the streams (each 4096 bytes
// or more, so none is in the mini stream).
func compound(streams map[string][]byte) []byte {
	names := []string{"WordDocument", "1Table"}
	var data bytes.Buffer
	fat := []uint32{0xFFFFFFFD, 0xFFFFFFFE} // the FAT sector, the directory
	starts := map[string]int{}
	next := 2
	for _, n := range names {
		s := streams[n]
		for len(s)%512 != 0 {
			s = append(s, 0)
		}
		starts[n] = next
		k := len(s) / 512
		for i := 0; i < k; i++ {
			if i == k-1 {
				fat = append(fat, 0xFFFFFFFE)
			} else {
				fat = append(fat, uint32(next+i+1))
			}
		}
		next += k
		data.Write(s)
	}
	var out bytes.Buffer
	h := make([]byte, 512)
	copy(h, []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1})
	le16 := binary.LittleEndian.PutUint16
	le32 := binary.LittleEndian.PutUint32
	le16(h[0x18:], 0x3E)
	le16(h[0x1A:], 3)
	le16(h[0x1C:], 0xFFFE)
	le16(h[0x1E:], 9)
	le16(h[0x20:], 6)
	le32(h[0x2C:], 1)
	le32(h[0x30:], 1)
	le32(h[0x38:], 4096)
	le32(h[0x3C:], 0xFFFFFFFE)
	le32(h[0x44:], 0xFFFFFFFE)
	for i := 0; i < 109; i++ {
		le32(h[0x4C+i*4:], 0xFFFFFFFF)
	}
	le32(h[0x4C:], 0)
	out.Write(h)
	fs := make([]byte, 512)
	for i := range fs {
		fs[i] = 0xFF
	}
	for i, v := range fat {
		le32(fs[i*4:], v)
	}
	out.Write(fs)
	dir := make([]byte, 512)
	entry := func(i int, name string, typ byte, start, size int, child int) {
		e := dir[i*128:]
		u := utf16.Encode([]rune(name))
		for k, c := range u {
			le16(e[k*2:], c)
		}
		le16(e[64:], uint16(len(u)*2+2))
		e[66] = typ
		le32(e[68:], 0xFFFFFFFF)
		le32(e[72:], 0xFFFFFFFF)
		le32(e[76:], uint32(child))
		le32(e[116:], uint32(start))
		le32(e[120:], uint32(size))
	}
	entry(0, "Root Entry", 5, 0xFFFFFFFE, 0, 1)
	for i, n := range names {
		entry(i+1, n, 2, starts[n], len(streams[n]), 0xFFFFFFFF)
	}
	le32(dir[128+72:], 2) // WordDocument's right sibling: 1Table
	out.Write(dir)
	out.Write(data.Bytes())
	return out.Bytes()
}
