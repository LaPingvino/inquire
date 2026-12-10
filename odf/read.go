package odf

import (
	"fmt"
	"os"
	"path"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/layout"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/style"
)

// Options are how an ODT is read.
type Options struct {
	// Passthrough keeps the package and an index of what was mapped
	// (docs/DESIGN.md §7): every block gets an id, and what does not map
	// stays as {=raw} blocks.
	Passthrough bool
}

// Import reads an ODT file into a bundle, keeping it for passthrough.
func Import(file string) (*bundle.Bundle, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	return Read(data, Options{Passthrough: true})
}

// region is a tracked change.
type region struct {
	kind, author, date, text string
}

// reader is the state of one import.
type reader struct {
	opt     Options
	pkg     *office.Package
	content []byte
	named   map[string]*office.Node // named styles by "family/name"
	autos   map[string]*office.Node // automatic styles by "family/name"
	lists   map[string]*office.Node // list styles by name
	regions map[string]region
	notes   []*model.Block // footnotes in order
	data    map[string]string
	files   map[string][]byte
	assetOf map[string]string
	used    map[string]bool
	sheet   *style.Sheet
	idx     *office.Index
	page    map[string]any
	entries []entry
	// anchored frames: their layout, the entries of the blocks in each
	// text frame, whether a frame's text is being read and the prefix of
	// the ids made there
	layout       *layout.Layout
	frameEntries map[string][]entry
	inFrame      bool
	prefix       string
	frameN       int
	hosted       map[*office.Node]bool // the frames read as blocks of their own
	frameNodes   map[string]*office.Node
	// headers and footers (masters.go): styles.xml's master pages and
	// page layouts; region is set while one is read
	masterStyles *office.Node
	pageLayouts  map[string]*office.Node
	region       bool
	unpatched    []string // the frames in frames, written with their host
}

// entry is a top-level block read and the body elements it came from.
type entry struct {
	slots  []int
	opaque []string
	made   bool
}

// Read reads ODT bytes into a bundle.
func Read(data []byte, opt Options) (*bundle.Bundle, error) {
	pkg, err := office.OpenPackage(data)
	if err != nil {
		return nil, fmt.Errorf("odt: %w", err)
	}
	r := newReader(pkg, opt)
	text, err := r.load()
	if err != nil {
		return nil, err
	}
	blocks := r.body(text)
	return r.finish(blocks, data)
}

func newReader(pkg *office.Package, opt Options) *reader {
	return &reader{opt: opt, pkg: pkg, named: map[string]*office.Node{}, autos: map[string]*office.Node{},
		lists: map[string]*office.Node{}, regions: map[string]region{}, data: map[string]string{}, files: map[string][]byte{},
		assetOf: map[string]string{}, used: map[string]bool{}, page: map[string]any{},
		layout: &layout.Layout{Masters: map[string]*layout.Master{}}, frameEntries: map[string][]entry{},
		hosted: map[*office.Node]bool{}, frameNodes: map[string]*office.Node{}, pageLayouts: map[string]*office.Node{},
		idx: &office.Index{Format: "odt", Styles: map[string]string{}, Notes: map[string]office.Note{}, Data: map[string]string{}}}
}

// load reads styles and content; it returns office:text.
func (r *reader) load() (*office.Node, error) {
	var err error
	if r.content, err = r.pkg.Read("content.xml"); err != nil {
		return nil, fmt.Errorf("odt: %w", err)
	}
	doc, err := office.Parse(r.content)
	if err != nil {
		return nil, fmt.Errorf("odt: content.xml: %w", err)
	}
	r.sheet = style.Default()
	if d, err := r.pkg.Read("styles.xml"); err == nil {
		if t, err := office.Parse(d); err == nil && t.Root() != nil {
			r.styles(t.Root())
		}
	}
	root := doc.Root()
	r.collect(root.Child(Office, "automatic-styles"), r.autos)
	text := root.Path(Office, "body", "text")
	if text == nil {
		return nil, fmt.Errorf("odt: no office:text")
	}
	r.readRegions(text.Child(Text, "tracked-changes"))
	return text, nil
}

// collect notes styles and list styles of a styles element.
func (r *reader) collect(n *office.Node, into map[string]*office.Node) {
	if n == nil {
		return
	}
	for _, s := range n.Elements() {
		switch {
		case s.Is(Style, "style"):
			into[s.Get(Style, "family")+"/"+s.Get(Style, "name")] = s
		case s.Is(Text, "list-style"):
			r.lists[s.Get(Style, "name")] = s
		}
	}
}

func (r *reader) styles(root *office.Node) {
	r.collect(root.Child(Office, "styles"), r.named)
	r.collect(root.Child(Office, "automatic-styles"), r.autos)
	for i, k := range root.Path(Office, "automatic-styles").Children(Style, "page-layout") {
		if i == 0 {
			r.readPage(k.Child(Style, "page-layout-properties"))
		}
		r.pageLayouts[k.Get(Style, "name")] = k
	}
	r.masterStyles = root.Child(Office, "master-styles")
	for _, k := range sortedKeys(r.named) {
		s := r.named[k]
		fam := map[string]string{"paragraph": style.Paragraph, "text": style.Character}[s.Get(Style, "family")]
		name := office.StyleName(s.Get(Style, "name"))
		if fam == "" || plumbing[name] {
			continue
		}
		var p style.Props
		readProps(s, &p)
		p.BasedOn = office.StyleName(s.Get(Style, "parent-style-name"))
		p.Next = office.StyleName(s.Get(Style, "next-style-name"))
		if p.Next == name {
			p.Next = ""
		}
		r.idx.Styles[fam+"/"+name] = propsHash(&p)
		if d := r.sheet.Get(fam, name); d != nil && propsHash(d) == propsHash(&p) {
			continue
		}
		r.sheet.Set(fam, name, &p)
	}
}

// plumbing styles: what the writer adds that styles.toml has no word for
var plumbing = map[string]bool{"HorizontalLine": true}

func (r *reader) readPage(pp *office.Node) {
	if pp == nil {
		return
	}
	w, h := readLen(pp.Get(FO, "page-width")), readLen(pp.Get(FO, "page-height"))
	if w == nil || h == nil {
		return
	}
	r.page["paper"] = office.PaperName(w.Pt(), h.Pt())
	var box []float64
	for _, side := range []string{"top", "right", "bottom", "left"} {
		if l := readLen(pp.Get(FO, "margin-"+side)); l != nil {
			box = append(box, l.Pt())
		}
	}
	if len(box) == 4 {
		r.page["margins"] = office.Margins(box[0], box[1], box[2], box[3])
	}
	if c := pp.Child(Style, "columns"); c != nil && atoi(c.Get(FO, "column-count")) > 1 {
		r.layout.Page.Columns = atoi(c.Get(FO, "column-count"))
		if g := readLen(c.Get(FO, "column-gap")); g != nil {
			r.layout.Page.ColumnGap = *g
		}
	}
}

func (r *reader) readRegions(tc *office.Node) {
	for _, cr := range tc.Children(Text, "changed-region") {
		id := cr.Get(Text, "id")
		if id == "" {
			id = cr.Get("http://www.w3.org/XML/1998/namespace", "id")
		}
		for _, k := range cr.Elements() {
			info := k.Child(Office, "change-info")
			rg := region{kind: k.Name.Local, author: info.Child(DC, "creator").InnerText(), date: plainDate(info.Child(DC, "date").InnerText())}
			var paras []string
			for _, p := range k.Children(Text, "p") {
				paras = append(paras, p.InnerText())
			}
			rg.text = strings.Join(paras, " ")
			r.regions[id] = rg
		}
	}
}

// finish makes the bundle: content, styles, data, assets, passthrough.
func (r *reader) finish(blocks []*model.Block, src []byte) (*bundle.Bundle, error) {
	blocks = append(blocks, r.notes...)
	b := bundle.New("")
	b.Content = djot.Write(blocks)
	b.Reparse()
	r.readMeta(b)
	for k, v := range r.data {
		r.idx.Data[k] = v
	}
	office.SetData(b, r.data)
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
	if !r.layout.Empty() {
		b.LayoutTOML = r.layout.Encode()
		if b.Layout, err = layout.Parse(b.LayoutTOML); err != nil {
			return nil, err
		}
	}
	if r.opt.Passthrough {
		if err := r.index(b); err != nil {
			return nil, err
		}
		b.Files[Source] = src
		b.Files[office.IndexFile] = r.idx.Encode()
	}
	return b, nil
}

func (r *reader) readMeta(b *bundle.Bundle) {
	d, err := r.pkg.Read("meta.xml")
	if err != nil {
		return
	}
	t, err := office.Parse(d)
	if err != nil {
		return
	}
	m := t.Find(Office, "meta")
	if m == nil {
		return
	}
	b.Meta.Title = strings.TrimSpace(m.Child(DC, "title").InnerText())
	b.Meta.Author = strings.TrimSpace(m.Child(Meta, "initial-creator").InnerText())
	if b.Meta.Author == "" {
		b.Meta.Author = strings.TrimSpace(m.Child(DC, "creator").InnerText())
	}
	b.Meta.Date = plainDate(strings.TrimSpace(m.Child(Meta, "creation-date").InnerText()))
}

// asset is the bundle path of a package picture, read in once.
func (r *reader) asset(href string) (string, bool) {
	part := path.Clean(strings.TrimPrefix(href, "./"))
	if a, ok := r.assetOf[part]; ok {
		return a, true
	}
	data, err := r.pkg.Read(part)
	if err != nil {
		return "", false
	}
	name := office.AssetName(part, data)
	a := "assets/" + name
	for n := 2; r.files[a] != nil; n++ {
		a = fmt.Sprintf("assets/%d-%s", n, name)
	}
	r.files[a] = data
	r.assetOf[part] = a
	return a, true
}
