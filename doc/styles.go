package doc

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/style"
	"github.com/LaPingvino/inquire/units"
)

// std is a style of the style sheet ([MS-DOC] 2.9.260 STD).
type std struct {
	name       string
	sti        int
	stk        int // 1 paragraph, 2 character, 3 table, 4 numbering
	base       int // istd of the style it is based on (0x0FFF: none)
	papx, chpx []byte
}

const (
	stkPara      = 1
	stkChar      = 2
	istdNil      = 0x0FFF
	stiNormal    = 0
	stiDefPF     = 65 // Default Paragraph Font
	stiHyperlink = 85
)

// parseStsh reads the style sheet; styles are by istd (nil: empty slot).
func parseStsh(b []byte) []*std {
	if len(b) < 2 {
		return nil
	}
	cbStshi := int(le.Uint16(b))
	if 2+cbStshi > len(b) || cbStshi < 4 {
		return nil
	}
	stshi := b[2 : 2+cbStshi]
	cstd, cbBase := int(le.Uint16(stshi)), int(le.Uint16(stshi[2:]))
	var out []*std
	at := 2 + cbStshi
	for i := 0; i < cstd && at+2 <= len(b); i++ {
		cb := int(le.Uint16(b[at:]))
		at += 2
		if at+cb > len(b) {
			break
		}
		if cb == 0 {
			out = append(out, nil)
			continue
		}
		out = append(out, parseStd(b[at:at+cb], cbBase))
		at += cb
	}
	return out
}

func parseStd(b []byte, cbBase int) *std {
	if len(b) < 10 || cbBase < 10 || cbBase > len(b) {
		return nil
	}
	w1, w2 := le.Uint16(b), le.Uint16(b[2:])
	s := &std{sti: int(w1 & 0x0FFF), stk: int(w2 & 0x000F), base: int(w2 >> 4)}
	cupx := int(le.Uint16(b[4:]) & 0x000F)
	at := cbBase
	if at+2 > len(b) {
		return s
	}
	cch := int(le.Uint16(b[at:]))
	at += 2
	if at+cch*2 > len(b) {
		return s
	}
	u := make([]uint16, cch)
	for i := range u {
		u[i] = le.Uint16(b[at+i*2:])
	}
	s.name = string(utf16.Decode(u))
	at += cch*2 + 2 // the name's terminating null
	var upx [][]byte
	for i := 0; i < cupx; i++ {
		if at%2 == 1 {
			at++
		}
		if at+2 > len(b) {
			break
		}
		n := int(le.Uint16(b[at:]))
		at += 2
		if at+n > len(b) {
			break
		}
		upx = append(upx, b[at:at+n])
		at += n
	}
	switch {
	case s.stk == stkPara && len(upx) >= 2:
		if len(upx[0]) >= 2 {
			s.papx = upx[0][2:] // after the istd
		}
		s.chpx = upx[1]
	case s.stk == stkChar && len(upx) >= 1:
		s.chpx = upx[0]
	}
	return s
}

// id is the style's name as styles.toml has it: Word's built-in names
// in English whatever the language of the file, spaces left out.
func (s *std) id() string {
	switch {
	case s.sti == stiNormal:
		return "Normal"
	case s.sti >= 1 && s.sti <= 9:
		return "Heading" + strconv.Itoa(s.sti)
	case s.sti != stiUser:
		if n := builtinBySti(s.sti); n != "" {
			return n
		}
	}
	name, _, _ := strings.Cut(s.name, ",") // "Heading 1,h1": aliases after the comma
	return office.StyleName(strings.ReplaceAll(strings.TrimSpace(name), " ", ""))
}

// styleSheet holds the styles and finds what each one sets.
type styleSheet struct {
	stds  []*std
	fonts []string // the font table's names
}

func (ss *styleSheet) get(istd int) *std {
	if istd < 0 || istd >= len(ss.stds) {
		return nil
	}
	return ss.stds[istd]
}

// charOn is whether a toggle property is on in a style and the styles
// it is based on.
func (ss *styleSheet) charOn(istd int, op uint16) bool {
	for depth := 0; depth < 11; depth++ {
		s := ss.get(istd)
		if s == nil {
			return false
		}
		for _, sp := range sprms(s.chpx) {
			if sp.op == op {
				return sp.val()&1 == 1
			}
		}
		istd = s.base
	}
	return false
}

// props are what a style sets itself, as InQuire's style properties.
func (ss *styleSheet) props(s *std) *style.Props {
	p := &style.Props{}
	if b := ss.get(s.base); b != nil && s.base != istdNil {
		p.BasedOn = b.id()
	}
	for _, sp := range sprms(s.chpx) {
		charProp(p, sp, ss.fonts)
	}
	for _, sp := range sprms(s.papx) {
		paraProp(p, sp)
	}
	return p
}

func length(twips int) *units.Length { l := units.Length(float64(twips) / 20); return &l }

func charProp(p *style.Props, sp sprm, fonts []string) {
	on := sp.val() == 1
	switch sp.op {
	case sprmCRgFtc0:
		if i := int(le.Uint16(sp.arg)); i < len(fonts) && fonts[i] != "" {
			f := fonts[i]
			p.Font = &f
		}
	case sprmCCv:
		c := fmt.Sprintf("#%02x%02x%02x", sp.arg[0], sp.arg[1], sp.arg[2])
		p.Color = &c
	case sprmCIco:
		if i := sp.val(); i >= 1 && i <= len(palette) && p.Color == nil {
			c := fmt.Sprintf("#%02x%02x%02x", palette[i-1][0], palette[i-1][1], palette[i-1][2])
			p.Color = &c
		}
	case sprmCFBold:
		p.Bold = boolp(on)
	case sprmCFItalic:
		p.Italic = boolp(on)
	case sprmCFStrike, sprmCFDStrike:
		p.Strike = boolp(on)
	case sprmCKul:
		p.Underline = boolp(sp.val() != 0)
	case sprmCHps:
		l := units.Length(float64(le.Uint16(sp.arg)) / 2)
		p.Size = &l
	}
}

func boolp(b bool) *bool { return &b }

var aligns = map[int]string{0: "left", 1: "center", 2: "right", 3: "justify"}

func paraProp(p *style.Props, sp sprm) {
	switch sp.op {
	case sprmPJc80, sprmPJc:
		if a, ok := aligns[sp.val()]; ok {
			p.Align = &a
		}
	case sprmPFKeepFollow:
		p.KeepWithNext = boolp(sp.val() != 0)
	case sprmPFPageBreakBf:
		p.PageBreakBefore = style.BreakOf(sp.val() != 0)
	case sprmPDyaBefore:
		p.SpaceBefore = length(int(le.Uint16(sp.arg)))
	case sprmPDyaAfter:
		p.SpaceAfter = length(int(le.Uint16(sp.arg)))
	case sprmPDxaLeft80, sprmPDxaLeft:
		p.IndentLeft = length(sp.val())
	case sprmPDxaLeft180, sprmPDxaLeft1:
		p.IndentFirst = length(sp.val())
	case sprmPDxaRight80, sprmPDxaRight:
		p.IndentRight = length(sp.val())
	case sprmPDyaLine:
		if len(sp.arg) == 4 && le.Uint16(sp.arg[2:]) == 1 {
			l := math.Round(float64(int16(le.Uint16(sp.arg)))/240*100) / 100
			p.Leading = &l
		}
	}
}
