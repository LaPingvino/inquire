// SPDX-License-Identifier: MIT

// Package metafile draws vector metafiles: Windows' WMF and EMF (an
// EMF+ file by the EMF records it carries beside its EMF+ ones) and
// LibreOffice's StarView metafile (SVM, the pictures of ODF documents'
// charts and formulas and of RTF from LibreOffice). Decode reads a file
// into a Picture, a list of what it draws in points; a Picture is
// rasterised (PNG) or drawn as vectors into a PDF (Draw).
//
// The records real files use are played: lines, polygons, rectangles,
// ellipses, arcs and paths with their pens and brushes (a hatch is
// drawn as its lines, a pattern as its mean colour), fill rules,
// clipping, the window, viewport and world transforms and map modes,
// text (by the font's name, size, weight, slant, angle and colour,
// characters no standard font has from the computer's fonts), embedded
// bitmaps and SVM's gradients. A record not known is skipped; a damaged
// file draws what it has before the damage.
package metafile

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image/color"
)

// Kind is a metafile's format.
type Kind string

const (
	WMF Kind = "wmf"
	EMF Kind = "emf"
	SVM Kind = "svm"
)

// ErrFormat is data that is no metafile Decode reads.
var ErrFormat = errors.New("metafile: not a WMF, EMF or SVM file")

// Picture is a metafile as drawn: its size in points and what it draws
// in order, in points from its top left corner (y down).
type Picture struct {
	Kind Kind
	// W, H are the picture's size in points, from its header (WMF's
	// placeable header, EMF's frame, SVM's preferred size).
	W, H float64
	// PlusOnly: an EMF whose drawing is in EMF+ records only (no EMF
	// records beside them), which are not played: it draws nothing.
	PlusOnly bool
	ops      []op
	// Skipped counts the records of each kind not played (by the
	// format's record type), for reports.
	Skipped map[int]int
	// Unsupported names what an SVG has that is not drawn (an element,
	// a feature), each once, in the order met
	Unsupported []string
	// Notes say what an SVG's text prints otherwise than it asks (a
	// font not found, a stand-in, another weight), each once
	Notes []Note
}

// Bounds is the picture's size in points.
func (p *Picture) Bounds() (w, h float64) { return p.W, p.H }

// Empty: the picture draws nothing.
func (p *Picture) Empty() bool { return len(p.ops) == 0 }

// KindOf is the kind of metafile data is, by its header; "" if none.
func KindOf(data []byte) Kind {
	switch {
	case bytes.HasPrefix(data, []byte("VCLMTF")):
		return SVM
	case len(data) >= 44 && binary.LittleEndian.Uint32(data) == 1 && string(data[40:44]) == " EMF":
		return EMF
	case len(data) >= 22 && binary.LittleEndian.Uint32(data) == 0x9AC6CDD7:
		return WMF
	case len(data) >= 18 && (binary.LittleEndian.Uint16(data) == 1 || binary.LittleEndian.Uint16(data) == 2) &&
		binary.LittleEndian.Uint16(data[2:]) == 9 && (binary.LittleEndian.Uint16(data[4:]) == 0x100 ||
		binary.LittleEndian.Uint16(data[4:]) == 0x300):
		return WMF
	}
	return ""
}

// Decode reads a WMF, EMF or SVM file, telling them by their headers. A
// file damaged after its header is read as far as it goes.
func Decode(data []byte) (pic *Picture, err error) {
	defer func() {
		if recovering {
			if r := recover(); r != nil {
				pic, err = nil, ErrFormat
			}
		}
	}()
	switch KindOf(data) {
	case SVM:
		return decodeSVM(data)
	case EMF:
		return decodeEMF(data)
	case WMF:
		return decodeWMF(data)
	}
	return nil, ErrFormat
}

// recovering: a panic decoding or painting (a bug) is caught, the file
// taken as damaged; tests fuzz with it off.
var recovering = true

// add appends an op, dropping one with no finite geometry.
func (p *Picture) add(o op) {
	if !o.finite() {
		return
	}
	p.ops = append(p.ops, o)
}

func (p *Picture) skip(kind int) {
	if p.Skipped == nil {
		p.Skipped = map[int]int{}
	}
	p.Skipped[kind]++
}

// rgb is an opaque colour.
func rgb(r, g, b uint8) color.RGBA { return color.RGBA{r, g, b, 255} }
