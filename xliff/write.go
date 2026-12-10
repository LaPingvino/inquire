package xliff

import (
	"encoding/xml"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/model"
)

// The namespaces: XLIFF 2.x core (2.1 keeps 2.0's), and InQuire's own
// for what rebuilds the document from the file alone.
const (
	NS    = "urn:oasis:names:tc:xliff:document:2.0"
	InqNS = "https://github.com/LaPingvino/inquire/xliff"
)

// QuoteNote is the note on a quotation with a source: it is a published
// text, and its translation is the authorised one, not the translator's.
const QuoteNote = "Quotation from a published source: use its authorised translation, do not translate it yourself."

// Options are what a file says beyond the document.
type Options struct {
	SrcLang  string // the document's language (meta's lang, else "und")
	TrgLang  string // the language it is translated into ("" leaves it to the tool)
	Original string // the file it was made from (file's original=)
}

// Write writes the document's text as XLIFF 2.1.
func Write(b *bundle.Bundle, w io.Writer, o Options) error {
	if o.SrcLang == "" {
		o.SrcLang = b.Meta.Lang
	}
	if o.SrcLang == "" {
		o.SrcLang = "und"
	}
	x := &writer{}
	x.line(0, `<?xml version="1.0" encoding="UTF-8"?>`)
	head := `<xliff xmlns="` + NS + `" xmlns:inq="` + InqNS + `" version="2.1" srcLang="` + attr(o.SrcLang) + `"`
	if o.TrgLang != "" {
		head += ` trgLang="` + attr(o.TrgLang) + `"`
	}
	x.line(0, head+">")
	file := `<file id="f1"`
	if o.Original != "" {
		file += ` original="` + attr(o.Original) + `"`
	}
	x.line(1, file+">")
	if b.Meta.Title != "" {
		x.unitText("meta.title", `inq:kind="title"`, "the document's title", false, []model.Inline{model.T(b.Meta.Title)})
	}
	if front := frontOf(b); front != "" {
		x.line(2, `<unit id="meta.front" translate="no" inq:kind="front">`)
		x.line(3, `<notes><note category="role">the document's settings (meta, styles, layout, data): kept as they are</note></notes>`)
		x.line(3, `<originalData><data id="d1">`+text(front)+`</data></originalData>`)
		x.line(3, `<segment id="s1"><source><ph id="1" dataRef="d1" canCopy="no" canDelete="no"/></source></segment>`)
		x.line(2, "</unit>")
	}
	var quotes int // depth inside quotes with a source
	visit(b.Doc, visitor{
		enter: func(id string, bl *model.Block) {
			x.group(id, bl)
			if bl.Kind == model.Quote && bl.Attr.Get("source") != "" {
				quotes++
			}
		},
		leave: func(_ string, bl *model.Block) {
			if bl.Kind == model.Quote && bl.Attr.Get("source") != "" {
				quotes--
			}
			x.depth--
			x.line(x.depth+2, "</group>")
		},
		unit:   func(n node) { x.unit(n, quotes > 0) },
		opaque: x.opaque,
	})
	x.line(1, "</file>")
	x.line(0, "</xliff>")
	_, err := io.WriteString(w, x.b.String())
	return err
}

type writer struct {
	b     strings.Builder
	depth int // groups open
}

func (x *writer) line(indent int, s string) {
	x.b.WriteString(strings.Repeat(" ", indent))
	x.b.WriteString(s)
	x.b.WriteByte('\n')
}

// group opens a container's group, with what rebuilds it.
func (x *writer) group(id string, bl *model.Block) {
	a := []string{`id="` + attr(id) + `"`, `inq:kind="` + bl.Kind.String() + `"`}
	if !bl.Attr.Empty() {
		a = append(a, `inq:attr="`+attr(bl.Attr.String())+`"`)
	}
	switch bl.Kind {
	case model.List:
		if bl.Ordered {
			a = append(a, `inq:ordered="yes"`, `inq:start="`+strconv.Itoa(bl.Start)+`"`)
		}
		if bl.Marker != "" {
			a = append(a, `inq:marker="`+attr(bl.Marker)+`"`)
		}
		if bl.Loose {
			a = append(a, `inq:loose="yes"`)
		}
	case model.Footnote:
		a = append(a, `inq:label="`+attr(bl.Label)+`"`)
	case model.Table:
		if bl.Header {
			a = append(a, `inq:header="yes"`)
		}
		if len(bl.Align) > 0 {
			a = append(a, `inq:align="`+attr(strings.Join(bl.Align, ","))+`"`)
		}
	}
	x.line(x.depth+2, "<group "+strings.Join(a, " ")+">")
	x.depth++
}

// unit writes a translatable place.
func (x *writer) unit(n node, quoted bool) {
	bl := n.block
	var a []string
	var ins []model.Inline
	note := role(bl)
	switch {
	case n.source:
		a = append(a, `inq:kind="source"`)
		ins = djot.ParseInlines(bl.Attr.Get("source"))
		note = "the quotation's source, in the document's language"
		quoted = false
	case n.cell:
		a = append(a, `inq:kind="cell"`, `inq:row="`+strconv.Itoa(n.row)+`"`, `inq:col="`+strconv.Itoa(n.col)+`"`)
		ins = bl.Rows[n.row][n.col]
		note = fmt.Sprintf("table cell, row %d, column %d", n.row+1, n.col+1)
		if n.row == 0 && bl.Header {
			note = fmt.Sprintf("table header, column %d", n.col+1)
		}
	default:
		a = append(a, `inq:kind="`+bl.Kind.String()+`"`)
		if bl.Kind == model.Heading {
			a = append(a, `inq:level="`+strconv.Itoa(bl.Level)+`"`)
		}
		if !bl.Attr.Empty() {
			a = append(a, `inq:attr="`+attr(bl.Attr.String())+`"`)
		}
		ins = bl.Inlines
	}
	x.unitText(n.id, strings.Join(a, " "), note, quoted, ins)
}

// unitText writes a unit of text: its notes, the placeholders' original
// data, its source.
func (x *writer) unitText(id, attrs, note string, quoted bool, ins []model.Inline) {
	in := x.depth + 2
	open := `<unit id="` + attr(id) + `"`
	if quoted {
		open += ` translate="no"`
	}
	if attrs != "" {
		open += " " + attrs
	}
	x.line(in, open+">")
	var notes []string
	if note != "" {
		notes = append(notes, `<note category="role">`+text(note)+`</note>`)
	}
	if quoted {
		notes = append(notes, `<note category="quotation" priority="1">`+text(QuoteNote)+`</note>`)
	}
	if len(notes) > 0 {
		x.line(in+1, "<notes>")
		for _, n := range notes {
			x.line(in+2, n)
		}
		x.line(in+1, "</notes>")
	}
	s := &source{}
	s.inlines(ins)
	if len(s.data) > 0 {
		x.line(in+1, "<originalData>")
		for i, d := range s.data {
			x.line(in+2, `<data id="d`+strconv.Itoa(i+1)+`">`+text(d)+`</data>`)
		}
		x.line(in+1, "</originalData>")
	}
	x.line(in+1, `<segment id="s1">`)
	x.line(in+2, `<source xml:space="preserve">`+s.b.String()+`</source>`)
	x.line(in+1, "</segment>")
	x.line(in, "</unit>")
}

// opaque writes a block that is not translated (code, a passthrough
// element, a break) as a unit marked translate="no" holding it whole,
// so the file alone rebuilds the document.
func (x *writer) opaque(id string, bl *model.Block) {
	in := x.depth + 2
	x.line(in, `<unit id="`+attr(id)+`" translate="no" inq:kind="block">`)
	x.line(in+1, `<notes><note category="role">`+text(bl.Kind.String()+": kept as it is")+`</note></notes>`)
	x.line(in+1, `<originalData><data id="d1">`+text(djot.WriteBlock(bl))+`</data></originalData>`)
	x.line(in+1, `<segment id="s1"><source><ph id="1" dataRef="d1" canCopy="no" canDelete="no"/></source></segment>`)
	x.line(in, "</unit>")
}

// frontOf is the document's front matter as a single file has it (its
// meta, styles, layout and data, in TOML), without the +++ lines.
func frontOf(b *bundle.Bundle) string {
	full := b.TextIn(bundle.Djot)
	if !strings.HasPrefix(full, "+++\n") {
		return ""
	}
	end := strings.Index(full, "\n+++\n")
	if end < 0 {
		return ""
	}
	return full[4 : end+1]
}

// role is a note on what the block is, for the translator.
func role(bl *model.Block) string {
	r := bl.Kind.String()
	if bl.Kind == model.Heading {
		r = "heading " + strconv.Itoa(bl.Level)
	}
	if s := bl.Attr.Style(); s != "" {
		r += ", style " + s
	}
	return r
}

// source is a unit's text with its inline formatting as placeholders.
type source struct {
	b    strings.Builder
	data []string // the original data, d1, d2, …
	n    int      // inline codes so far
}

// sentinel stands for an inline's content while its marks are written.
const sentinel = "Zq9InQuireContent9qZ"

func (s *source) ref(d string) string {
	s.data = append(s.data, d)
	return "d" + strconv.Itoa(len(s.data))
}

func (s *source) inlines(ins []model.Inline) {
	for _, in := range ins {
		switch in.Kind {
		case model.Text:
			s.b.WriteString(text(in.Text))
		case model.SoftBreak:
			s.b.WriteString(" ")
		case model.Emph, model.Strong, model.Sub, model.Sup, model.Strike, model.Span, model.Link, model.Insert, model.Mark:
			shell := in
			shell.Children = []model.Inline{model.T(sentinel)}
			marks := djot.WriteInlines([]model.Inline{shell})
			start, end, ok := strings.Cut(marks, sentinel)
			if !ok {
				s.inlines(in.Children)
				continue
			}
			s.n++
			ds, de := s.ref(start), s.ref(end)
			typ, sub := "fmt", ""
			switch in.Kind {
			case model.Strong:
				sub = "xlf:b"
			case model.Emph:
				sub = "xlf:i"
			case model.Link:
				typ = "link"
			}
			open := `<pc id="` + strconv.Itoa(s.n) + `" dataRefStart="` + ds + `" dataRefEnd="` + de + `" canDelete="no" type="` + typ + `"`
			if sub != "" {
				open += ` subType="` + sub + `"`
			}
			s.b.WriteString(open + ">")
			s.inlines(in.Children)
			s.b.WriteString("</pc>")
		default:
			s.n++
			d := s.ref(djot.WriteInlines([]model.Inline{in}))
			ph := `<ph id="` + strconv.Itoa(s.n) + `" dataRef="` + d + `" canCopy="no" canDelete="no"`
			if disp := display(in); disp != "" {
				ph += ` disp="` + attr(disp) + `"`
			}
			s.b.WriteString(ph + "/>")
		}
	}
}

// display is how a tool shows a placeholder.
func display(in model.Inline) string {
	switch in.Kind {
	case model.NoteRef:
		return "[note " + in.Text + "]"
	case model.Field:
		return "{{" + in.Text + "}}"
	case model.Image:
		return "[picture: " + in.Text + "]"
	case model.CodeSpan:
		return in.Text
	case model.HardBreak:
		return "↵"
	}
	return ""
}

func text(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(clean(s)))
	return b.String()
}

func attr(s string) string { return text(s) }

// clean leaves out what XML 1.0 cannot hold.
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\t' || r == '\n' || r == '\r' || (r >= 0x20 && r != 0xFFFE && r != 0xFFFF) {
			return r
		}
		return -1
	}, s)
}
