package roff

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

// The fixture exercises every mapping of the writer; the golden is the
// page as written, so the test fails if a mapping is dropped or
// changed.
const fixture = `+++
[meta]
title = "widget"
author = "A. U. Thor"
+++

# NAME

widget - frobnicates the *sprockets* with ` + "`care`" + `

# SYNOPSIS

*widget* [*--fast*] _file_ ...

# DESCRIPTION

A paragraph with *bold words*, _italic words_, ` + "`code span`" + `, a
[link](https://example.org/widget) and a note.[^n1]

- *--fast* frobnicates faster, with no questions asked.
- first bullet
- second bullet, with a nested list:
  - nested one
  - nested two

1. one
2. two

` + "```sh" + `
widget --fast .dotfile
echo "done"
` + "```" + `

> Quoted text, said by someone.

| Part | Count |
|------|-------|
| gear | 3 |
| spring | 12 |

.Second starts with a dot and a back\slash and "quotes".

[^n1]: The note text.
`

const golden = `'\" t
.TH WIDGET 1 "December 2026" "InQuire" "User Commands"
.SH NAME
widget \- frobnicates the \fBsprockets\fR with \f(CRcare\fR
.SH SYNOPSIS
\fBwidget\fR [\fB\-\-fast\fR] \fIfile\fR ...
.SH DESCRIPTION
A paragraph with \fBbold words\fR, \fIitalic words\fR, \f(CRcode span\fR, a link\f(CR <https://example.org/widget>\fR and a note.[1]
.TP
.B \-\-fast
frobnicates faster, with no questions asked.
.IP "\(bu" 4
first bullet
.IP "\(bu" 4
second bullet, with a nested list:
.RS
.IP "\(bu" 4
nested one
.IP "\(bu" 4
nested two
.RE
.IP "1." 4
one
.IP "2." 4
two
.nf
widget \-\-fast .dotfile
echo "done"
.fi
.RS
Quoted text, said by someone.
.RE
.TS
allbox;
l l .
Part	Count
_
gear	3
spring	12
.TE
.PP
\&.Second starts with a dot and a back\eslash and "quotes".
.SH FOOTNOTES
.IP "[1]" 4
The note text.
`

func TestWriteGolden(t *testing.T) {
	b, err := bundle.Parse(fixture)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := Write(b, &out, Options{Date: "December 2026"}); err != nil {
		t.Fatal(err)
	}
	if out.String() != golden {
		t.Errorf("golden mismatch:\ngot:\n%s\nwant:\n%s", out.String(), golden)
	}
}

// A paragraph of one bold run is a .B line, of bold and plain .BR, of
// italic and plain .IR.
func TestWriteFontLines(t *testing.T) {
	b, err := bundle.Parse("*Only bold*\n\n*Term* and its text\n\n_Emph_ and its text\n")
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := Write(b, &out, Options{Date: "December 2026"}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{".B Only bold\n", `.BR "Term" "and its text"`, `.IR "Emph" "and its text"`} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in:\n%s", want, out.String())
		}
	}
}

// A link alone in a paragraph is .UR/.UE.
func TestWriteLinkBlock(t *testing.T) {
	b, err := bundle.Parse("[the manual](https://example.org/manual)\n")
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := Write(b, &out, Options{Date: "December 2026"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "the manual\n.UR https://example.org/manual\n.UE\n") {
		t.Errorf("no .UR/.UE in:\n%s", out.String())
	}
}

// A long table cell is wrapped in T{ … T} so tbl can fold it (a bare
// long cell would set its column's width and run the table past the
// line); a short cell stands bare.
func TestWriteTableLongCell(t *testing.T) {
	b, err := bundle.Parse("| Part | Note |\n|---|---|\n| gear | a note of some length, well over forty characters of text |\n| spring | short |\n")
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := Write(b, &out, Options{Date: "December 2026"}); err != nil {
		t.Fatal(err)
	}
	s := out.String()
	if !strings.Contains(s, "T{\na note of some length, well over forty characters of text\nT}") {
		t.Errorf("long cell not wrapped:\n%s", s)
	}
	if strings.Contains(s, "T{\nshort\nT}") || !strings.Contains(s, "\tshort\n") {
		t.Errorf("short cell wrapped:\n%s", s)
	}
}

func TestEscape(t *testing.T) {
	for in, want := range map[string]string{
		`back\slash`:  `back\eslash`,
		"well-known":  `well\-known`,
		".TH is text": `\&.TH is text`,
		"'quoted":     "\\&'quoted",

		"plain": "plain",
	} {
		if got := Escape(in); got != want {
			t.Errorf("Escape(%q) = %q, want %q", in, got, want)
		}
	}
}
