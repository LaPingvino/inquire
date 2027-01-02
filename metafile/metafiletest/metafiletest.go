// SPDX-License-Identifier: MIT

// Package metafiletest builds small metafiles that draw something, for
// the tests of metafile and of the writers that use it.
package metafiletest

import (
	"bytes"
	"encoding/binary"
	"math"
)

// le builds little-endian bytes.
type le struct{ bytes.Buffer }

func (b *le) u16(v ...int) *le {
	for _, x := range v {
		_ = binary.Write(&b.Buffer, binary.LittleEndian, uint16(int16(x)))
	}
	return b
}

func (b *le) u32(v ...uint32) *le {
	for _, x := range v {
		_ = binary.Write(&b.Buffer, binary.LittleEndian, x)
	}
	return b
}

func (b *le) f32(v ...float32) *le {
	for _, x := range v {
		_ = binary.Write(&b.Buffer, binary.LittleEndian, x)
	}
	return b
}

// wmfRecord appends a WMF record: its function and 16-bit parameters.
func wmfRecord(b *le, fn int, params ...int) {
	b.u32(uint32(3 + len(params))).u16(fn).u16(params...)
}

// WMF is a placeable WMF 1 inch by half an inch (1440 units an
// inch): a red rectangle over its left half, a blue ellipse in its right
// half drawn under an anisotropic window.
func WMF() []byte {
	var b le
	b.u32(0x9AC6CDD7).u16(0, 0, 0, 1440, 720, 1440).u32(0).u16(0)
	b.u16(1, 9, 0x300).u32(0).u16(2).u32(0).u16(0)
	wmfRecord(&b, 0x020B, 0, 0)          // window origin
	wmfRecord(&b, 0x020C, 720, 1440)     // window extent (y, x)
	wmfRecord(&b, 0x02FC, 0, 0xFF, 0, 0) // a red solid brush (style, colorref, hatch)
	wmfRecord(&b, 0x012D, 0)
	wmfRecord(&b, 0x02FA, 5, 0, 0, 0, 0) // the null pen
	wmfRecord(&b, 0x012D, 1)
	wmfRecord(&b, 0x041B, 720, 720, 0, 0) // rectangle: bottom, right, top, left
	wmfRecord(&b, 0x02FC, 0, 0, 0xFF, 0)  // blue brush
	wmfRecord(&b, 0x012D, 2)
	wmfRecord(&b, 0x0418, 720, 1440, 0, 720) // ellipse
	wmfRecord(&b, 0x0000)
	return b.Bytes()
}

// emfRecord appends an EMF record.
func emfRecord(b *le, typ int, body []byte) {
	b.u32(uint32(typ), uint32(8+len(body)))
	b.Write(body)
}

// EMF is an EMF 100 by 50 mm (a 1000 by 500 pixel device, 10
// pixels a millimetre): a green rectangle over its left half; its right
// half a polygon turned by a world transform.
func EMF() []byte {
	var b le
	var h le
	h.u32(0, 0, 999, 499)    // bounds
	h.u32(0, 0, 10000, 5000) // frame, hundredths of a millimetre
	h.u32(0x464D4520, 0x10000, 0, 0)
	h.u16(1, 0).u32(0, 0, 0)
	h.u32(1000, 500, 100, 50)
	emfRecord(&b, 1, h.Bytes())
	var r le
	emfRecord(&b, 39, r.u32(1, 0, 0x00FF00, 0).Bytes()) // brush 1: green
	r.Reset()
	emfRecord(&b, 37, r.u32(1).Bytes())
	r.Reset()
	emfRecord(&b, 37, r.u32(0x80000008).Bytes()) // NULL_PEN
	r.Reset()
	emfRecord(&b, 43, r.u32(0, 0, 500, 500).Bytes())
	r.Reset()
	// a world transform: a square of 200 turned by 45°, about its centre
	c, s := float32(math.Cos(math.Pi/4)), float32(math.Sin(math.Pi/4))
	emfRecord(&b, 35, r.f32(c, s, -s, c, 750, 250).Bytes())
	r.Reset()
	emfRecord(&b, 39, r.u32(2, 0, 0xFF0000, 0).Bytes()) // brush 2: blue (0x00BBGGRR)
	r.Reset()
	emfRecord(&b, 37, r.u32(2).Bytes())
	r.Reset()
	r.u32(0, 0, 0, 0, 4)
	r.u16(-100, -100, 100, -100, 100, 100, -100, 100)
	emfRecord(&b, 86, r.Bytes())
	r.Reset()
	emfRecord(&b, 14, r.u32(0, 0, 20).Bytes())
	return b.Bytes()
}

// svmAction appends an SVM action.
func svmAction(b *le, typ int, body []byte) {
	b.u16(typ, 1).u32(uint32(len(body)))
	b.Write(body)
}

// SVM is an SVM 20 by 10 mm (hundredths): a yellow rectangle on its
// left half, its right half a linear gradient black to white, and
// "Hi" in red.
func SVM() []byte {
	var acts, a le
	a.u32(0x00FFFF00) // the fill colour, and set
	a.WriteByte(1)
	svmAction(&acts, 133, a.Bytes())
	a.Reset()
	a.u32(0)
	a.WriteByte(0)
	svmAction(&acts, 132, a.Bytes()) // no line
	a.Reset()
	svmAction(&acts, 103, a.u32(0, 0, 999, 999).Bytes())
	a.Reset()
	// gradient: rect, then Gradient (compat 1, 2+2*8+... bytes)
	a.u32(1000, 0, 1999, 999)
	var g le
	g.u16(0).u16(0x8000, 0, 0, 0).u16(0x8000, 0xFFFF, 0xFFFF, 0xFFFF).u16(900, 0, 50, 50, 100, 100, 0)
	a.u16(1).u32(uint32(g.Len()))
	a.Write(g.Bytes())
	svmAction(&acts, 125, a.Bytes())
	a.Reset()
	svmAction(&acts, 134, a.u32(0x00FF0000).Bytes()) // text colour red
	a.Reset()
	svmAction(&acts, 136, a.u16(1).Bytes()) // baseline
	a.Reset()
	var f le
	f.u16(5).WriteString("Arial")
	f.u16(0).u32(0, 400).u16(1, 0, 0, 5, 0, 0, 0, 0, 0, 0)
	a.u16(1).u32(uint32(f.Len()))
	a.Write(f.Bytes())
	svmAction(&acts, 138, a.Bytes())
	a.Reset()
	a.u32(100, 700).u16(2).WriteString("Hi")
	a.u16(0, 2).u16(2, 'H', 'i')
	svmAction(&acts, 112, a.Bytes())
	var b le
	b.WriteString("VCLMTF")
	var hdr le
	hdr.u32(0)
	hdr.u16(1).u32(27).u16(0).u32(0, 0, 1, 1, 1, 1)
	hdr.WriteByte(1)
	hdr.u32(2000, 1000, 8)
	b.u16(1).u32(uint32(hdr.Len()))
	b.Write(hdr.Bytes())
	b.Write(acts.Bytes())
	return b.Bytes()
}
