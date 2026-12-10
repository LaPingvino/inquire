package doc

// istdDefChar is the character style text has when none is set.
const istdDefChar = 10

// pieceSprms are the sprms a piece's Prm points at (Prm1; a Prm0's
// single sprm is left out).
func (d *reader) pieceSprms(pi int) []sprm {
	if pi < 0 || pi >= len(d.clx.pieces) {
		return nil
	}
	prm := d.clx.pieces[pi].prm
	if prm&1 == 0 {
		return nil
	}
	if i := int(prm >> 1); i < len(d.clx.prcs) {
		return sprms(d.clx.prcs[i])
	}
	return nil
}

// chp are a character's properties from its CHPX and its piece.
func (d *reader) chp(c char) chp {
	run := -1
	if r := find(d.chpx, c.fc); r != nil {
		run = r.start
	}
	key := [2]int{run, c.piece}
	if v, ok := d.chpCache[key]; ok {
		return v
	}
	v := chp{istd: istdDefChar}
	var sps []sprm
	if r := find(d.chpx, c.fc); r != nil {
		sps = sprms(r.grpprl)
	}
	sps = append(sps, d.pieceSprms(c.piece)...)
	for _, sp := range sps {
		d.charSprm(&v, sp)
	}
	d.chpCache[key] = v
	return v
}

// toggle is a toggle operand: 0 off, 1 on, 0x80 as the style, 0x81 the
// style's opposite.
func (d *reader) toggle(v int, istd int, op uint16) bool {
	switch v {
	case 0x80:
		return false // as the style: no mark of its own
	case 0x81:
		return !d.ss.charOn(istd, op)
	}
	return v == 1
}

func (d *reader) charSprm(v *chp, sp sprm) {
	switch sp.op {
	case sprmCFBold:
		v.bold = d.toggle(sp.val(), v.istd, sp.op)
	case sprmCFItalic:
		v.italic = d.toggle(sp.val(), v.istd, sp.op)
	case sprmCFStrike, sprmCFDStrike:
		v.strike = d.toggle(sp.val(), v.istd, sp.op)
	case sprmCFVanish:
		v.vanish = d.toggle(sp.val(), v.istd, sp.op)
	case sprmCKul:
		v.underline = sp.val() != 0
	case sprmCIss:
		v.sup, v.sub = sp.val() == 1, sp.val() == 2
	case sprmCIstd:
		v.istd = int(le.Uint16(sp.arg))
	case sprmCPicLocation:
		if len(sp.arg) == 4 {
			v.pic = int(le.Uint32(sp.arg)) + 1
		}
	case sprmCFSpec:
		v.spec = sp.val() == 1
	}
}

// pap fills in a paragraph's properties from the PAPX of its mark.
func (d *reader) pap(c char, p *para) {
	var sps []sprm
	if r := find(d.papx, c.fc); r != nil {
		p.istd = r.istd
		sps = sprms(r.grpprl)
	}
	sps = append(sps, d.pieceSprms(c.piece)...)
	for _, sp := range sps {
		if sp.op == sprmPHugePapx { // the properties are in the Data stream
			sps = append(sps, d.hugePapx(sp)...)
		}
	}
	for _, sp := range sps {
		switch sp.op {
		case sprmPIstd:
			p.istd = int(le.Uint16(sp.arg))
		case sprmPFInTable:
			p.inTable = sp.val() != 0
		case sprmPItap:
			p.inTable = p.inTable || sp.val() > 0
		case sprmPFTtp:
			p.ttp = sp.val() != 0
		case sprmPFInnerTtp:
			p.innerTtp = sp.val() != 0
		case sprmPIlfo:
			p.ilfo = sp.val()
		case sprmPIlvl:
			p.ilvl = sp.val()
		case sprmTTableHeader:
			p.header = sp.val() != 0
		}
	}
	p.inTable = p.inTable || p.ttp || p.innerTtp // a row's end mark is in its table
}

// hugePapx are the sprms a sprmPHugePapx points at in the Data stream
// (a PrcData: their size, then them).
func (d *reader) hugePapx(sp sprm) []sprm {
	if len(sp.arg) < 4 {
		return nil
	}
	at := int(le.Uint32(sp.arg))
	if at < 0 || at+2 > len(d.data) {
		return nil
	}
	n := int(le.Uint16(d.data[at:]))
	if at+2+n > len(d.data) {
		return nil
	}
	return sprms(d.data[at+2 : at+2+n])
}
