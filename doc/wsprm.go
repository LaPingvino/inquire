package doc

import (
	"math"
	"strings"

	"github.com/LaPingvino/inquire/style"
	"github.com/LaPingvino/inquire/units"
)

// The sprms the writer uses besides the reader's ([MS-DOC] 2.6): Word
// 97's own (the "80" ones where later Words added others), so that Word
// 97 reads them too.
const (
	sprmCFSpec        = 0x0855
	sprmCIco          = 0x2A42
	sprmCCv           = 0x6870
	sprmCRgFtc0       = 0x4A4F
	sprmCRgFtc1       = 0x4A50
	sprmCRgFtc2       = 0x4A51
	sprmCPicLocation  = 0x6A03
	sprmPFKeep        = 0x2405
	sprmPDyaLine      = 0x6412
	sprmPFWidowCtrl   = 0x2431
	sprmPOutLvl       = 0x2640
	sprmTDxaGapHalf   = 0x9602
	sprmTFCantSplit   = 0x3403
	sprmSBkc          = 0x3009
	sprmSFTitlePage   = 0x300A
	sprmSCcolumns     = 0x500B
	sprmSDxaColumns   = 0x900C
	sprmSFPgnRestart  = 0x3011
	sprmSDyaHdrTop    = 0xB017
	sprmSDyaHdrBottom = 0xB018
	sprmSPgnStart97   = 0x501C
	sprmSBOrient      = 0x301D
	sprmSXaPage       = 0xB01F
	sprmSYaPage       = 0xB020
	sprmSDxaLeft      = 0xB021
	sprmSDxaRight     = 0xB022
	sprmSDyaTop       = 0x9023
	sprmSDyaBottom    = 0x9024
)

// grpprl builds a list of sprms.
type grpprl []byte

func (g *grpprl) op(op uint16) { *g = le.AppendUint16(*g, op) }

func (g *grpprl) b(op uint16, v byte) { g.op(op); *g = append(*g, v) }

func (g *grpprl) w(op uint16, v int) { g.op(op); *g = le.AppendUint16(*g, uint16(int16(v))) }

func (g *grpprl) l(op uint16, v uint32) { g.op(op); *g = le.AppendUint32(*g, v) }

func (g *grpprl) flag(op uint16, on bool) {
	v := byte(0)
	if on {
		v = 1
	}
	g.b(op, v)
}

func tw(pt float64) int { return int(math.Round(pt * 20)) }

// aligns by name: Word's jc.
var jcOf = map[string]byte{"left": 0, "start": 0, "center": 1, "centre": 1, "right": 2, "end": 2, "justify": 3, "justified": 3}

// paraSprms are the paragraph properties a style or a paragraph sets.
func paraSprms(g *grpprl, p style.Props) {
	if p.Align != nil {
		if jc, ok := jcOf[strings.ToLower(*p.Align)]; ok {
			g.b(sprmPJc80, jc)
		}
	}
	if p.KeepWithNext != nil {
		g.flag(sprmPFKeepFollow, *p.KeepWithNext)
	}
	if p.PageBreakBefore != nil {
		g.flag(sprmPFPageBreakBf, p.PageBreakBefore.On()) // (a side: a plain page break)
	}
	for _, x := range []struct {
		op uint16
		v  *units.Length
	}{{sprmPDxaRight80, p.IndentRight}, {sprmPDxaLeft80, p.IndentLeft}, {sprmPDxaLeft180, p.IndentFirst},
		{sprmPDyaBefore, p.SpaceBefore}, {sprmPDyaAfter, p.SpaceAfter}} {
		if x.v != nil {
			g.w(x.op, tw(x.v.Pt()))
		}
	}
	if p.Leading != nil && *p.Leading > 0 {
		g.op(sprmPDyaLine) // LSPD: a multiple of single spacing
		*g = le.AppendUint16(*g, uint16(math.Round(240**p.Leading)))
		*g = le.AppendUint16(*g, 1)
	}
	if p.OutlineLevel != nil && *p.OutlineLevel >= 1 && *p.OutlineLevel <= 9 {
		g.b(sprmPOutLvl, byte(*p.OutlineLevel-1))
	}
}

// charSprms are the character properties a style or a run sets; font
// is the font table's index of a font name.
func charSprms(g *grpprl, p style.Props, font func(string) int) {
	switch {
	case p.Mono != nil && *p.Mono:
		ftc(g, font(monoFont))
	case p.Font != nil && *p.Font != "":
		ftc(g, font(*p.Font))
	}
	if p.Size != nil && p.Size.Pt() > 0 {
		g.w(sprmCHps, int(math.Round(p.Size.Pt()*2)))
	}
	for _, f := range []struct {
		op uint16
		v  *bool
	}{{sprmCFBold, p.Bold}, {sprmCFItalic, p.Italic}, {sprmCFStrike, p.Strike}} {
		if f.v != nil {
			g.flag(f.op, *f.v)
		}
	}
	if p.Underline != nil {
		g.flag(sprmCKul, *p.Underline)
	}
	if p.Color != nil {
		color(g, *p.Color)
	}
}

func ftc(g *grpprl, i int) {
	g.w(sprmCRgFtc0, i)
	g.w(sprmCRgFtc1, i)
	g.w(sprmCRgFtc2, i)
}

// palette is Word 97's colour index (ico), from 1.
var palette = [][3]uint8{{0, 0, 0}, {0, 0, 255}, {0, 255, 255}, {0, 255, 0}, {255, 0, 255}, {255, 0, 0}, {255, 255, 0},
	{255, 255, 255}, {0, 0, 128}, {0, 128, 128}, {0, 128, 0}, {128, 0, 128}, {128, 0, 0}, {128, 128, 0}, {128, 128, 128}, {192, 192, 192}}

// color sets a colour: the nearest of Word 97's sixteen, and the colour
// itself for later Words.
func color(g *grpprl, c string) {
	r, gr, b, ok := units.Color(c)
	if !ok {
		return
	}
	best, dist := 0, math.MaxInt
	for i, p := range palette {
		d := sq(int(p[0])-int(r)) + sq(int(p[1])-int(gr)) + sq(int(p[2])-int(b))
		if d < dist {
			best, dist = i, d
		}
	}
	g.b(sprmCIco, byte(best+1))
	g.l(sprmCCv, uint32(r)|uint32(gr)<<8|uint32(b)<<16)
}

func sq(x int) int { return x * x }
