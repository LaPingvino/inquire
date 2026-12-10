package doc

// level is a list level's numbering: its number format and first number.
type level struct {
	nfc   int // 23 is a bullet, 255 none
	start int
}

const (
	nfcBullet = 23
	nfcNone   = 255
)

// lists are the list definitions by list format override (ilfo, from 1).
type lists struct {
	byLsid map[int32][]level
	lfos   []int32 // lsid by ilfo-1
}

// parseLists reads PlfLst, the LVLs after it, and PlfLfo ([MS-DOC]
// 2.9.183, 2.9.150, 2.9.184).
func parseLists(table []byte, f *fib) *lists {
	l := &lists{byLsid: map[int32][]level{}}
	if 2*fcPlfLfo+1 >= len(f.fcLcb) {
		return l
	}
	fc, lcb := int(f.fcLcb[2*fcPlfLst]), int(f.fcLcb[2*fcPlfLst+1])
	if lcb >= 2 && fc+lcb <= len(table) {
		l.readLst(table, fc, lcb)
	}
	if lfo := f.part(table, fcPlfLfo); len(lfo) >= 4 {
		n := int(int32(le.Uint32(lfo)))
		for i := 0; i < n && 4+i*16+16 <= len(lfo); i++ {
			l.lfos = append(l.lfos, int32(le.Uint32(lfo[4+i*16:])))
		}
	}
	return l
}

func (l *lists) readLst(table []byte, fc, lcb int) {
	n := int(int16(le.Uint16(table[fc:])))
	if n < 0 || 2+n*28 > lcb {
		return
	}
	type lstf struct {
		lsid   int32
		simple bool
	}
	var defs []lstf
	for i := 0; i < n; i++ {
		b := table[fc+2+i*28:]
		defs = append(defs, lstf{lsid: int32(le.Uint32(b)), simple: b[26]&1 == 1})
	}
	at := fc + lcb
	for _, d := range defs {
		count := 9
		if d.simple {
			count = 1
		}
		var lv []level
		for k := 0; k < count; k++ {
			if at+28 > len(table) {
				return
			}
			b := table[at:]
			lv = append(lv, level{start: int(int32(le.Uint32(b))), nfc: int(b[4])})
			at += 28 + int(b[24]) + int(b[25])
			if at+2 > len(table) {
				return
			}
			at += 2 + 2*int(le.Uint16(table[at:]))
		}
		l.byLsid[d.lsid] = lv
	}
}

// level is the numbering of level ilvl of list format override ilfo
// (false: not a list).
func (l *lists) level(ilfo, ilvl int) (level, bool) {
	if ilfo <= 0 || ilfo > len(l.lfos) {
		return level{}, false
	}
	lv := l.byLsid[l.lfos[ilfo-1]]
	if len(lv) == 0 {
		return level{nfc: nfcBullet}, true
	}
	if ilvl >= len(lv) || ilvl < 0 {
		ilvl = len(lv) - 1
	}
	return lv[ilvl], true
}
