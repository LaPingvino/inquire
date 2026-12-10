//nolint:lll // XML templates read best on one line each
package pptx

import (
	"bytes"
	"cmp"
	"fmt"
	"io"
	"os"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/slides"
)

// ExportFile writes a bundle as a .pptx file (Export), only once it
// succeeded.
func ExportFile(b *bundle.Bundle, file string) error {
	var buf bytes.Buffer
	if err := Export(b, &buf); err != nil {
		return err
	}
	return os.WriteFile(file, buf.Bytes(), 0o644)
}

// Export writes a bundle as PPTX: the imported package patched when the
// bundle came from one (DESIGN.md §7), else a fresh package (Write).
//
// Patching keeps every part it need not change byte for byte: a slide
// whose content is unchanged is copied whole with its notes; in a
// changed slide the shapes whose blocks are unchanged are kept, a text
// shape is rewritten paragraph by paragraph (unchanged paragraphs keep
// their bytes, new ones take their neighbour's look), a changed picture
// or table is written again where it stood, a shape whose blocks were
// deleted goes. Slides follow content.dj's order; new slides are made on
// the source's layout of their master's name; deleted ones are removed.
func Export(b *bundle.Bundle, out io.Writer) error {
	if src, ok := b.Files[Source]; ok {
		if data, ok := b.Files[office.IndexFile]; ok {
			if idx, err := office.ReadIndex(data); err == nil && idx.Format == "pptx" {
				return patch(b, src, idx, out)
			}
		}
	}
	data, err := Write(b)
	if err != nil {
		return err
	}
	_, err = out.Write(data)
	return err
}

// patcher is one patching export.
type patcher struct {
	*writer
	d       *source
	idx     *office.Index
	entries map[string]*office.Entry
	changed map[string][]byte
	removed map[string]bool
	layout  map[string]string // master name → layout part
	slideN  int               // the last slide part number taken
	notesN  int
	pres    *relsEdit // presentation.xml's relationships
	// addedNotesMaster is the relationship of a notes master the export
	// had to add
	addedNotesMaster string
}

var (
	partNum = regexp.MustCompile(`(\d+)\.xml$`)
	cNvPrID = regexp.MustCompile(`<p:cNvPr id="(\d+)"`)
)

//nolint:gocyclo,funlen // the steps of one export, in order
func patch(b *bundle.Bundle, src []byte, idx *office.Index, out io.Writer) error {
	d, err := readDeck(src)
	if err != nil {
		return err
	}
	if len(d.slides) != idx.Elements {
		data, err := Write(b) // not the package the index was made for
		if err != nil {
			return err
		}
		_, err = out.Write(data)
		return err
	}
	for _, s := range d.slides {
		d.slidePart(s) // the shapes' blocks, as the import made them
	}
	p := &patcher{writer: newWriter(b), d: d, idx: idx, entries: idx.ByID(), changed: map[string][]byte{},
		removed: map[string]bool{}, layout: map[string]string{}}
	for part, name := range d.names {
		p.layout[name] = part
	}
	p.pres = p.relsFor(d.pres)
	p.mediaBase = "inquire"
	for n := 2; p.hasPrefix("ppt/media/" + p.mediaBase); n++ {
		p.mediaBase = fmt.Sprintf("inquire%d", n)
	}
	for _, name := range d.pkg.Names() {
		if m := partNum.FindStringSubmatch(name); m != nil {
			n, _ := strconv.Atoi(m[1])
			switch {
			case strings.HasPrefix(name, "ppt/slides/slide"):
				p.slideN = max(p.slideN, n)
			case strings.HasPrefix(name, "ppt/notesSlides/notesSlide"):
				p.notesN = max(p.notesN, n)
			}
		}
	}
	if t, ok := relOfType(d.pres.rels, relNotesM); ok {
		p.notesMaster = t
	} else {
		p.notesMaster = ""
	}
	hashes := map[string]string{}
	for _, s := range idx.Slides {
		hashes[s.ID] = s.Hash
	}
	byID := map[string]*slide{}
	for _, s := range d.slides {
		byID[s.id] = s
	}

	type entry struct {
		old  *slide
		part string // a new slide's part
	}
	var order []entry
	used := map[*slide]bool{}
	for _, s := range slides.Split(b) {
		var src *slide
		if a := anchor(s); a != nil {
			src = byID[a.ID()]
		}
		if src != nil && !used[src] {
			used[src] = true
			if slideHash(s) != hashes[src.id] {
				if err := p.patchSlide(src, s); err != nil {
					return err
				}
			}
			order = append(order, entry{old: src})
			continue
		}
		p.slideN++
		part := fmt.Sprintf("ppt/slides/slide%d.xml", p.slideN)
		if len(s.Notes) > 0 {
			p.ensureNotesMaster()
		}
		p.notesN++
		lp := p.layout[slides.MasterOf(p.l, s.Master)]
		if lp == "" && len(d.layouts) > 0 {
			lp = d.layouts[0]
		}
		p.writeSlidePart(part, "../slideLayouts/"+path.Base(lp), fmt.Sprintf("ppt/notesSlides/notesSlide%d.xml", p.notesN), s)
		order = append(order, entry{part: part})
	}
	for _, s := range d.slides {
		if !used[s] {
			p.removeSlide(s)
		}
	}

	// the slide list, the presentation's relationships
	same := len(order) == len(d.slides)
	for i, e := range order {
		same = same && e.old == d.slides[i]
	}
	if !same {
		pr := p.pres
		var ids strings.Builder
		next := 256
		for _, s := range d.slides {
			n, _ := strconv.Atoi(s.sldID.Get("", "id"))
			next = max(next, n+1)
		}
		for _, e := range order {
			if e.old != nil {
				ids.Write(d.pres.data[e.old.sldID.Start:e.old.sldID.End])
				continue
			}
			rid := pr.add(relSlide, "slides/"+path.Base(e.part))
			fmt.Fprintf(&ids, `<p:sldId id="%d" r:id="%s"/>`, next, rid)
			next++
		}
		for _, s := range d.slides {
			if !used[s] {
				pr.drop(s.sldID.Get(nsR, "id"))
			}
		}
		p.changed[d.pres.name] = []byte(replaceList(d.pres, ids.String()))
	}
	if p.addedNotesMaster != "" {
		p.changed[d.pres.name] = []byte(addNotesMasterID(string(p.changedOr(d.pres.name, d.pres.data)), p.addedNotesMaster))
	}
	if p.pres.changed() {
		p.changed[relsName(d.pres.name)] = p.pres.bytes()
	}
	if err := p.contentTypes(); err != nil {
		return err
	}
	var added []office.Part
	for _, n := range p.p.names {
		if !d.pkg.Has(n) {
			added = append(added, office.Part{Name: n, Data: p.p.parts[n]})
		} else if !bytes.Equal(p.p.parts[n], mustRead(d.pkg, n)) {
			p.changed[n] = p.p.parts[n]
		}
	}
	return rewrite(d.pkg, out, p.changed, p.removed, added)
}

func mustRead(pkg *office.Package, name string) []byte {
	data, _ := pkg.Read(name)
	return data
}

func (p *patcher) changedOr(name string, data []byte) []byte {
	if c, ok := p.changed[name]; ok {
		return c
	}
	return data
}

func (p *patcher) hasPrefix(prefix string) bool {
	for _, n := range p.d.pkg.Names() {
		if strings.HasPrefix(n, prefix) {
			return true
		}
	}
	return false
}

// anchor is the block a slide is known by: the break that started it
// (which wins over a title given to it later), else its heading.
func anchor(s slides.Slide) *model.Block {
	if s.Anchor != nil {
		return s.Anchor
	}
	return s.Heading
}

// replaceList is presentation.xml with its slide list's content
// replaced (a list added before the slide size when it had none).
func replaceList(pres *part, ids string) string {
	lst := pres.root.Child(nsP, "sldIdLst")
	data := string(pres.data)
	if lst == nil {
		at := strings.Index(data, "<p:sldSz")
		if at < 0 || ids == "" {
			return data
		}
		return data[:at] + "<p:sldIdLst>" + ids + "</p:sldIdLst>" + data[at:]
	}
	if ids == "" {
		return data[:lst.Start] + data[lst.End:]
	}
	open := strings.Index(data[lst.Start:], ">") + lst.Start + 1
	if strings.HasSuffix(data[lst.Start:open], "/>") { // <p:sldIdLst/>
		return data[:lst.Start] + "<p:sldIdLst>" + ids + "</p:sldIdLst>" + data[lst.End:]
	}
	closeAt := strings.LastIndex(data[:lst.End], "</")
	return data[:open] + ids + data[closeAt:]
}

// removeSlide takes a slide out of the package: its part, its
// relationships and its notes slide.
func (p *patcher) removeSlide(s *slide) {
	p.removed[s.p.name] = true
	p.removed[relsName(s.p.name)] = true
	if s.notes != nil {
		p.removed[s.notes.name] = true
		p.removed[relsName(s.notes.name)] = true
	}
}

// contentTypes updates [Content_Types].xml: overrides of removed parts
// go, those of added parts and defaults of new extensions come in.
func (p *patcher) contentTypes() error {
	const name = "[Content_Types].xml"
	data, err := p.d.pkg.Read(name)
	if err != nil {
		return err
	}
	t, err := office.Parse(data)
	if err != nil || t.Root() == nil {
		return fmt.Errorf("pptx: %s: %v", name, err)
	}
	repl := map[*office.Node]string{}
	have := map[string]bool{}
	for _, k := range t.Root().Elements() {
		switch k.Name.Local {
		case "Override":
			pn := strings.TrimPrefix(k.Get("", "PartName"), "/")
			if p.removed[pn] {
				repl[k] = ""
			}
		case "Default":
			have[strings.ToLower(k.Get("", "Extension"))] = true
		}
	}
	var add strings.Builder
	var exts []string
	for x := range p.p.defaults {
		exts = append(exts, x)
	}
	sort.Strings(exts)
	for _, x := range exts {
		if !have[x] {
			fmt.Fprintf(&add, `<Default Extension="%s" ContentType="%s"/>`, x, p.p.defaults[x])
		}
	}
	for _, n := range p.p.names {
		if ct, ok := p.p.overrides["/"+n]; ok && !p.d.pkg.Has(n) {
			fmt.Fprintf(&add, `<Override PartName="/%s" ContentType="%s"/>`, n, ct)
		}
	}
	if len(repl) == 0 && add.Len() == 0 {
		return nil
	}
	root := t.Root()
	out := office.Splice(data, &office.Node{Start: 0, End: len(data)}, repl)
	at := strings.LastIndex(out, "</")
	if at < 0 || root == nil {
		return fmt.Errorf("pptx: %s has no end", name)
	}
	p.changed[name] = []byte(out[:at] + add.String() + out[at:])
	return nil
}

// rewrite copies the package, leaving out removed parts.
func rewrite(pkg *office.Package, out io.Writer, changed map[string][]byte, removed map[string]bool, added []office.Part) error {
	if len(removed) == 0 {
		return pkg.Rewrite(out, changed, added)
	}
	return pkg.RewriteWithout(out, changed, removed, added)
}

// relsEdit is a part's relationships with some added and some dropped.
type relsEdit struct {
	rels
	orig    []byte
	have    int // how many of rels.list were there
	dropped map[string]bool
}

// relsFor reads a part's relationships for editing.
func (p *patcher) relsFor(pt *part) *relsEdit {
	data, _ := p.d.pkg.Read(relsName(pt.name))
	e := &relsEdit{orig: data, dropped: map[string]bool{}}
	t, err := office.Parse(data)
	if err == nil && t.Root() != nil {
		for _, x := range t.Root().Children(nsPR, "Relationship") {
			e.list = append(e.list, [4]string{x.Get("", "Id"), x.Get("", "Type"), x.Get("", "Target"), x.Get("", "TargetMode")})
		}
	}
	e.have = len(e.list)
	return e
}

func (e *relsEdit) drop(id string) { e.dropped[id] = true }

func (e *relsEdit) changed() bool { return len(e.list) > e.have || len(e.dropped) > 0 }

// bytes are the relationships written: the original bytes with the
// dropped ones cut out and the added ones before the end.
func (e *relsEdit) bytes() []byte {
	if len(e.orig) == 0 {
		var r rels
		r.list = e.list
		return r.xml()
	}
	t, err := office.Parse(e.orig)
	if err != nil || t.Root() == nil {
		var r rels
		r.list = e.list
		return r.xml()
	}
	repl := map[*office.Node]string{}
	for _, x := range t.Root().Children(nsPR, "Relationship") {
		if e.dropped[x.Get("", "Id")] {
			repl[x] = ""
		}
	}
	out := office.Splice(e.orig, &office.Node{Start: 0, End: len(e.orig)}, repl)
	var add strings.Builder
	for _, x := range e.list[e.have:] {
		fmt.Fprintf(&add, `<Relationship Id="%s" Type="%s" Target="%s"`, x[0], x[1], esc(x[2]))
		if x[3] != "" {
			fmt.Fprintf(&add, ` TargetMode="%s"`, x[3])
		}
		add.WriteString(`/>`)
	}
	at := strings.LastIndex(out, "</")
	return []byte(out[:at] + add.String() + out[at:])
}

// patchSlide writes a changed slide again over its source.
//
//nolint:gocyclo,funlen // one case a kind of shape
func (p *patcher) patchSlide(src *slide, s slides.Slide) error {
	sr := p.relsFor(src.p)
	if m := slides.MasterOf(p.l, s.Master); m != src.master && p.layout[m] != "" {
		// master=… changed: the slide moves to that layout
		for _, x := range sr.list {
			if x[1] == relLayout {
				sr.drop(x[0])
			}
		}
		sr.add(relLayout, "../slideLayouts/"+path.Base(p.layout[m]))
	}
	sw := &slideW{writer: p.writer, builds: map[int][]target{}}
	sw.r = sr.rels
	for _, m := range cNvPrID.FindAllSubmatch(src.p.data, -1) {
		n, _ := strconv.Atoi(string(m[1]))
		sw.id = max(sw.id, n)
	}
	repl := map[*office.Node]string{}

	// the title
	title := src.title
	if title == nil {
		for _, sh := range src.shapes {
			if t, ok := phType(sh.n); ok && (t == "title" || t == "ctrTitle") {
				title = sh
			}
		}
	}
	oldTitle := ""
	if title != nil && title.kind == shTitle {
		oldTitle = djot.WriteInlines(p.d.titleInlines(src, title))
	}
	switch newTitle := djot.WriteInlines(s.Title); {
	case newTitle == oldTitle:
	case title != nil:
		var tmpl *office.Node
		if len(title.paras) > 0 {
			tmpl = title.paras[0]
		}
		para := ""
		if len(s.Title) > 0 {
			para = sw.paraLike(slides.Para{Inlines: s.Title}, src.p.data, tmpl, false)
		}
		repl[title.n] = p.withParas(src.p.data, title.n, para)
	default:
		sw.x.WriteString(shape(sw.next(), "Title", `type="title"`, nil, `<a:bodyPr/>`, sw.para(slides.Para{Inlines: s.Title}, &sw.r, 0, "")))
	}

	// the body: each block to the shape it came from; new text joins
	// the text shape before it
	shapeOf := map[string]*rshape{}
	for _, sh := range src.shapes {
		shapeOf[sh.key] = sh
	}
	tops := map[*rshape][]*model.Block{}
	var fresh []*model.Block // new pictures and tables, and text with no shape to go to
	var lastText *rshape
	var pending []*model.Block // new text before any text shape
	for _, bl := range s.Body {
		var sh *rshape
		if e := p.entries[bl.ID()]; e != nil && strings.HasPrefix(e.Body, src.id+"/") {
			sh = shapeOf[strings.TrimPrefix(e.Body, src.id+"/")]
		}
		visual := slides.IsFigure(bl) || bl.Kind == model.Table
		switch {
		case sh != nil:
			tops[sh] = append(tops[sh], bl)
			if sh.kind == shText {
				if len(pending) > 0 {
					tops[sh] = append(pending, tops[sh]...)
					pending = nil
				}
				lastText = sh
			}
		case bl.Kind == model.Raw:
			// a passthrough block from another slide cannot move here
		case visual:
			fresh = append(fresh, bl)
		case lastText != nil:
			tops[lastText] = append(tops[lastText], bl)
		default:
			pending = append(pending, bl)
		}
	}
	if len(pending) > 0 {
		// to the first text shape, else an empty body placeholder, else a
		// new text box
		var to *rshape
		for _, sh := range src.shapes {
			if to == nil && sh.kind == shText {
				to = sh
			}
		}
		for _, sh := range src.shapes {
			if t, ok := phType(sh.n); to == nil && ok && (t == "body" || t == "obj" || t == "subTitle") && sh.kind == shGlue {
				to = sh
				sh.bullets = t != "subTitle"
			}
		}
		if to != nil {
			tops[to] = append(pending, tops[to]...)
		} else {
			fresh = append(fresh, pending...)
		}
	}
	for _, sh := range src.shapes {
		bls := tops[sh]
		switch {
		case sh.kind == shText || sh.kind == shGlue && len(bls) > 0:
			if len(bls) == 0 {
				if _, ok := phType(sh.n); ok {
					repl[sh.n] = p.withParas(src.p.data, sh.n, "")
				} else {
					repl[sh.n] = ""
				}
				continue
			}
			if x := p.textShape(sw, src, sh, bls); x != string(src.p.data[sh.n.Start:sh.n.End]) {
				repl[sh.n] = x
			}
		case sh.kind == shPic || sh.kind == shTable:
			if len(bls) == 0 {
				repl[sh.n] = ""
				continue
			}
			bl := bls[0]
			if e := p.entries[bl.ID()]; e != nil && len(e.Hashes) == 1 && e.Hashes[0] == office.Key(djot.WriteBlock(bl)) {
				continue
			}
			box := slides.Box{}
			if x := sh.n.Find(nsA, "xfrm"); x != nil && x.Child(nsA, "off") != nil {
				box = xfrmBox(x)
			}
			saved := sw.x
			sw.x = strings.Builder{}
			sw.visual(bl, box)
			repl[sh.n] = sw.x.String()
			sw.x = saved
		case sh.kind == shRaw:
			if len(bls) == 0 {
				repl[sh.n] = ""
			}
		}
	}
	p.patchFoot(sw, src, s, repl)
	p.editedPictures(sw, src, s)
	if len(fresh) > 0 {
		bb, _ := slides.FrameBox(p.l, slides.MasterOf(p.l, s.Master), "body", p.w, p.h)
		var text []*model.Block
		for _, bl := range fresh {
			if slides.IsFigure(bl) || bl.Kind == model.Table {
				sw.visual(bl, bb)
			} else {
				text = append(text, bl)
			}
		}
		if len(text) > 0 {
			id := sw.next()
			fmt.Fprintf(&sw.x, `<p:sp><p:nvSpPr><p:cNvPr id="%d" name="Text %d"/><p:cNvSpPr txBox="1"/><p:nvPr/></p:nvSpPr>`+
				`<p:spPr>%s<a:prstGeom prst="rect"><a:avLst/></a:prstGeom><a:noFill/></p:spPr>`+
				`<p:txBody><a:bodyPr wrap="square" rtlCol="0"><a:normAutofit/></a:bodyPr><a:lstStyle/>%s</p:txBody></p:sp>`,
				id, id, xfrm(bb), sw.paras(id, slides.Paras(text), 0))
		}
	}
	tree := src.p.root.Path(nsP, "cSld", "spTree")
	xml := office.Splice(src.p.data, &office.Node{Start: 0, End: len(src.p.data)}, repl)
	if sw.x.Len() > 0 {
		// new shapes at the end of the tree: find its end again after the
		// splice
		shift := 0
		for n, r := range repl {
			if n.End <= tree.End {
				shift += len(r) - (n.End - n.Start)
			}
		}
		end := tree.End + shift
		at := strings.LastIndex(xml[:end], "</")
		xml = xml[:at] + sw.x.String() + xml[at:]
	}
	sr.rels = sw.r
	if err := p.patchNotes(src, s, sr); err != nil {
		return err
	}
	if xml != string(src.p.data) {
		p.changed[src.p.name] = []byte(xml)
	}
	if sr.changed() {
		p.changed[relsName(src.p.name)] = sr.bytes()
	}
	return nil
}

// patchFoot writes the slide's footnotes box again (its paragraphs
// from the footnotes the slide now cites), takes it away when it cites
// none, or adds one at the body's foot.
func (p *patcher) patchFoot(sw *slideW, src *slide, s slides.Slide, repl map[*office.Node]string) {
	ps := slides.FootParas(s)
	found := false
	for _, sh := range src.shapes {
		if sh.kind != shFoot {
			continue
		}
		found = true
		if len(ps) == 0 {
			repl[sh.n] = ""
			continue
		}
		repl[sh.n] = p.withParas(src.p.data, sh.n, sw.paras(0, ps, p.bodySize))
	}
	if found || len(ps) == 0 {
		return
	}
	bb, _ := slides.FrameBox(p.l, slides.MasterOf(p.l, s.Master), "body", p.w, p.h)
	box := slides.Box{X: bb.X, Y: bb.Y + bb.H*0.8, W: bb.W, H: bb.H * 0.2}
	id := sw.next()
	fmt.Fprintf(&sw.x, `<p:sp><p:nvSpPr><p:cNvPr id="%d" name="%s"/><p:cNvSpPr txBox="1"/><p:nvPr/></p:nvSpPr>`+
		`<p:spPr>%s<a:prstGeom prst="rect"><a:avLst/></a:prstGeom><a:noFill/></p:spPr>`+
		`<p:txBody><a:bodyPr wrap="square" rtlCol="0"><a:normAutofit/></a:bodyPr><a:lstStyle/>%s</p:txBody></p:sp>`,
		id, slides.FootnotesName, xfrm(box), sw.paras(id, ps, p.bodySize))
}

// editedPictures adds the pictures an edit put in the slide's text as
// picture shapes over the body (the text itself does not hold them).
func (p *patcher) editedPictures(sw *slideW, src *slide, s slides.Slide) {
	oldTitle := ""
	if src.title != nil && src.title.kind == shTitle {
		oldTitle = djot.WriteInlines(p.d.titleInlines(src, src.title))
	}
	pics := slides.EditedPictures(s, djot.WriteInlines(s.Title) != oldTitle, func(bl *model.Block) bool {
		e := p.entries[bl.ID()]
		if e == nil {
			return true
		}
		us := unitsOf(bl)
		if len(us) != len(e.Hashes) {
			return true
		}
		for i, u := range us {
			if unitKey(u) != e.Hashes[i] {
				return true
			}
		}
		return false
	})
	if len(pics) == 0 {
		return
	}
	bb, _ := slides.FrameBox(p.l, slides.MasterOf(p.l, s.Master), "body", p.w, p.h)
	for i, box := range slides.PictureBoxes(len(pics), bb) {
		sw.picture(slides.Region{Box: box, Picture: &pics[i].Image, Link: pics[i].Link})
	}
}

// visual writes a picture or table block at box.
func (s *slideW) visual(bl *model.Block, box slides.Box) {
	if slides.IsFigure(bl) {
		pic := slides.Figure(bl)
		s.picture(slides.Region{Box: box, Picture: &pic, Link: slides.FigureLink(bl)})
		return
	}
	s.table(slides.Region{Box: box, Table: bl})
}

// withParas is a text shape with its paragraphs replaced (an empty
// paragraph when paras is "").
func (p *patcher) withParas(data []byte, sh *office.Node, paras string) string {
	if paras == "" {
		paras = `<a:p><a:endParaRPr lang="` + p.lang + `"/></a:p>`
	}
	tx := sh.Child(nsP, "txBody")
	if tx == nil {
		return string(data[sh.Start:sh.End])
	}
	ps := tx.Children(nsA, "p")
	if len(ps) == 0 {
		at := strings.LastIndex(string(data[:tx.End]), "</")
		if at < tx.Start {
			return string(data[sh.Start:sh.End])
		}
		return string(data[sh.Start:at]) + paras + string(data[at:sh.End])
	}
	return string(data[sh.Start:ps[0].Start]) + paras + string(data[ps[len(ps)-1].End:sh.End])
}

// textShape is a text shape written again from its blocks: paragraphs
// whose text is unchanged keep their bytes (DESIGN.md §7).
func (p *patcher) textShape(sw *slideW, src *slide, sh *rshape, bls []*model.Block) string {
	if len(sh.paras) == 0 {
		var b strings.Builder
		var tmpl *office.Node
		if tx := sh.n.Child(nsP, "txBody"); tx != nil {
			tmpl = tx.Child(nsA, "p")
		}
		for _, bl := range bls {
			for _, u := range unitsOf(bl) {
				b.WriteString(sw.paraLike(u, src.p.data, tmpl, sh.bullets))
			}
		}
		return p.withParas(src.p.data, sh.n, b.String())
	}
	base := sh.n.Start
	data := src.p.data[base:sh.n.End]
	els := make([]*office.Node, len(sh.paras))
	for i, para := range sh.paras {
		els[i] = &office.Node{Start: para.Start - base, End: para.End - base}
	}
	idx := &office.Index{}
	key := src.id + "/" + sh.key
	for _, e := range p.idx.Blocks {
		if e.Body == key {
			idx.Blocks = append(idx.Blocks, e)
		}
	}
	return office.Reassemble(office.CutBody(data, els), idx, bls, unitsOf, unitKey, func(u slides.Para, slot int) string {
		tmpl := sh.paras[0]
		if slot >= 0 && slot < len(sh.paras) {
			tmpl = sh.paras[slot]
		}
		return sw.paraLike(u, src.p.data, tmpl, sh.bullets)
	})
}

// patchNotes writes a slide's notes again when they changed: the notes
// placeholder's paragraphs, or a new notes slide.
func (p *patcher) patchNotes(src *slide, s slides.Slide, sr *relsEdit) error {
	var old []*model.Block
	if src.notesS != nil {
		old, _ = p.d.blocks(src.notes, src.notesS.paras, false)
	}
	if djot.Write(old) == djot.Write(s.Notes) {
		return nil
	}
	if src.notes == nil || src.notesS == nil {
		if len(s.Notes) == 0 {
			return nil
		}
		p.ensureNotesMaster()
		p.notesN++
		var r rels
		r.list = sr.list
		p.writeNotes(fmt.Sprintf("ppt/notesSlides/notesSlide%d.xml", p.notesN), src.p.name, s, &r)
		sr.list = r.list
		return nil
	}
	nr := p.relsFor(src.notes)
	nw := &slideW{writer: p.writer, builds: map[int][]target{}}
	nw.r = nr.rels
	var tmpl *office.Node
	if len(src.notesS.paras) > 0 {
		tmpl = src.notesS.paras[0]
	}
	var b strings.Builder
	for _, u := range slides.Paras(s.Notes) {
		b.WriteString(nw.paraLike(u, src.notes.data, tmpl, false))
	}
	n := src.notesS.n
	x := string(src.notes.data[:n.Start]) + p.withParas(src.notes.data, n, b.String()) + string(src.notes.data[n.End:])
	p.changed[src.notes.name] = []byte(x)
	nr.rels = nw.r
	if nr.changed() {
		p.changed[relsName(src.notes.name)] = nr.bytes()
	}
	return nil
}

// ensureNotesMaster adds a notes master (and its theme) to a package
// that has none, so new notes slides have one.
func (p *patcher) ensureNotesMaster() {
	if p.notesMaster != "" {
		return
	}
	name := "ppt/notesMasters/notesMaster1.xml"
	for n := 2; p.d.pkg.Has(name); n++ {
		name = fmt.Sprintf("ppt/notesMasters/notesMaster%d.xml", n)
	}
	th := "ppt/theme/themeInQuire.xml"
	p.notesMaster = name
	p.p.add(th, []byte(theme(p.font)), ctTheme)
	p.p.add(name, []byte(notesMaster(p.w, p.h)), ctNotesM)
	var nm rels
	nm.add(relTheme, "../theme/"+path.Base(th))
	p.p.add(relsName(name), nm.xml(), "")
	p.addedNotesMaster = p.pres.add(relNotesM, "notesMasters/"+path.Base(name))
}

// addNotesMasterID adds the notes master to presentation.xml and its
// relationships.
func addNotesMasterID(pres, rid string) string {
	at := strings.Index(pres, "</p:sldMasterIdLst>")
	if at < 0 {
		return pres
	}
	at += len("</p:sldMasterIdLst>")
	return pres[:at] + `<p:notesMasterIdLst><p:notesMasterId r:id="` + rid + `"/></p:notesMasterIdLst>` + pres[at:]
}

// paraLike is a paragraph in the look of tmpl (an a:p of the source, nil
// for none): tmpl's paragraph properties when its level and bullet are
// the same, else the level and bullet said as the shape needs them
// (bullets: the shape's paragraphs have bullets unless they say
// otherwise); runs in the look of tmpl's first run.
func (s *slideW) paraLike(u slides.Para, data []byte, tmpl *office.Node, bullets bool) string {
	var b strings.Builder
	b.WriteString(`<a:p>`)
	lvl := min(u.Level, 8)
	if tmpl != nil && tmpl.Child(nsA, "pPr") != nil && sameInfo(paraInfo(tmpl, bullets), u, lvl) {
		pPr := tmpl.Child(nsA, "pPr")
		b.Write(data[pPr.Start:pPr.End])
	} else {
		b.WriteString(pPrFor(u, lvl, bullets))
	}
	var rPr *office.Node
	if tmpl != nil {
		if r := tmpl.Child(nsA, "r"); r != nil {
			rPr = r.Child(nsA, "rPr")
		}
	}
	for _, run := range slides.Runs(u.Inlines, s.b) {
		run.Bold = run.Bold || u.Heading
		run.Italic = run.Italic || u.Quote
		run.Code = run.Code || u.Code
		b.WriteString(s.runLike(run, data, rPr))
	}
	if tmpl != nil {
		if e := tmpl.Child(nsA, "endParaRPr"); e != nil {
			b.Write(data[e.Start:e.End])
		}
	}
	b.WriteString(`</a:p>`)
	return b.String()
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// sameInfo reports whether a template paragraph's list look is the
// paragraph's: level, bullet or number, first number, numbering, bullet
// character.
func sameInfo(in pinfo, u slides.Para, lvl int) bool {
	num := ""
	if u.Bullet == "number" {
		if t := autoNum(u.Numbering, u.Marker); t != "arabicPeriod" {
			num = t
		}
	}
	char := ""
	if u.Bullet == "bullet" {
		char = u.Char
	}
	return in.lvl == lvl && in.bullet == u.Bullet && in.start == u.Start*boolInt(u.Start > 1) && in.num == num && in.char == char
}

// pPrFor says a paragraph's level and bullet.
func pPrFor(u slides.Para, lvl int, bullets bool) string {
	switch {
	case u.Bullet == "bullet" && bullets:
		return fmt.Sprintf(`<a:pPr lvl="%d"/>`, lvl)
	case u.Bullet == "bullet":
		return fmt.Sprintf(`<a:pPr marL="%d" lvl="%d" indent="%d"><a:buFont typeface="Arial"/><a:buChar char="%s"/></a:pPr>`, e(indent*float64(lvl+1)), lvl, -e(indent), office.Attr(cmp.Or(u.Char, "•")))
	case u.Bullet == "number":
		start := ""
		if u.Start > 1 {
			start = fmt.Sprintf(` startAt="%d"`, u.Start)
		}
		return fmt.Sprintf(`<a:pPr marL="%d" lvl="%d" indent="%d"><a:buFont typeface="+mj-lt"/><a:buAutoNum type="%s"%s/></a:pPr>`, e(indent*float64(lvl+1)), lvl, -e(indent), autoNum(u.Numbering, u.Marker), start)
	case bullets:
		return fmt.Sprintf(`<a:pPr marL="%d" lvl="%d" indent="0"><a:buNone/></a:pPr>`, e(indent*float64(lvl)), lvl)
	case lvl > 0:
		return fmt.Sprintf(`<a:pPr lvl="%d"/>`, lvl)
	}
	return ""
}

// the run properties a run's look says, which a template's lose
var lookAttrs = map[string]bool{"b": true, "i": true, "u": true, "strike": true, "baseline": true, "dirty": true, "err": true}

// runLike is a run in the look of rPr (a source run's properties, nil
// for none) with the run's own look over it.
func (s *slideW) runLike(run slides.Run, data []byte, rPr *office.Node) string {
	if rPr == nil {
		return s.run(run, &s.r, 0)
	}
	var a strings.Builder
	a.WriteString(`<a:rPr`)
	for _, at := range rPr.Attr {
		if at.Name.Space == "" && !lookAttrs[at.Name.Local] {
			fmt.Fprintf(&a, ` %s="%s"`, at.Name.Local, office.Attr(at.Value))
		}
	}
	for _, f := range []struct {
		on   bool
		attr string
	}{{run.Bold, ` b="1"`}, {run.Italic, ` i="1"`}, {run.Underline, ` u="sng"`}, {run.Strike, ` strike="sngStrike"`},
		{run.Sup && !run.Note, ` baseline="30000"`}, {run.Note, fmt.Sprintf(` baseline="%d"`, slides.NoteRaise*1000)}, {run.Sub, ` baseline="-25000"`}} {
		if f.on {
			a.WriteString(f.attr)
		}
	}
	var kids strings.Builder
	for _, k := range rPr.Elements() {
		if k.Is(nsA, "hlinkClick") || run.Code && (k.Is(nsA, "latin") || k.Is(nsA, "cs")) {
			continue
		}
		kids.Write(data[k.Start:k.End])
	}
	if run.Code {
		kids.WriteString(`<a:latin typeface="Courier New"/><a:cs typeface="Courier New"/>`)
	}
	if run.URL != "" {
		kids.WriteString(`<a:hlinkClick r:id="` + s.r.external(relLink, run.URL) + `"/>`)
	}
	if kids.Len() == 0 {
		a.WriteString(`/>`)
	} else {
		a.WriteString(`>` + kids.String() + `</a:rPr>`)
	}
	switch {
	case run.Break:
		return `<a:br>` + a.String() + `</a:br>`
	case run.Field == "page":
		return `<a:fld id="{B6F15528-21DE-4FAA-801E-634DDDAF4B2B}" type="slidenum">` + a.String() + `<a:t>‹#›</a:t></a:fld>`
	}
	return `<a:r>` + a.String() + `<a:t>` + esc(run.Text) + `</a:t></a:r>`
}
