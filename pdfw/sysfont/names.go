package sysfont

import (
	"encoding/binary"
	"strings"
	"unicode/utf16"
)

// ReadNames are a name table's names by ID: Windows's (Unicode) where
// there are, else Macintosh's (Roman, read as ASCII); English first.
func ReadNames(t []byte) map[int]string {
	be := binary.BigEndian
	out := map[int]string{}
	if len(t) < 6 {
		return out
	}
	n, strOff := int(be.Uint16(t[2:])), int(be.Uint16(t[4:]))
	rank := map[int]int{}
	for i := range n {
		rec := 6 + 12*i
		if len(t) < rec+12 {
			break
		}
		plat, enc, lang := be.Uint16(t[rec:]), be.Uint16(t[rec+2:]), be.Uint16(t[rec+4:])
		id, length, off := int(be.Uint16(t[rec+6:])), int(be.Uint16(t[rec+8:])), int(be.Uint16(t[rec+10:]))
		if strOff+off+length > len(t) {
			continue
		}
		raw := t[strOff+off : strOff+off+length]
		var s string
		r := 0
		switch {
		case plat == 3 && (enc == 1 || enc == 10) || plat == 0:
			u := make([]uint16, len(raw)/2)
			for j := range u {
				u[j] = be.Uint16(raw[2*j:])
			}
			s = string(utf16.Decode(u))
			r = 3
			if plat == 3 && lang == 0x409 || plat == 0 {
				r = 4
			}
		case plat == 1 && enc == 0:
			s = string(raw)
			r = 1
			if lang == 0 {
				r = 2
			}
		default:
			continue
		}
		if s = strings.TrimSpace(s); s != "" && r > rank[id] {
			out[id], rank[id] = s, r
		}
	}
	return out
}
