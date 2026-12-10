package doc

import (
	"errors"
	"sort"
)

// piece is a run of characters of the text, stored together in the
// WordDocument stream ([MS-DOC] 2.9.177 Pcd).
type piece struct {
	cpStart, cpEnd int
	fc             int  // byte offset of the first character
	compressed     bool // 8-bit characters, else UTF-16
	prm            uint16
}

// clx is the piece table and the property modifiers the pieces name.
type clx struct {
	pieces []piece
	prcs   [][]byte // grpprls of the Prc, by index
}

func parseClx(b []byte) (*clx, error) {
	c := &clx{}
	for i := 0; i < len(b); {
		switch b[i] {
		case 0x01:
			if i+3 > len(b) {
				return nil, errors.New("doc: Prc cut short")
			}
			n := int(int16(le.Uint16(b[i+1:])))
			if n < 0 || i+3+n > len(b) {
				return nil, errors.New("doc: Prc cut short")
			}
			c.prcs = append(c.prcs, b[i+3:i+3+n])
			i += 3 + n
		case 0x02:
			if i+5 > len(b) {
				return nil, errors.New("doc: Pcdt cut short")
			}
			lcb := int(le.Uint32(b[i+1:]))
			if i+5+lcb > len(b) || lcb < 4 {
				return nil, errors.New("doc: Pcdt cut short")
			}
			c.pieces = parsePlcPcd(b[i+5 : i+5+lcb])
			return c, nil
		default:
			return nil, errors.New("doc: bad piece table")
		}
	}
	return nil, errors.New("doc: no piece table")
}

func parsePlcPcd(b []byte) []piece {
	n := (len(b) - 4) / 12
	ps := make([]piece, 0, n)
	for i := 0; i < n; i++ {
		pcd := b[(n+1)*4+i*8:]
		fc := le.Uint32(pcd[2:])
		p := piece{cpStart: int(le.Uint32(b[i*4:])), cpEnd: int(le.Uint32(b[i*4+4:])), prm: le.Uint16(pcd[6:])}
		p.compressed = fc&0x40000000 != 0
		p.fc = int(fc & 0x3FFFFFFF)
		if p.compressed {
			p.fc /= 2
		}
		ps = append(ps, p)
	}
	return ps
}

// cp1252 are the characters 0x80–0x9F of a compressed piece ([MS-DOC]
// 2.4.1); other bytes are Latin-1.
var cp1252 = [32]uint16{
	0x20AC, 0x81, 0x201A, 0x0192, 0x201E, 0x2026, 0x2020, 0x2021, 0x02C6, 0x2030, 0x0160, 0x2039, 0x0152, 0x8D, 0x017D, 0x8F,
	0x90, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014, 0x02DC, 0x2122, 0x0161, 0x203A, 0x0153, 0x9D, 0x017E, 0x0178,
}

// char is one character position: its UTF-16 unit, where it is stored
// and the piece it is in.
type char struct {
	u     uint16
	fc    int
	piece int
}

// chars are the text's characters by CP, from the pieces.
func (c *clx) chars(wd []byte) []char {
	var out []char
	for pi, p := range c.pieces {
		for cp := p.cpStart; cp < p.cpEnd; cp++ {
			k := cp - p.cpStart
			if p.compressed {
				at := p.fc + k
				if at >= len(wd) {
					return out
				}
				u := uint16(wd[at])
				if u >= 0x80 && u < 0xA0 {
					u = cp1252[u-0x80]
				}
				out = append(out, char{u: u, fc: at, piece: pi})
				continue
			}
			at := p.fc + 2*k
			if at+2 > len(wd) {
				return out
			}
			out = append(out, char{u: le.Uint16(wd[at:]), fc: at, piece: pi})
		}
	}
	return out
}

// sprm is one property modifier: its operation code and operand.
type sprm struct {
	op  uint16
	arg []byte
}

// The sprms this reader knows ([MS-DOC] 2.6).
const (
	sprmCFBold        = 0x0835
	sprmCFItalic      = 0x0836
	sprmCFStrike      = 0x0837
	sprmCFVanish      = 0x083C
	sprmCFDStrike     = 0x2A53
	sprmCKul          = 0x2A3E
	sprmCIss          = 0x2A48
	sprmCIstd         = 0x4A30
	sprmCHps          = 0x4A43
	sprmPIstd         = 0x4600
	sprmPHugePapx     = 0x6646
	sprmPIlvl         = 0x260A
	sprmPIlfo         = 0x460B
	sprmPFInTable     = 0x2416
	sprmPFTtp         = 0x2417
	sprmPFInnerTtp    = 0x244C
	sprmPItap         = 0x6649
	sprmPJc80         = 0x2403
	sprmPJc           = 0x2461
	sprmPFKeepFollow  = 0x2406
	sprmPFPageBreakBf = 0x2407
	sprmPDyaBefore    = 0xA413
	sprmPDyaAfter     = 0xA414
	sprmPDxaLeft80    = 0x840F
	sprmPDxaLeft      = 0x845E
	sprmPDxaLeft180   = 0x8411
	sprmPDxaLeft1     = 0x8460
	sprmPDxaRight80   = 0x840E
	sprmPDxaRight     = 0x845D
	sprmTTableHeader  = 0x3404
	sprmTDefTable     = 0xD608
	sprmPChgTabs      = 0xC615
)

// operandSize is the bytes of a sprm's operand by its spra; -1 is
// variable.
var operandSize = [8]int{1, 1, 2, 4, 2, 2, -1, 3}

// sprms splits a grpprl into its sprms (stopping at anything cut short).
func sprms(g []byte) []sprm {
	var out []sprm
	for i := 0; i+2 <= len(g); {
		op := le.Uint16(g[i:])
		i += 2
		n := operandSize[op>>13]
		if n < 0 {
			if i >= len(g) {
				break
			}
			switch op {
			case sprmTDefTable:
				if i+2 > len(g) {
					return out
				}
				n = int(le.Uint16(g[i:])) - 1
				i += 2
			default:
				n = int(g[i])
				i++
			}
		}
		if n < 0 || i+n > len(g) {
			break
		}
		out = append(out, sprm{op, g[i : i+n]})
		i += n
	}
	return out
}

// val is a sprm's operand as a number.
func (s sprm) val() int {
	switch len(s.arg) {
	case 0:
		return 0
	case 1:
		return int(s.arg[0])
	case 2, 3:
		return int(int16(le.Uint16(s.arg)))
	}
	return int(int32(le.Uint32(s.arg)))
}

// fkpRun is a run of the WordDocument stream that one PAPX or CHPX
// covers: [start, end) in bytes.
type fkpRun struct {
	start, end int
	istd       int // a PAPX's style
	grpprl     []byte
}

// readBte reads a PlcBtePapx or PlcBteChpx and the FKP pages it names.
func readBte(plc, wd []byte, papx bool) []fkpRun {
	if len(plc) < 4 {
		return nil
	}
	n := (len(plc) - 4) / 8
	var runs []fkpRun
	for i := 0; i < n; i++ {
		pn := int(le.Uint32(plc[(n+1)*4+i*4:]) & 0x3FFFFF)
		if (pn+1)*512 > len(wd) {
			continue
		}
		page := wd[pn*512 : (pn+1)*512]
		if papx {
			runs = append(runs, papxFkp(page)...)
		} else {
			runs = append(runs, chpxFkp(page)...)
		}
	}
	sort.SliceStable(runs, func(i, j int) bool { return runs[i].start < runs[j].start })
	return runs
}

func chpxFkp(page []byte) []fkpRun {
	crun := int(page[511])
	if (crun+1)*4+crun > 511 {
		return nil
	}
	var runs []fkpRun
	for i := 0; i < crun; i++ {
		r := fkpRun{start: int(le.Uint32(page[i*4:])), end: int(le.Uint32(page[i*4+4:]))}
		if off := int(page[(crun+1)*4+i]) * 2; off > 0 && off < 511 {
			cb := int(page[off])
			if off+1+cb <= 511 {
				r.grpprl = page[off+1 : off+1+cb]
			}
		}
		runs = append(runs, r)
	}
	return runs
}

func papxFkp(page []byte) []fkpRun {
	crun := int(page[511])
	if (crun+1)*4+crun*13 > 511 {
		return nil
	}
	var runs []fkpRun
	for i := 0; i < crun; i++ {
		r := fkpRun{start: int(le.Uint32(page[i*4:])), end: int(le.Uint32(page[i*4+4:]))}
		if off := int(page[(crun+1)*4+i*13]) * 2; off > 0 && off < 510 {
			cb, at := int(page[off]), off+1
			n := 2*cb - 1
			if cb == 0 {
				n, at = 2*int(page[off+1]), off+2
			}
			if n >= 2 && at+n <= 511 {
				r.istd = int(le.Uint16(page[at:]))
				r.grpprl = page[at+2 : at+n]
			}
		}
		runs = append(runs, r)
	}
	return runs
}

// find is the run holding byte fc (nil if none).
func find(runs []fkpRun, fc int) *fkpRun {
	i := sort.Search(len(runs), func(i int) bool { return runs[i].end > fc })
	if i < len(runs) && runs[i].start <= fc {
		return &runs[i]
	}
	return nil
}
