package diagram

import (
	"bytes"
	"encoding/xml"
	"path"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/metafile"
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

// Restore makes each picture of a diagram (a paragraph holding only an
// SVG that keeps its spec, as DiagramView wrote it) the diagram block
// again, in place: the paragraph's id and style its own if the kept
// attributes have none, a spec file back in the bundle, the SVG asset
// gone when nothing else names it. A reader of a format that keeps the
// SVG calls it; it reports how many it restored.
func Restore(b *bundle.Bundle) int {
	if b == nil || b.Doc == nil {
		return 0
	}
	n := 0
	used := map[string]int{}
	model.WalkInlines(b.Doc.Blocks, func(in *model.Inline) {
		if in.Kind == model.Image {
			used[in.URL]++
		}
	})
	var walk func(bs []*model.Block)
	walk = func(bs []*model.Block) {
		for i, bl := range bs {
			walk(bl.Children)
			url, ok := lonePicture(bl)
			if !ok {
				continue
			}
			data := b.Files[url]
			if !metafile.IsSVG(data) {
				continue
			}
			d, file, spec, ok := Extract(data)
			if !ok {
				continue
			}
			if d.Attr.ID == "" {
				d.Attr.ID = bl.Attr.ID
			}
			if len(d.Attr.Classes) == 0 {
				d.Attr.Classes = bl.Attr.Classes
			}
			d.Src = bl.Src
			if file != "" && !safeSpec(file) { // a name an imported file gives: inside the bundle, no layer
				continue
			}
			if file != "" {
				if b.Files == nil {
					b.Files = map[string][]byte{}
				}
				if _, have := b.Files[file]; !have {
					b.Files[file] = spec
				}
			}
			if used[url]--; used[url] == 0 {
				delete(b.Files, url)
			}
			bs[i] = d
			n++
		}
	}
	walk(b.Doc.Blocks)
	return n
}

// lonePicture is the address of the one picture a paragraph holds (and
// nothing but spaces).
func lonePicture(b *model.Block) (string, bool) {
	if b.Kind != model.Para {
		return "", false
	}
	url := ""
	for _, in := range b.Inlines {
		switch {
		case in.Kind == model.Image && url == "":
			url = in.URL
		case (in.Kind == model.Text || in.Kind == model.SoftBreak) && strings.TrimSpace(in.Text) == "":
		default:
			return "", false
		}
	}
	return url, url != ""
}

// safeSpec reports whether a spec file named in an imported SVG may go
// into the bundle: inside it, and not its content or a layer.
func safeSpec(name string) bool {
	if !bundle.Inside(name) {
		return false
	}
	switch strings.ToLower(path.Clean(name)) {
	case bundle.ContentFile, bundle.ContentFileMD, bundle.InqsFile, bundle.StylesFile, bundle.LayoutFile, bundle.DataFile:
		return false
	}
	return !strings.HasPrefix(strings.ToLower(path.Clean(name)), "passthrough/")
}
