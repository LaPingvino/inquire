package rtf

import (
	"unicode/utf8"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/korean"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
)

// codePages are the Windows and DOS code pages \ansicpg and \cpg name.
var codePages = map[int]encoding.Encoding{
	437: charmap.CodePage437, 850: charmap.CodePage850, 852: charmap.CodePage852, 855: charmap.CodePage855,
	860: charmap.CodePage860, 862: charmap.CodePage862, 863: charmap.CodePage863, 865: charmap.CodePage865,
	866: charmap.CodePage866, 874: charmap.Windows874,
	1250: charmap.Windows1250, 1251: charmap.Windows1251, 1252: charmap.Windows1252, 1253: charmap.Windows1253,
	1254: charmap.Windows1254, 1255: charmap.Windows1255, 1256: charmap.Windows1256, 1257: charmap.Windows1257,
	1258: charmap.Windows1258, 10000: charmap.Macintosh, 10007: charmap.MacintoshCyrillic,
	932: japanese.ShiftJIS, 936: simplifiedchinese.GBK, 949: korean.EUCKR, 950: traditionalchinese.Big5,
	28591: charmap.ISO8859_1, 28592: charmap.ISO8859_2, 28595: charmap.ISO8859_5, 28597: charmap.ISO8859_7,
}

// charsetPages are the code pages of a font's \fcharset.
var charsetPages = map[int]int{
	0: 1252, 77: 10000, 128: 932, 129: 949, 134: 936, 136: 950, 161: 1253, 162: 1254, 163: 1258,
	177: 1255, 178: 1256, 186: 1257, 204: 1251, 222: 874, 238: 1250, 254: 437, 255: 850,
}

// decode is bytes in a code page as text (Windows-1252 when unknown).
func decode(b []byte, cp int) string {
	if len(b) == 0 {
		return ""
	}
	enc := codePages[cp]
	if enc == nil {
		enc = charmap.Windows1252
	}
	out, err := enc.NewDecoder().Bytes(b)
	if err != nil {
		out, _ = charmap.Windows1252.NewDecoder().Bytes(b)
	}
	return string(out)
}

// encoder is the text writer's: ASCII as itself, the rest as \uN with
// a ? for readers that know no Unicode.
func appendText(dst []byte, s string) []byte {
	for _, r := range s {
		switch {
		case r == '\\' || r == '{' || r == '}':
			dst = append(dst, '\\', byte(r))
		case r == '\t':
			dst = append(dst, `\tab `...)
		case r == '\n':
			dst = append(dst, `\line `...)
		case r == '\u00a0':
			dst = append(dst, `\~`...)
		case r == '\u00ad':
			dst = append(dst, `\-`...)
		case r == '\u2011':
			dst = append(dst, `\_`...)
		case r < 0x20:
		case r < 0x80:
			dst = append(dst, byte(r))
		case r == utf8.RuneError:
			dst = append(dst, '?')
		case r > 0xFFFF:
			r -= 0x10000
			dst = appendU(dst, 0xD800+(r>>10))
			dst = appendU(dst, 0xDC00+(r&0x3FF))
		default:
			dst = appendU(dst, r)
		}
	}
	return dst
}

func appendU(dst []byte, r rune) []byte {
	v := int(r)
	if v > 32767 {
		v -= 65536
	}
	dst = append(dst, `\u`...)
	dst = appendInt(dst, v)
	return append(dst, " ?"...) // the space ends the number, as Word and pandoc read it best
}

func appendInt(dst []byte, v int) []byte {
	if v < 0 {
		dst = append(dst, '-')
		v = -v
	}
	var buf [20]byte
	i := len(buf)
	for {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
		if v == 0 {
			break
		}
	}
	return append(dst, buf[i:]...)
}
