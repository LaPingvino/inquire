package doc

import (
	"strings"
	"unicode/utf16"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"

	"github.com/LaPingvino/inquire/internal/cfb"
)

// Property ids of the summary information ([MS-OLEPS] 2.25).
const (
	pidCodepage = 1
	pidTitle    = 2
	pidAuthor   = 4
	vtI2        = 2
	vtLPSTR     = 30
	vtLPWSTR    = 31
)

var codepages = map[int]encoding.Encoding{
	1250: charmap.Windows1250, 1251: charmap.Windows1251, 1252: charmap.Windows1252, 1253: charmap.Windows1253,
	1254: charmap.Windows1254, 1255: charmap.Windows1255, 1256: charmap.Windows1256, 1257: charmap.Windows1257,
	1258: charmap.Windows1258, 874: charmap.Windows874, 437: charmap.CodePage437, 850: charmap.CodePage850,
	28591: charmap.ISO8859_1, 28592: charmap.ISO8859_2,
}

// summary is the title and author of the summary information stream
// ("" when absent).
func summary(f *cfb.File) (title, author string) {
	b, err := f.Stream("\x05SummaryInformation")
	if err != nil || len(b) < 48 {
		return "", ""
	}
	sec := int(le.Uint32(b[44:]))
	if sec+8 > len(b) {
		return "", ""
	}
	n := int(le.Uint32(b[sec+4:]))
	props := map[int]int{}
	for i := 0; i < n && sec+8+i*8+8 <= len(b); i++ {
		props[int(le.Uint32(b[sec+8+i*8:]))] = sec + int(le.Uint32(b[sec+8+i*8+4:]))
	}
	cp := 1252
	if at, ok := props[pidCodepage]; ok && at+6 <= len(b) && le.Uint32(b[at:]) == vtI2 {
		cp = int(le.Uint16(b[at+4:]))
	}
	str := func(pid int) string {
		at, ok := props[pid]
		if !ok || at+8 > len(b) {
			return ""
		}
		return propString(b[at:], cp)
	}
	return str(pidTitle), str(pidAuthor)
}

func propString(b []byte, cp int) string {
	typ, cnt := le.Uint32(b), int(le.Uint32(b[4:]))
	switch typ {
	case vtLPSTR:
		if 8+cnt > len(b) {
			return ""
		}
		raw := b[8 : 8+cnt]
		if cp == 1200 { // UTF-16 in an LPSTR
			u := make([]uint16, len(raw)/2)
			for i := range u {
				u[i] = le.Uint16(raw[i*2:])
			}
			return clean(string(utf16.Decode(u)))
		}
		if cp == 65001 {
			return clean(string(raw))
		}
		enc, ok := codepages[cp]
		if !ok {
			enc = charmap.Windows1252
		}
		s, err := enc.NewDecoder().String(string(raw))
		if err != nil {
			return ""
		}
		return clean(s)
	case vtLPWSTR:
		if 8+cnt*2 > len(b) {
			return ""
		}
		u := make([]uint16, cnt)
		for i := range u {
			u[i] = le.Uint16(b[8+i*2:])
		}
		return clean(string(utf16.Decode(u)))
	}
	return ""
}

func clean(s string) string { return strings.TrimSpace(strings.TrimRight(s, "\x00")) }
