package doc

import (
	"encoding/binary"
	"errors"
	"fmt"
)

var le = binary.LittleEndian

// The FibRgFcLcb97 pairs this reader uses, by index ([MS-DOC] 2.5.6).
const (
	fcStshf       = 1
	fcPlcffndRef  = 2
	fcPlcffndTxt  = 3
	fcPlcfBteChpx = 12
	fcPlcfBtePapx = 13
	fcSttbfFfn    = 15
	fcPlcfSed     = 6
	fcPlcfHdd     = 11
	fcClx         = 33
	fcPlcfendRef  = 46
	fcPlcfendTxt  = 47
	fcPlfLst      = 73
	fcPlfLfo      = 74
)

// FibRgLw97 counts, by index.
const (
	lwCcpText = 3
	lwCcpFtn  = 4
	lwCcpHdd  = 5
	lwCcpMcr  = 6
	lwCcpAtn  = 7
	lwCcpEdn  = 8
)

// fib is the File Information Block at the start of the WordDocument
// stream: where everything else is.
type fib struct {
	nFib  uint16
	flags uint16
	lw    []int32
	fcLcb []uint32 // fc, lcb pairs
}

const (
	fEncrypted    = 0x0100
	fWhichTblStm  = 0x0200
	fObfuscated   = 0x8000
	wIdent        = 0xA5EC
	nFibWord97Min = 0x00C0
)

func parseFIB(wd []byte) (*fib, error) {
	if len(wd) < 34 || le.Uint16(wd) != wIdent {
		return nil, errors.New("doc: no Word document (bad FIB)")
	}
	f := &fib{nFib: le.Uint16(wd[2:]), flags: le.Uint16(wd[10:])}
	if f.nFib < nFibWord97Min {
		return nil, fmt.Errorf("doc: a Word 6/95 file (nFib %#x): only Word 97 and later are read", f.nFib)
	}
	if f.flags&fEncrypted != 0 {
		return nil, errors.New("doc: the document is encrypted (password protected)")
	}
	off := 32
	csw := int(le.Uint16(wd[off:]))
	off += 2 + csw*2
	if off+2 > len(wd) {
		return nil, errors.New("doc: FIB cut short")
	}
	cslw := int(le.Uint16(wd[off:]))
	off += 2
	if off+cslw*4+2 > len(wd) {
		return nil, errors.New("doc: FIB cut short")
	}
	for i := 0; i < cslw; i++ {
		f.lw = append(f.lw, int32(le.Uint32(wd[off+i*4:])))
	}
	off += cslw * 4
	cb := int(le.Uint16(wd[off:]))
	off += 2
	for i := 0; i < cb*2 && off+i*4+4 <= len(wd); i++ {
		f.fcLcb = append(f.fcLcb, le.Uint32(wd[off+i*4:]))
	}
	return f, nil
}

// count is a FibRgLw97 value (0 when absent or negative).
func (f *fib) count(i int) int {
	if i >= len(f.lw) || f.lw[i] < 0 {
		return 0
	}
	return int(f.lw[i])
}

// part is the bytes the FIB's pair i points at in the table stream (nil
// when empty or outside it).
func (f *fib) part(table []byte, i int) []byte {
	if 2*i+1 >= len(f.fcLcb) {
		return nil
	}
	fc, lcb := f.fcLcb[2*i], f.fcLcb[2*i+1]
	if lcb == 0 || uint64(fc)+uint64(lcb) > uint64(len(table)) {
		return nil
	}
	return table[fc : fc+lcb]
}

// tableStream is the name of the table stream the FIB chooses.
func (f *fib) tableStream() string {
	if f.flags&fWhichTblStm != 0 {
		return "1Table"
	}
	return "0Table"
}
