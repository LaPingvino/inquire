package diagram

import (
	"bytes"
	"encoding/xml"
	"strings"

	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/model"
)

// The drawing of a diagram keeps its spec, so that a format that keeps
// the SVG (ODT, DOCX, HTML, EPUB) reads back as the diagram block it
// was: an element in the SVG's metadata,
//
//	<metadata><inquire:diagram xmlns:inquire="…" lang="dot" attr="{#deps width=8cm}"
//	  spec="maps/mts.toml">the spec's text</inquire:diagram></metadata>
//
// attr the block's attributes (spec= among them for one from a file),
// spec the file for a diagram from a file (the text is the file's then).
// An SVG reader ignores metadata; InQuire's own reads it (Extract).

// Namespace is the metadata element's XML namespace.
const Namespace = "https://github.com/LaPingvino/inquire/diagram"

type metaElem struct {
	XMLName xml.Name `xml:"https://github.com/LaPingvino/inquire/diagram diagram"`
	Lang    string   `xml:"lang,attr,omitempty"`
	Attr    string   `xml:"attr,attr,omitempty"`
	Spec    string   `xml:"spec,attr,omitempty"`
	Text    string   `xml:",chardata"`
}

// Embed puts the block's spec into an SVG's metadata, right after the
// root's start tag.
func Embed(data []byte, b *model.Block, src Source) []byte {
	loc := rootRE.FindIndex(data)
	if loc == nil {
		return data
	}
	a := b.Attr
	e := metaElem{Lang: b.Lang, Spec: src.File, Text: string(src.Data)}
	if !a.Empty() {
		e.Attr = a.String()
	}
	var buf bytes.Buffer
	buf.WriteString(`<metadata><inquire:diagram xmlns:inquire="` + Namespace + `"`)
	attr := func(k, v string) {
		if v != "" {
			buf.WriteString(" " + k + `="`)
			_ = xml.EscapeText(&buf, []byte(v))
			buf.WriteString(`"`)
		}
	}
	attr("lang", e.Lang)
	attr("attr", e.Attr)
	attr("spec", e.Spec)
	buf.WriteString(">")
	_ = xml.EscapeText(&buf, []byte(e.Text))
	buf.WriteString("</inquire:diagram></metadata>\n")
	out := make([]byte, 0, len(data)+buf.Len())
	out = append(out, data[:loc[1]]...)
	out = append(out, '\n')
	out = append(out, buf.Bytes()...)
	return append(out, data[loc[1]:]...)
}

// Extract reads the diagram block an SVG drawing keeps (Embed): the
// block (its spec= naming the file for one from a file), and the file's
// name and bytes ("" inline). ok false: the SVG keeps none.
func Extract(data []byte) (b *model.Block, file string, spec []byte, ok bool) {
	i := bytes.Index(data, []byte(Namespace))
	if i < 0 {
		return nil, "", nil, false
	}
	start := bytes.LastIndex(data[:i], []byte("<inquire:diagram"))
	end := bytes.Index(data[i:], []byte("</inquire:diagram>"))
	if start < 0 || end < 0 {
		return nil, "", nil, false
	}
	var e metaElem
	if err := xml.Unmarshal(data[start:i+end+len("</inquire:diagram>")], &e); err != nil {
		return nil, "", nil, false
	}
	b = &model.Block{Kind: model.Diagram, Lang: e.Lang}
	if e.Attr != "" {
		if a, format, n, aok := djot.ParseAttr(e.Attr); aok && format == "" && n == len(e.Attr) {
			b.Attr = a
		}
	}
	if e.Spec != "" {
		if b.Attr.Get("spec") == "" {
			b.Attr.Set("spec", e.Spec)
		}
		return b, e.Spec, []byte(e.Text), true
	}
	b.Text = e.Text
	if b.Text != "" && !strings.HasSuffix(b.Text, "\n") {
		b.Text += "\n"
	}
	if b.Lang == "" {
		b.Lang = model.DiagramInqWire
	}
	return b, "", nil, true
}
