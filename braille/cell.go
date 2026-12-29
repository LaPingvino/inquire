// Package braille writes a document as a braille book in BRF
// (Braille ASCII / NABCC, CRLF, form-feed pages): title page, table
// of contents with braille page numbers, chapter page breaks,
// endnotes, running page numbers, configurable cells per line and
// lines per page (docs/BRAILLE.md).
//
// Translation is pure Go, no cgo, no subprocess: deterministic and
// wasm-safe, like the rest of InQuire. Tables are grade-1
// (uncontracted) starter tables whose assignments follow the
// corresponding liblouis tables; the table data is separated in
// tables.go/tenji.go with its provenance and licence in NOTICE.
// Grade 2 (contracted) is refused, never approximated: see
// docs/BRAILLE.md for the grade-2/3 roadmap.
package braille

import "fmt"

// Cell is one six-dot braille cell. Bit n-1 is dot n.
type Cell uint8

// Dots makes a cell from dot numbers, e.g. Dots(1, 4, 6) is č in Czech.
func Dots(ds ...int) Cell {
	var c Cell
	for _, d := range ds {
		if d >= 1 && d <= 6 {
			c |= 1 << (d - 1)
		}
	}
	return c
}

// ParseDots makes a cell from a liblouis-style dot string: "146".
// "" and "0" are the blank cell.
func ParseDots(s string) Cell {
	var c Cell
	for _, r := range s {
		if r >= '1' && r <= '6' {
			c |= 1 << (r - '1')
		}
	}
	return c
}

// DotsString is the cell as liblouis writes it: "146", blank is "0".
func (c Cell) DotsString() string {
	if c == 0 {
		return "0"
	}
	s := ""
	for d := 1; d <= 6; d++ {
		if c&(1<<(d-1)) != 0 {
			s += fmt.Sprint(d)
		}
	}
	return s
}

// Unicode is the cell as a Unicode braille pattern (U+2800+bits).
func (c Cell) Unicode() rune { return rune(0x2800 + int(c)) }

// nabcc is the North American Braille ASCII Code: index is the cell's
// bit pattern, value is the ASCII byte a BRF file stores for it.
// Capital sign (dot 6) is ',', number sign (dots 3456) is '#',
// full stop (dots 256) is '4', comma (dot 2) is '1'.
const nabcc = " A1B'K2L@CIF/MSP\"E3H9O6R^DJG>NTQ,*5<-U8V.%[$+X!&;:4\\0Z7(_?W]#Y)="

// ASCII is the cell's BRF (Braille ASCII / NABCC) byte.
func (c Cell) ASCII() byte {
	if int(c) >= len(nabcc) {
		return '?'
	}
	return nabcc[c]
}

// Cells is a run of braille cells. A blank cell is a space.
type Cells []Cell

func (cs Cells) String() string {
	r := make([]rune, len(cs))
	for i, c := range cs {
		r[i] = c.Unicode()
	}
	return string(r)
}

// ASCII renders cells as BRF bytes (no line breaks).
func (cs Cells) ASCII() string {
	b := make([]byte, len(cs))
	for i, c := range cs {
		b[i] = c.ASCII()
	}
	return string(b)
}
