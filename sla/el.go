// Package sla reads and writes Scribus documents (.sla, Scribus 1.6's
// format; docs/DESIGN.md §8): pages and master pages with their frames,
// linked text frames as one flow, paragraph and character styles,
// colours, pictures, tables, footnotes and lists, mapped onto the
// content model, styles.toml and layout.toml. What InQuire has no model
// for (CMYK colours, shapes, layers, Scribus's own settings) is kept
// with the source file for a faithful export (passthrough), as the
// office formats keep theirs.
package sla

import (
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/internal/office"
)

// el writes one XML element: its attributes in the order given.
type el struct {
	b    strings.Builder
	name string
}

func newEl(name string) *el {
	e := &el{name: name}
	e.b.WriteString("<" + name)
	return e
}

// a adds an attribute.
func (e *el) a(k, v string) *el {
	e.b.WriteString(" " + k + `="` + office.Attr(v) + `"`)
	return e
}

// f adds a number attribute.
func (e *el) f(k string, v float64) *el { return e.a(k, num(v)) }

// i adds an integer attribute.
func (e *el) i(k string, v int) *el { return e.a(k, strconv.Itoa(v)) }

// empty is the element closed: <name …/>.
func (e *el) empty() string { return e.b.String() + "/>" }

// open is the element's start tag.
func (e *el) open() string { return e.b.String() + ">" }

// num writes a number as Scribus does: as short as it says it, to a
// thousandth of a point.
func num(v float64) string {
	s := strconv.FormatFloat(float64(int64(v*1000+sign(v)*0.5))/1000, 'f', -1, 64)
	if s == "-0" {
		return "0"
	}
	return s
}

func sign(v float64) float64 {
	if v < 0 {
		return -1
	}
	return 1
}

// rect is a frame's outline as Scribus writes it, for path and copath.
func rect(w, h float64) string {
	return "M0 0 L" + num(w) + " 0 L" + num(w) + " " + num(h) + " L0 " + num(h) + " L0 0 Z"
}
