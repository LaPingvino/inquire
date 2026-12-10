package slots

import (
	"cmp"
	"fmt"
	"path"
	"sort"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/layout"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/odf"
	"github.com/LaPingvino/inquire/ooxml"
)

const w = ooxml.W

// docxStyle is a paragraph style of the package: its name and outline
// level (1–9; 0 none).
type docxStyle struct {
	name    string
	outline int
}

// docxScan is one DOCX sample being read.
type docxScan struct {
	b      *bundle.Bundle
	idx    *office.Index
	pkg    *office.Package
	els    []*office.Node
	styles map[string]docxStyle
	blocks map[string]*model.Block
	cands  []candidate
	run    int // counts the non-filler blocks: filler on both sides of one does not join
	notes  []string
	// odt: the sample is an ODT (paragraphs' placeholders are
	// text:placeholder, its frames' elements are not looked up)
	odt bool
}

func findDOCX(data []byte) (*Sample, error) {
	b, err := ooxml.Read(data, ooxml.Options{Passthrough: true})
	if err != nil {
		return nil, err
	}
	idxData, ok := b.Files[office.IndexFile]
	if !ok {
		return nil, fmt.Errorf("slots: the DOCX is not read with passthrough (an ISO Strict file?): it cannot be filled in place")
	}
	idx, err := office.ReadIndex(idxData)
	if err != nil {
		return nil, err
	}
	pkg, err := office.OpenPackage(data)
	if err != nil {
		return nil, err
	}
	docXML, err := pkg.Read("word/document.xml")
	if err != nil {
		return nil, err
	}
	t, err := office.Parse(docXML)
	if err != nil {
		return nil, err
	}
	body := t.Root().Child(w, "body")
	sc := &docxScan{b: b, idx: idx, pkg: pkg, els: ooxml.BodyElements(body), styles: readDocxStyles(pkg), blocks: map[string]*model.Block{}}
	model.Walk(b.Doc.Blocks, func(bl, _ *model.Block) bool {
		if id := bl.ID(); id != "" {
			sc.blocks[id] = bl
		}
		return true
	})
	sc.body()
	for _, part := range headerParts(pkg) {
		sc.headerFooter(part)
	}
	s := &Sample{Slots: cut(sc.cands), Bundle: b, Notes: sc.notes}
	s.Fields = docxFields(pkg)
	measure(s)
	return s, nil
}

// readDocxStyles are the paragraph styles' names and outline levels.
func readDocxStyles(pkg *office.Package) map[string]docxStyle {
	out := map[string]docxStyle{}
	d, err := pkg.Read("word/styles.xml")
	if err != nil {
		return out
	}
	t, err := office.Parse(d)
	if err != nil || t.Root() == nil {
		return out
	}
	for _, s := range t.Root().Children(w, "style") {
		if s.Get(w, "type") != "paragraph" {
			continue
		}
		st := docxStyle{name: s.Child(w, "name").Get(w, "val")}
		if o := s.Path(w, "pPr", "outlineLvl"); o != nil {
			var n int
			if _, err := fmt.Sscan(o.Get(w, "val"), &n); err == nil && n < 9 {
				st.outline = n + 1
			}
		}
		out[office.StyleName(s.Get(w, "styleId"))] = st
	}
	return out
}

// headerParts are the package's header and footer parts, in name order.
func headerParts(pkg *office.Package) []string {
	var out []string
	for _, n := range pkg.Names() {
		if base := path.Base(n); path.Dir(n) == "word" && (strings.HasPrefix(base, "header") || strings.HasPrefix(base, "footer")) &&
			strings.HasSuffix(base, ".xml") {
			out = append(out, n)
		}
	}
	sort.Strings(out)
	return out
}

// role is the role of a paragraph block by its style.
func (sc *docxScan) role(bl *model.Block) string {
	if bl.Kind == model.Heading {
		return Heading(bl.Level)
	}
	id := bl.Attr.Style()
	st := sc.styles[id]
	if r := StyleRole(id, st.name, st.outline); r != "" {
		return r
	}
	return RoleBody
}

// body reads the main flow's blocks (and the frames among them) in order.
func (sc *docxScan) body() {
	for _, e := range sc.idx.Blocks {
		if e.Body != "" {
			continue
		}
		bl := sc.blocks[e.ID]
		if bl == nil {
			continue
		}
		var el *office.Node
		if len(e.Slots) > 0 && e.Slots[0] >= 0 && e.Slots[0] < len(sc.els) {
			el = sc.els[e.Slots[0]]
		}
		sc.block(bl, el, Flow, "", "word/document.xml")
	}
}

// add notes a candidate; a block that is not filler breaks the run.
func (sc *docxScan) add(c candidate, container, frame string) {
	c.Container = container
	if container == Frame {
		c.Frame = frame
	}
	c.group = fmt.Sprintf("%s/%s#%d", container, frame, sc.run)
	sc.cands = append(sc.cands, c)
}

func (sc *docxScan) context() { sc.run++ }

// block reads one block of a body (the flow, or a frame's when frame is
// its name), el its element.
//
//nolint:gocyclo // one case a kind of block
func (sc *docxScan) block(bl *model.Block, el *office.Node, container, frame, part string) {
	switch bl.Kind {
	case model.Para, model.Heading:
		sc.paragraph(bl, el, container, frame, part)
	case model.List, model.Quote:
		text := model.BlockText(bl)
		f := FillerOf(text)
		if f == "" || !allFiller(bl) || f == Prompt && blockLinked(bl) {
			sc.context()
			return
		}
		role := RoleList
		if bl.Kind == model.Quote {
			role = RoleQuote
		}
		sc.add(candidate{Slot: Slot{ID: bl.ID(), Role: role, Filler: f, Text: text, Blocks: []string{bl.ID()}, Part: part,
			Style: firstStyle(bl)}}, container, frame)
	case model.Table:
		sc.table(bl, el, part)
	case model.Div:
		if bl.Attr.Get("table") == "grid" {
			sc.gridTable(bl, el, part)
			return
		}
		name := layout.FrameOf(bl)
		if name == "" {
			for _, c := range bl.Children {
				sc.block(c, nil, container, frame, part)
			}
			return
		}
		sc.frame(bl, name, part)
	case model.Raw:
		if el != nil && el.Is(w, "sdt") {
			sc.blockControl(bl, el, container, frame, part)
			return
		}
		sc.context()
	default:
		sc.context()
	}
}

// allFiller reports whether every paragraph under a block is filler.
func allFiller(bl *model.Block) bool {
	ok := true
	model.Walk([]*model.Block{bl}, func(b, _ *model.Block) bool {
		if (b.Kind == model.Para || b.Kind == model.Heading) && strings.TrimSpace(model.PlainText(b.Inlines)) != "" &&
			FillerOf(model.PlainText(b.Inlines)) == "" {
			ok = false
		}
		return true
	})
	return ok
}

// firstStyle is the style of a block's first paragraph.
func firstStyle(bl *model.Block) string {
	s := ""
	model.Walk([]*model.Block{bl}, func(b, _ *model.Block) bool {
		if s == "" && (b.Kind == model.Para || b.Kind == model.Heading) {
			s = b.Attr.Style()
		}
		return s == ""
	})
	return s
}

// control is a content control under n showing its placeholder: the
// sdt, its text, its tag (or alias), whether it holds a picture.
type control struct {
	n             *office.Node
	text, tag     string
	picture, plch bool
}

// controlOf reads a w:sdt.
func controlOf(sdt *office.Node) control {
	pr := sdt.Child(w, "sdtPr")
	c := control{n: sdt, plch: pr.Child(w, "showingPlcHdr") != nil, picture: pr.Child(w, "picture") != nil}
	c.tag = pr.Child(w, "tag").Get(w, "val")
	if c.tag == "" {
		c.tag = pr.Child(w, "alias").Get(w, "val")
	}
	c.text = strings.TrimSpace(sdtText(sdt.Child(w, "sdtContent")))
	return c
}

// sdtText is a content's text, its paragraphs on lines.
func sdtText(n *office.Node) string {
	var b strings.Builder
	var walk func(*office.Node)
	walk = func(n *office.Node) {
		switch {
		case n == nil:
		case n.Is(w, "t"):
			b.WriteString(n.InnerText())
		case n.Is(w, "tab"):
			b.WriteString("\t")
		case n.Is(w, "p"):
			if b.Len() > 0 {
				b.WriteString("\n")
			}
			for _, k := range n.Kids {
				walk(k)
			}
		case n.Is(w, "del"), n.Is(w, "instrText"), n.Is(w, "pPr"), n.Is(w, "rPr"), n.Is(w, "sdtPr"):
		default:
			for _, k := range n.Kids {
				walk(k)
			}
		}
	}
	walk(n)
	return b.String()
}

// inlineControls are the content controls inside a paragraph (not in
// its text boxes).
func inlineControls(p *office.Node) []control {
	var out []control
	var walk func(*office.Node)
	walk = func(n *office.Node) {
		for _, k := range n.Elements() {
			switch {
			case k.Is(w, "sdt"):
				out = append(out, controlOf(k))
			case k.Is(w, "r"), k.Is(w, "pPr"):
			default:
				walk(k)
			}
		}
	}
	walk(p)
	return out
}

// tagRole is the role a content control's tag or alias gives ("" none).
func tagRole(tag string) string {
	switch r := StyleRole("", tag, 0); r {
	case RoleTitle, RoleSubtitle, RoleDate, RoleName, RoleAddress, RoleCaption:
		return r
	}
	return ""
}

// paragraph reads a paragraph: filler text, a content control showing
// its placeholder, a fill-in line's label.
func (sc *docxScan) paragraph(bl *model.Block, el *office.Node, container, frame, part string) {
	text := model.PlainText(bl.Inlines)
	c := candidate{Slot: Slot{ID: bl.ID(), Role: roleIn(sc.role(bl), container), Text: strings.TrimSpace(text), Blocks: []string{bl.ID()},
		Part: part, Style: bl.Attr.Style()}}
	if c.Style == "" && bl.Kind == model.Heading {
		c.Style = "Heading" + strconv.Itoa(min(max(bl.Level, 1), 6)) // as render looks it up
	}
	if el != nil {
		c.at = locator{"para", el.Start}
	}
	if el != nil && sc.odt {
		if ph := el.Find(odf.Text, "placeholder"); ph != nil {
			c.Filler, c.Text, c.Tag = Placeholder, strings.TrimSpace(ph.InnerText()), ph.Get(odf.Text, "description")
			c.at = locator{"odfph", ph.Start}
			c.partOf(text)
			sc.add(c, container, frame)
			return
		}
	}
	if el != nil && !sc.odt {
		for _, ctl := range inlineControls(el) {
			if !ctl.plch {
				continue
			}
			c.Filler, c.Text, c.Tag, c.at = Control, ctl.text, ctl.tag, locator{"sdt", ctl.n.Start}
			if c.partOf(text) && tagRole(ctl.tag) != "" {
				c.Role = tagRole(ctl.tag)
			}
			sc.add(c, container, frame)
			return
		}
		if label, ok := fillInLabel(el); ok && FillerOf(label) != "" {
			c.Filler, c.Text, c.Role, c.at = FillerOf(label), label, RoleLabel, locator{"label", el.Start}
			sc.add(c, container, frame)
			sc.context()
			return
		}
	}
	if c.Filler = FillerOf(text); c.Filler == "" || c.Filler == Prompt && hasLink(bl.Inlines) {
		sc.context() // "Click here to see the plan" linked is a link, not a prompt
		return
	}
	sc.add(c, container, frame)
}

// blockLinked reports whether a block's paragraphs hold a link.
func blockLinked(bl *model.Block) bool {
	found := false
	model.Walk([]*model.Block{bl}, func(b, _ *model.Block) bool {
		found = found || hasLink(b.Inlines)
		return !found
	})
	return found
}

// linkedXML reports whether a paragraph's XML holds a link: a
// w:hyperlink, a HYPERLINK field.
func linkedXML(p *office.Node) bool {
	if p.Find(w, "hyperlink") != nil {
		return true
	}
	found := false
	var walk func(*office.Node)
	walk = func(n *office.Node) {
		for _, k := range n.Elements() {
			switch {
			case k.Is(w, "instrText"):
				found = found || strings.Contains(strings.ToUpper(k.InnerText()), "HYPERLINK")
			case k.Is(w, "fldSimple"):
				found = found || strings.Contains(strings.ToUpper(k.Get(w, "instr")), "HYPERLINK")
			}
			walk(k)
		}
	}
	walk(p)
	return found
}

// hasLink reports whether inlines hold a link.
func hasLink(ins []model.Inline) bool {
	for _, in := range ins {
		if in.Kind == model.Link || hasLink(in.Children) {
			return true
		}
	}
	return false
}

// roleIn is a paragraph's role in its container: a text box's body text
// a sidebar's, a header's or footer's paragraph that.
func roleIn(role, container string) string {
	switch {
	case container == Frame && role == RoleBody:
		return RoleSidebar
	case container == Header:
		return RoleHeader
	case container == Footer:
		return RoleFooter
	}
	return role
}

// partOf makes a slot whose filler is part of its paragraph's text
// partial, with the text around it; it reports whether it is.
func (c *candidate) partOf(text string) bool {
	before, after, ok := strings.Cut(text, c.Text)
	if !ok || strings.TrimSpace(before+after) == "" {
		return false
	}
	c.Partial, c.Before, c.After = true, strings.TrimSpace(before), strings.TrimSpace(after)
	return true
}

// fillInLabel is a fill-in line's label: the text before a paragraph's
// last tab, when that tab stop has a leader (a line to write on).
func fillInLabel(p *office.Node) (string, bool) {
	leader := false
	for _, t := range p.Path(w, "pPr", "tabs").Children(w, "tab") {
		if l := t.Get(w, "leader"); l != "" && l != "none" {
			leader = true
		}
	}
	if !leader {
		return "", false
	}
	text := sdtText(p)
	label, rest, ok := strings.Cut(text, "\t")
	if !ok || strings.TrimSpace(rest) != "" {
		return "", false
	}
	return strings.TrimSpace(label), true
}

// blockControl reads a content control at body level (a Raw block): a
// picture placeholder, or paragraphs of placeholder text.
func (sc *docxScan) blockControl(bl *model.Block, el *office.Node, container, frame, part string) {
	ctl := controlOf(el)
	if !ctl.plch {
		sc.context()
		return
	}
	c := candidate{Slot: Slot{ID: bl.ID(), Filler: Control, Text: ctl.text, Tag: ctl.tag, Blocks: []string{bl.ID()}, Part: part,
		at: locator{"sdt", el.Start}}}
	if ctl.picture {
		c.Filler, c.Role = Picture, RolePicture
		if ext := el.Find(ooxml.WP, "extent"); ext != nil {
			c.Capacity.W, c.Capacity.H = emuPt(ext.Get("", "cx")), emuPt(ext.Get("", "cy"))
		}
		sc.add(c, PictureBox, frame)
		sc.context()
		return
	}
	c.Role = tagRole(ctl.tag)
	if p := el.Find(w, "p"); p != nil {
		sid := office.StyleName(p.Path(w, "pPr", "pStyle").Get(w, "val"))
		c.Style = sid
		if c.Role == "" {
			c.Role = StyleRole(sid, sc.styles[sid].name, sc.styles[sid].outline)
		}
	}
	if c.Role == "" {
		c.Role = RoleBody
	}
	sc.add(c, container, frame)
}

func emuPt(s string) float64 {
	var n float64
	_, _ = fmt.Sscan(s, &n)
	return n / 12700
}

// table reads a table's cells: each cell of filler a slot.
func (sc *docxScan) table(bl *model.Block, el *office.Node, part string) {
	var rows []*office.Node
	if el != nil {
		rows = el.Children(w, "tr")
	}
	found := false
	for r, row := range bl.Rows {
		for c, cell := range row {
			text := strings.TrimSpace(model.PlainText(cell))
			cd := candidate{Slot: Slot{ID: fmt.Sprintf("%s/r%dc%d", bl.ID(), r+1, c+1), Role: RoleCell, Text: text, Part: part}}
			if r < len(rows) {
				if tcs := rows[r].Children(w, "tc"); c < len(tcs) {
					cd.at = locator{"cell", tcs[c].Start}
					for _, ctl := range inlineControls(tcs[c].Child(w, "p")) {
						if ctl.plch {
							cd.Filler, cd.Text, cd.Tag, cd.at = Control, ctl.text, ctl.tag, locator{"sdt", ctl.n.Start}
						}
					}
				}
			}
			if cd.Filler == "" {
				cd.Filler = FillerOf(text)
			}
			if cd.Filler == "" || cd.Filler == Prompt && hasLink(cell) {
				continue
			}
			found = true
			sc.add(cd, Cell, "")
		}
	}
	if !found {
		sc.context()
	}
}

// gridTable reads a grid table's cells (a div of rows of cells).
func (sc *docxScan) gridTable(bl *model.Block, el *office.Node, part string) {
	var rows []*office.Node
	switch {
	case el != nil && el.Is(w, "tbl"):
		rows = el.Children(w, "tr")
	case el != nil && el.Is(odf.Table, "table"):
		rows = odfRows(el)
	}
	found := false
	for r, row := range bl.Children {
		for c, cell := range row.Children {
			text := strings.TrimSpace(model.BlockText(cell))
			cd := candidate{Slot: Slot{ID: fmt.Sprintf("%s/r%dc%d", bl.ID(), r+1, c+1), Role: RoleCell, Text: text, Part: part,
				Style: firstStyle(cell)}}
			if r < len(rows) {
				if tcs := cellsOf(rows[r]); c < len(tcs) {
					cd.at = locator{"cell", tcs[c].Start}
					for _, ctl := range inlineControls(tcs[c]) {
						if ctl.plch {
							cd.Filler, cd.Text, cd.Tag, cd.at = Control, ctl.text, ctl.tag, locator{"sdt", ctl.n.Start}
						}
					}
				}
			}
			if cd.Filler == "" {
				cd.Filler = sc.cellFiller(cell, text)
			}
			if cd.Filler == "" {
				continue
			}
			found = true
			sc.add(cd, Cell, "")
		}
	}
	if !found {
		sc.context()
	}
}

// cellFiller is the filler a grid table's cell holds ("" none): an
// ODT's "<…>" prompt is its placeholder; a linked prompt is a link.
func (sc *docxScan) cellFiller(cell *model.Block, text string) string {
	if sc.odt {
		for _, x := range cell.Children {
			if t := model.PlainText(x.Inlines); IsPrompt(t) && strings.HasPrefix(strings.TrimSpace(t), "<") {
				return Placeholder
			}
		}
	}
	f := FillerOf(text)
	if f == Prompt && blockLinked(cell) {
		return ""
	}
	return f
}

// frame reads a text box's (or a picture frame's) blocks.
func (sc *docxScan) frame(bl *model.Block, name, part string) {
	sc.context()
	container := Frame
	if lf, ok := sc.b.Layout.Anchored(name); ok {
		if lf.Region != "" && lf.Anchor == layout.AnchorPage {
			return // a header or footer part: headerFooter reads it, in its own part
		}
		switch lf.Region {
		case "header":
			container = Header
		case "footer":
			container = Footer
		}
	}
	byID := map[string]office.Entry{}
	for _, e := range sc.idx.Blocks {
		if e.Body == office.FrameBody(name) {
			byID[e.ID] = e
		}
	}
	box := sc.frameElements(name)
	for _, c := range bl.Children {
		var el *office.Node
		if e, ok := byID[c.ID()]; ok && len(e.Slots) > 0 && e.Slots[0] >= 0 && e.Slots[0] < len(box) {
			el = box[e.Slots[0]]
		}
		sc.block(c, el, container, name, part)
	}
	sc.context()
}

// frameElements are a text box's elements, found as the import found
// them: its host paragraph's nth frame.
func (sc *docxScan) frameElements(name string) []*office.Node {
	if sc.odt {
		return nil
	}
	for _, fe := range sc.idx.Frames {
		if fe.Name != name || fe.Host < 0 || fe.Host >= len(sc.els) {
			continue
		}
		hosted := ooxml.HostedFrames(sc.els[fe.Host])
		if fe.Nth < len(hosted) {
			if c := hosted[fe.Nth].Find(w, "txbxContent"); c != nil {
				return ooxml.BodyElements(c)
			}
		}
	}
	return nil
}

// headerFooter reads a header or footer part's paragraphs.
func (sc *docxScan) headerFooter(part string) {
	d, err := sc.pkg.Read(part)
	if err != nil {
		return
	}
	t, err := office.Parse(d)
	if err != nil || t.Root() == nil {
		sc.notes = append(sc.notes, part+": not read: "+fmt.Sprint(err))
		return
	}
	container, role := Header, RoleHeader
	if t.Root().Is(w, "ftr") {
		container, role = Footer, RoleFooter
	}
	base := strings.TrimSuffix(path.Base(part), ".xml")
	at := sc.regionBlocks(part, container)
	n := 0
	var walk func(*office.Node)
	walk = func(x *office.Node) {
		for _, k := range x.Elements() {
			if !k.Is(w, "p") {
				walk(k)
				continue
			}
			n++
			text := strings.TrimSpace(sdtText(k))
			c := candidate{Slot: Slot{ID: fmt.Sprintf("%s/p%d", base, n), Role: role, Text: text, Part: part,
				Style: office.StyleName(k.Path(w, "pPr", "pStyle").Get(w, "val")), at: locator{"para", k.Start}}}
			for _, ctl := range inlineControls(k) {
				if ctl.plch && c.Filler == "" {
					c.Filler, c.Text, c.Tag, c.at = Control, ctl.text, ctl.tag, locator{"sdt", ctl.n.Start}
					c.partOf(text)
				}
			}
			if c.Filler == "" {
				if c.Filler = FillerOf(text); c.Filler == Prompt && linkedXML(k) {
					c.Filler = "" // "Click here to …" linked: a link
				}
			}
			box := at(text)
			if c.Filler != "" {
				c.box = box
				sc.add(c, container, base)
			}
		}
	}
	walk(t.Root())
}

// regionBlocks finds, for a header's or footer's paragraph text in
// order, the block the import made of it (in its header or footer
// frame: the render's box id), else the frame's id; "" when no frame of
// the part is drawn (a part no section uses).
func (sc *docxScan) regionBlocks(part, container string) func(text string) string {
	region := map[string]string{Header: layout.RegionHeader, Footer: layout.RegionFooter}[container]
	names := sc.regionFrames()[part]
	if len(names) == 0 && sc.b.Layout != nil { // not told by the section: any of the region's
		for _, lf := range sc.b.Layout.AnchoredFrames {
			if lf.Region == region && lf.Anchor == layout.AnchorPage {
				names = append(names, lf.Name)
			}
		}
	}
	var paras []*model.Block // the frames' paragraphs, in order
	for _, name := range names {
		if f := byID(sc.b.Doc.Blocks, name); f != nil {
			model.Walk(f.Children, func(b, _ *model.Block) bool {
				if b.Kind == model.Para || b.Kind == model.Heading {
					paras = append(paras, b)
				}
				return true
			})
		}
	}
	norm := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	cursor := 0
	return func(text string) string {
		t := norm(text)
		for k := cursor; k < len(paras); k++ {
			if norm(model.PlainText(paras[k].Inlines)) == t {
				cursor = k + 1
				return paras[k].ID()
			}
		}
		if len(names) == 1 {
			return names[0]
		}
		return ""
	}
}

// regionFrames are the header and footer frames the import made of each
// part, by part: the last section's references, in the order the
// import takes them (headers, then footers; a first page's before the
// rest), paired with the bundle's frames of that region in order.
func (sc *docxScan) regionFrames() map[string][]string {
	out := map[string][]string{}
	if sc.b.Layout == nil {
		return out
	}
	for region, parts := range sc.sectionParts() {
		var frames []string
		for _, lf := range sc.b.Layout.AnchoredFrames {
			if lf.Region == region && lf.Anchor == layout.AnchorPage {
				frames = append(frames, lf.Name)
			}
		}
		if len(frames) != len(parts) {
			continue // not paired with certainty: the paragraphs' text decides
		}
		for i, p := range parts {
			out[p] = append(out[p], frames[i])
		}
	}
	return out
}

// sectionParts are the header and footer parts the last section uses,
// by region, as the import takes them (a first page's before the rest;
// a missing or empty part left out).
func (sc *docxScan) sectionParts() map[string][]string {
	out := map[string][]string{}
	d, err := sc.pkg.Read("word/document.xml")
	if err != nil {
		return out
	}
	t, err := office.Parse(d)
	if err != nil || t.Root() == nil {
		return out
	}
	sect := t.Root().Path(w, "body", "sectPr")
	if sect == nil {
		return out
	}
	rels := partRels(sc.pkg, "word/document.xml")
	uses := []string{"default"}
	if tp := sect.Child(w, "titlePg"); tp != nil {
		if v := tp.Get(w, "val"); v == "" || v == "1" || v == "true" || v == "on" {
			uses = []string{"first", "default"}
		}
	}
	for _, region := range []string{layout.RegionHeader, layout.RegionFooter} {
		refs := map[string]string{}
		for _, ref := range sect.Children(w, region+"Reference") {
			refs[cmp.Or(ref.Get(w, "type"), "default")] = rels[ref.Get(nsR, "id")].target
		}
		for _, u := range uses {
			if p := refs[u]; p != "" && sc.pkg.Has(p) && !emptyPart(sc.pkg, p) {
				out[region] = append(out[region], p)
			}
		}
	}
	return out
}

// emptyPart reports whether a header or footer part holds no text and
// no drawing (the import makes no frame of it).
func emptyPart(pkg *office.Package, part string) bool {
	d, err := pkg.Read(part)
	if err != nil {
		return true
	}
	t, err := office.Parse(d)
	if err != nil || t.Root() == nil {
		return true
	}
	return strings.TrimSpace(sdtText(t.Root())) == "" && t.Root().Find(w, "drawing") == nil && t.Root().Find(w, "pict") == nil
}

// odfRows are an ODF table's rows (header rows too).
func odfRows(tbl *office.Node) []*office.Node {
	var out []*office.Node
	for _, k := range tbl.Elements() {
		switch {
		case k.Is(odf.Table, "table-row"):
			out = append(out, k)
		case k.Is(odf.Table, "table-header-rows"), k.Is(odf.Table, "table-rows"), k.Is(odf.Table, "table-row-group"):
			out = append(out, odfRows(k)...)
		}
	}
	return out
}

// cellsOf are a table row's cells (DOCX or ODF).
func cellsOf(row *office.Node) []*office.Node {
	if row.Is(w, "tr") {
		return row.Children(w, "tc")
	}
	return row.Children(odf.Table, "table-cell")
}
