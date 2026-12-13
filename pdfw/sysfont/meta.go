//go:build !js

package sysfont

import (
	"bytes"
	"encoding/binary"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// A face's names and style read from its file's own tables (name,
// OS/2, fvar), not through a glyph reader: a CFF2 variable font
// (Cantarell, Source Serif 4's OpenType release), which golang.org/x/image
// cannot open, is found by its family as any other, and so is a Type 1
// font (.pfb, .pfa: Bitstream Charter), read from its header. The face's
// file is read when its family is first asked for, and kept.

// faceMeta is what Face chooses a face by: its family names, style and
// weight, and, for a variable face, its axes and named instances.
type faceMeta struct {
	family    string // typographic (name ID 16), else name ID 1
	winFamily string // name ID 1
	sub       string // typographic subfamily (17), else 2
	weight    int    // OS/2's (0: none)
	italic    bool   // OS/2's, or the subfamily's name
	axes      []varAxis
	instances []varInstance
	type1     bool
	colour    string // its colour glyphs' table (sbix, CBDT, COLR, SVG), "" for none
}

// varAxis is a variable font's axis: its tag and range (design units).
type varAxis struct {
	tag           string
	min, def, max float64
}

// varInstance is a variable font's named instance: its subfamily name
// and its place on each axis, by tag.
type varInstance struct {
	sub    string
	coords map[string]float64
}

// metaOf is a face's meta, read once; ok false if its file is no font
// read so (sys.mu held).
func metaOf(face string) (faceMeta, bool) {
	if m, ok := sys.meta[face]; ok {
		return m, m.family != ""
	}
	m := readMeta(face)
	sys.meta[face] = m
	return m, m.family != ""
}

// readMeta reads a face's meta; the zero faceMeta if it cannot. Only
// the tables it needs are read of the file (a CJK collection is tens of
// megabytes), and of a Type 1 font its clear-text header.
func readMeta(face string) faceMeta {
	path, index := SplitFace(face)
	fh, err := os.Open(path)
	if err != nil {
		return faceMeta{}
	}
	defer fh.Close()
	if type1File(path) {
		if index != 0 {
			return faceMeta{}
		}
		head := make([]byte, 64<<10)
		n, _ := io.ReadFull(fh, head)
		return type1Meta(head[:n])
	}
	tables := tableDir(fh, index, "name", "OS/2", "fvar")
	if tables == nil {
		return faceMeta{}
	}
	names := ReadNames(tables["name"])
	m := faceMeta{family: names[16], winFamily: names[1], sub: names[17]}
	if m.family == "" {
		m.family = names[1]
	}
	if m.sub == "" {
		m.sub = names[2]
	}
	if t := tables["OS/2"]; len(t) >= 64 {
		w := int(binary.BigEndian.Uint16(t[4:]))
		if w >= 1 && w <= 1000 {
			if w < 10 { // some old fonts give 1–9 for 100–900
				w *= 100
			}
			m.weight = w
		}
		sel := binary.BigEndian.Uint16(t[62:])
		m.italic = sel&1 != 0 || sel&(1<<9) != 0
	}
	ls := strings.ToLower(m.sub)
	m.italic = m.italic || strings.Contains(ls, "italic") || strings.Contains(ls, "oblique")
	m.axes, m.instances = readFvar(tables["fvar"], names)
	for _, tag := range []string{"sbix", "CBDT", "COLR", "SVG "} {
		if _, ok := tables[tag]; ok {
			m.colour = strings.TrimSpace(tag)
			break
		}
	}
	return m
}

// tableDir are the tables tags of a font file's face (index: of a
// collection), read, and its other tables, empty (there, not read); nil
// if it is no font file.
func tableDir(r io.ReaderAt, index int, tags ...string) map[string][]byte {
	be := binary.BigEndian
	read := func(off int64, n int) []byte {
		b := make([]byte, n)
		if _, err := r.ReadAt(b, off); err != nil {
			return nil
		}
		return b
	}
	hdr := read(0, 12)
	if hdr == nil {
		return nil
	}
	var off int64
	if string(hdr[:4]) == "ttcf" {
		if n := int(be.Uint32(hdr[8:])); index < 0 || index >= n {
			return nil
		}
		o := read(12+4*int64(index), 4)
		if o == nil {
			return nil
		}
		off = int64(be.Uint32(o))
		if hdr = read(off, 12); hdr == nil {
			return nil
		}
	} else if index != 0 {
		return nil
	}
	switch string(hdr[:4]) {
	case "\x00\x01\x00\x00", "OTTO", "true":
	default:
		return nil
	}
	n := int(be.Uint16(hdr[4:]))
	dir := read(off+12, 16*n)
	if dir == nil {
		return nil
	}
	out := map[string][]byte{}
	for i := range n {
		rec := dir[16*i:]
		if !slices.Contains(tags, string(rec[:4])) {
			out[string(rec[:4])] = []byte{}
			continue
		}
		at, length := be.Uint32(rec[8:]), be.Uint32(rec[12:])
		if length > 1<<20 {
			continue // no name, OS/2 or fvar table is so long
		}
		if b := read(int64(at), int(length)); b != nil {
			out[string(rec[:4])] = b
		}
	}
	return out
}

// readFvar are a variable font's axes and named instances (nil if it is
// not one).
func readFvar(t []byte, names map[int]string) ([]varAxis, []varInstance) {
	be := binary.BigEndian
	if len(t) < 16 {
		return nil, nil
	}
	axesOff, nAxes, axisSize := int(be.Uint16(t[4:])), int(be.Uint16(t[8:])), int(be.Uint16(t[10:]))
	nInst, instSize := int(be.Uint16(t[12:])), int(be.Uint16(t[14:]))
	fixed := func(b []byte) float64 { return float64(int32(be.Uint32(b))) / 65536 }
	if axisSize < 20 || nAxes == 0 || len(t) < axesOff+nAxes*axisSize {
		return nil, nil
	}
	axes := make([]varAxis, nAxes)
	for i := range axes {
		a := t[axesOff+i*axisSize:]
		axes[i] = varAxis{tag: string(a[:4]), min: fixed(a[4:]), def: fixed(a[8:]), max: fixed(a[12:])}
	}
	var insts []varInstance
	at := axesOff + nAxes*axisSize
	for i := range nInst {
		rec := at + i*instSize
		if instSize < 4+4*nAxes || len(t) < rec+4+4*nAxes {
			break
		}
		in := varInstance{sub: names[int(be.Uint16(t[rec:]))], coords: map[string]float64{}}
		for j, a := range axes {
			in.coords[a.tag] = fixed(t[rec+4+4*j:])
		}
		insts = append(insts, in)
	}
	return axes, insts
}

// type1File tells whether a file is a Type 1 font's, by its name.
func type1File(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".pfb", ".pfa", ".t1":
		return true
	}
	return false
}

var (
	t1Name   = regexp.MustCompile(`/(FamilyName|FullName|Weight)\s*\(([^)]*)\)`)
	t1Angle  = regexp.MustCompile(`/ItalicAngle\s+(-?[0-9.]+)`)
	t1Header = regexp.MustCompile(`^%!(PS-AdobeFont|FontType1)`)
)

// type1Meta is a Type 1 font's meta, from its clear-text header (its
// FontInfo dictionary): FamilyName, Weight ("Bold"), ItalicAngle.
func type1Meta(data []byte) faceMeta {
	if len(data) > 6 && data[0] == 0x80 && data[1] == 1 { // a .pfb: its first segment
		n := int(binary.LittleEndian.Uint32(data[2:]))
		data = data[6:min(len(data), 6+n)]
	} else if i := bytes.Index(data, []byte("eexec")); i > 0 {
		data = data[:i]
	}
	if !t1Header.Match(data) {
		return faceMeta{}
	}
	m := faceMeta{type1: true, weight: 400}
	for _, g := range t1Name.FindAllSubmatch(data, -1) {
		v := strings.TrimSpace(string(g[2]))
		switch string(g[1]) {
		case "FamilyName":
			m.family, m.winFamily = v, v
		case "Weight":
			m.sub = v
			if _, w, _ := SplitStyle("x " + v); w > 0 {
				m.weight = w
			}
		case "FullName":
			_, _, it := SplitStyle(v)
			m.italic = m.italic || it
		}
	}
	if g := t1Angle.FindSubmatch(data); g != nil {
		if a, err := strconv.ParseFloat(string(g[1]), 64); err == nil && math.Abs(a) > 0.5 {
			m.italic = true
		}
	}
	if m.weight == 400 && !strings.EqualFold(m.sub, "Regular") { // "Normal", "Roman", "Book", "Medium" at 400
		m.sub = "Regular"
	}
	if m.italic && !strings.Contains(strings.ToLower(m.sub), "italic") {
		m.sub = strings.TrimPrefix(m.sub+" Italic", "Regular ")
	}
	return m
}
