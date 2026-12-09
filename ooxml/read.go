package ooxml

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/style"
	"github.com/LaPingvino/inquire/units"
)

// Options are how a DOCX is read.
type Options struct {
	// Passthrough keeps the package and an index of what was mapped
	// (docs/DESIGN.md §7): every block gets an id, and what does not map
	// stays as {=raw} blocks.
	Passthrough bool
}

// Import reads a DOCX file into a bundle, keeping it for passthrough.
func Import(file string) (*bundle.Bundle, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	return Read(data, Options{Passthrough: true})
}

// styleInfo is a style of the package.
type styleInfo struct {
	typ, id, name, basedOn string
	n                      *office.Node
	isDefault              bool
}

// reader is the state of one import.
type reader struct {
	opt      Options
	pkg      *office.Package
	docData  []byte
	rels     *rels
	styles   map[string]*styleInfo
	defPara  string
	nums     numDefs
	notes    map[string]*office.Node // footnotes by id
	comments map[string]*office.Node
	noteLbl  map[string]string // footnote id → label
	noteIDs  []string          // footnote ids in label order
	data     map[string]string // field values by name
	files    map[string][]byte
	assetOf  map[string]string // media part → asset path
	used     map[string]bool   // ids taken
	sheet    *style.Sheet
	idx      *office.Index
	page     map[string]any
	entries  []entry
	// glueNames are the bookmarks at body level that name a block
	glueNames []string
}

// Read reads DOCX bytes into a bundle.
func Read(data []byte, opt Options) (*bundle.Bundle, error) {
	pkg, err := office.OpenPackage(data)
	if err != nil {
		return nil, fmt.Errorf("docx: %w", err)
	}
	r := newReader(pkg, opt)
	if err = r.load(); err != nil {
		return nil, err
	}
	doc, err := office.Parse(r.docData)
	if err != nil {
		return nil, fmt.Errorf("docx: document.xml: %w", err)
	}
	body := doc.Root().Child(W, "body")
	if body == nil {
		return nil, fmt.Errorf("docx: no body")
	}
	blocks := r.body(body)
	return r.finish(blocks, data)
}

func newReader(pkg *office.Package, opt Options) *reader {
	return &reader{opt: opt, pkg: pkg, styles: map[string]*styleInfo{}, notes: map[string]*office.Node{},
		comments: map[string]*office.Node{}, noteLbl: map[string]string{}, data: map[string]string{},
		files: map[string][]byte{}, assetOf: map[string]string{}, used: map[string]bool{}, page: map[string]any{},
		idx: &office.Index{Format: "docx", Styles: map[string]string{}, Notes: map[string]office.Note{}, Data: map[string]string{}}}
}

// load reads the parts around the body: relationships, styles,
// numbering, notes, comments.
func (r *reader) load() error {
	var err error
	if r.docData, err = r.pkg.Read("word/document.xml"); err != nil {
		return fmt.Errorf("docx: %w", err)
	}
	if d, err := r.pkg.Read("word/_rels/document.xml.rels"); err == nil {
		r.rels = readRels(d, "rId")
	} else {
		r.rels = newRels("rId")
	}
	if d, err := r.pkg.Read("word/styles.xml"); err == nil {
		r.readStyles(d)
	} else {
		r.sheet = style.Default()
	}
	if d, err := r.pkg.Read("word/numbering.xml"); err == nil {
		r.nums, _ = readNumbering(d)
	}
	r.readNotes("word/footnotes.xml", "footnote", r.notes)
	r.readNotes("word/comments.xml", "comment", r.comments)
	return nil
}

func (r *reader) readNotes(part, local string, into map[string]*office.Node) {
	d, err := r.pkg.Read(part)
	if err != nil {
		return
	}
	t, err := office.Parse(d)
	if err != nil || t.Root() == nil {
		return
	}
	for _, n := range t.Root().Children(W, local) {
		into[n.Get(W, "id")] = n
	}
}

func (r *reader) readStyles(data []byte) {
	r.sheet = style.Default()
	t, err := office.Parse(data)
	if err != nil || t.Root() == nil {
		return
	}
	var defaults style.Props
	if dd := t.Root().Child(W, "docDefaults"); dd != nil {
		readProps(dd.Path(W, "pPrDefault", "pPr"), dd.Path(W, "rPrDefault", "rPr"), &defaults)
	}
	for _, s := range t.Root().Children(W, "style") {
		si := &styleInfo{typ: s.Get(W, "type"), id: s.Get(W, "styleId"), name: s.Child(W, "name").Get(W, "val"),
			basedOn: s.Child(W, "basedOn").Get(W, "val"), n: s, isDefault: s.Get(W, "default") == "1" || s.Get(W, "default") == "true"}
		r.styles[si.id] = si
		if si.typ == "paragraph" && si.isDefault {
			r.defPara = si.id
		}
	}
	for _, si := range r.styles {
		fam := map[string]string{"paragraph": style.Paragraph, "character": style.Character, "table": style.Table}[si.typ]
		if fam == "" || plumbing[si.id] || si.isDefault && fam != style.Paragraph {
			continue
		}
		p := r.styleProps(si, fam)
		if si.id == r.defPara || si.basedOn == "" && fam == style.Paragraph {
			p = style.Over(defaults, p)
			p.BasedOn, p.Next = r.styleRef(si.basedOn), r.styleRef(si.n.Child(W, "next").Get(W, "val"))
		}
		r.idx.Styles[fam+"/"+si.id] = propsHash(&p)
		if d := r.sheet.Get(fam, si.id); d != nil && propsHash(d) == propsHash(&p) {
			continue // as the defaults have it
		}
		r.sheet.Set(fam, si.id, &p)
	}
}

// styleRef is a style id as styles.toml names it ("" for plumbing).
func (r *reader) styleRef(id string) string {
	if plumbing[id] {
		return ""
	}
	return id
}

func (r *reader) styleProps(si *styleInfo, fam string) style.Props {
	var p style.Props
	readProps(si.n.Child(W, "pPr"), si.n.Child(W, "rPr"), &p)
	p.BasedOn = r.styleRef(si.basedOn)
	p.Next = r.styleRef(si.n.Child(W, "next").Get(W, "val"))
	if fam == style.Paragraph && p.OutlineLevel == nil {
		if lvl := headingLevel(si); lvl > 0 && r.sheet.Get(style.Paragraph, si.id) != nil {
			p.OutlineLevel = r.sheet.Get(style.Paragraph, si.id).OutlineLevel
		}
	}
	if fam == style.Table {
		if tp := si.n.Child(W, "tblPr"); tp != nil {
			p.Border = readBorder(tp)
		}
		for _, c := range si.n.Children(W, "tblStylePr") {
			if c.Get(W, "type") == "firstRow" {
				p.HeaderBold = onOff(c.Path(W, "rPr", "b"))
			}
		}
	}
	return p
}

var headingName = regexp.MustCompile(`^(?i)heading ?([1-9])$`)

// headingLevel is the heading level a style gives by its name (0: none).
func headingLevel(si *styleInfo) int {
	for _, s := range []string{si.id, si.name} {
		if m := headingName.FindStringSubmatch(s); m != nil {
			return int(m[1][0] - '0')
		}
	}
	return 0
}

// finish makes the bundle: content, styles, data, assets, passthrough.
func (r *reader) finish(blocks []*model.Block, src []byte) (*bundle.Bundle, error) {
	for _, id := range r.noteIDs {
		n := r.notes[id]
		fb := &model.Block{Kind: model.Footnote, Label: r.noteLbl[id]}
		if n != nil {
			fb.Children = r.noteBlocks(n)
		}
		blocks = append(blocks, fb)
	}
	b := bundle.New("")
	b.Content = djot.Write(blocks)
	b.Reparse()
	r.readMeta(b)
	r.setData(b)
	if len(r.page) > 0 {
		r.sheet.Page = r.page
	}
	var err error
	if b.StylesTOML, err = r.sheet.Encode(); err != nil {
		return nil, err
	}
	if b.Styles, err = style.Parse(b.StylesTOML); err != nil {
		return nil, err
	}
	for k, v := range r.files {
		b.Files[k] = v
	}
	if r.opt.Passthrough {
		if err := r.index(b, blocks); err != nil {
			return nil, err
		}
		b.Files[Source] = src
		b.Files[office.IndexFile] = r.idx.Encode()
	}
	return b, nil
}

func (r *reader) readMeta(b *bundle.Bundle) {
	d, err := r.pkg.Read("docProps/core.xml")
	if err != nil {
		return
	}
	t, err := office.Parse(d)
	if err != nil || t.Root() == nil {
		return
	}
	for _, k := range t.Root().Elements() {
		switch k.Name.Local {
		case "title":
			b.Meta.Title = strings.TrimSpace(k.InnerText())
		case "creator":
			b.Meta.Author = strings.TrimSpace(k.InnerText())
		case "created":
			b.Meta.Date = plainDate(strings.TrimSpace(k.InnerText()))
		}
	}
}

// setData puts the field values read into data.toml (data.x) and meta
// (title, author, date when core.xml had none).
func (r *reader) setData(b *bundle.Bundle) {
	data := map[string]any{}
	for name, v := range r.data {
		r.idx.Data[name] = v
		switch name {
		case "title", "author", "date":
			m := map[string]*string{"title": &b.Meta.Title, "author": &b.Meta.Author, "date": &b.Meta.Date}[name]
			if *m == "" {
				*m = v
			}
			continue
		}
		key, ok := strings.CutPrefix(name, "data.")
		if !ok {
			continue
		}
		cur := data
		parts := strings.Split(key, ".")
		for _, p := range parts[:len(parts)-1] {
			next, ok := cur[p].(map[string]any)
			if !ok {
				next = map[string]any{}
				cur[p] = next
			}
			cur = next
		}
		cur[parts[len(parts)-1]] = v
	}
	b.Data = data
	all := map[string]any{}
	for k, v := range data {
		all[k] = v
	}
	if m := metaMap(b.Meta); len(m) > 0 {
		all["meta"] = m
	}
	if len(all) > 0 {
		var buf bytes.Buffer
		enc := toml.NewEncoder(&buf)
		enc.Indent = ""
		_ = enc.Encode(all)
		b.DataTOML = buf.String()
	}
}

// metaMap is the meta table's set keys.
func metaMap(m bundle.Meta) map[string]any {
	out := map[string]any{}
	for k, v := range map[string]string{"title": m.Title, "author": m.Author, "date": m.Date, "lang": m.Lang, "paper": m.Paper} {
		if v != "" {
			out[k] = v
		}
	}
	return out
}

// readPage reads the last section's page size and margins.
func (r *reader) readPage(sect *office.Node) {
	sz := sect.Child(W, "pgSz")
	if sz == nil {
		return
	}
	pt := func(s string) float64 { f, _ := strconv.ParseFloat(s, 64); return f / 20 }
	w, h := pt(sz.Get(W, "w")), pt(sz.Get(W, "h"))
	r.page["paper"] = paperName(w, h)
	if m := sect.Child(W, "pgMar"); m != nil {
		box := []string{ptStr(pt(m.Get(W, "top"))), ptStr(pt(m.Get(W, "right"))), ptStr(pt(m.Get(W, "bottom"))),
			ptStr(pt(m.Get(W, "left")))}
		if box[0] == box[1] && box[1] == box[2] && box[2] == box[3] {
			box = box[:1]
		}
		r.page["margins"] = strings.Join(box, " ")
	}
}

func ptStr(f float64) string { return strconv.FormatFloat(math.Round(f*100)/100, 'f', -1, 64) + "pt" }

// paperName is a page size by name when it is a known paper, else W×H.
func paperName(w, h float64) string {
	for _, n := range []string{"a4", "letter", "a5"} {
		pw, ph, _ := units.Paper(n)
		if math.Abs(pw-w) < 2 && math.Abs(ph-h) < 2 {
			return n
		}
		if math.Abs(pw-h) < 2 && math.Abs(ph-w) < 2 {
			return n + " landscape"
		}
	}
	return ptStr(w) + "×" + ptStr(h)
}

// asset is the bundle path of a media part, read in once.
func (r *reader) asset(target string) (string, bool) {
	part := path.Clean(path.Join("word", target))
	if a, ok := r.assetOf[part]; ok {
		return a, true
	}
	data, err := r.pkg.Read(part)
	if err != nil {
		return "", false
	}
	a := "assets/" + path.Base(part)
	for n := 2; r.files[a] != nil; n++ {
		a = fmt.Sprintf("assets/%d-%s", n, path.Base(part))
	}
	r.files[a] = data
	r.assetOf[part] = a
	return a, true
}
