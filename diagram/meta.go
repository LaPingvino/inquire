package diagram

import (
	"bytes"
	"encoding/xml"
	"path"
	"sort"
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
// attr the block's attributes (spec= among them for one from a file,
// style= for one that names its sheet), spec the file for a diagram
// from a file (the text is the file's then), house the document's house
// sheet (meta's diagram-style) when it has one. Each style sheet file
// the drawing was drawn with, and the house sheet's, follows it, so
// nothing the document needs to draw it again is lost (docs/DESIGN.md,
// principle 7):
//
//	<inquire:sheet xmlns:inquire="…" name="styles/guide.toml">the sheet's text</inquire:sheet>
//
// and so does each data file its spec read (a map's [areas] geojson),
// by its name in the bundle:
//
//	<inquire:data xmlns:inquire="…" name="maps/zones.geojson">the file's text</inquire:data>
//
// An SVG reader ignores metadata; InQuire's own reads it (Extract).

// Namespace is the metadata element's XML namespace.
const Namespace = "https://github.com/LaPingvino/inquire/diagram"

type metaElem struct {
	XMLName xml.Name `xml:"https://github.com/LaPingvino/inquire/diagram diagram"`
	Lang    string   `xml:"lang,attr,omitempty"`
	Attr    string   `xml:"attr,attr,omitempty"`
	Spec    string   `xml:"spec,attr,omitempty"`
	House   string   `xml:"house,attr,omitempty"`
	Text    string   `xml:",chardata"`
}

type fileElem struct {
	XMLName xml.Name
	Name    string `xml:"name,attr"`
	Text    string `xml:",chardata"`
}

// Embed puts the block's spec into an SVG's metadata, right after the
// root's start tag, with the document's house sheet (house), the style
// sheet files it was drawn with (sheets, by name) and the data files
// its spec read (datas, by name).
func Embed(data []byte, b *model.Block, src Source, house string, sheets, datas map[string][]byte) []byte {
	loc := rootRE.FindIndex(data)
	if loc == nil {
		return data
	}
	a := b.Attr
	e := metaElem{Lang: b.Lang, Spec: src.File, House: house, Text: string(src.Data)}
	if !a.Empty() {
		e.Attr = a.String()
	}
	var buf bytes.Buffer
	attr := func(k, v string) {
		if v != "" {
			buf.WriteString(" " + k + `="`)
			_ = xml.EscapeText(&buf, []byte(v))
			buf.WriteString(`"`)
		}
	}
	buf.WriteString(`<metadata><inquire:diagram xmlns:inquire="` + Namespace + `"`)
	attr("lang", e.Lang)
	attr("attr", e.Attr)
	attr("spec", e.Spec)
	attr("house", e.House)
	buf.WriteString(">")
	_ = xml.EscapeText(&buf, []byte(e.Text))
	buf.WriteString("</inquire:diagram>")
	files := func(elem string, m map[string][]byte) {
		names := make([]string, 0, len(m))
		for n := range m {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			buf.WriteString(`<inquire:` + elem + ` xmlns:inquire="` + Namespace + `"`)
			attr("name", n)
			buf.WriteString(">")
			_ = xml.EscapeText(&buf, m[n])
			buf.WriteString("</inquire:" + elem + ">")
		}
	}
	files("sheet", sheets)
	files("data", datas)
	buf.WriteString("</metadata>\n")
	out := make([]byte, 0, len(data)+buf.Len())
	out = append(out, data[:loc[1]]...)
	out = append(out, '\n')
	out = append(out, buf.Bytes()...)
	return append(out, data[loc[1]:]...)
}

// Kept is what an SVG drawing keeps of its diagram block (Embed): the
// block (its spec= naming the file for one from a file), the spec
// file's name and bytes ("" inline), the document's house sheet, the
// style sheet files and the data files, by name.
type Kept struct {
	Block  *model.Block
	File   string
	Spec   []byte
	House  string
	Sheets map[string][]byte
	Data   map[string][]byte
}

// Extract reads the diagram block an SVG drawing keeps (Embed). ok
// false: the SVG keeps none. (A drawing from before style sheets keeps
// no sheets and no house.)
func Extract(data []byte) (k Kept, ok bool) {
	i := bytes.Index(data, []byte(Namespace))
	if i < 0 {
		return Kept{}, false
	}
	start := bytes.LastIndex(data[:i], []byte("<inquire:diagram"))
	end := bytes.Index(data[i:], []byte("</inquire:diagram>"))
	if start < 0 || end < 0 {
		return Kept{}, false
	}
	end += i + len("</inquire:diagram>")
	var e metaElem
	if err := xml.Unmarshal(data[start:end], &e); err != nil {
		return Kept{}, false
	}
	k.House = e.House
	k.Sheets, k.Data = extractFiles(data[end:], "sheet"), extractFiles(data[end:], "data")
	b := &model.Block{Kind: model.Diagram, Lang: e.Lang}
	k.Block = b
	if e.Attr != "" {
		if a, format, n, aok := djot.ParseAttr(e.Attr); aok && format == "" && n == len(e.Attr) {
			b.Attr = a
		}
	}
	if e.Spec != "" {
		if b.Attr.Get("spec") == "" {
			b.Attr.Set("spec", e.Spec)
		}
		k.File, k.Spec = e.Spec, []byte(e.Text)
		return k, true
	}
	b.Text = e.Text
	if b.Text != "" && !strings.HasSuffix(b.Text, "\n") {
		b.Text += "\n"
	}
	if b.Lang == "" {
		b.Lang = model.DiagramInqWire
	}
	return k, true
}

// extractFiles are the file elements (<inquire:sheet>, <inquire:data>)
// that follow a diagram element in its metadata (data: what follows
// it), by name.
func extractFiles(data []byte, elem string) map[string][]byte {
	if stop := bytes.Index(data, []byte("</metadata>")); stop >= 0 {
		data = data[:stop]
	}
	open, end := []byte("<inquire:"+elem+" "), []byte("</inquire:"+elem+">")
	var out map[string][]byte
	for {
		start := bytes.Index(data, open)
		if start < 0 {
			return out
		}
		stop := bytes.Index(data[start:], end)
		if stop < 0 {
			return out
		}
		stop += start + len(end)
		var e fileElem
		if err := xml.Unmarshal(data[start:stop], &e); err == nil && e.Name != "" && e.XMLName.Space == Namespace {
			if out == nil {
				out = map[string][]byte{}
			}
			out[e.Name] = []byte(e.Text)
		}
		data = data[stop:]
	}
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
			k, ok := Extract(data)
			if !ok {
				continue
			}
			d, file, spec := k.Block, k.File, k.Spec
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
			if b.Files == nil {
				b.Files = map[string][]byte{}
			}
			if file != "" {
				if _, have := b.Files[file]; !have {
					b.Files[file] = spec
				}
			}
			for name, data := range k.Sheets { // its style sheets, where they may go
				if _, have := b.Files[name]; !have && safeSpec(name) && bundle.SheetFile(name) {
					b.Files[name] = data
				}
			}
			for name, data := range k.Data { // its data files, where they may go
				if _, have := b.Files[name]; !have && safeSpec(name) && bundle.DataName(name) {
					b.Files[name] = data
				}
			}
			if b.Meta.DiagramStyle == "" && k.House != "" { // a format that lost the document's meta
				b.Meta.DiagramStyle = k.House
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
