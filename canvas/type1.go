package canvas

import (
	"bytes"
	"cmp"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	gofont "github.com/go-text/typesetting/font"
	ot "github.com/go-text/typesetting/font/opentype"

	"github.com/LaPingvino/inquire/pdfparse"
	"github.com/LaPingvino/inquire/pdfw/sysfont"
)

// Type 1 fonts. A PostScript Type 1 font (.pfb, its binary form; .pfa,
// its text one: Bitstream Charter, the TeX fonts' older releases) is
// printed converted to a TrueType font: its charstrings decrypted and
// run (hsbw, the lines and curves, flex, hint replacement and seac's
// accented letters; the hints themselves are not kept), its curves made
// quadratic, its glyphs mapped to their characters by their names (the
// Adobe Glyph List: pdfparse.GlyphRune). The PDF embeds that, subset, as
// any TrueType font (not the Type 1 program as FontFile): one text path
// for every font. What a Type 1 font has beyond its outlines and
// widths (its .afm's kerning pairs) is not used: InQuire does not kern
// Latin text in any font.

// IsType1 tells whether a font file is a Type 1 font's (binary or text).
func IsType1(data []byte) bool {
	if len(data) > 6 && data[0] == 0x80 && data[1] == 1 {
		data = data[6:]
	}
	return bytes.HasPrefix(data, []byte("%!PS-AdobeFont")) || bytes.HasPrefix(data, []byte("%!FontType1"))
}

// type1Fonts are the fonts Type1Font made, by their file's SHA-256.
var type1Fonts sync.Map

// Type1Font is a Type 1 font file as a TrueType font file, made once
// for a file.
func Type1Font(data []byte) ([]byte, error) {
	sum := fontSum(data)
	if v, ok := type1Fonts.Load(sum); ok {
		r := v.(instanced) //nolint:errcheck // type1Fonts holds instanced values only
		return r.data, r.err
	}
	out, err := type1Font(data)
	type1Fonts.Store(sum, instanced{out, err})
	return out, err
}

// t1Font is a Type 1 font read: its header's values and its glyphs'
// charstrings (decrypted), by name.
type t1Font struct {
	family, full, weight, ps string
	italicAngle              float64
	fixedPitch               bool
	underPos, underThick     float64
	matrix                   [6]float64
	bbox                     [4]float64
	subrs                    [][]byte
	glyphs                   map[string][]byte
	order                    []string // the glyphs' names, in the font's order
}

var (
	t1Str    = regexp.MustCompile(`/(FontName|FamilyName|FullName|Weight)\s*(?:\(([^)]*)\)|/(\S+))`)
	t1Num    = regexp.MustCompile(`/(ItalicAngle|UnderlinePosition|UnderlineThickness)\s+(-?[0-9.]+)`)
	t1Bool   = regexp.MustCompile(`/isFixedPitch\s+(true|false)`)
	t1Array  = regexp.MustCompile(`/(FontMatrix|FontBBox)\s*[\[{]([^\]}]*)[\]}]`)
	t1LenIV  = regexp.MustCompile(`/lenIV\s+(\d+)`)
	t1Binary = regexp.MustCompile(`(\d+)\s+(\S+) `) // a binary string's length and its RD (or -|), one space before its bytes
)

// type1Font is Type1Font, made.
func type1Font(data []byte) ([]byte, error) {
	f, err := readType1(data)
	if err != nil {
		return nil, err
	}
	upem := 1000
	if f.matrix[0] > 0 {
		upem = int(math.Round(1 / f.matrix[0]))
	}
	scale := float64(upem) * f.matrix[0] // 1 for the usual matrix
	glyphs, mapping, err := f.outlines(scale)
	if err != nil {
		return nil, err
	}
	b := buildGlyphs(glyphs, float64(upem)/2048)
	weight := 400
	if _, w, _ := sysfont.SplitStyle("x " + f.weight); w > 0 {
		weight = w
	} else if strings.HasPrefix(strings.ToLower(f.weight), "demi") {
		weight = 600
	}
	bold, italic := weight >= 600, math.Abs(f.italicAngle) > 0.5
	asc, desc := int(f.bbox[3]*scale), int(f.bbox[1]*scale)
	if asc == 0 && desc == 0 {
		asc, desc = int(b.box.yMax), int(b.box.yMin)
	}
	cmap := newCmap([]byte{0, 0, 0, 0}, mapping)
	if cmap == nil {
		return nil, errors.New("its characters do not fit a cmap")
	}
	family := cmp.Or(f.family, f.full)
	sub := styleName(weight, italic)
	names := map[int]string{1: family, 2: sub, 4: cmp.Or(f.full, family+" "+sub), 6: psName(f.ps), 16: family, 17: sub}
	tables := []sfntTable{
		{"OS/2", type1OS2(weight, bold, italic, asc, desc, b, mapping)},
		{"cmap", cmap},
		{"glyf", b.glyf},
		{"head", b.head(nil, upem, bold, italic)},
		{"hhea", b.hhea(nil, asc, desc, 0)},
		{"hmtx", b.hmtx},
		{"loca", b.loca},
		{"maxp", b.maxp()},
		{"name", nameTable(names)},
		{"post", postTable(-math.Abs(f.italicAngle), int(f.underPos*scale), int(f.underThick*scale), f.fixedPitch)},
	}
	return writeSfnt([]byte{0, 1, 0, 0}, tables), nil
}

// outlines are the font's glyphs (.notdef first, then the font's in its
// order), scaled to the TrueType font's units, and the character each
// glyph's name stands for (a no-break space as wide as a space).
func (f *t1Font) outlines(scale float64) ([]outlineGlyph, map[rune]gofont.GID, error) {
	names := []string{".notdef"}
	for _, n := range f.order {
		if n != ".notdef" {
			names = append(names, n)
		}
	}
	glyphs := make([]outlineGlyph, len(names))
	mapping := map[rune]gofont.GID{}
	for gid, n := range names {
		segs, adv, err := f.run(n, 0)
		if err != nil && gid != 0 {
			return nil, nil, fmt.Errorf("glyph %s: %w", n, err)
		}
		for i := range segs {
			for j := range segs[i].Args {
				segs[i].Args[j].X *= float32(scale)
				segs[i].Args[j].Y *= float32(scale)
			}
		}
		glyphs[gid] = outlineGlyph{segs, adv * scale}
		if r := pdfparse.GlyphRune(n); r != 0 && gid != 0 {
			if _, taken := mapping[r]; !taken {
				mapping[r] = gofont.GID(gid)
			}
		}
	}
	if len(mapping) == 0 {
		return nil, nil, errors.New("no glyph of it is named for a character")
	}
	if _, ok := mapping[0xA0]; !ok {
		if g, ok := mapping[' ']; ok {
			mapping[0xA0] = g
		}
	}
	return glyphs, mapping, nil
}

// type1OS2 is a version 4 OS/2 table for a converted Type 1 font.
func type1OS2(weight int, bold, italic bool, asc, desc int, b builtGlyphs, mapping map[rune]gofont.GID) []byte {
	be := binary.BigEndian
	t := make([]byte, 96)
	be.PutUint16(t, 4)
	// xAvgCharWidth: of the glyphs that have an advance
	sum, n := 0, 0
	for i := 0; i+4 <= len(b.hmtx); i += 4 {
		if a := int(be.Uint16(b.hmtx[i:])); a > 0 {
			sum += a
			n++
		}
	}
	if n > 0 {
		be.PutUint16(t[2:], uint16(sum/n))
	}
	be.PutUint16(t[4:], uint16(weight))
	be.PutUint16(t[6:], 5) // usWidthClass: medium
	be.PutUint16(t[62:], fsSelection(0, bold, italic))
	first, last := rune(0xFFFF), rune(0)
	for r := range mapping {
		first, last = min(first, r), max(last, r)
	}
	be.PutUint16(t[64:], uint16(min(first, 0xFFFF)))
	be.PutUint16(t[66:], uint16(min(last, 0xFFFF)))
	be.PutUint16(t[68:], uint16(int16(asc)))    // sTypoAscender
	be.PutUint16(t[70:], uint16(int16(desc)))   // sTypoDescender
	be.PutUint16(t[74:], uint16(max(0, asc)))   // usWinAscent
	be.PutUint16(t[76:], uint16(max(0, -desc))) // usWinDescent
	be.PutUint32(t[78:], 1)                     // ulCodePageRange1: Latin 1
	return t
}

// readType1 reads a Type 1 font: its clear-text part, then the private
// part eexec decrypts (its Subrs and CharStrings).
func readType1(data []byte) (*t1Font, error) {
	clear, private, err := t1Parts(data)
	if err != nil {
		return nil, err
	}
	f := &t1Font{matrix: [6]float64{0.001, 0, 0, 0.001, 0, 0}, glyphs: map[string][]byte{},
		underPos: -100, underThick: 50}
	f.readHeader(clear)
	lenIV := 4
	if m := t1LenIV.FindSubmatch(private); m != nil {
		lenIV, _ = strconv.Atoi(string(m[1])) //nolint:errcheck // the pattern's digits
	}
	cs := func(b []byte) []byte {
		if lenIV < 0 {
			return b // not encrypted
		}
		return decrypt(b, 4330, lenIV)
	}
	f.readSubrs(private, cs)
	if err := f.readCharStrings(private, cs); err != nil {
		return nil, err
	}
	return f, nil
}

// readHeader reads the clear-text part's values: the names, the italic
// angle, the underline, the matrix and box. (Its encoding is not
// read: glyphs are mapped to characters by their names.)
func (f *t1Font) readHeader(clear []byte) {
	for _, m := range t1Str.FindAllSubmatch(clear, -1) {
		v := cmp.Or(string(m[2]), string(m[3]))
		switch string(m[1]) {
		case "FontName":
			f.ps = v
		case "FamilyName":
			f.family = v
		case "FullName":
			f.full = v
		case "Weight":
			f.weight = v
		}
	}
	for _, m := range t1Num.FindAllSubmatch(clear, -1) {
		v, _ := strconv.ParseFloat(string(m[2]), 64) //nolint:errcheck // the pattern's digits
		switch string(m[1]) {
		case "ItalicAngle":
			f.italicAngle = v
		case "UnderlinePosition":
			f.underPos = v
		case "UnderlineThickness":
			f.underThick = v
		}
	}
	if m := t1Bool.FindSubmatch(clear); m != nil {
		f.fixedPitch = string(m[1]) == "true"
	}
	for _, m := range t1Array.FindAllSubmatch(clear, -1) {
		var vs []float64
		for _, w := range bytes.Fields(m[2]) {
			if v, err := strconv.ParseFloat(string(w), 64); err == nil {
				vs = append(vs, v)
			}
		}
		switch {
		case string(m[1]) == "FontMatrix" && len(vs) == 6 && vs[0] > 0:
			copy(f.matrix[:], vs)
		case string(m[1]) == "FontBBox" && len(vs) == 4:
			copy(f.bbox[:], vs)
		}
	}
}

// t1Parts are a Type 1 font's clear-text part and its private part,
// decrypted: a .pfb's segments (text, binary), else a .pfa's text with
// its encrypted part in hexadecimal after eexec.
func t1Parts(data []byte) (clear, private []byte, err error) {
	if len(data) > 6 && data[0] == 0x80 {
		return pfbParts(data)
	}
	i := bytes.Index(data, []byte("eexec"))
	if i < 0 {
		return nil, nil, errors.New("no eexec part")
	}
	clear, rest := data[:i], bytes.TrimLeft(data[i+5:], " \t\r\n")
	if end := bytes.Index(rest, []byte("0000000000")); end > 0 { // the zeros before cleartomark
		rest = rest[:end]
	}
	h := bytes.Map(func(r rune) rune {
		if r == ' ' || r == '\t' || r == '\r' || r == '\n' {
			return -1
		}
		return r
	}, rest)
	enc := make([]byte, hex.DecodedLen(len(h)))
	if _, err := hex.Decode(enc, h[:len(h)&^1]); err != nil {
		enc = rest // binary, right after eexec (rare)
	}
	return clear, decrypt(enc, 55665, 4), nil
}

// pfbParts are t1Parts of a .pfb: its first text segment, its binary
// segments together, decrypted.
func pfbParts(data []byte) (clear, private []byte, err error) {
	var bin []byte
	for len(data) >= 2 && data[0] == 0x80 && data[1] != 3 {
		if len(data) < 6 {
			return nil, nil, errors.New("a .pfb segment cut short")
		}
		n := int(binary.LittleEndian.Uint32(data[2:]))
		if n < 0 || 6+n > len(data) {
			return nil, nil, errors.New("a .pfb segment past the file's end")
		}
		switch seg := data[6 : 6+n]; {
		case data[1] == 1 && clear == nil:
			clear = seg
		case data[1] == 2:
			bin = append(bin, seg...)
		}
		data = data[6+n:]
	}
	if clear == nil || bin == nil {
		return nil, nil, errors.New("no clear-text or binary part")
	}
	return clear, decrypt(bin, 55665, 4), nil
}

// decrypt is Type 1's decryption (eexec's key 55665, a charstring's
// 4330), its first skip bytes (random) left out.
func decrypt(b []byte, key uint16, skip int) []byte {
	out := make([]byte, len(b))
	r := key
	for i, c := range b {
		out[i] = c ^ byte(r>>8)
		r = (uint16(c)+r)*52845 + 22719
	}
	if skip > len(out) {
		return nil
	}
	return out[skip:]
}

// binaryAt reads, at p[i:], a binary string ("n RD " and its n
// bytes): the bytes and where they end.
func binaryAt(p []byte, i int) ([]byte, int, bool) {
	m := t1Binary.FindSubmatchIndex(p[i:])
	if m == nil || m[0] > 4 {
		return nil, i, false
	}
	n, err := strconv.Atoi(string(p[i+m[2] : i+m[3]]))
	start := i + m[1]
	if err != nil || n < 0 || start+n > len(p) {
		return nil, i, false
	}
	return p[start : start+n], start + n, true
}

// readSubrs reads the private part's Subrs: "dup i n RD <n bytes> NP",
// each decrypted by cs.
func (f *t1Font) readSubrs(p []byte, cs func([]byte) []byte) {
	i := bytes.Index(p, []byte("/Subrs"))
	if i < 0 {
		return
	}
	j := i + len("/Subrs")
	for {
		k := bytes.Index(p[j:], []byte("dup"))
		if k < 0 || k > 40 {
			return
		}
		j += k + 3
		fields := bytes.Fields(p[j:min(len(p), j+16)])
		if len(fields) < 1 {
			return
		}
		idx, err := strconv.Atoi(string(fields[0]))
		if err != nil || idx < 0 || idx > 65535 {
			return
		}
		j += bytes.Index(p[j:], fields[0]) + len(fields[0])
		b, end, ok := binaryAt(p, j)
		if !ok {
			return
		}
		for len(f.subrs) <= idx {
			f.subrs = append(f.subrs, nil)
		}
		f.subrs[idx] = cs(b)
		j = end
	}
}

// readCharStrings reads the private part's CharStrings: "/name n RD
// <n bytes> ND", each decrypted by cs.
func (f *t1Font) readCharStrings(p []byte, cs func([]byte) []byte) error {
	i := bytes.Index(p, []byte("/CharStrings"))
	j := -1
	if i >= 0 {
		j = bytes.Index(p[i:], []byte("begin"))
	}
	if j < 0 {
		return errors.New("no CharStrings")
	}
	j += i + len("begin")
	for {
		k := bytes.IndexByte(p[j:], '/')
		if e := bytes.Index(p[j:], []byte("end")); k < 0 || e >= 0 && e < k {
			break
		}
		j += k + 1
		n := j
		for n < len(p) && p[n] > ' ' && p[n] != '/' {
			n++
		}
		name := string(p[j:n])
		b, end, ok := binaryAt(p, n)
		if !ok {
			break
		}
		if _, dup := f.glyphs[name]; !dup {
			f.order = append(f.order, name)
		}
		f.glyphs[name] = cs(b)
		j = end
	}
	if len(f.glyphs) == 0 {
		return errors.New("no CharStrings")
	}
	return nil
}

// t1Machine runs a Type 1 charstring: its operand stack, the
// PostScript stack othersubrs leave their results on, where it is, and
// the outline it draws.
type t1Machine struct {
	f      *t1Font
	stack  []float64
	ps     []float64
	x, y   float64
	adv    float64
	sbx    float64
	segs   []ot.Segment
	open   bool
	flex   []ot.SegmentPoint // flex's points, while in it
	inFlex bool
	done   bool
	depth  int
}

// run is a glyph's outline and advance (its charstring run), drawn from
// (dx, 0): an accent of seac's from where seac puts it.
func (f *t1Font) run(name string, dx float64) ([]ot.Segment, float64, error) {
	cs, ok := f.glyphs[name]
	if !ok {
		return nil, 0, fmt.Errorf("no glyph %s", name)
	}
	m := &t1Machine{f: f, x: dx}
	err := m.exec(cs)
	m.closePath()
	return m.segs, m.adv, err
}

func (m *t1Machine) pt() ot.SegmentPoint { return ot.SegmentPoint{X: float32(m.x), Y: float32(m.y)} }

func (m *t1Machine) moveTo(dx, dy float64) {
	m.x, m.y = m.x+dx, m.y+dy
	if m.inFlex {
		m.flex = append(m.flex, m.pt())
		return
	}
	m.closePath()
	m.segs = append(m.segs, ot.Segment{Op: ot.SegmentOpMoveTo, Args: [3]ot.SegmentPoint{m.pt()}})
	m.open = true
}

func (m *t1Machine) lineTo(dx, dy float64) {
	m.x, m.y = m.x+dx, m.y+dy
	m.segs = append(m.segs, ot.Segment{Op: ot.SegmentOpLineTo, Args: [3]ot.SegmentPoint{m.pt()}})
}

func (m *t1Machine) curveTo(dx1, dy1, dx2, dy2, dx3, dy3 float64) {
	x1, y1 := m.x+dx1, m.y+dy1
	x2, y2 := x1+dx2, y1+dy2
	m.x, m.y = x2+dx3, y2+dy3
	m.segs = append(m.segs, ot.Segment{Op: ot.SegmentOpCubeTo, Args: [3]ot.SegmentPoint{
		{X: float32(x1), Y: float32(y1)}, {X: float32(x2), Y: float32(y2)}, m.pt()}})
}

func (m *t1Machine) closePath() { m.open = false }

var errT1 = errors.New("a charstring Type 1 does not have")

// exec runs a charstring (a Subr's too, from callsubr).
//
//nolint:gocyclo,funlen,cyclop // one case an operator
func (m *t1Machine) exec(cs []byte) error {
	m.depth++
	defer func() { m.depth-- }()
	if m.depth > 10 {
		return errors.New("subroutines nested too deep")
	}
	arg := func(i int) float64 {
		if i < len(m.stack) {
			return m.stack[i]
		}
		return 0
	}
	for i := 0; i < len(cs) && !m.done; {
		v := cs[i]
		i++
		switch {
		case v >= 32 && v <= 246:
			m.stack = append(m.stack, float64(int(v)-139))
			continue
		case v >= 247 && v <= 250:
			if i >= len(cs) {
				return errT1
			}
			m.stack = append(m.stack, float64((int(v)-247)*256+int(cs[i])+108))
			i++
			continue
		case v >= 251 && v <= 254:
			if i >= len(cs) {
				return errT1
			}
			m.stack = append(m.stack, float64(-(int(v)-251)*256-int(cs[i])-108))
			i++
			continue
		case v == 255:
			if i+4 > len(cs) {
				return errT1
			}
			m.stack = append(m.stack, float64(int32(binary.BigEndian.Uint32(cs[i:]))))
			i += 4
			continue
		}
		op := int(v)
		if v == 12 {
			if i >= len(cs) {
				return errT1
			}
			op = 1200 + int(cs[i])
			i++
		}
		switch op {
		case 1, 3, 1201, 1202, 1200: // hstem, vstem, vstem3, hstem3, dotsection: hints, not kept
		case 13: // hsbw: sbx wx
			m.sbx, m.adv = arg(0), arg(1)
			m.x += m.sbx
		case 1207: // sbw: sbx sby wx wy
			m.sbx, m.adv = arg(0), arg(2)
			m.x, m.y = m.x+m.sbx, m.y+arg(1)
		case 21: // rmoveto
			m.moveTo(arg(0), arg(1))
		case 22: // hmoveto
			m.moveTo(arg(0), 0)
		case 4: // vmoveto
			m.moveTo(0, arg(0))
		case 5: // rlineto
			m.lineTo(arg(0), arg(1))
		case 6: // hlineto
			m.lineTo(arg(0), 0)
		case 7: // vlineto
			m.lineTo(0, arg(0))
		case 8: // rrcurveto
			m.curveTo(arg(0), arg(1), arg(2), arg(3), arg(4), arg(5))
		case 30: // vhcurveto
			m.curveTo(0, arg(0), arg(1), arg(2), arg(3), 0)
		case 31: // hvcurveto
			m.curveTo(arg(0), 0, arg(1), arg(2), 0, arg(3))
		case 9: // closepath
			m.closePath()
		case 14: // endchar
			m.done = true
		case 1212: // div
			if n := len(m.stack); n >= 2 && m.stack[n-1] != 0 {
				m.stack = append(m.stack[:n-2], m.stack[n-2]/m.stack[n-1])
			}
			continue
		case 10: // callsubr
			n := len(m.stack)
			if n == 0 {
				return errT1
			}
			idx := int(m.stack[n-1])
			m.stack = m.stack[:n-1]
			if idx < 0 || idx >= len(m.f.subrs) {
				return fmt.Errorf("no Subr %d", idx)
			}
			if err := m.exec(m.f.subrs[idx]); err != nil {
				return err
			}
			continue // a Subr leaves its operands for what follows
		case 11: // return
			return nil
		case 1216: // callothersubr: args... n othersubr#
			if err := m.otherSubr(); err != nil {
				return err
			}
			continue
		case 1217: // pop: from the PostScript stack
			if n := len(m.ps); n > 0 {
				m.stack = append(m.stack, m.ps[n-1])
				m.ps = m.ps[:n-1]
			}
			continue
		case 1233: // setcurrentpoint: after flex, where it ended (kept from its points: an accent's are moved)
		case 1206: // seac: asb adx ady bchar achar
			return m.seac(arg(0), arg(1), arg(2), int(arg(3)), int(arg(4)))
		default:
			return fmt.Errorf("%w: operator %d", errT1, op)
		}
		m.stack = m.stack[:0]
	}
	return nil
}

// otherSubr runs callothersubr: flex (0, 1, 2), hint replacement (3);
// another's operands go to the PostScript stack as they are, for pop.
func (m *t1Machine) otherSubr() error {
	n := len(m.stack)
	if n < 2 {
		return errT1
	}
	which, count := int(m.stack[n-1]), int(m.stack[n-2])
	m.stack = m.stack[:n-2]
	if count < 0 || count > len(m.stack) {
		return errT1
	}
	args := slices.Clone(m.stack[len(m.stack)-count:])
	m.stack = m.stack[:len(m.stack)-count]
	switch which {
	case 1: // flex begins: the moves that follow are its points
		m.inFlex, m.flex = true, m.flex[:0]
	case 2: // a flex point (the rmoveto before it put it)
	case 0: // flex ends: its seven points (the reference point first) are two curves
		m.inFlex = false
		if len(m.flex) >= 7 {
			p := m.flex
			m.segs = append(m.segs,
				ot.Segment{Op: ot.SegmentOpCubeTo, Args: [3]ot.SegmentPoint{p[1], p[2], p[3]}},
				ot.Segment{Op: ot.SegmentOpCubeTo, Args: [3]ot.SegmentPoint{p[4], p[5], p[6]}})
			m.x, m.y = float64(p[6].X), float64(p[6].Y)
		}
		m.ps = append(m.ps[:0], m.y, m.x) // popped as x, then y, for setcurrentpoint
		return nil
	case 3: // hint replacement: subr 3, which callsubr then calls
		m.ps = append(m.ps[:0], 3)
		return nil
	}
	m.ps = m.ps[:0]
	for i := len(args) - 1; i >= 0; i-- {
		m.ps = append(m.ps, args[i])
	}
	return nil
}

// seac draws an accented letter: its base's glyph (bchar, by
// StandardEncoding), then its accent's (achar) moved by (adx, ady), its
// own side bearing (asb) taken off.
func (m *t1Machine) seac(asb, adx, ady float64, bchar, achar int) error {
	base, accent := standardEncoding[bchar], standardEncoding[achar]
	if base == "" || accent == "" {
		return fmt.Errorf("seac of codes %d and %d", bchar, achar)
	}
	bs, _, err := m.f.run(base, 0)
	if err != nil {
		return err
	}
	as, _, err := m.f.run(accent, adx-asb)
	if err != nil {
		return err
	}
	for i := range as {
		for j := range as[i].Args {
			as[i].Args[j].Y += float32(ady)
		}
	}
	m.segs = append(append(m.segs, bs...), as...)
	m.done = true
	return nil
}

// standardEncoding is Adobe's StandardEncoding: the glyph of each code.
var standardEncoding = func() map[int]string {
	m := map[int]string{}
	at := func(code int, names ...string) {
		for i, n := range names {
			if n != "" {
				m[code+i] = n
			}
		}
	}
	at(32, "space", "exclam", "quotedbl", "numbersign", "dollar", "percent", "ampersand", "quoteright",
		"parenleft", "parenright", "asterisk", "plus", "comma", "hyphen", "period", "slash",
		"zero", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine",
		"colon", "semicolon", "less", "equal", "greater", "question", "at")
	for c := 'A'; c <= 'Z'; c++ {
		m[int(c)] = string(c)
	}
	at(91, "bracketleft", "backslash", "bracketright", "asciicircum", "underscore", "quoteleft")
	for c := 'a'; c <= 'z'; c++ {
		m[int(c)] = string(c)
	}
	at(123, "braceleft", "bar", "braceright", "asciitilde")
	at(161, "exclamdown", "cent", "sterling", "fraction", "yen", "florin", "section", "currency",
		"quotesingle", "quotedblleft", "guillemotleft", "guilsinglleft", "guilsinglright", "fi", "fl")
	at(177, "endash", "dagger", "daggerdbl", "periodcentered", "", "paragraph", "bullet",
		"quotesinglbase", "quotedblbase", "quotedblright", "guillemotright", "ellipsis", "perthousand", "", "questiondown")
	at(193, "grave", "acute", "circumflex", "tilde", "macron", "breve", "dotaccent", "dieresis", "",
		"ring", "cedilla", "", "hungarumlaut", "ogonek", "caron", "emdash")
	at(225, "AE")
	at(227, "ordfeminine")
	at(232, "Lslash", "Oslash", "OE", "ordmasculine")
	at(241, "ae")
	at(245, "dotlessi")
	at(248, "lslash", "oslash", "oe", "germandbls")
	return m
}()
