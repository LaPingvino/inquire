package odp

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/layout"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/slides"
	"github.com/LaPingvino/inquire/units"
)

// The namespaces an ODP reader needs.
const (
	nsOffice = "urn:oasis:names:tc:opendocument:xmlns:office:1.0"
	nsStyle  = "urn:oasis:names:tc:opendocument:xmlns:style:1.0"
	nsText   = "urn:oasis:names:tc:opendocument:xmlns:text:1.0"
	nsTable  = "urn:oasis:names:tc:opendocument:xmlns:table:1.0"
	nsDraw   = "urn:oasis:names:tc:opendocument:xmlns:drawing:1.0"
	nsFO     = "urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0"
	nsXLink  = "http://www.w3.org/1999/xlink"
	nsDC     = "http://purl.org/dc/elements/1.1/"
	nsMeta   = "urn:oasis:names:tc:opendocument:xmlns:meta:1.0"
	nsSVG    = "urn:oasis:names:tc:opendocument:xmlns:svg-compatible:1.0"
	nsPres   = "urn:oasis:names:tc:opendocument:xmlns:presentation:1.0"
	nsXML    = "http://www.w3.org/XML/1998/namespace"
)

// Source is where an imported ODP is kept in a bundle (DESIGN.md §7).
const Source = office.SourcePrefix + "odp"

// ImportFile reads an .odp file into a bundle, keeping it for
// passthrough.
func ImportFile(file string) (*bundle.Bundle, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	return Read(data)
}

// shape kinds
const (
	shTitle = "title" // the title placeholder
	shText  = "text"  // a frame with text: a body placeholder, a text box
	shPic   = "pic"   // a picture
	shTable = "table" // a table
	shRaw   = "raw"   // kept whole, a passthrough block: shapes with text that do not map
	shGlue  = ""      // kept where it is, not in the text: empty placeholders, footers, decoration, charts
	shNotes = "notes" // the page's presentation:notes
	shPage  = "page"  // what belongs to the page, not a shape: animations, forms
	shFoot  = "foot"  // the footnotes box the writer made (slides.FootnotesName): read as footnotes, kept as it is
	shGroup = "group" // a draw:g: its shapes are read as the page's own (their bytes stay inside the group when patched)
)

// shape is a child element of a draw:page.
type shape struct {
	n     *office.Node
	pos   int      // its position among its parent's child elements
	top   int      // the position of the page's child element it is (or is in)
	kids  []*shape // a group's shapes (or a draw:a's)
	link  string   // a draw:a's target around it
	key   string
	kind  string
	class string         // presentation:class
	box   *office.Node   // the text box (text shapes, titles, empty placeholders)
	els   []*office.Node // the text box's mapped elements: a block each
	// blocks are the blocks made of it, an element each for text shapes
	blocks []*model.Block
}

// page is one draw:page as read.
type page struct {
	n      int
	id     string // the anchor id: s1, s2, …
	node   *office.Node
	master string // the master name
	shapes []*shape
	byKey  map[string]*shape
	title  *shape
	// empty is an empty title placeholder (an untitled slide's), body an
	// empty body placeholder (outline or subtitle)
	empty  *shape
	body   *shape
	notes  *shape
	nbox   *office.Node   // the notes' text box
	nels   []*office.Node // the notes' mapped elements
	nextID int
}

// master is a style:master-page.
type master struct {
	style  string            // its style:name
	name   string            // the master name in layout.toml
	ph     map[string]string // presentation:style-name of its placeholders by class
	frames []layout.Frame
}

// deck is a presentation as read.
type deck struct {
	pkg      *office.Package
	content  []byte
	styles   []byte
	pres     *office.Node // office:presentation
	cauto    *office.Node // content.xml's office:automatic-styles
	pages    []*page
	autos    map[string]*office.Node // automatic styles by "family/name"
	named    map[string]*office.Node // common styles by "family/name"
	lists    map[string]*office.Node // list styles by name
	masters  []*master
	byStyle  map[string]*master
	byName   map[string]*master
	w, h     float64
	files    map[string][]byte
	assetOf  map[string]string
	pageName map[string]bool
}

// readDeck reads an ODP package's structure, masters and pages.
func readDeck(data []byte) (*deck, error) {
	pkg, err := office.OpenPackage(data)
	if err != nil {
		return nil, fmt.Errorf("odp: %w", err)
	}
	d := &deck{pkg: pkg, autos: map[string]*office.Node{}, named: map[string]*office.Node{}, lists: map[string]*office.Node{},
		byStyle: map[string]*master{}, byName: map[string]*master{}, files: map[string][]byte{}, assetOf: map[string]string{},
		pageName: map[string]bool{}, w: 28 / 2.54 * 72, h: 15.75 / 2.54 * 72}
	if d.content, err = pkg.Read("content.xml"); err != nil {
		return nil, fmt.Errorf("odp: %w", err)
	}
	t, err := office.Parse(d.content)
	if err != nil || t.Root() == nil {
		return nil, fmt.Errorf("odp: content.xml: %v", err)
	}
	if d.styles, err = pkg.Read("styles.xml"); err == nil {
		if st, err := office.Parse(d.styles); err == nil && st.Root() != nil {
			d.collect(st.Root().Child(nsOffice, "styles"), d.named)
			d.collect(st.Root().Child(nsOffice, "automatic-styles"), d.autos)
			d.readMasters(st.Root())
		}
	}
	d.cauto = t.Root().Child(nsOffice, "automatic-styles")
	d.collect(d.cauto, d.autos)
	d.pres = t.Root().Path(nsOffice, "body", "presentation")
	if d.pres == nil {
		return nil, fmt.Errorf("odp: no office:presentation")
	}
	for _, pg := range d.pres.Children(nsDraw, "page") {
		p := &page{n: len(d.pages) + 1, node: pg, master: slides.ContentMaster}
		p.id = fmt.Sprintf("s%d", p.n)
		if m := d.byStyle[pg.Get(nsDraw, "master-page-name")]; m != nil {
			p.master = m.name
		}
		d.pageName[pg.Get(nsDraw, "name")] = true
		d.pages = append(d.pages, p)
		d.readShapes(p)
	}
	return d, nil
}

// collect notes the styles and list styles of a styles element.
func (d *deck) collect(n *office.Node, into map[string]*office.Node) {
	for _, s := range n.Elements() {
		switch {
		case s.Is(nsStyle, "style"):
			into[s.Get(nsStyle, "family")+"/"+s.Get(nsStyle, "name")] = s
		case s.Is(nsText, "list-style"):
			d.lists[s.Get(nsStyle, "name")] = s
		}
	}
}

var (
	validName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]*$`)
	escName   = regexp.MustCompile(`_([0-9A-Fa-f]{2})_`)
)

// displayName is a style's name as shown: its display name, else its
// name with LibreOffice's _20_ escapes undone.
func displayName(n *office.Node) string {
	if s := n.Get(nsStyle, "display-name"); s != "" {
		return s
	}
	return escName.ReplaceAllStringFunc(n.Get(nsStyle, "name"), func(m string) string {
		v, _ := strconv.ParseUint(m[1:3], 16, 8)
		return string(rune(v))
	})
}

// masterName is the layout.toml name of a master page: its name when
// that is a plain word (so InQuire's own Title, Section and Content come
// back), else its words run together in CamelCase.
func masterName(display string) string {
	if validName.MatchString(display) {
		return display
	}
	var b strings.Builder
	for _, w := range strings.FieldsFunc(display, func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9')
	}) {
		b.WriteString(strings.ToUpper(w[:1]) + w[1:])
	}
	if b.Len() == 0 || !validName.MatchString(b.String()) {
		return "Layout" + b.String()
	}
	return b.String()
}

// readMasters reads the master pages: a layout.toml master each with its
// title and body placeholders as frames, and the page size.
func (d *deck) readMasters(root *office.Node) {
	taken := map[string]bool{}
	for i, mp := range root.Path(nsOffice, "master-styles").Children(nsStyle, "master-page") {
		if i == 0 {
			d.pageSize(root, mp.Get(nsStyle, "page-layout-name"))
		}
		name := masterName(displayName(mp))
		for n := 2; taken[name]; n++ {
			name = fmt.Sprintf("%s%d", strings.TrimRight(name, "0123456789"), n)
		}
		taken[name] = true
		m := &master{style: mp.Get(nsStyle, "name"), name: name, ph: map[string]string{}}
		bodies := 0
		for _, f := range mp.Children(nsDraw, "frame") {
			class := f.Get(nsPres, "class")
			if _, ok := m.ph[class]; !ok && class != "" {
				m.ph[class] = f.Get(nsPres, "style-name")
			}
			fname := ""
			switch class {
			case "title":
				fname = "title"
			case "outline", "subtitle": // body, body2, … in order: a second column is a second outline
				fname = slides.BodyFrame(bodies + 1)
				bodies++
			}
			if fname == "" || hasFrame(m.frames, fname) {
				continue
			}
			b := frameBox(f)
			m.frames = append(m.frames, layout.Frame{Name: fname, X: units.Length(b.X), Y: units.Length(b.Y),
				W: units.Length(b.W), H: units.Length(b.H)})
		}
		if nf := mp.Child(nsPres, "notes").Find(nsDraw, "frame"); nf != nil && nf.Get(nsPres, "class") == "notes" {
			m.ph["notes"] = nf.Get(nsPres, "style-name")
		}
		d.masters = append(d.masters, m)
		d.byStyle[m.style] = m
		d.byName[m.name] = m
	}
}

func hasFrame(fs []layout.Frame, name string) bool {
	for _, f := range fs {
		if f.Name == name {
			return true
		}
	}
	return false
}

func (d *deck) pageSize(root *office.Node, layoutName string) {
	for _, pl := range root.Path(nsOffice, "automatic-styles").Children(nsStyle, "page-layout") {
		if pl.Get(nsStyle, "name") != layoutName {
			continue
		}
		pp := pl.Child(nsStyle, "page-layout-properties")
		w, h := length(pp.Get(nsFO, "page-width")), length(pp.Get(nsFO, "page-height"))
		if w > 0 && h > 0 {
			d.w, d.h = w, h
		}
	}
}

// length is an ODF length in points (0 if it does not parse).
func length(s string) float64 {
	f, err := units.ParseLength(s)
	if err != nil {
		return 0
	}
	return f
}

// frameBox is a shape's position and size.
func frameBox(n *office.Node) slides.Box {
	return slides.Box{X: length(n.Get(nsSVG, "x")), Y: length(n.Get(nsSVG, "y")),
		W: length(n.Get(nsSVG, "width")), H: length(n.Get(nsSVG, "height"))}
}

var nonKey = regexp.MustCompile(`[^A-Za-z0-9_-]`)

// shapeKey is how the index knows a shape: its draw:id or xml:id, else
// its position on the page (pos: "3", or "3_2" in a group).
func shapeKey(n *office.Node, pos string, seen map[string]bool) string {
	k := n.Get(nsDraw, "id")
	if k == "" {
		k = n.Get(nsXML, "id")
	}
	k = nonKey.ReplaceAllString(k, "_")
	if k == "" || seen[k] {
		k = pos
	}
	seen[k] = true
	return k
}

// readShapes sorts a page's child elements into the kinds; a group's
// shapes are sorted as the page's own.
func (d *deck) readShapes(p *page) {
	seen := map[string]bool{}
	p.byKey = map[string]*shape{}
	for i, n := range p.node.Elements() {
		p.shapes = append(p.shapes, d.readShape(p, n, i, i, strconv.Itoa(i+1), seen))
	}
}

// all is the page's shapes with the groups' shapes in their place.
func (p *page) all() []*shape {
	var out []*shape
	var walk func([]*shape)
	walk = func(shs []*shape) {
		for _, sh := range shs {
			out = append(out, sh)
			walk(sh.kids)
		}
	}
	walk(p.shapes)
	return out
}

func (d *deck) readShape(p *page, n *office.Node, pos, top int, where string, seen map[string]bool) *shape {
	sh := &shape{n: n, pos: pos, top: top, key: shapeKey(n, where, seen), class: n.Get(nsPres, "class")}
	p.byKey[sh.key] = sh
	inGroup := strings.Contains(where, "_")
	switch {
	case n.Is(nsPres, "notes") && !inGroup:
		sh.kind = shNotes
		if p.notes == nil {
			p.notes = sh
			for _, f := range n.Children(nsDraw, "frame") {
				if f.Get(nsPres, "class") == "notes" && f.Child(nsDraw, "text-box") != nil {
					p.nbox = f.Child(nsDraw, "text-box")
					p.nels = textEls(p.nbox)
					break
				}
			}
		}
	case n.Name.Space != nsDraw || n.Name.Local == "page-thumbnail":
		sh.kind = shPage // forms, animations, foreign elements
		if inGroup {
			sh.kind = shGlue
		}
	case n.Is(nsDraw, "g"), n.Is(nsDraw, "a"): // a group; a shape to click
		sh.kind = shGroup
		for j, k := range n.Elements() {
			kid := d.readShape(p, k, j, top, fmt.Sprintf("%s_%d", where, j+1), seen)
			if n.Is(nsDraw, "a") && kid.link == "" {
				kid.link = n.Get(nsXLink, "href")
			}
			sh.kids = append(sh.kids, kid)
		}
	case n.Is(nsDraw, "frame"):
		d.frame(p, sh)
	case len(textEls(n)) > 0:
		// a shape's own text (a custom shape, a rectangle, …) reads as
		// a text box's
		sh.kind, sh.box, sh.els = shText, n, textEls(n)
	case strings.TrimSpace(n.InnerText()) != "":
		sh.kind = shRaw // shapes with text that do not map
	default:
		sh.kind = shGlue
	}
	return sh
}

// fixed placeholders: not content
var fixedClasses = map[string]bool{"header": true, "footer": true, "date-time": true, "page-number": true, "page": true, "handout": true}

func (d *deck) frame(p *page, sh *shape) {
	n := sh.n
	sh.box = n.Child(nsDraw, "text-box")
	switch {
	case fixedClasses[sh.class]:
		sh.kind = shGlue
	case sh.box != nil:
		sh.els = textEls(sh.box)
		switch {
		case sh.class == "title" && p.title == nil && p.empty == nil && len(sh.els) == 0:
			p.empty = sh
		case len(sh.els) == 0:
			sh.kind = shGlue
			if p.body == nil && (sh.class == "outline" || sh.class == "subtitle") {
				p.body = sh
			}
		case sh.class == "title" && p.title == nil:
			sh.kind = shTitle
			p.title = sh
		case sh.class == "" && n.Get(nsDraw, "name") == slides.FootnotesName:
			sh.kind = shFoot
		default:
			sh.kind = shText
		}
	case n.Child(nsTable, "table") != nil: // before the picture: a table's is its preview
		sh.kind = shTable
	case n.Child(nsDraw, "image") != nil:
		sh.kind = shPic
	case strings.TrimSpace(n.InnerText()) != "":
		sh.kind = shRaw
	default:
		sh.kind = shGlue
	}
}

// textEls are a text box's mapped elements: its paragraphs and lists
// that hold text (empty paragraphs stay in the glue between them).
func textEls(box *office.Node) []*office.Node {
	var out []*office.Node
	for _, e := range box.Elements() {
		if (e.Is(nsText, "p") || e.Is(nsText, "h") || e.Is(nsText, "list")) && hasText(e) {
			out = append(out, e)
		}
	}
	return out
}

func hasText(e *office.Node) bool {
	return strings.TrimSpace(e.InnerText()) != "" || e.Find(nsText, "page-number") != nil
}

// Read reads ODP bytes into a bundle: a slide a titled heading (or an
// anchored break), the body's text as paragraphs and lists, pictures,
// tables, the notes, and what does not map as passthrough blocks. The
// package and an index of what was mapped are kept, so Export patches
// it (DESIGN.md §7).
func Read(data []byte) (*bundle.Bundle, error) {
	b, _, err := read(data)
	return b, err
}

func read(data []byte) (*bundle.Bundle, *deck, error) {
	d, err := readDeck(data)
	if err != nil {
		return nil, nil, err
	}
	var parts []slides.Part
	for _, p := range d.pages {
		parts = append(parts, d.slidePart(p))
	}
	b := bundle.New("slides")
	b.Meta.SlideLevel = slides.JoinLevel
	d.readMeta(b)
	b.Content = djot.Write(slides.Join(parts))
	b.Reparse()
	b.LayoutTOML = d.layoutTOML()
	if b.Layout, err = layout.Parse(b.LayoutTOML); err != nil {
		return nil, nil, fmt.Errorf("odp: layout: %w", err)
	}
	for k, v := range d.files {
		b.Files[k] = v
	}
	idx, err := d.index(b)
	if err != nil {
		return nil, nil, err
	}
	b.Files[Source] = data
	b.Files[office.IndexFile] = idx.Encode()
	return b, d, nil
}

func (d *deck) readMeta(b *bundle.Bundle) {
	data, err := d.pkg.Read("meta.xml")
	if err != nil {
		return
	}
	t, err := office.Parse(data)
	if err != nil || t.Root() == nil {
		return
	}
	m := t.Root().Child(nsOffice, "meta")
	b.Meta.Title = strings.TrimSpace(m.Child(nsDC, "title").InnerText())
	b.Meta.Author = strings.TrimSpace(m.Child(nsMeta, "initial-creator").InnerText())
	if b.Meta.Author == "" {
		b.Meta.Author = strings.TrimSpace(m.Child(nsDC, "creator").InnerText())
	}
}

// slidePart is a page's content as blocks, every top-level block with
// an id (s3-1, s3-2, …).
func (d *deck) slidePart(p *page) slides.Part {
	sp := slides.Part{ID: p.id, Master: p.master}
	if p.title != nil {
		for i, e := range p.title.els {
			if i > 0 {
				sp.Title = append(sp.Title, model.Inline{Kind: model.HardBreak})
			}
			sp.Title = append(sp.Title, d.flatInlines(e)...)
		}
	}
	var frames []layout.Frame
	if m := d.byName[p.master]; m != nil {
		frames = m.frames
	}
	bodies := 0 // the page's outline placeholders so far: the n-th stands in the n-th body frame
	for _, sh := range p.all() {
		frame := ""
		if sh.class == "outline" || sh.class == "subtitle" {
			bodies++
			if f := slides.BodyFrame(bodies); bodies > 1 && hasFrame(frames, f) {
				frame = f
			}
		}
		switch sh.kind {
		case shText:
			for _, e := range sh.els {
				bl := d.element(e)
				bl.Attr.ID = p.newID()
				if frame != "" {
					bl.Attr.Set("frame", frame)
				}
				sh.blocks = append(sh.blocks, bl)
			}
		case shPic:
			sh.blocks = []*model.Block{{Kind: model.Para, Attr: model.Attr{ID: p.newID()}, Inlines: d.picture(sh)}}
		case shTable:
			bl := d.table(sh.n.Child(nsTable, "table"))
			bl.Attr.ID = p.newID()
			sh.blocks = []*model.Block{bl}
		case shRaw:
			sh.blocks = []*model.Block{d.raw(p, sh)}
		case shFoot:
			for _, e := range sh.els {
				sp.Foot = append(sp.Foot, d.element(e))
			}
		}
		sp.Body = append(sp.Body, sh.blocks...)
	}
	for _, e := range p.nels {
		sp.Notes = append(sp.Notes, d.element(e))
	}
	return sp
}

func (p *page) newID() string {
	p.nextID++
	return fmt.Sprintf("%s-%d", p.id, p.nextID)
}

// raw is a shape kept whole: a passthrough block with a preview of its
// text.
func (d *deck) raw(p *page, sh *shape) *model.Block {
	bl := &model.Block{Kind: model.Raw, Lang: "odp", Attr: model.Attr{ID: fmt.Sprintf("%s-x%s", p.id, sh.key)}}
	what := sh.n.Name.Local
	if sh.n.Is(nsDraw, "frame") {
		if k := sh.n.Elements(); len(k) > 0 {
			what = k[0].Name.Local
		}
	}
	bl.Attr.Set("kind", what)
	preview := strings.Join(strings.Fields(sh.n.InnerText()), " ")
	if len([]rune(preview)) > 60 {
		preview = string([]rune(preview)[:60]) + "…"
	}
	bl.Text = preview
	return bl
}

// picture is a picture frame as an image inline (its file in assets/,
// or the URL it links), inside a link when it stands in a draw:a.
func (d *deck) picture(sh *shape) []model.Inline {
	n := sh.n
	alt := strings.TrimSpace(n.Child(nsSVG, "desc").InnerText())
	if alt == "" {
		alt = strings.TrimSpace(n.Child(nsSVG, "title").InnerText())
	}
	href := n.Child(nsDraw, "image").Get(nsXLink, "href")
	url := d.asset(href)
	img := model.Inline{Kind: model.Image, Text: alt}
	if url == "" {
		url = outside(href)
		if strings.HasPrefix(href, "../") && url != "" { // a file beside the deck: kept a link
			img.Attr.Set("linked", "true")
		}
	}
	img.URL = url
	if sh.link != "" {
		return []model.Inline{{Kind: model.Link, URL: sh.link, Children: []model.Inline{img}}}
	}
	return []model.Inline{img}
}

// outside is a linked picture's URL: as written, a path beside the file
// without the "../" that leaves the package ("" for none).
func outside(href string) string {
	switch {
	case strings.Contains(href, "://"):
		return href
	case strings.HasPrefix(href, "../"):
		return strings.TrimPrefix(href, "../")
	}
	return ""
}

// asset is the bundle path of a picture in the package, read in once
// ("" for one outside it).
func (d *deck) asset(href string) string {
	part := strings.TrimPrefix(href, "./")
	if a, ok := d.assetOf[part]; ok {
		return a
	}
	data, err := d.pkg.Read(part)
	if err != nil {
		return ""
	}
	name := office.AssetName(part, data)
	a := "assets/" + name
	for n := 2; d.files[a] != nil; n++ {
		a = fmt.Sprintf("assets/%d-%s", n, name)
	}
	d.files[a] = data
	d.assetOf[part] = a
	return a
}

// layoutTOML writes the masters read: the page and a master each, in
// the package's order.
func (d *deck) layoutTOML() string {
	var b strings.Builder
	fmt.Fprintf(&b, "[page]\npaper = %q\n", office.PaperName(d.w, d.h))
	for _, m := range d.masters {
		fmt.Fprintf(&b, "\n[master.%s]\nframes = [\n", m.name)
		for _, f := range m.frames {
			fmt.Fprintf(&b, "  { name = %q, x = %q, y = %q, w = %q, h = %q },\n", f.Name,
				office.Pt(f.X.Pt()), office.Pt(f.Y.Pt()), office.Pt(f.W.Pt()), office.Pt(f.H.Pt()))
		}
		b.WriteString("]\n")
	}
	return b.String()
}

// blockKey is the hash a block is known by in the index: its Djot
// without its id.
func blockKey(bl *model.Block) string {
	c := *bl
	c.Attr.ID = ""
	return office.Key(djot.WriteBlock(&c))
}

// index records, a slide each, its anchor, page and content hash, and,
// a top-level block each, the shape it came from (Body "s3/<key>"),
// for text the element of the text box (Slots) and its hash.
func (d *deck) index(b *bundle.Bundle) (*office.Index, error) {
	idx := &office.Index{Format: "odp", Elements: len(d.pages)}
	ss := slides.Split(b)
	if len(ss) != len(d.pages) {
		return nil, fmt.Errorf("odp: %d slides read back from %d", len(ss), len(d.pages))
	}
	byID := map[string]*model.Block{}
	for _, bl := range b.Doc.Blocks {
		byID[bl.ID()] = bl
	}
	for i, p := range d.pages {
		part := p.node.Get(nsDraw, "name")
		if part == "" {
			part = strconv.Itoa(p.n)
		}
		idx.Slides = append(idx.Slides, office.SlideEntry{ID: p.id, Part: part, Hash: slideHash(ss[i])})
		for _, sh := range p.all() {
			for k, bl0 := range sh.blocks {
				bl := byID[bl0.Attr.ID]
				if bl == nil {
					return nil, fmt.Errorf("odp: block #%s not read back", bl0.Attr.ID)
				}
				e := office.Entry{ID: bl.ID(), Kind: bl.Kind.String(), Body: p.id + "/" + sh.key, Hashes: []string{blockKey(bl)}}
				if sh.kind == shText {
					e.Slots = []int{k}
				}
				idx.Blocks = append(idx.Blocks, e)
			}
		}
	}
	return idx, nil
}

// slideHash is a slide's content: its master, title, body, notes and
// footnotes as text.
func slideHash(s slides.Slide) string {
	parts := []string{s.Master, djot.WriteInlines(s.Title)}
	for _, bl := range s.Body {
		parts = append(parts, djot.WriteBlock(bl))
	}
	parts = append(parts, "notes")
	for _, bl := range s.Notes {
		parts = append(parts, djot.WriteBlock(bl))
	}
	if len(s.Footnotes) > 0 { // the footnotes box
		parts = append(parts, "footnotes")
		for _, bl := range s.Footnotes {
			parts = append(parts, djot.WriteBlock(bl))
		}
	}
	return office.Key(parts...)
}
