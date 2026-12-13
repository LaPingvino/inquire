package ooxml

import (
	"fmt"
	"os"
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/layout"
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
	tocs    int // the tables of contents read
	opt     Options
	pkg     *office.Package
	docData []byte
	rels    *rels
	styles  map[string]*styleInfo
	defPara string
	defLang string // the language of docDefaults' runs
	// autoHyph: settings.xml's w:autoHyphenation is on (a paragraph
	// hyphenates where w:suppressAutoHyphens does not stop it)
	autoHyph bool
	props    map[string]string // the custom document properties
	nums     numDefs
	counts   map[string]*[9]int // list items counted so far, by numbering
	// listsBy are the top-level numbered lists by the numbering they
	// count in: two or more of one go on from each other (a shared
	// numId across what stands between them), and are named alike
	listsBy         map[string][]*model.Block
	countersInOrder []string
	listNo          map[*office.Node]int    // a list paragraph's number
	notes           map[string]*office.Node // footnotes by id
	comments        map[string]*office.Node
	noteLbl         map[string]string // footnote id → label
	noteIDs         []string          // footnote ids in label order
	data            map[string]string // field values by name
	files           map[string][]byte
	assetOf         map[string]string // media part → asset path
	used            map[string]bool   // ids taken
	// regionSrc: the header and footer frames' parts, by frame name
	regionSrc map[string]regionPart
	// sources: Word's bibliography (b:Sources), BibTeX's fields by tag
	sources map[string]map[string]string
	// inBib: Word's bibliography field goes on into the next paragraph;
	// bibSeen: the document has one (it lists every source)
	inBib, bibSeen bool
	linked         map[string]bool // bookmark names a link or reference field points to
	sheet          *style.Sheet
	idx            *office.Index
	page           map[string]any
	entries        []entry
	// glueNames are the bookmarks at body level that name a block
	glueNames []string
	// anchored frames (frames.go): their layout, the entries of each text
	// box's blocks, whether a text box is being read and the prefix of
	// the ids made there, the run elements read as frames
	layout       *layout.Layout
	frameEntries map[string][]entry
	inFrame      bool
	prefix       string
	frameN       int
	hosted       map[*office.Node]bool
	frameNodes   map[string]*office.Node
	unpatched    []string // the text boxes in text boxes, written with their host
	losses       []string // what the read could not keep (bundle.Notes)
	pagePlaced   int      // frames placed on the page (their page number not known)
	liftAlign    string   // the alignment of the paragraph holding a lifted frame (liftedDrawing)
}

// Read reads DOCX bytes into a bundle.
func Read(data []byte, opt Options) (*bundle.Bundle, error) {
	data, strict, _ := office.Transitional(data) // ISO Strict: its namespaces renamed
	if strict {
		opt.Passthrough = false // a patch would mix transitional names and Strict values
	}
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
	var sect *office.Node
	if s := body.Elements(); len(s) > 0 && s[len(s)-1].Is(W, "sectPr") {
		sect = s[len(s)-1]
		r.readMaster(doc.Root(), sect)
	}
	blocks := r.body(body)
	office.ApplyTOCProps(blocks, r.props)
	if !r.opt.Passthrough { // (read for patching: as the index has it)
		office.PageBreaksIn(blocks)
		office.WritingLinesIn(blocks)
	}
	if sect != nil {
		blocks = append(blocks, r.headerFooters(sect)...) // after the body, as an ODT's
	}
	if r.props[office.RunningProp] == "" || r.opt.Passthrough { // (InQuire's own sections: its running content, kept)
		r.otherHeaders(body)
	}
	return r.finish(blocks, data)
}

func newReader(pkg *office.Package, opt Options) *reader {
	return &reader{opt: opt, pkg: pkg, styles: map[string]*styleInfo{}, notes: map[string]*office.Node{},
		comments: map[string]*office.Node{}, noteLbl: map[string]string{}, data: map[string]string{},
		files: map[string][]byte{}, assetOf: map[string]string{}, used: map[string]bool{},
		regionSrc: map[string]regionPart{}, linked: map[string]bool{}, page: map[string]any{},
		layout: &layout.Layout{Masters: map[string]*layout.Master{}}, frameEntries: map[string][]entry{},
		hosted: map[*office.Node]bool{}, frameNodes: map[string]*office.Node{},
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
	r.props = office.PackageProps(r.pkg) // (the styles' leading marks among them)
	if d, err := r.pkg.Read("word/styles.xml"); err == nil {
		r.readStyles(d)
	} else {
		r.sheet = style.Default()
	}
	if d, err := r.pkg.Read("word/numbering.xml"); err == nil {
		r.nums, _ = readNumbering(d)
	}
	r.readSources()
	r.layout.Page.NumberFirstPage = office.NumberFirstPage(r.props)
	if pn, top, ok := office.PageFlags(r.props); ok { // InQuire's own file: as its layout had them
		r.layout.Page.PageNumbers, r.layout.Page.SpaceAtTop = pn, top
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
		if c := defaults.Color; c != nil && r.props[inkProp] != "" && strings.EqualFold(*c, "#"+r.props[inkProp]) {
			defaults.Color = nil // InQuire's black for text without a colour (inkProp)
		}
		r.defLang = dd.Path(W, "rPrDefault", "rPr", "lang").Get(W, "val")
	}
	defaults.Lang = nil // (the document's: its meta)
	r.autoHyph = r.autoHyphenation()
	if r.autoHyph && (defaults.Hyphenation == nil || *defaults.Hyphenation) { // hyphenated, but where suppressed
		t := true
		defaults.Hyphenation = &t
	} else {
		defaults.Hyphenation = nil
	}
	for _, s := range t.Root().Children(W, "style") {
		si := &styleInfo{typ: s.Get(W, "type"), id: office.StyleName(s.Get(W, "styleId")), name: s.Child(W, "name").Get(W, "val"),
			basedOn: office.StyleName(s.Child(W, "basedOn").Get(W, "val")), n: s,
			isDefault: s.Get(W, "default") == "1" || s.Get(W, "default") == "true"}
		r.styles[si.id] = si
		if si.typ == "paragraph" && si.isDefault {
			r.defPara = si.id
		}
	}
	for _, si := range r.styles {
		fam := map[string]string{"paragraph": style.Paragraph, "character": style.Character, "table": style.Table}[si.typ]
		if fam == "" {
			continue
		}
		if plumbing[si.id] || si.isDefault && fam != style.Paragraph {
			// InQuire's own stands for it, what the file says of what
			// InQuire models over it (a header row's bold an edit wrote
			// there); indexed as the model has it, so an edit to it is
			// patched in
			if d := r.sheet.Get(fam, si.id); d != nil {
				if p := r.styleProps(si, fam); !plumbing[si.id] && (p.Border != nil || p.HeaderBold != nil) {
					q := style.Over(*d, style.Props{Border: p.Border, HeaderBold: p.HeaderBold})
					r.sheet.Set(fam, si.id, &q)
					d = &q
				}
				r.idx.Styles[fam+"/"+si.id] = propsHash(d)
			}
			continue
		}
		p := r.styleProps(si, fam)
		if si.id == r.defPara || si.basedOn == "" && fam == style.Paragraph {
			p = style.Over(defaults, p)
			p.BasedOn, p.Next = r.styleRef(si.basedOn), r.styleRef(si.n.Child(W, "next").Get(W, "val"))
		}
		if mark := r.props[style.TableKeepMarkProp(si.id)]; fam == style.Table && mark != "" {
			style.ReadTableKeepMark(&p, mark) // a table style's keeps, which Word's cannot say
		}
		if mark := r.props[style.BoxMarkProp(fam, si.id)]; fam == style.Character && mark != "" {
			style.ReadBoxMark(&p, mark) // a pill's padding and radius, which run shading cannot say
		}
		if mark := r.props[style.BoxMarkProp(fam, si.id)]; fam == style.Paragraph && mark != "" {
			style.ReadBoxMarkText(&p, mark) // a box's radius, badge and exact borders and padding
		}
		if mark := r.props[style.LeadingMarkProp(si.id)]; fam == style.Paragraph && mark != "" {
			style.ReadLeadingMark(&p, mark) // InQuire's leading, written as an exact line
		}
		if mark := r.props[style.WidowsMarkProp(si.id)]; fam == style.Paragraph && mark != "" {
			style.ReadWidowsMark(&p, mark) // widows and orphans Word's switch cannot say
		}
		r.idx.Styles[fam+"/"+si.id] = propsHash(style.Rounded(&p))
		if d := r.sheet.Get(fam, si.id); d != nil && propsHash(d) == propsHash(&p) {
			continue // as the defaults have it
		}
		r.sheet.Set(fam, si.id, &p)
	}
}

// styleRef is a style id as styles.toml names it ("" for plumbing).
func (r *reader) styleRef(id string) string {
	id = office.StyleName(id)
	if plumbing[id] {
		return ""
	}
	return id
}

// autoHyphenation reports whether settings.xml turns hyphenation on.
func (r *reader) autoHyphenation() bool {
	d, err := r.pkg.Read("word/settings.xml")
	if err != nil {
		return false
	}
	t, err := office.Parse(d)
	if err != nil || t.Root() == nil {
		return false
	}
	on := onOff(t.Root().Child(W, "autoHyphenation"))
	return on != nil && *on
}

func (r *reader) styleProps(si *styleInfo, fam string) style.Props {
	var p style.Props
	readProps(si.n.Child(W, "pPr"), si.n.Child(W, "rPr"), &p)
	if p.Lang != nil && *p.Lang == r.defLang {
		p.Lang = nil // (the document's language: its meta says it)
	}
	if p.Hyphenation != nil && *p.Hyphenation && !r.autoHyph {
		p.Hyphenation = nil // (not suppressed, but the document does not hyphenate)
	}
	if rPr := si.n.Child(W, "rPr"); fam == style.Character && p.Background == nil && rPr.Child(W, "shd") != nil {
		p.Background = getShd(rPr) // a character style's shading, on its runs
	}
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
			p.Padding = readCellMar(tp)
		}
		for _, c := range si.n.Children(W, "tblStylePr") {
			if c.Get(W, "type") == "firstRow" {
				p.HeaderBold = onOff(c.Path(W, "rPr", "b"))
			}
		}
		if p.HeaderBold == nil && !si.isDefault {
			// Word draws a header row bold only when its style says so;
			// InQuire's default is bold (style.Props.HeaderIsBold)
			plain := false
			p.HeaderBold = &plain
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
	r.nameLists()
	model.SeqAsText(blocks)
	b := bundle.New("")
	if _, _, own := office.PageFlags(r.props); own && r.pagePlaced > 0 { // (a file InQuire wrote: its frames had pages)
		r.losses = append(r.losses, fmt.Sprintf("%d frame(s) placed on the page keep their place, not their page number "+
			"(a DOCX anchors them in a paragraph): they go with their paragraph", r.pagePlaced))
	}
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
	r.sourcesData()
	if r.bibSeen && b.Meta.Nocite == "" {
		b.Meta.Nocite = "@*" // Word's bibliography lists every source, cited or not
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
		if err := r.index(b, blocks); err != nil {
			return nil, err
		}
		b.Files[Source] = src
		b.Files[office.IndexFile] = r.idx.Encode()
	}
	return b, nil
}

func (r *reader) readMeta(b *bundle.Bundle) {
	for name, v := range r.props {
		office.SetProp(b, name, v)
	}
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
		case "language":
			if l := strings.TrimSpace(k.InnerText()); l != "" {
				b.Meta.Lang = l
			}
		}
	}
}

// readPage reads the last section's page size and margins.
func (r *reader) readPage(sect *office.Node) {
	sz := sect.Child(W, "pgSz")
	if sz == nil {
		return
	}
	pt := func(s string) float64 { f, _ := twipsPt(s); return f }
	w, h := pt(sz.Get(W, "w")), pt(sz.Get(W, "h"))
	r.page["paper"] = office.PaperName(w, h)
	if m := sect.Child(W, "pgMar"); m != nil {
		r.page["margins"] = office.Margins(pt(m.Get(W, "top")), pt(m.Get(W, "right")), pt(m.Get(W, "bottom")), pt(m.Get(W, "left")))
		if g := pt(m.Get(W, "gutter")); g > 0 {
			r.layout.Page.Gutter = units.Length(g)
		}
	}
	if d, err := r.pkg.Read("word/settings.xml"); err == nil {
		if t, err := office.Parse(d); err == nil && t.Root() != nil {
			if on := onOff(t.Root().Child(W, "mirrorMargins")); on != nil && *on {
				r.layout.Page.MirrorMargins = true
			}
		}
	}
	if pn := sect.Child(W, "pgNumType"); pn != nil {
		if n, err := strconv.Atoi(pn.Get(W, "start")); err == nil {
			r.layout.Page.FirstNumber = &n
		}
	}
	if c := sect.Child(W, "cols"); c != nil {
		if n, _ := strconv.Atoi(c.Get(W, "num")); n > 1 {
			r.layout.Page.Columns, r.layout.Page.ColumnGap = n, units.Length(pt(c.Get(W, "space")))
		}
	}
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
