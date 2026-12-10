package pptx

import (
	"fmt"
	"os"
	"path"
	"regexp"
	"sort"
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

// The namespaces of PresentationML and DrawingML.
const (
	nsP  = "http://schemas.openxmlformats.org/presentationml/2006/main"
	nsA  = "http://schemas.openxmlformats.org/drawingml/2006/main"
	nsR  = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
	nsPR = "http://schemas.openxmlformats.org/package/2006/relationships"
	nsMC = "http://schemas.openxmlformats.org/markup-compatibility/2006"
)

// Source is where an imported PPTX is kept in a bundle (DESIGN.md §7).
const Source = office.SourcePrefix + "pptx"

// ImportFile reads a .pptx file into a bundle, keeping it for
// passthrough.
func ImportFile(file string) (*bundle.Bundle, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	return Read(data)
}

// rel is one relationship of a part, its target resolved to a part name
// (or kept as it is when external).
type rel struct {
	Type, Target string
	External     bool
}

// readRels reads the relationships of part (none when it has no rels
// part).
func readRels(pkg *office.Package, part string) map[string]rel {
	out := map[string]rel{}
	data, err := pkg.Read(relsName(part))
	if err != nil {
		return out
	}
	t, err := office.Parse(data)
	if err != nil || t.Root() == nil {
		return out
	}
	dir := path.Dir(part)
	for _, x := range t.Root().Children(nsPR, "Relationship") {
		r := rel{Type: x.Get("", "Type"), Target: x.Get("", "Target"), External: x.Get("", "TargetMode") == "External"}
		if !r.External {
			if strings.HasPrefix(r.Target, "/") {
				r.Target = strings.TrimPrefix(r.Target, "/")
			} else {
				r.Target = path.Clean(path.Join(dir, r.Target))
			}
		}
		out[x.Get("", "Id")] = r
	}
	return out
}

func relOfType(rs map[string]rel, typ string) (string, bool) {
	var ids []string
	for id, r := range rs {
		if r.Type == typ {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return "", false
	}
	sort.Strings(ids)
	return rs[ids[0]].Target, true
}

// part is an XML part read and parsed.
type part struct {
	name string
	data []byte
	root *office.Node
	rels map[string]rel
}

func readPart(pkg *office.Package, name string) (*part, error) {
	data, err := pkg.Read(name)
	if err != nil {
		return nil, err
	}
	t, err := office.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("pptx: %s: %w", name, err)
	}
	if t.Root() == nil {
		return nil, fmt.Errorf("pptx: %s is empty", name)
	}
	return &part{name: name, data: data, root: t.Root(), rels: readRels(pkg, name)}, nil
}

// shape kinds
const (
	shTitle = "title" // the title placeholder
	shText  = "text"  // text: a body placeholder, a text box, a shape with text
	shPic   = "pic"   // a picture
	shTable = "table" // a table
	shRaw   = "raw"   // kept whole, a passthrough block: charts, groups, media, …
	shGlue  = ""      // kept where it is, not in the text: empty placeholders, dates, footers, decoration
	shFoot  = "foot"  // the footnotes box the writer made (slides.FootnotesName): read as footnotes, kept as it is
)

// rshape is a shape of a slide's tree.
type rshape struct {
	n    *office.Node
	key  string // its cNvPr id
	kind string
	ph   string // the placeholder's type ("" not a placeholder; "body" by default)
	// bullets: the paragraphs have bullets unless they say otherwise (a
	// body placeholder's)
	bullets bool
	paras   []*office.Node // the mapped paragraphs (not empty ones)
	blocks  []*model.Block
	slots   [][]int // each block's paragraphs (indexes into paras)
}

// slide is one slide as read.
type slide struct {
	n      int
	id     string // the anchor id: s1, s2, …
	sldID  *office.Node
	p      *part
	notes  *part
	layout string // the layout part
	master string // the master name the layout maps to
	shapes []*rshape
	title  *rshape
	notesS *rshape // the notes' body placeholder
	nextID int     // block ids handed out
}

// source is a presentation as read.
type source struct {
	pkg     *office.Package
	pres    *part
	slides  []*slide
	w, h    float64 // the slide size in points
	layouts []string
	names   map[string]string // layout part → master name
	// phFrame is, by layout part, the body frame each of its content
	// placeholders is (by phKey): "body", "body2", …
	phFrame map[string]map[string]string
	files   map[string][]byte // assets
	assetOf map[string]string // media part → asset path
	l       *layout.Layout
}

// readDeck reads the presentation's structure and its slides' shapes.
func readDeck(data []byte) (*source, error) {
	pkg, err := office.OpenPackage(data)
	if err != nil {
		return nil, fmt.Errorf("pptx: %w", err)
	}
	d := &source{pkg: pkg, names: map[string]string{}, phFrame: map[string]map[string]string{},
		files: map[string][]byte{}, assetOf: map[string]string{}, w: 960, h: 540}
	presName := "ppt/presentation.xml"
	if t, ok := relOfType(readRels(pkg, ""), relOffice); ok {
		presName = t
	}
	if d.pres, err = readPart(pkg, presName); err != nil {
		return nil, err
	}
	if sz := d.pres.root.Child(nsP, "sldSz"); sz != nil {
		cx, _ := strconv.ParseFloat(sz.Get("", "cx"), 64)
		cy, _ := strconv.ParseFloat(sz.Get("", "cy"), 64)
		if cx > 0 && cy > 0 {
			d.w, d.h = cx/emu, cy/emu
		}
	}
	d.readLayouts()
	for i, sid := range d.pres.root.Path(nsP, "sldIdLst").Children(nsP, "sldId") {
		r, ok := d.pres.rels[sid.Get(nsR, "id")]
		if !ok || r.Type != relSlide {
			continue
		}
		p, err := readPart(pkg, r.Target)
		if err != nil {
			return nil, err
		}
		s := &slide{n: i + 1, id: fmt.Sprintf("s%d", len(d.slides)+1), sldID: sid, p: p}
		if t, ok := relOfType(p.rels, relLayout); ok {
			s.layout = t
		}
		s.master = d.names[s.layout]
		if s.master == "" {
			s.master = slides.ContentMaster
		}
		if t, ok := relOfType(p.rels, relNotes); ok {
			if np, err := readPart(pkg, t); err == nil {
				s.notes = np
			}
		}
		d.slides = append(d.slides, s)
		d.readShapes(s)
	}
	return d, nil
}

var validName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]*$`)

// readLayouts names every layout of the presentation's masters (a
// layout.toml master each) and reads their title and body frames.
func (d *source) readLayouts() {
	d.l = &layout.Layout{Masters: map[string]*layout.Master{}}
	d.l.Page.Paper = office.PaperName(d.w, d.h)
	taken := map[string]bool{}
	var masters []string
	for _, id := range d.pres.root.Path(nsP, "sldMasterIdLst").Children(nsP, "sldMasterId") {
		if r, ok := d.pres.rels[id.Get(nsR, "id")]; ok {
			masters = append(masters, r.Target)
		}
	}
	for _, mName := range masters {
		mp, err := readPart(d.pkg, mName)
		if err != nil {
			continue
		}
		for _, id := range mp.root.Path(nsP, "sldLayoutIdLst").Children(nsP, "sldLayoutId") {
			r, ok := mp.rels[id.Get(nsR, "id")]
			if !ok {
				continue
			}
			lp, err := readPart(d.pkg, r.Target)
			if err != nil {
				continue
			}
			name := layoutName(lp.root)
			for n := 2; taken[name]; n++ {
				name = fmt.Sprintf("%s%d", strings.TrimRight(name, "0123456789"), n)
			}
			taken[name] = true
			d.names[r.Target] = name
			d.layouts = append(d.layouts, r.Target)
			frames, byPh := d.frames(lp, mp)
			d.l.Masters[name] = &layout.Master{Frames: frames}
			d.phFrame[r.Target] = byPh
		}
	}
}

// layoutName is the master name a slide layout maps to: its own name
// when that is a plain word (InQuire's layouts are named after their
// masters), else by its type (title → Title, secHead → Section, obj →
// Content), else its name's words run together.
func layoutName(root *office.Node) string {
	name := strings.TrimSpace(root.Child(nsP, "cSld").Get("", "name"))
	if validName.MatchString(name) {
		return name
	}
	switch root.Get("", "type") {
	case "title":
		return slides.TitleMaster
	case "secHead":
		return slides.SectionMaster
	case "obj", "tx":
		return slides.ContentMaster
	}
	var b strings.Builder
	for _, w := range strings.FieldsFunc(name, func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9')
	}) {
		b.WriteString(strings.ToUpper(w[:1]) + w[1:])
	}
	if b.Len() == 0 || !validName.MatchString(b.String()) {
		return "Layout" + b.String()
	}
	return b.String()
}

// frames are a layout's title and body placeholders as frames, a
// placeholder without a position taking the master's of its type. The
// body placeholders (body, object, subtitle) are frames "body", "body2",
// … in the layout's order, so that Two Content's and Comparison's
// columns stay apart; byPh maps each one's key (phKey) to its frame.
func (d *source) frames(lp, mp *part) (out []layout.Frame, byPh map[string]string) {
	byPh = map[string]string{}
	hasTitle, bodies := false, 0
	for _, sp := range lp.root.Path(nsP, "cSld", "spTree").Children(nsP, "sp") {
		typ, ok := phType(sp)
		if !ok {
			continue
		}
		name := ""
		switch typ {
		case "title", "ctrTitle":
			if hasTitle {
				continue
			}
			name = "title"
		case "body", "subTitle", "obj":
			name = slides.BodyFrame(bodies + 1)
		default:
			continue
		}
		x := sp.Path(nsP, "spPr").Child(nsA, "xfrm")
		if x == nil && (name == "title" || name == "body") {
			x = masterXfrm(mp, name) // a second body without a place of its own would lie over the first
		}
		if x == nil {
			continue
		}
		if name == "title" {
			hasTitle = true
		} else {
			bodies++
			byPh[phKey(sp)] = name
		}
		box := xfrmBox(x)
		out = append(out, layout.Frame{Name: name, X: units.Length(box.X), Y: units.Length(box.Y),
			W: units.Length(box.W), H: units.Length(box.H)})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Name == "title" && out[j].Name != "title" }) // title first
	return out, byPh
}

// phKey is how a slide's placeholder finds its layout's: by idx, else
// (no idx) by type.
func phKey(sp *office.Node) string {
	ph := sp.Path(nsP, "nvSpPr", "nvPr", "ph")
	if ph == nil {
		ph = sp.Path(nsP, "nvPicPr", "nvPr", "ph")
	}
	if ph == nil {
		ph = sp.Path(nsP, "nvGraphicFramePr", "nvPr", "ph")
	}
	if idx := ph.Get("", "idx"); idx != "" && idx != "0" {
		return "idx" + idx
	}
	typ := ph.Get("", "type")
	if typ == "" || typ == "obj" {
		typ = "body"
	}
	return "type" + typ
}

// bodyFrame is the body frame a slide's shape stands in: its layout
// placeholder's ("" for none, or the first body frame).
func (d *source) bodyFrame(s *slide, sh *rshape) string {
	if _, ok := phType(sh.n); !ok && sh.n.Path(nsP, "nvGraphicFramePr", "nvPr", "ph") == nil {
		return ""
	}
	if name := d.phFrame[s.layout][phKey(sh.n)]; name != "body" {
		return name
	}
	return ""
}

func masterXfrm(mp *part, name string) *office.Node {
	for _, sp := range mp.root.Path(nsP, "cSld", "spTree").Children(nsP, "sp") {
		typ, ok := phType(sp)
		if !ok {
			continue
		}
		if name == "title" && (typ == "title" || typ == "ctrTitle") || name == "body" && typ == "body" {
			return sp.Path(nsP, "spPr").Child(nsA, "xfrm")
		}
	}
	return nil
}

func xfrmBox(x *office.Node) slides.Box {
	f := func(n *office.Node, a string) float64 { v, _ := strconv.ParseFloat(n.Get("", a), 64); return v / emu }
	off, ext := x.Child(nsA, "off"), x.Child(nsA, "ext")
	return slides.Box{X: f(off, "x"), Y: f(off, "y"), W: f(ext, "cx"), H: f(ext, "cy")}
}

// phType is a rshape's placeholder type ("body" when a placeholder names
// none), ok false when it is not a placeholder.
func phType(sp *office.Node) (string, bool) {
	ph := sp.Path(nsP, "nvSpPr", "nvPr", "ph")
	if ph == nil {
		ph = sp.Path(nsP, "nvPicPr", "nvPr", "ph")
	}
	if ph == nil {
		return "", false
	}
	if t := ph.Get("", "type"); t != "" {
		return t, true
	}
	return "body", true
}

// nvName is the cNvPr of a rshape (any kind).
func cNvPr(sh *office.Node) *office.Node {
	for _, k := range sh.Elements() {
		if strings.HasPrefix(k.Name.Local, "nv") {
			if c := k.Child(nsP, "cNvPr"); c != nil {
				return c
			}
		}
	}
	return nil
}

// readShapes sorts a slide's shapes into the kinds and reads their
// content; the notes slide's body placeholder is the notes.
func (d *source) readShapes(s *slide) {
	tree := s.p.root.Path(nsP, "cSld", "spTree")
	seen := map[string]bool{}
	var add func(tree *office.Node)
	add = func(tree *office.Node) {
		for _, n := range tree.Elements() {
			d.addShape(s, n, seen, add)
		}
	}
	add(tree)
	if s.notes != nil {
		for _, sp := range s.notes.root.Path(nsP, "cSld", "spTree").Children(nsP, "sp") {
			if typ, ok := phType(sp); ok && typ == "body" {
				s.notesS = &rshape{n: sp, key: cNvPr(sp).Get("", "id"), kind: shText}
				s.notesS.paras = textParas(sp)
				break
			}
		}
	}
}

// addShape reads one shape of a slide's tree; a group's shapes are read
// as the slide's own (their bytes stay inside the group when patched).
func (d *source) addShape(s *slide, n *office.Node, seen map[string]bool, group func(*office.Node)) {
	switch n.Name.Local {
	case "nvGrpSpPr", "grpSpPr", "extLst":
		return
	case "grpSp":
		if n.Is(nsP, "grpSp") {
			group(n)
			return
		}
	case "AlternateContent":
		// the choice PowerPoint shows: its shapes are read (the other
		// branches stay as they are when patched)
		if c := n.Child(nsMC, "Choice"); c != nil && n.Is(nsMC, "AlternateContent") {
			group(c)
			return
		}
	}
	// the key is the shape's id, unless it has none or shares it (copied
	// shapes): then its place in the tree
	key := cNvPr(n).Get("", "id")
	if key == "" || seen[key] {
		key = fmt.Sprintf("at%d", len(s.shapes)+1)
	}
	seen[key] = true
	sh := &rshape{n: n, key: key}
	s.shapes = append(s.shapes, sh)
	switch {
	case n.Is(nsP, "sp"):
		d.textShape(s, sh)
	case n.Is(nsP, "pic"):
		sh.kind = shPic
		if n.Path(nsP, "nvPicPr", "nvPr").Find(nsA, "videoFile") != nil || n.Path(nsP, "nvPicPr", "nvPr").Find(nsA, "audioFile") != nil {
			sh.kind = shRaw
		}
	case n.Is(nsP, "graphicFrame"):
		sh.kind = shRaw
		if n.Find(nsA, "tbl") != nil {
			sh.kind = shTable
		}
	case n.Is(nsP, "cxnSp"):
		sh.kind = shGlue
	default: // content parts
		sh.kind = shRaw
	}
}

// textParas are a rshape's paragraphs that hold text.
func textParas(sp *office.Node) []*office.Node {
	var out []*office.Node
	for _, p := range sp.Path(nsP, "txBody").Children(nsA, "p") {
		if strings.TrimSpace(p.InnerText()) != "" || p.Child(nsA, "fld") != nil {
			out = append(out, p)
		}
	}
	return out
}

func (d *source) textShape(s *slide, sh *rshape) {
	typ, isPh := phType(sh.n)
	sh.ph = typ
	sh.paras = textParas(sh.n)
	switch {
	case isPh && (typ == "title" || typ == "ctrTitle") && s.title == nil:
		sh.kind = shTitle
		s.title = sh
		if len(sh.paras) == 0 {
			sh.kind = shGlue // an empty title: an untitled slide
		}
	case isPh && (typ == "dt" || typ == "ftr" || typ == "sldNum" || typ == "hdr" || typ == "sldImg"):
		sh.kind = shGlue
	case !isPh && strings.HasPrefix(cNvPr(sh.n).Get("", "name"), PlaceholderPrefix):
		sh.kind = shPic // a picture PowerPoint cannot draw, as the writer left it
	case len(sh.paras) == 0:
		sh.kind = shGlue
	case !isPh && cNvPr(sh.n).Get("", "name") == slides.FootnotesName:
		sh.kind = shFoot
	default:
		sh.kind = shText
		sh.bullets = isPh && (typ == "body" || typ == "obj")
	}
}

// Read reads PPTX bytes into a bundle: a slide a titled heading (or an
// anchored break), the body's text as paragraphs and lists, pictures,
// tables, the notes, and what does not map as passthrough blocks. The
// package and an index of what was mapped are kept, so Export patches
// it (DESIGN.md §7).
func Read(data []byte) (*bundle.Bundle, error) {
	data, strict, _ := office.Transitional(data) // ISO Strict: its namespaces renamed
	d, err := readDeck(data)
	if err != nil {
		return nil, err
	}
	var parts []slides.Part
	for _, s := range d.slides {
		parts = append(parts, d.slidePart(s))
	}
	b := bundle.New("slides")
	b.Meta.SlideLevel = slides.JoinLevel
	d.readMeta(b)
	b.Content = djot.Write(slides.Join(parts))
	b.Reparse()
	b.LayoutTOML = layoutTOML(d.l, d.layouts, d.names)
	if b.Layout, err = layout.Parse(b.LayoutTOML); err != nil {
		return nil, fmt.Errorf("pptx: layout: %w", err)
	}
	for k, v := range d.files {
		b.Files[k] = v
	}
	idx, err := d.index(b)
	if err != nil {
		return nil, err
	}
	if !strict { // a patch would mix transitional names and Strict values: Strict exports fresh
		b.Files[Source] = data
		b.Files[office.IndexFile] = idx.Encode()
	}
	return b, nil
}

func (d *source) readMeta(b *bundle.Bundle) {
	data, err := d.pkg.Read("docProps/core.xml")
	if err != nil {
		return
	}
	t, err := office.Parse(data)
	if err != nil || t.Root() == nil {
		return
	}
	for _, k := range t.Root().Elements() {
		switch k.Name.Local {
		case "title":
			b.Meta.Title = strings.TrimSpace(k.InnerText())
		case "creator":
			b.Meta.Author = strings.TrimSpace(k.InnerText())
		}
	}
}

// slidePart is a slide's content as blocks, every top-level block with
// an id (s3-1, s3-2, …).
func (d *source) slidePart(s *slide) slides.Part {
	p := slides.Part{ID: s.id, Master: s.master}
	if s.title != nil && s.title.kind == shTitle {
		p.Title = d.titleInlines(s, s.title)
	}
	for _, sh := range s.shapes {
		switch sh.kind {
		case shText:
			sh.blocks, sh.slots = d.blocks(s.p, sh.paras, sh.bullets)
			for _, bl := range sh.blocks {
				bl.Attr.ID = s.newID()
			}
		case shPic:
			sh.blocks = []*model.Block{{Kind: model.Para, Attr: model.Attr{ID: s.newID()}, Inlines: d.picture(s, sh)}}
		case shTable:
			sh.blocks = []*model.Block{d.table(s, sh)}
			sh.blocks[0].Attr.ID = s.newID()
		case shRaw:
			sh.blocks = []*model.Block{d.raw(s, sh)}
		case shFoot:
			foot, _ := d.blocks(s.p, sh.paras, false)
			p.Foot = append(p.Foot, foot...)
		}
		if f := d.bodyFrame(s, sh); f != "" && sh.kind != shRaw {
			for _, bl := range sh.blocks {
				bl.Attr.Set("frame", f)
			}
		}
		p.Body = append(p.Body, sh.blocks...)
	}
	if s.notesS != nil {
		p.Notes, _ = d.blocks(s.notes, s.notesS.paras, false)
	}
	return p
}

func (s *slide) newID() string {
	s.nextID++
	return fmt.Sprintf("%s-%d", s.id, s.nextID)
}

func (d *source) titleInlines(s *slide, sh *rshape) []model.Inline {
	var out []model.Inline
	for i, p := range sh.paras {
		if i > 0 {
			out = append(out, model.Inline{Kind: model.HardBreak})
		}
		out = append(out, d.inlines(s.p, p)...)
	}
	return out
}

// raw is a rshape kept whole: a passthrough block with a preview of its
// text.
func (d *source) raw(s *slide, sh *rshape) *model.Block {
	bl := &model.Block{Kind: model.Raw, Lang: "pptx", Attr: model.Attr{ID: fmt.Sprintf("%s-x%s", s.id, sh.key)}}
	what := sh.n.Name.Local
	if g := sh.n.Find(nsA, "graphicData"); g != nil {
		uri := g.Get("", "uri")
		what = uri[strings.LastIndexByte(uri, '/')+1:]
	}
	bl.Attr.Set("kind", what)
	preview := strings.Join(strings.Fields(paraTexts(sh.n)), " ")
	if preview == "" { // no text: its name says what it is, but is not the deck's text
		if name := cNvPr(sh.n).Get("", "name"); name != "" {
			bl.Attr.Set("name", name)
		}
	}
	if len([]rune(preview)) > 60 {
		preview = string([]rune(preview)[:60]) + "…"
	}
	bl.Text = preview
	return bl
}

// paraTexts is the text under n, a space between paragraphs, so the
// texts of a group's shapes do not run together.
func paraTexts(n *office.Node) string {
	if n.Is(nsA, "p") {
		return n.InnerText() + " "
	}
	var b strings.Builder
	for _, k := range n.Kids {
		if k.IsText() {
			b.WriteString(k.InnerText())
			continue
		}
		b.WriteString(paraTexts(k))
	}
	return b.String()
}

// picture is a picture rshape as an image inline (its media in assets/;
// an SVG rather than its PNG stand-in; a linked picture by its URL),
// inside a link when clicking it follows one.
func (d *source) picture(s *slide, sh *rshape) []model.Inline {
	nv := cNvPr(sh.n)
	alt := nv.Get("", "descr")
	url := d.kept(s, nv)
	linked := false
	if blip := sh.n.Find(nsA, "blip"); blip != nil && url == "" {
		id := blip.Get(nsR, "embed")
		for _, k := range blip.Path(nsA, "extLst").Children(nsA, "ext") {
			for _, svg := range k.Elements() {
				if svg.Name.Local == "svgBlip" && svg.Get(nsR, "embed") != "" {
					id = svg.Get(nsR, "embed")
				}
			}
		}
		if r, ok := s.p.rels[id]; ok && !r.External {
			url = d.asset(r.Target)
		} else if r, ok := s.p.rels[blip.Get(nsR, "link")]; ok && r.External {
			url, linked = r.Target, !strings.Contains(r.Target, ":")
		}
	}
	if p, ok := strings.CutPrefix(nv.Get("", "name"), PlaceholderPrefix); ok && sh.n.Is(nsP, "sp") && url == "" {
		url = p
	}
	img := model.Inline{Kind: model.Image, Text: alt, URL: url}
	if linked { // a file beside the deck: kept a link
		img.Attr.Set("linked", "true")
	}
	if h := nv.Child(nsA, "hlinkClick"); h != nil {
		if r, ok := s.p.rels[h.Get(nsR, "id")]; ok && r.External && r.Target != "" {
			return []model.Inline{{Kind: model.Link, URL: r.Target, Children: []model.Inline{img}}}
		}
	}
	return []model.Inline{img}
}

// kept is the original the writer kept beside a picture PowerPoint
// cannot draw (named from its cNvPr's extension), on its placeholder or
// on the picture of its PNG drawing; "" none.
func (d *source) kept(s *slide, nv *office.Node) string {
	for _, x := range nv.Path(nsA, "extLst").Children(nsA, "ext") {
		if x.Get("", "uri") != extOriginal {
			continue
		}
		for _, o := range x.Elements() {
			if r, ok := s.p.rels[o.Get(nsR, "id")]; ok && !r.External {
				if a := d.asset(r.Target); a != "" {
					return a
				}
			}
		}
	}
	return ""
}

// asset is the bundle path of a media part, read in once.
func (d *source) asset(part string) string {
	if a, ok := d.assetOf[part]; ok {
		return a
	}
	data, err := d.pkg.Read(part)
	if err != nil {
		return ""
	}
	a := "assets/" + path.Base(part)
	for n := 2; d.files[a] != nil; n++ {
		a = fmt.Sprintf("assets/%d-%s", n, path.Base(part))
	}
	d.files[a] = data
	d.assetOf[part] = a
	return a
}

// table is a table rshape: the first row a header when the table says
// so, alignment from the first body row, merged cells empty.
func (d *source) table(s *slide, sh *rshape) *model.Block {
	tbl := sh.n.Find(nsA, "tbl")
	bl := &model.Block{Kind: model.Table, Header: tbl.Child(nsA, "tblPr").Get("", "firstRow") == "1"}
	for _, tr := range tbl.Children(nsA, "tr") {
		var row [][]model.Inline
		for _, tc := range tr.Children(nsA, "tc") {
			var cell []model.Inline
			if tc.Get("", "hMerge") != "1" && tc.Get("", "vMerge") != "1" {
				for i, p := range tc.Path(nsA, "txBody").Children(nsA, "p") {
					if i > 0 && len(cell) > 0 {
						cell = append(cell, model.T(" "))
					}
					cell = append(cell, d.inlines(s.p, p)...)
				}
			}
			row = append(row, cell)
		}
		bl.Rows = append(bl.Rows, row)
	}
	cols := 0
	for _, r := range bl.Rows {
		cols = max(cols, len(r))
	}
	for i := range bl.Rows {
		for len(bl.Rows[i]) < cols {
			bl.Rows[i] = append(bl.Rows[i], nil)
		}
	}
	bl.Align = make([]string, cols)
	rows := tbl.Children(nsA, "tr")
	if len(rows) > 0 {
		r := rows[0]
		if len(rows) > 1 && bl.Header {
			r = rows[1]
		}
		for c, tc := range r.Children(nsA, "tc") {
			if c < cols {
				bl.Align[c] = map[string]string{"l": "left", "ctr": "center", "r": "right"}[tc.Path(nsA, "txBody", "p", "pPr").Get("", "algn")]
			}
		}
	}
	return bl
}

// layoutTOML writes the layout read from the deck: its page and a
// master each layout, in the deck's order.
func layoutTOML(l *layout.Layout, order []string, names map[string]string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "[page]\npaper = %q\n", l.Page.Paper)
	for _, part := range order {
		name := names[part]
		m := l.Masters[name]
		fmt.Fprintf(&b, "\n[master.%s]\nframes = [\n", name)
		for _, f := range m.Frames {
			fmt.Fprintf(&b, "  { name = %q, x = %q, y = %q, w = %q, h = %q },\n", f.Name,
				office.Pt(f.X.Pt()), office.Pt(f.Y.Pt()), office.Pt(f.W.Pt()), office.Pt(f.H.Pt()))
		}
		b.WriteString("]\n")
	}
	return b.String()
}
