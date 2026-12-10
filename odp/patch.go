package odp

import (
	"bytes"
	"cmp"
	"fmt"
	"io"
	"os"
	"regexp"
	"sort"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/slides"
)

// Export writes a bundle as ODP: the imported package patched when the
// bundle came from one (docs/DESIGN.md §7), else a fresh package.
func Export(b *bundle.Bundle, out io.Writer) error {
	if src, ok := b.Files[Source]; ok {
		if data, ok := b.Files[office.IndexFile]; ok {
			if idx, err := office.ReadIndex(data); err == nil && idx.Format == "odp" {
				return patch(b, src, idx, out)
			}
		}
	}
	return fresh(b, out)
}

// ExportFile writes a bundle as an .odp file (Export).
func ExportFile(b *bundle.Bundle, file string) error {
	var buf bytes.Buffer
	if err := Export(b, &buf); err != nil {
		return err
	}
	return os.WriteFile(file, buf.Bytes(), 0o644)
}

func fresh(b *bundle.Bundle, out io.Writer) error {
	data, err := Write(b)
	if err != nil {
		return err
	}
	_, err = out.Write(data)
	return err
}

// patcher is an export over the imported package.
type patcher struct {
	w    *writer
	d    *deck
	src  []byte // content.xml
	idx  *office.Index
	byID map[string]*office.Entry
	orig []slides.Slide // the source's slides as imported
}

func patch(b *bundle.Bundle, src []byte, idx *office.Index, out io.Writer) error {
	ob, d, err := read(src)
	if err != nil {
		return err
	}
	if len(d.pages) != idx.Elements || len(idx.Slides) != len(d.pages) {
		return fresh(b, out) // not the package the index was made for
	}
	for i, p := range d.pages {
		if idx.Slides[i].ID != p.id {
			return fresh(b, out)
		}
	}
	pt := newPatcher(b, d, idx)
	pt.orig = slides.Split(ob)
	content := pt.withStyles(pt.content(slides.Split(b)))
	changed := map[string][]byte{}
	if content != string(d.content) {
		changed["content.xml"] = []byte(content)
	}
	var added []office.Part
	var names []string
	for name := range pt.w.picData {
		names = append(names, name)
	}
	sort.Strings(names)
	if len(names) > 0 {
		var man strings.Builder
		for _, name := range names {
			added = append(added, office.Part{Name: name, Data: pt.w.picData[name]})
			fmt.Fprintf(&man, `<manifest:file-entry manifest:full-path="%s" manifest:media-type="%s"/>`, esc(name), mediaType(name))
		}
		if m, err := d.pkg.Read("META-INF/manifest.xml"); err == nil {
			s := string(m)
			if i := strings.LastIndex(s, "</manifest:manifest>"); i >= 0 {
				changed["META-INF/manifest.xml"] = []byte(s[:i] + man.String() + s[i:])
			}
		}
	}
	return d.pkg.Rewrite(out, changed, added)
}

func newPatcher(b *bundle.Bundle, d *deck, idx *office.Index) *patcher {
	pt := &patcher{w: newWriter(b), d: d, src: d.content, idx: idx, byID: idx.ByID()}
	w := pt.w
	w.pre = office.FreshPrefix(d.content, d.styles)
	w.auto.pre = w.pre
	for _, m := range d.masters {
		w.masterName[m.name] = m.style
	}
	for _, m := range slides.Masters(w.l) { // a master the package lacks: its first
		if w.masterName[m] == "" && len(d.masters) > 0 {
			w.masterName[m] = d.masters[0].style
		}
	}
	// a picture the package has (unchanged) is used as it is
	for part, asset := range d.assetOf {
		if data, err := d.pkg.Read(part); err == nil && bytes.Equal(data, b.Files[asset]) {
			w.pictures[asset] = part
		}
	}
	w.phStyle = pt.phStyle
	w.pageName = func(n int) string {
		name := fmt.Sprintf("page%d", n)
		for k := 2; d.pageName[name]; k++ {
			name = fmt.Sprintf("page%d-%d", n, k)
		}
		d.pageName[name] = true
		return name
	}
	w.freePart = func(name string) bool { return !d.pkg.Has(name) && w.picData[name] == nil }
	// an automatic style the package has with just the properties new
	// text needs is used as it is
	for _, s := range d.cauto.Children(nsStyle, "style") {
		k := s.Get(nsStyle, "family") + "|" + inner(d.content, s)
		if _, ok := w.auto.names[k]; !ok {
			w.auto.names[k] = s.Get(nsStyle, "name")
		}
	}
	return pt
}

// phSuffix is how LibreOffice names a master's presentation style of a
// placeholder class (<master>-title, <master>-outline1, …).
var phSuffix = map[string]string{"title": "title", "outline": "outline1", "subtitle": "subtitle", "notes": "notes"}

// phStyle is the presentation style of a placeholder on a master: the
// master's own style for the class when the package has one (a common
// style: automatic ones of styles.xml cannot be used in content.xml).
func (pt *patcher) phStyle(name, class string) string {
	m := pt.d.byName[slides.MasterOf(pt.w.l, name)]
	if m == nil && len(pt.d.masters) > 0 {
		m = pt.d.masters[0]
	}
	if m == nil {
		return ""
	}
	if s := m.style + "-" + phSuffix[class]; pt.d.named["presentation/"+s] != nil {
		return s
	}
	if s := m.ph[class]; s != "" && pt.d.named["presentation/"+s] != nil {
		return s
	}
	return ""
}

// inner is an element's content as written.
func inner(src []byte, n *office.Node) string {
	s := string(src[n.Start:n.End])
	if strings.HasSuffix(s, "/>") {
		return ""
	}
	i := strings.IndexByte(s, '>')
	j := strings.LastIndexByte(s, '<')
	if i < 0 || j <= i {
		return ""
	}
	return s[i+1 : j]
}

// startTag and endTag are an element's tags as written (endTag "" when
// it closes itself).
func startTag(src []byte, n *office.Node) string {
	s := string(src[n.Start:n.End])
	return s[:strings.IndexByte(s, '>')+1]
}

func endTag(src []byte, n *office.Node) string {
	s := string(src[n.Start:n.End])
	if strings.HasSuffix(s, "/>") {
		return ""
	}
	return s[strings.LastIndexByte(s, '<'):]
}

// tags are an element's start and end tag, an element that closes
// itself opened and closed.
func tags(src []byte, n *office.Node) (string, string) {
	open, end := startTag(src, n), endTag(src, n)
	if end != "" {
		return open, end
	}
	qname := strings.FieldsFunc(open[1:], func(r rune) bool { return strings.ContainsRune(" />\n\t\r", r) })[0]
	return strings.TrimRight(strings.TrimSuffix(open, "/>"), " \t\r\n") + ">", "</" + qname + ">"
}

// cutIn cuts the element n around its children els, as office.CutBody
// does a whole part; without children, Prefix is n up to its end tag
// (made one when n closes itself).
func cutIn(src []byte, n *office.Node, els []*office.Node) office.Body {
	if len(els) == 0 {
		if end := endTag(src, n); end != "" {
			s := string(src[n.Start:n.End])
			return office.Body{Prefix: s[:len(s)-len(end)], Suffix: end}
		}
		open, end := tags(src, n)
		return office.Body{Prefix: open, Suffix: end}
	}
	b := office.Body{Prefix: string(src[n.Start:els[0].Start])}
	prev := els[0].Start
	for _, e := range els {
		b.Glue = append(b.Glue, string(src[prev:e.Start]))
		b.Elems = append(b.Elems, string(src[e.Start:e.End]))
		prev = e.End
	}
	b.Suffix = string(src[prev:n.End])
	return b
}

// slideID is the id that anchors a slide.
func slideID(s slides.Slide) string {
	switch {
	case s.Anchor != nil: // an anchoring break wins over a title given later
		return s.Anchor.ID()
	case s.Heading != nil:
		return s.Heading.ID()
	}
	return ""
}

// content is content.xml again: an unchanged slide's page as it was, a
// changed one patched, new ones made, in the content's order.
func (pt *patcher) content(cur []slides.Slide) string {
	at := map[string]int{}
	for i, p := range pt.d.pages {
		at[p.id] = i
	}
	var nodes []*office.Node
	for _, p := range pt.d.pages {
		nodes = append(nodes, p.node)
	}
	cut := cutIn(pt.src, pt.d.pres, nodes)
	var s strings.Builder
	s.Write(pt.src[:pt.d.pres.Start])
	s.WriteString(cut.Prefix)
	used := map[int]bool{}
	for i, cs := range cur {
		j, ok := at[slideID(cs)]
		if !ok || used[j] {
			pw := &pageW{writer: pt.w, n: i + 1}
			s.WriteString(pw.page(cs))
			continue
		}
		used[j] = true
		s.WriteString(cut.Glue[j])
		if slideHash(cs) == pt.idx.Slides[j].Hash {
			s.WriteString(cut.Elems[j])
			continue
		}
		s.WriteString(pt.page(i+1, pt.d.pages[j], pt.orig[j], cs))
	}
	s.WriteString(cut.Suffix)
	s.Write(pt.src[pt.d.pres.End:])
	return s.String()
}

// withStyles adds the automatic styles new content uses.
func (pt *patcher) withStyles(s string) string {
	pre := pt.w.pre
	var add strings.Builder
	if strings.Contains(s, `"`+pre+`dp1"`) {
		add.WriteString(`<style:style style:name="` + pre + `dp1" style:family="drawing-page"/>`)
	}
	if strings.Contains(s, `"`+pre+`gr1"`) {
		add.WriteString(`<style:style style:name="` + pre + `gr1" style:family="graphic">` +
			`<style:graphic-properties draw:stroke="none" draw:fill="none" draw:textarea-vertical-align="top"/></style:style>`)
	}
	add.WriteString(listStyles(pre, func(name string) bool { return strings.Contains(s, `text:style-name="`+name+`"`) }, pt.w.lists))
	add.WriteString(strings.Join(pt.w.auto.xml, ""))
	if add.Len() == 0 {
		return s
	}
	if i := strings.Index(s, "</office:automatic-styles>"); i >= 0 {
		return s[:i] + add.String() + s[i:]
	}
	if i := strings.Index(s, "<office:automatic-styles/>"); i >= 0 {
		return s[:i] + "<office:automatic-styles>" + add.String() + "</office:automatic-styles>" + s[i+len("<office:automatic-styles/>"):]
	}
	if i := strings.Index(s, "<office:body"); i >= 0 {
		return s[:i] + "<office:automatic-styles>" + add.String() + "</office:automatic-styles>" + s[i:]
	}
	return s
}

// plan is where a changed slide's blocks go: text blocks into the text
// shapes, the shapes kept, and new frames after a shape (-1: first).
type plan struct {
	text  map[*shape][]*model.Block
	keep  map[*shape]*model.Block
	fill  []*model.Block // new text for the empty body placeholder
	after map[int][]string
}

// isText reports whether a block goes into a text box.
func isText(bl *model.Block) bool {
	return bl.Kind != model.Raw && bl.Kind != model.Table && !slides.IsFigure(bl)
}

// shapeOf is the shape of this page a block came from (nil if none).
func (pt *patcher) shapeOf(pg *page, bl *model.Block) *shape {
	e := pt.byID[bl.ID()]
	if e == nil || bl.ID() == "" {
		return nil
	}
	sid, key, _ := strings.Cut(e.Body, "/")
	if sid != pg.id {
		return nil
	}
	return pg.byKey[key]
}

// assign sorts a changed slide's body into its page's shapes: a known
// block back to its shape, a new text block into the text shape of the
// text before it (else the next one, else a new body frame), a new
// picture or table into a new frame after the shape before it. A raw
// block away from its slide is dropped.
func (pt *patcher) assign(pw *pageW, pg *page, cs slides.Slide) *plan {
	p := &plan{text: map[*shape][]*model.Block{}, keep: map[*shape]*model.Block{}, after: map[int][]string{}}
	last := -1
	for _, sh := range []*shape{pg.title, pg.empty} {
		if sh != nil {
			last = sh.top
		}
	}
	// new text before the first text shape goes into it, unless an empty
	// body placeholder takes it
	firstTakes := pg.body == nil
	var lastText *shape
	var pending []*model.Block
	pendingAt := -1
	for _, bl := range cs.Body {
		sh := pt.shapeOf(pg, bl)
		if sh != nil && !fits(sh, bl) {
			sh = nil
		}
		switch {
		case sh != nil && sh.kind == shText:
			if firstTakes && lastText == nil {
				p.text[sh] = append(p.text[sh], pending...)
				pending = nil
			}
			p.text[sh] = append(p.text[sh], bl)
			lastText, last = sh, sh.top
		case sh != nil && p.keep[sh] == nil:
			p.keep[sh] = bl
			last = sh.top
		case bl.Kind == model.Raw:
		case isText(bl) && lastText != nil:
			p.text[lastText] = append(p.text[lastText], bl)
		case isText(bl):
			if len(pending) == 0 {
				pendingAt = last
			}
			pending = append(pending, bl)
		default:
			p.after[last] = append(p.after[last], pt.newVisual(pw, bl, pt.bodyBox(cs), false))
		}
	}
	switch {
	case len(pending) > 0 && pg.body != nil:
		p.fill = pending
	case len(pending) > 0:
		master := slides.MasterOf(pt.w.l, cs.Master)
		p.after[pendingAt] = append(p.after[pendingAt], pw.bodyFrame(master, pt.bodyBox(cs), slides.Paras(pending)))
	}
	return p
}

// fits reports whether a block still is what its shape holds.
func fits(sh *shape, bl *model.Block) bool {
	switch sh.kind {
	case shText:
		return isText(bl)
	case shPic:
		return slides.IsFigure(bl)
	case shTable:
		return bl.Kind == model.Table
	case shRaw:
		return bl.Kind == model.Raw
	}
	return false
}

// bodyBox is where new content goes on a slide: its master's body frame.
func (pt *patcher) bodyBox(cs slides.Slide) slides.Box {
	w := pt.w
	if b, ok := slides.FrameBox(w.l, slides.MasterOf(w.l, cs.Master), "body", w.w, w.h); ok {
		return b
	}
	return slides.Box{X: w.w * 0.05, Y: w.h * 0.2, W: w.w * 0.9, H: w.h * 0.7}
}

// newVisual is a picture or table in a frame of its own (a picture's
// link around it unless it stands in a draw:a already).
func (pt *patcher) newVisual(pw *pageW, bl *model.Block, box slides.Box, inLink bool) string {
	if bl.Kind == model.Table {
		return pw.table(slides.Region{Box: box, Table: bl})
	}
	fig := slides.Figure(bl)
	link := slides.FigureLink(bl)
	if inLink {
		link = ""
	}
	return pw.picture(slides.Region{Box: box, Picture: &fig, Link: link})
}

// page patches a changed slide's page: shapes whose blocks are unchanged
// as they were, text shapes reassembled element by element, changed
// pictures and tables made again where they were, shapes whose blocks
// are gone left out, the title and notes rewritten only when changed.
func (pt *patcher) page(n int, pg *page, was, cs slides.Slide) string {
	pw := &pageW{writer: pt.w, n: n, builds: map[int][]string{}}
	cut := cutIn(pt.src, pg.node, pg.node.Elements())
	p := pt.assign(pw, pg, cs)
	var x strings.Builder
	x.WriteString(pt.pageStart(cut.Prefix, was, cs))
	if pg.title == nil && pg.empty == nil && len(cs.Title) > 0 {
		master := slides.MasterOf(pt.w.l, cs.Master)
		box, _ := slides.FrameBox(pt.w.l, master, "title", pt.w.w, pt.w.h)
		x.WriteString(pw.titleFrame(master, box, pw.runs(cs.Title, 0, slides.Para{})))
	}
	x.WriteString(strings.Join(p.after[-1], ""))
	for k, sh := range pg.shapes {
		x.WriteString(pt.shapeXML(pw, pg, cut, k, sh, p, was, cs))
		x.WriteString(strings.Join(p.after[k], ""))
	}
	x.WriteString(pt.newFoot(pw, pg, cs))
	x.WriteString(pt.editedPictures(pw, was, cs))
	if pg.notes == nil && len(cs.Notes) > 0 {
		x.WriteString(pw.notes(cs))
	}
	x.WriteString(cut.Suffix)
	return x.String()
}

var masterAttr = regexp.MustCompile(`draw:master-page-name="[^"]*"`)

// pageStart is the page's start with the master the slide now uses.
func (pt *patcher) pageStart(prefix string, was, cs slides.Slide) string {
	if cs.Master == was.Master {
		return prefix
	}
	name := pt.w.masterName[slides.MasterOf(pt.w.l, cs.Master)]
	if name == "" {
		return prefix
	}
	i := strings.IndexByte(prefix, '>')
	return masterAttr.ReplaceAllString(prefix[:i], `draw:master-page-name="`+esc(name)+`"`) + prefix[i:]
}

//nolint:gocyclo // one case a kind of shape
func (pt *patcher) shapeXML(pw *pageW, pg *page, cut office.Body, k int, sh *shape, p *plan, was, cs slides.Slide) string {
	switch sh.kind {
	case shGroup: // its shapes, each as a page's own, inside the group as written
		gcut := cutIn(pt.src, sh.n, sh.n.Elements())
		var x strings.Builder
		x.WriteString(cut.Glue[k] + gcut.Prefix)
		for j, m := range sh.kids {
			x.WriteString(pt.shapeXML(pw, pg, gcut, j, m, p, was, cs))
		}
		return x.String() + gcut.Suffix
	case shFoot: // the footnotes box: written again when the notes changed
		ps := slides.FootParas(cs)
		switch {
		case footText(was) == footText(cs):
			return cut.Slot(k)
		case len(ps) == 0:
			return ""
		}
		return cut.Glue[k] + pt.fill(sh.n, sh.n, sh.box, pw.paras(ps, true))
	case shTitle:
		switch {
		case djot.WriteInlines(was.Title) == djot.WriteInlines(cs.Title):
			return cut.Slot(k)
		case len(cs.Title) == 0:
			return ""
		}
		return cut.Glue[k] + pt.fill(sh.n, sh.n, sh.box, pt.titlePara(pw, sh, cs.Title))
	case shNotes:
		switch {
		case notesText(was.Notes) == notesText(cs.Notes):
			return cut.Slot(k)
		case pg.nbox == nil:
			return cut.Glue[k] + pw.notes(cs)
		}
		return cut.Glue[k] + pt.fill(sh.n, frameOf(sh.n, pg.nbox), pg.nbox, pw.notesParas(cs.Notes))
	case shText:
		if len(p.text[sh]) == 0 {
			return ""
		}
		return cut.Glue[k] + pt.textShape(pw, pg, sh, p.text[sh])
	case shPic, shTable:
		bl := p.keep[sh]
		switch {
		case bl == nil:
			return ""
		case pt.byID[bl.ID()] != nil && blockKey(bl) == pt.byID[bl.ID()].Hashes[0]:
			return cut.Slot(k)
		}
		return cut.Glue[k] + pt.newVisual(pw, bl, frameBox(sh.n), sh.link != "")
	case shRaw:
		if p.keep[sh] == nil {
			return ""
		}
	}
	if sh == pg.body && len(p.fill) > 0 {
		return cut.Glue[k] + pt.fill(sh.n, sh.n, sh.box, pw.paras(slides.Paras(p.fill), sh.class == "outline"))
	}
	if sh == pg.empty && pg.title == nil && len(cs.Title) > 0 {
		return cut.Glue[k] + pt.fill(sh.n, sh.n, sh.box, pt.titlePara(pw, sh, cs.Title))
	}
	return cut.Slot(k)
}

func notesText(bs []*model.Block) string { return djot.Write(bs) }

// footText is a slide's footnotes as text.
func footText(s slides.Slide) string { return djot.Write(s.Footnotes) }

// newFoot is a footnotes box at the body's foot for a page that has
// none and now cites notes ("" otherwise).
func (pt *patcher) newFoot(pw *pageW, pg *page, cs slides.Slide) string {
	ps := slides.FootParas(cs)
	if len(ps) == 0 {
		return ""
	}
	for _, sh := range pg.all() {
		if sh.kind == shFoot {
			return ""
		}
	}
	bb := pt.bodyBox(cs)
	box := slides.Box{X: bb.X, Y: bb.Y + bb.H*0.8, W: bb.W, H: bb.H * 0.2}
	return fmt.Sprintf(`<draw:frame draw:style-name="%sgr1" draw:name="%s" %s><draw:text-box>%s</draw:text-box></draw:frame>`,
		pw.pre, slides.FootnotesName, geom(box), pw.paras(ps, true))
}

// editedPictures are the pictures an edit put in the slide's text, as
// frames over the body (the text itself does not hold them).
func (pt *patcher) editedPictures(pw *pageW, was, cs slides.Slide) string {
	pics := slides.EditedPictures(cs, djot.WriteInlines(was.Title) != djot.WriteInlines(cs.Title), func(bl *model.Block) bool {
		e := pt.byID[bl.ID()]
		return e == nil || bl.ID() == "" || len(e.Hashes) == 0 || blockKey(bl) != e.Hashes[0]
	})
	var x strings.Builder
	for i, box := range slides.PictureBoxes(len(pics), pt.bodyBox(cs)) {
		x.WriteString(pw.picture(slides.Region{Box: box, Picture: &pics[i].Image, Link: pics[i].Link}))
	}
	return x.String()
}

// frameOf is the draw:frame under n that holds box.
func frameOf(n, box *office.Node) *office.Node {
	for _, f := range n.Children(nsDraw, "frame") {
		if f.Child(nsDraw, "text-box") == box {
			return f
		}
	}
	return n
}

var placeholderAttr = regexp.MustCompile(`\s+presentation:placeholder="true"`)

// fill is outer with the text box box (in frame, under outer) holding
// inner instead; the frame is no longer an empty placeholder.
func (pt *patcher) fill(outer, frame, box *office.Node, inner string) string {
	src := pt.src
	ft := startTag(src, frame)
	var b strings.Builder
	b.Write(src[outer.Start:frame.Start])
	b.WriteString(placeholderAttr.ReplaceAllString(ft, ""))
	b.Write(src[frame.Start+len(ft) : box.Start])
	open, end := tags(src, box)
	b.WriteString(open + inner + end)
	b.Write(src[box.End:outer.End])
	return b.String()
}

var idAttrs = regexp.MustCompile(`\s+(xml:id|text:id|draw:id)="[^"]*"`)

// titlePara is a title's paragraph, in the look of the shape's first.
func (pt *patcher) titlePara(pw *pageW, sh *shape, title []model.Inline) string {
	open := "<text:p>"
	if len(sh.els) > 0 && sh.els[0].Is(nsText, "p") {
		open = startTag(pt.src, sh.els[0])
		return open + pt.inSpan(sh.els[0], pw.runs(title, 0, slides.Para{})) + "</text:p>"
	}
	return open + pw.runs(title, 0, slides.Para{}) + "</text:p>"
}

// inSpan is runs inside the span a paragraph's text started in (the
// look of its first run), when it started in one.
func (pt *patcher) inSpan(p *office.Node, runs string) string {
	for _, k := range p.Kids {
		switch {
		case k.IsText() && strings.TrimSpace(k.Text) == "":
			continue
		case k.Is(nsText, "span") && k.Get(nsText, "style-name") != "":
			return `<text:span text:style-name="` + esc(k.Get(nsText, "style-name")) + `">` + runs + `</text:span>`
		}
		break
	}
	return runs
}

// textShape is a text shape with its text box reassembled: elements
// whose block is unchanged as they were, the others made again in the
// look of the element they replace.
func (pt *patcher) textShape(pw *pageW, pg *page, sh *shape, bls []*model.Block) string {
	body := pg.id + "/" + sh.key
	sub := &office.Index{Format: "odp"}
	for _, e := range pt.idx.Blocks {
		if e.Body == body {
			sub.Blocks = append(sub.Blocks, e)
		}
	}
	old := map[int]string{}
	for _, e := range sub.Blocks {
		if len(e.Slots) > 0 && len(e.Hashes) > 0 {
			old[e.Slots[0]] = e.Hashes[0]
		}
	}
	cur := map[string]bool{}
	for _, bl := range bls {
		cur[blockKey(bl)] = true
	}
	given := map[int]bool{}
	cut := cutIn(pt.src, sh.n, sh.els)
	return office.Reassemble(cut, sub, bls, func(bl *model.Block) []*model.Block { return []*model.Block{bl} }, blockKey,
		func(bl *model.Block, slot int) string {
			// the replaced element's ids (an animation's target) go to its
			// first replacement when the element itself is gone
			keepIDs := slot >= 0 && !cur[old[slot]] && !given[slot]
			if slot >= 0 {
				given[slot] = true
			}
			return pt.genText(pw, sh, bl, slot, keepIDs)
		})
}

// genText is a block as a text box element, in the look of the element
// at slot (-1: none).
func (pt *patcher) genText(pw *pageW, sh *shape, bl *model.Block, slot int, keepIDs bool) string {
	ps := slides.Paras([]*model.Block{bl})
	lists := bl.Kind == model.List || sh.class == "outline"
	if slot < 0 || slot >= len(sh.els) {
		return pw.paras(ps, lists)
	}
	t := sh.els[slot]
	tag := startTag(pt.src, t)
	if !keepIDs {
		tag = idAttrs.ReplaceAllString(tag, "")
	}
	switch {
	case t.Is(nsText, "p") && bl.Kind == model.Para && len(ps) == 1:
		return tag + pt.inSpan(t, pw.runs(ps[0].Inlines, 0, ps[0])) + endTag(pt.src, t)
	case t.Is(nsText, "list") && (bl.Kind == model.List || lists):
		style := t.Get(nsText, "style-name")
		pw.styleFor = func(level int, pa slides.Para) string {
			if lk := pt.d.listLook(style, level); lk.label == pa.Bullet && lk.number == pa.Numbering &&
				(pa.Bullet != "number" || lk.marker == cmp.Or(pa.Marker, ".")) && (pa.Bullet != "bullet" || lk.char == pa.Char) {
				if level == 0 {
					return style
				}
				return ""
			}
			return pw.listStyle(pa)
		}
		if p := t.Find(nsText, "p"); p != nil {
			pw.pOpen = idAttrs.ReplaceAllString(startTag(pt.src, p), "")
		}
		defer func() { pw.styleFor, pw.pOpen = nil, "" }()
		return pw.paras(ps, true)
	}
	return pw.paras(ps, lists)
}
