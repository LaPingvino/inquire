package odf

import (
	"fmt"
	"os"
	"path"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/layout"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/style"
	"github.com/LaPingvino/inquire/units"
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
	tocs    int // the tables of contents read
	opt     Options
	pkg     *office.Package
	content []byte
	named   map[string]*office.Node // named styles by "family/name"
	autos   map[string]*office.Node // content.xml's automatic styles by "family/name"
	mautos  map[string]*office.Node // styles.xml's (headers' and footers')
	fonts   map[string]string       // font faces' families by their declared name
	// stdNormal: the document's default paragraph style "Standard" is
	// InQuire's Normal (it has no "Normal" of its own)
	stdNormal bool
	// defLang is the language of the default paragraph style
	defLang string
	props   map[string]string       // the custom document properties
	lists   map[string]*office.Node // list styles by name
	// lists' item counts so far, by list style and by xml:id (what a
	// continuing list goes on from), and each item's number
	listCounts, listIDs map[string]*[10]int
	listNo              map[*office.Node]int
	// listsBy are the top-level numbered lists by the count they go on
	// with: two or more of one continue each other, and are named alike
	listsBy   map[*[10]int][]*model.Block
	listOrder []*[10]int
	regions   map[string]region
	notes     []*model.Block // footnotes in order
	data      map[string]string
	files     map[string][]byte
	assetOf   map[string]string
	used      map[string]bool
	sheet     *style.Sheet
	// outline is the counter the chapter numbering is ("" none);
	// seqStyles each sequence's numbering
	outline   string
	seqStyles map[string]string
	idx       *office.Index
	page      map[string]any
	entries   []entry
	// anchored frames: their layout, the entries of the blocks in each
	// text frame, whether a frame's text is being read and the prefix of
	// the ids made there
	layout       *layout.Layout
	frameEntries map[string][]entry
	inFrame      bool
	prefix       string
	frameN       int
	hosted       map[*office.Node]string // the frames read as blocks of their own, their names
	frameNodes   map[string]*office.Node
	// headers and footers (masters.go): styles.xml's master pages and
	// page layouts; region is set while one is read
	masterStyles *office.Node
	pageLayouts  map[string]*office.Node
	region       bool
	unpatched    []string // the frames in frames, written with their host
	losses       []string // what the read could not keep (bundle.Notes)
}

// entry is a top-level block read and the body elements it came from.
type entry struct {
	slots   []int
	opaque  []string
	carried []string
	made    bool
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
	office.ApplyTOCProps(blocks, r.props)
	if !r.opt.Passthrough { // (read for patching: as the index has it)
		office.PageBreaksIn(blocks)
		office.WritingLinesIn(blocks)
	}
	return r.finish(blocks, data)
}

func newReader(pkg *office.Package, opt Options) *reader {
	return &reader{opt: opt, pkg: pkg, named: map[string]*office.Node{}, autos: map[string]*office.Node{},
		mautos: map[string]*office.Node{}, fonts: map[string]string{},
		lists: map[string]*office.Node{}, regions: map[string]region{}, data: map[string]string{}, files: map[string][]byte{},
		assetOf: map[string]string{}, used: map[string]bool{}, page: map[string]any{},
		layout: &layout.Layout{Masters: map[string]*layout.Master{}}, frameEntries: map[string][]entry{},
		hosted: map[*office.Node]string{}, frameNodes: map[string]*office.Node{}, pageLayouts: map[string]*office.Node{},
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
	r.props = office.PackageProps(r.pkg)
	if d, err := r.pkg.Read("styles.xml"); err == nil {
		if t, err := office.Parse(d); err == nil && t.Root() != nil {
			r.styles(t.Root())
			r.readOutline(t.Root().Child(Office, "styles"))
		}
	}
	root := doc.Root()
	r.fontDecls(root)
	r.collect(root.Child(Office, "automatic-styles"), r.autos)
	text := root.Path(Office, "body", "text")
	if text == nil {
		return nil, fmt.Errorf("odt: no office:text")
	}
	r.readRegions(text.Child(Text, "tracked-changes"))
	r.layout.Page.FirstNumber = r.firstNumber(text)
	r.layout.Page.NumberFirstPage = office.NumberFirstPage(r.props)
	if pn, top, ok := office.PageFlags(r.props); ok { // InQuire's own file: as its layout had them
		r.layout.Page.PageNumbers, r.layout.Page.SpaceAtTop = pn, top
		return text, nil
	}
	no := false
	r.layout.Page.PageNumbers = &no // its footers have its page numbers
	r.layout.Page.SpaceAtTop = true
	const noSpaceAtTop = `"AddParaTableSpacingAtStart" config:type="boolean">false<`
	if st, err := r.pkg.Read("settings.xml"); err == nil && strings.Contains(string(st), noSpaceAtTop) {
		r.layout.Page.SpaceAtTop = false
	}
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
	r.fontDecls(root)
	r.collect(root.Child(Office, "styles"), r.named)
	r.collect(root.Child(Office, "automatic-styles"), r.mautos)
	for i, k := range root.Path(Office, "automatic-styles").Children(Style, "page-layout") {
		if i == 0 {
			r.readPage(k.Child(Style, "page-layout-properties"))
			r.layout.Page.MirrorMargins = k.Get(Style, "page-usage") == "mirrored"
			if pp := k.Child(Style, "page-layout-properties"); pp != nil {
				if g := readLen(pp.Get(LOExt, "margin-gutter")); g != nil && *g > 0 {
					r.layout.Page.Gutter = *g
					r.ungutter(g.Pt()) // its margin-left holds the gutter: layout's left is without it
				}
			}
		}
		r.pageLayouts[k.Get(Style, "name")] = k
	}
	r.masterStyles = root.Child(Office, "master-styles")
	if pl := root.Path(Office, "automatic-styles").Child(Style, "page-layout"); pl != nil {
		if pp := pl.Child(Style, "page-layout-properties"); pp != nil {
			r.readPageBackground(pp)
		}
	}
	r.stdNormal = r.named["paragraph/Standard"] != nil && r.named["paragraph/Normal"] == nil
	base := officeBase()
	for _, d := range root.Path(Office, "styles").Children(Style, "default-style") {
		if d.Get(Style, "family") == "paragraph" {
			if tp := d.Child(Style, "text-properties"); tp != nil {
				r.defLang = office.JoinLang(tp.Get(FO, "language"), tp.Get(FO, "script"), tp.Get(FO, "country"))
			}
			readProps(d, &base)
			r.family(&base)
			base.Lang = nil // (the document's: its meta)
			if base.Hyphenation != nil && !*base.Hyphenation {
				base.Hyphenation = nil // (not hyphenating is the default)
			}
		}
	}
	for _, k := range sortedKeys(r.named) {
		s := r.named[k]
		fam := map[string]string{"paragraph": style.Paragraph, "text": style.Character, "table": style.Table}[s.Get(Style, "family")]
		name := r.styleName(fam, s.Get(Style, "name"))
		if fam == "" {
			continue
		}
		if plumbing[name] {
			// not read (InQuire's own stands for it), but indexed as the
			// model has it, so an edit to it is patched in
			if d := r.sheet.Get(fam, name); d != nil {
				r.idx.Styles[fam+"/"+name] = propsHash(d)
			}
			continue
		}
		var p style.Props
		readProps(s, &p)
		r.family(&p)
		if p.Lang != nil && *p.Lang == r.defLang {
			p.Lang = nil // (the document's language: its meta says it)
		}
		p.BasedOn = r.styleName(fam, s.Get(Style, "parent-style-name"))
		p.Next = r.styleName(fam, s.Get(Style, "next-style-name"))
		if fam == style.Paragraph && p.BasedOn == "" { // a root style: over the document's defaults
			b, next := p.BasedOn, p.Next
			p = style.Over(base, p)
			p.BasedOn, p.Next = b, next
		}
		if p.Next == name {
			p.Next = ""
		}
		if mark := r.props[style.BoxMarkProp(fam, name)]; (fam == style.Character || fam == style.Table) && mark != "" {
			style.ReadBoxMark(&p, mark) // a pill's padding and radius, which run shading cannot say
		}
		if mark := r.props[style.BoxMarkProp(fam, name)]; fam == style.Paragraph && mark != "" {
			style.ReadBoxMarkText(&p, mark) // a box's radius, badge and exact borders and padding
		}
		if mark := r.props[style.LeadingMarkProp(name)]; fam == style.Paragraph && mark != "" {
			style.ReadLeadingMark(&p, mark) // InQuire's leading, written as an exact line
		}
		r.idx.Styles[fam+"/"+name] = propsHash(style.Rounded(&p))
		if d := r.sheet.Get(fam, name); d != nil && (propsHash(d) == propsHash(&p) || sameStyle(fam, name, d, &p)) {
			// the default style as InQuire writes it: styles.toml need not
			// say it, and the default is what the index knows it as
			r.idx.Styles[fam+"/"+name] = propsHash(d)
			continue
		}
		r.sheet.Set(fam, name, &p)
	}
}

// sameStyle reports whether a style read is the default one as an ODT
// has it (the same style:style; a root style over officeBase, as read).
func sameStyle(fam, name string, def, read *style.Props) bool {
	want := *def
	if fam == style.Paragraph && want.BasedOn == "" {
		want = style.Over(officeBase(), want)
		want.BasedOn, want.Next = def.BasedOn, def.Next
	}
	if want.Next == name {
		want.Next = ""
	}
	return styleXML(fam, name, &want, "", nil) == styleXML(fam, name, read, "", nil)
}

// officeBase is what an office document's paragraphs have unless its
// styles say otherwise: no gaps or indents, a single line, no widow or
// orphan control (LibreOffice's own styles say 2 and 2).
func officeBase() style.Props {
	zero := units.Length(0)
	single := "100%"
	black := "#000000"
	none := 1
	return style.Props{SpaceBefore: &zero, SpaceAfter: &zero, IndentLeft: &zero, IndentRight: &zero, IndentFirst: &zero,
		LineHeight: &single, Color: &black, Widows: &none, Orphans: &none}
}

// styleName is a style's name as styles.toml has it: the default
// paragraph style "Standard" is Normal.
func (r *reader) styleName(fam, name string) string {
	name = office.StyleName(name)
	if r.stdNormal && fam == style.Paragraph && name == "Standard" {
		return "Normal"
	}
	return name
}

// fontDecls reads the font faces a part declares.
func (r *reader) fontDecls(root *office.Node) {
	for _, f := range root.Path(Office, "font-face-decls").Children(Style, "font-face") {
		if fam := strings.Trim(f.Get(SVG, "font-family"), "'\""); fam != "" {
			r.fonts[f.Get(Style, "name")] = fam
		}
	}
}

// family sets a font named by its declaration to its family.
func (r *reader) family(p *style.Props) {
	if p.Font != nil {
		if fam, ok := r.fonts[*p.Font]; ok {
			p.Font = &fam
		}
	}
}

// auto is an automatic style ("family/name"): a header's or footer's
// from styles.xml, the body's from content.xml.
func (r *reader) auto(key string) *office.Node {
	first, second := r.autos, r.mautos
	if r.region {
		first, second = second, first
	}
	if a := first[key]; a != nil {
		return a
	}
	return second[key]
}

// plumbing styles: what the writer adds that styles.toml has no word for
var plumbing = map[string]bool{"HorizontalLine": true, indexLink: true}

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
	if m := r.props[office.PropPrefix+"page-margins"]; m != "" { // the margins InQuire's page had (its header or footer moved them)
		if _, err := units.ParseBox(m); err == nil {
			r.page["margins"] = m
		}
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
	r.nameLists()
	model.SeqAsText(blocks)
	b := bundle.New("")
	b.Notes = r.losses
	if !r.opt.Passthrough { // (a patch keeps the paragraphs' properties as they were)
		office.DropLeadingAttrs(r.sheet, r.props, blocks)
		blocks = office.MarginNotesIn(blocks, r.layout) // (a patch keeps them as the frames they are)
		blocks = office.RegionsIn(blocks, r.layout, r.page)
		var said []string
		blocks, said = office.RunningIn(blocks, r.layout, r.sheet, r.props)
		b.Notes = append(b.Notes, said...)
		office.ColorsIn(r.sheet, r.layout, r.props) // (CMYK colours, gradients: kept in custom properties)
	}
	b.SetBlocks(blocks)
	b.Meta.Lang = r.defLang
	r.readMeta(b)
	for k, v := range r.data {
		r.idx.Data[k] = v
	}
	office.SetData(b, r.data)
	office.DropDefaultPage(r.page)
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
	if l := strings.TrimSpace(m.Child(DC, "language").InnerText()); l != "" {
		b.Meta.Lang = l
	}
	for name, v := range r.props {
		office.SetProp(b, name, v)
	}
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

// ungutter takes the gutter out of the page's left margin as read
// (LibreOffice's fo:margin-left holds it; layout.toml's margins do not).
func (r *reader) ungutter(g float64) {
	m, ok := r.page["margins"].(string)
	if !ok || r.props[office.PropPrefix+"page-margins"] != "" { // InQuire's own margins, as layout had them
		return
	}
	box, err := units.ParseBox(m)
	if err != nil {
		return
	}
	r.page["margins"] = office.Margins(box[0], box[1], box[2], max(box[3]-g, 0))
}
