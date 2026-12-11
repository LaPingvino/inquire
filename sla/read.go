package sla

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/layout"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/style"
	"github.com/LaPingvino/inquire/units"
)

// ReadOptions are how a document is read.
type ReadOptions struct {
	// Passthrough keeps the source for a faithful export.
	Passthrough bool
}

// reader turns a parsed document into a bundle.
type reader struct {
	d       *doc
	b       *bundle.Bundle
	sheet   *style.Sheet
	files   map[string][]byte
	notes   []*model.Block
	frames  []layout.Frame
	divs    []*model.Block
	picN    int
	skipped map[string]int
	defs    map[string]string // what InQuire writes for its default styles
	named   map[string]string // embedded pictures read → the names InQuire wrote them from
}

// Read reads a Scribus document (.sla, or gzipped as .sla.gz).
func Read(data []byte, o ReadOptions) (*bundle.Bundle, error) {
	data, err := unzip(data)
	if err != nil {
		return nil, err
	}
	d, err := parse(data)
	if err != nil {
		return nil, err
	}
	b := bundle.New("document")
	rd := &reader{d: d, b: b, sheet: b.Styles, files: map[string][]byte{}, skipped: map[string]int{}, defs: defaultEls(),
		named: map[string]string{}}
	rd.meta()
	rd.styles()
	lay, main := rd.layout()
	blocks := append(rd.divs, main...)
	blocks = append(blocks, rd.notes...)
	dropNumbering(blocks)
	lay.AnchoredFrames = rd.frames
	b.Layout = lay
	b.LayoutTOML = ""
	if !lay.Empty() {
		b.LayoutTOML = lay.Encode()
		if b.Layout, err = layout.Parse(b.LayoutTOML); err != nil {
			return nil, err
		}
	}
	for k, v := range rd.files {
		b.Files[k] = v
	}
	if len(rd.sheet.Own[style.Paragraph])+len(rd.sheet.Own[style.Character]) > 0 {
		if b.StylesTOML, err = rd.sheet.Encode(); err != nil {
			return nil, err
		}
	}
	if kept, text, styles, lay := rd.intention(); kept != nil {
		if text {
			blocks = kept.Doc.Blocks
			b.Meta = kept.Meta
			b.Data, b.DataTOML = kept.Data, kept.DataTOML
			for name, data := range rd.files { // the pictures by the names they had
				delete(b.Files, name)
				if real, ok := rd.named[name]; ok {
					b.Files[real] = data
				}
			}
		}
		if styles {
			b.Styles, b.StylesTOML = kept.Styles, kept.StylesTOML
		}
		if lay {
			b.Layout, b.LayoutTOML = kept.Layout, kept.LayoutTOML
		}
	}
	b.SetBlocks(blocks)
	var what []string
	for _, k := range []string{"shapes", "lines", "groups", "empty text frames", "text on paths", "other items"} {
		if n := rd.skipped[k]; n > 0 {
			what = append(what, fmt.Sprintf("%d %s", n, k))
		}
	}
	if len(what) > 0 {
		keep := "left out (read with passthrough, an export to .sla keeps them)"
		if o.Passthrough {
			keep = "kept for the export to .sla only"
		}
		b.Notes = append(b.Notes, "sla: "+strings.Join(what, ", ")+" "+keep)
	}
	if o.Passthrough {
		b.Files[Source] = data
		b.Files[IndexFile] = index(b)
	}
	return b, nil
}

// intention is the document InQuire wrote into the file, and which of
// its parts Scribus has not changed since: its text, its styles, its
// layout (nil when there is none).
func (rd *reader) intention() (kept *bundle.Bundle, text, styles, layout bool) {
	for _, o := range rd.d.objs {
		v, ok := o.attrs[attrDoc]
		if !ok {
			continue
		}
		kb, err := bundle.Parse(v[0])
		if err != nil {
			return nil, false, false, false
		}
		now := rd.d.fingerprint()
		same := func(p string) bool {
			x := fingerprintPart(v[1], p)
			return x != "" && x == fingerprintPart(now, p)
		}
		text, styles, layout = same("t"), same("s"), same("l")
		if !text {
			rd.b.Notes = append(rd.b.Notes, "sla: the text was changed in Scribus since InQuire wrote it: read from the frames")
		}
		return kb, text, styles, layout
	}
	return nil, false, false, false
}

func (rd *reader) meta() {
	r := rd.d.root
	m := &rd.b.Meta
	m.Title = attr(r, "TITLE")
	m.Author = attr(r, "AUTHOR")
	m.Date = attr(r, "DOCDATE")
	lang := attr(r, "DOCLANGINFO")
	if lang == "" {
		lang = attr(r, "LANGUAGE")
	}
	if lang == "" {
		if dc := rd.d.cstyles[defaultChar]; dc != nil {
			lang = attr(dc, "LANGUAGE")
		}
	}
	m.Lang = strings.ReplaceAll(lang, "_", "-")
}

// colorOf is a named colour at a shade as #rrggbb ("" for None or an
// unknown name).
func (rd *reader) colorOf(name, shade string) string {
	if name == "" || name == "None" {
		return ""
	}
	c, ok := rd.d.colors[name]
	if !ok {
		if _, _, _, ok := units.Color(name); ok && strings.HasPrefix(name, "#") {
			return strings.ToLower(name)
		}
		return ""
	}
	s := 100.0
	if v, err := strconv.ParseFloat(shade, 64); err == nil {
		s = v
	}
	return shaded(c.hex(), s)
}

// props reads a STYLE's, CHARSTYLE's, para's or ITEXT's attributes.
//
//nolint:gocyclo // one case an attribute
func (rd *reader) props(n *office.Node) style.Props {
	var p style.Props
	str := func(v string) *string { return &v }
	ln := func(v float64) *units.Length { l := units.Length(v); return &l }
	if f := attr(n, "FONT"); f != "" {
		fam, bold, italic := face(f)
		p.Font, p.Bold, p.Italic = str(fam), boolPtr(bold), boolPtr(italic)
	}
	if n.Has("", "FONTSIZE") {
		p.Size = ln(fl(n, "FONTSIZE"))
	}
	if n.Has("", "FCOLOR") {
		if c := rd.colorOf(attr(n, "FCOLOR"), attr(n, "FSHADE")); c != "" {
			p.Color = str(c)
		}
	}
	if n.Has("", "BCOLOR") {
		if c := rd.colorOf(attr(n, "BCOLOR"), attr(n, "BSHADE")); c != "" {
			p.Background = str(c)
		}
	}
	if n.Has("", "ALIGN") {
		switch attr(n, "ALIGN") {
		case "0":
			p.Align = str("left")
		case "1":
			p.Align = str("center")
		case "2":
			p.Align = str("right")
		case "3", "4":
			p.Align = str("justify")
		}
	}
	if n.Has("", "LINESP") && attr(n, "LINESPMode") == "0" {
		p.LineHeight = str(office.Pt(fl(n, "LINESP")))
	}
	for k, dst := range map[string]**units.Length{"INDENT": &p.IndentLeft, "RMARGIN": &p.IndentRight,
		"FIRST": &p.IndentFirst, "VOR": &p.SpaceBefore, "NACH": &p.SpaceAfter} {
		if n.Has("", k) {
			*dst = ln(fl(n, k))
		}
	}
	if attr(n, "KeepWithNext") == "1" {
		p.KeepWithNext = boolPtr(true)
	}
	if f := attr(n, "FEATURES"); f != "" {
		fs := strings.Fields(f)
		if slices.Contains(fs, "underline") || slices.Contains(fs, "underlinewords") {
			p.Underline = boolPtr(true)
		}
		if slices.Contains(fs, "strike") {
			p.Strike = boolPtr(true)
		}
	}
	return p
}

// styleIn is a Scribus style's name in InQuire.
func styleIn(name string) string {
	if name == "" || name == defaultPara {
		return "Normal"
	}
	return strings.ReplaceAll(name, " ", "")
}

// styles reads the paragraph and character styles; one exactly as
// InQuire writes its default of that name is left to the default.
func (rd *reader) styles() {
	normal := style.Props{}
	if dc := rd.d.cstyles[defaultChar]; dc != nil {
		normal = rd.props(dc)
	}
	if dp := rd.d.pstyles[defaultPara]; dp != nil {
		normal = style.Over(normal, rd.props(dp))
	}
	if !rd.same("STYLE", defaultPara) || !rd.same("CHARSTYLE", defaultChar) {
		normal = style.Over(*rd.sheet.Get(style.Paragraph, "Normal"), normal)
		normal.BasedOn = ""
		rd.sheet.Set(style.Paragraph, "Normal", &normal)
	}
	for _, name := range rd.d.porder {
		n := rd.d.pstyles[name]
		if name == defaultPara || rd.same("STYLE", name) {
			continue
		}
		p := rd.props(n)
		p.BasedOn = styleIn(attr(n, "PARENT"))
		if strings.HasPrefix(name, "Heading") || headingLevel(name) > 0 {
			if l := headingLevel(name); l > 0 {
				p.OutlineLevel = &l
			}
		}
		rd.sheet.Set(style.Paragraph, styleIn(name), &p)
	}
	for _, name := range rd.d.corder {
		n := rd.d.cstyles[name]
		if name == defaultChar || rd.same("CHARSTYLE", name) {
			continue
		}
		p := rd.props(n)
		if parent := attr(n, "CPARENT"); parent != "" && parent != defaultChar {
			p.BasedOn = styleIn(parent)
		}
		rd.sheet.Set(style.Character, styleIn(name), &p)
	}
}

// same reports whether the document's style is the one InQuire writes
// for its default of that name.
func (rd *reader) same(kind, name string) bool {
	var n *office.Node
	if kind == "STYLE" {
		n = rd.d.pstyles[name]
	} else {
		n = rd.d.cstyles[name]
	}
	if n == nil {
		return true
	}
	want, ok := rd.defs[kind+"\x00"+name]
	return ok && want == canonical(n)
}

// canonical is an element's attributes, sorted, as one string.
func canonical(n *office.Node) string {
	var parts []string
	for _, a := range n.Attr {
		parts = append(parts, a.Name.Local+"="+a.Value)
	}
	slices.Sort(parts)
	return strings.Join(parts, "\x00")
}

// defaultEls are the STYLE and CHARSTYLE elements InQuire writes for its
// default styles, canonical, by kind and name.
func defaultEls() map[string]string {
	b := bundle.New("document")
	w := &writer{b: b, sheet: withOwn(style.Default()), warned: map[string]bool{}}
	src := `<r>` + w.styles() + `</r>`
	out := map[string]string{}
	tree, err := office.Parse([]byte(src))
	if err != nil {
		return out
	}
	for _, k := range tree.Root().Elements() {
		name := attr(k, "NAME")
		if k.Name.Local == "CHARSTYLE" {
			name = attr(k, "CNAME")
		}
		out[k.Name.Local+"\x00"+name] = canonical(k)
	}
	return out
}

// headingLevel is the level a style's name says it is a heading of
// (Heading1, "Heading 2", h3), 0 for none.
func headingLevel(name string) int {
	n := strings.ToLower(strings.ReplaceAll(name, " ", ""))
	for _, p := range []string{"heading", "überschrift", "titre", "título", "kop", "h"} {
		if rest, ok := strings.CutPrefix(n, p); ok {
			if l, err := strconv.Atoi(rest); err == nil && l >= 1 && l <= 6 {
				return l
			}
		}
	}
	return 0
}

// pageAt is the page (from 1) an item is on, and the page.
func (rd *reader) pageAt(o *obj) (int, *page) {
	p := rd.d.pageOf(o)
	if p == nil {
		return 0, nil
	}
	return slices.Index(rd.d.pages, p) + 1, p
}

// chains are the linked text frames, each from its head.
func (rd *reader) chains() [][]*obj {
	var out [][]*obj
	for _, o := range rd.d.objs {
		if o.kind != "PAGEOBJECT" || o.ptype != ptText || o.back != -1 {
			continue
		}
		c := []*obj{o}
		seen := map[*obj]bool{o: true}
		for cur := o; cur.next != -1; {
			nx := rd.d.byID[cur.next]
			if nx == nil || seen[nx] {
				break
			}
			seen[nx] = true
			c = append(c, nx)
			cur = nx
		}
		out = append(out, c)
	}
	return out
}

// storyLen is how much text a story has.
func storyLen(o *obj) int {
	n := 0
	if o.story != nil {
		for _, k := range o.story.Children("", "ITEXT") {
			n += len(attr(k, "CH"))
		}
	}
	return n
}

// layout reads the page, the masters and the frames: the longest chain
// of linked text frames is the main flow (its frames the flow frames of
// masters), other text frames and pictures anchored frames on their
// pages, the masters' text and pictures fixed frames.
//
//nolint:gocyclo // one case a kind of item
func (rd *reader) layout() (*layout.Layout, []*model.Block) {
	d := rd.d
	lay := &layout.Layout{Masters: map[string]*layout.Master{}}
	pw, ph := fl(d.root, "PAGEWIDTH"), fl(d.root, "PAGEHEIGHT")
	if len(d.pages) > 0 {
		pw, ph = d.pages[0].w, d.pages[0].h
	}
	m := [4]float64{fl(d.root, "BORDERTOP"), fl(d.root, "BORDERRIGHT"), fl(d.root, "BORDERBOTTOM"), fl(d.root, "BORDERLEFT")}
	if pw > 0 && ph > 0 {
		lay.Page.Paper = office.PaperName(pw, ph)
		rd.b.Meta.Paper = ""
	}
	if m != [4]float64{} {
		lay.Page.Margins = office.Margins(m[0], m[1], m[2], m[3])
	}
	chains := rd.chains()
	var mainChain []*obj
	for _, c := range chains {
		if mainChain == nil || storyLen(c[0]) > storyLen(mainChain[0]) {
			mainChain = c
		}
	}
	var main []*model.Block
	if mainChain != nil {
		main = rd.story(mainChain[0])
		rd.flow(lay, mainChain, m, pw, ph)
	}
	rd.masterFrames(lay)
	for _, c := range chains {
		if len(mainChain) > 0 && c[0] == mainChain[0] {
			continue
		}
		rd.pageFrame(c)
	}
	for _, o := range d.objs {
		if o.kind != "PAGEOBJECT" {
			continue
		}
		switch o.ptype {
		case ptText:
		case ptImage:
			rd.pagePicture(o)
		case ptTable:
			rd.pageTable(o)
		case ptPolygon, 3, 1:
			rd.skipped["shapes"]++
		case ptLine, 7:
			rd.skipped["lines"]++
		case ptGroup:
			rd.skipped["groups"]++
		case 8:
			rd.skipped["text on paths"]++
		default:
			rd.skipped["other items"]++
		}
	}
	return lay, main
}

// flow makes the main chain's frames the flow frames of masters: one
// per SLA master when its pages have the frames in the same places, else
// one for each page that differs, based on its SLA master; a document
// whose chain fills each page inside its margins says only that.
//
//nolint:gocyclo // one step a page
func (rd *reader) flow(lay *layout.Layout, chain []*obj, m [4]float64, pw, ph float64) {
	type placed struct {
		page   int
		frames []layout.Frame
	}
	var per []placed
	plain, cols, gap := true, 0, 0.0
	for _, o := range chain {
		n, p := rd.pageAt(o)
		if p == nil {
			continue
		}
		x, y := o.x-p.x, o.y-p.y
		k := max(o.cols, 1)
		cw := (o.w - float64(k-1)*o.gap) / float64(k)
		var fs []layout.Frame
		for i := range k {
			fs = append(fs, layout.Frame{Name: frameName(o, i, k), X: units.Length(x + float64(i)*(cw+o.gap)),
				Y: units.Length(y), W: units.Length(cw), H: units.Length(o.h), Flow: "main"})
		}
		if math.Abs(x-m[3]) > 1 || math.Abs(y-m[0]) > 1 || math.Abs(o.w-(pw-m[1]-m[3])) > 1 ||
			math.Abs(o.h-(ph-m[0]-m[2])) > 1 || cols != 0 && cols != k {
			plain = false
		}
		cols, gap = k, o.gap
		if len(per) > 0 && per[len(per)-1].page == n {
			per[len(per)-1].frames = append(per[len(per)-1].frames, fs...)
			if len(per[len(per)-1].frames) > k {
				plain = false
			}
			continue
		}
		per = append(per, placed{page: n, frames: fs})
	}
	if plain && len(per) > 0 {
		if cols > 1 {
			lay.Page.Columns = cols
			lay.Page.ColumnGap = units.Length(gap)
		}
		return
	}
	// group pages by their SLA master and the frames' places
	key := func(fs []layout.Frame) string {
		var b strings.Builder
		for _, f := range fs {
			fmt.Fprintf(&b, "%.1f,%.1f,%.1f,%.1f;", f.X.Pt(), f.Y.Pt(), f.W.Pt(), f.H.Pt())
		}
		return b.String()
	}
	byMaster := map[string]string{} // SLA master → the key its pages have
	mixed := map[string]bool{}
	for _, pl := range per {
		ms := rd.d.pages[pl.page-1].master
		k := key(pl.frames)
		if v, ok := byMaster[ms]; ok && v != k {
			mixed[ms] = true
		}
		byMaster[ms] = k
	}
	names := map[int]string{}
	for _, pl := range per {
		ms := rd.d.pages[pl.page-1].master
		name := masterIn(ms) + " flow"
		if mixed[ms] {
			name = fmt.Sprintf("%s p%d", masterIn(ms), pl.page)
		}
		names[pl.page] = name
		if lay.Masters[name] == nil {
			lay.Masters[name] = &layout.Master{BasedOn: masterIn(ms), Frames: pl.frames}
		}
	}
	for n := 1; n <= len(rd.d.pages); n++ {
		name := names[n]
		if name == "" {
			name = masterIn(rd.d.pages[n-1].master)
		}
		if k := len(lay.Sequence); k > 0 && lay.Sequence[k-1].Master == name {
			lay.Sequence[k-1].Pages++
			continue
		}
		lay.Sequence = append(lay.Sequence, layout.Step{Master: name, Pages: 1})
	}
	if k := len(lay.Sequence); k > 0 {
		lay.Sequence[k-1].Pages = 0 // the last master goes on
	}
}

// masterIn is an SLA master's name in the layout.
func masterIn(name string) string {
	if name == "" {
		return "Normal"
	}
	return name
}

// frameName is a frame's name: its own in Scribus, else by its id.
func frameName(o *obj, col, cols int) string {
	name := o.name
	if name == "" {
		name = "Frame" + strconv.Itoa(o.id)
	}
	if cols > 1 {
		name += "." + strconv.Itoa(col+1)
	}
	return layout.FrameName(name)
}

// masterFrames are the master pages' fixed text, pictures and fills.
func (rd *reader) masterFrames(lay *layout.Layout) {
	for _, mp := range rd.d.masters {
		name := masterIn(mp.name)
		var fs []layout.Frame
		for _, o := range rd.d.objs {
			if o.kind != "MASTEROBJECT" || rd.d.pageOf(o) != mp {
				continue
			}
			f := layout.Frame{Name: frameName(o, 0, 1), X: units.Length(o.x - mp.x), Y: units.Length(o.y - mp.y),
				W: units.Length(o.w), H: units.Length(o.h)}
			switch o.ptype {
			case ptText:
				text, st := rd.fixedText(o)
				if text == "" {
					rd.skipped["empty text frames"]++
					continue
				}
				f.Text, f.Style = text, st
			case ptImage:
				f.Image = rd.picture(o)
				if f.Image == "" {
					continue
				}
			case ptPolygon, 3:
				f.Background = rd.colorOf(attr(o.n, "PCOLOR"), attr(o.n, "SHADE"))
				if f.Background == "" {
					rd.skipped["shapes"]++
					continue
				}
			default:
				rd.skipped["other items"]++
				continue
			}
			fs = append(fs, f)
		}
		if lay.Masters[name] == nil {
			lay.Masters[name] = &layout.Master{}
		}
		lay.Masters[name].Frames = append(fs, lay.Masters[name].Frames...)
	}
}

// fixedText is a master text frame's text as fixed text with fields,
// and its first paragraph's style.
func (rd *reader) fixedText(o *obj) (string, string) {
	paras := rd.paras(o.story)
	var parts []string
	st := ""
	for _, p := range paras {
		if st == "" {
			st = p.style
		}
		parts = append(parts, djotInlines(p.inlines))
	}
	text := strings.Join(parts, "\\\n")
	if strings.TrimSpace(strings.ReplaceAll(text, "\\\n", "")) == "" {
		return "", ""
	}
	if st == "Normal" {
		st = ""
	}
	return text, st
}

// pageFrame is a text frame (or chain) on a page: an anchored frame
// holding its story; a chain's further frames are anchored frames of
// its flow.
func (rd *reader) pageFrame(c []*obj) {
	head := c[0]
	blocks := rd.story(head)
	if len(blocks) == 0 {
		rd.skipped["empty text frames"]++
		return
	}
	n, p := rd.pageAt(head)
	if p == nil {
		return
	}
	name := frameName(head, 0, 1)
	f := layout.Frame{Name: name, Anchor: layout.AnchorPage, Page: n, X: units.Length(head.x - p.x),
		Y: units.Length(head.y - p.y), W: units.Length(head.w), H: units.Length(head.h),
		Background: rd.colorOf(attr(head.n, "PCOLOR"), attr(head.n, "SHADE")),
		Padding:    units.Box{fl(head.n, "TEXTRA"), fl(head.n, "REXTRA"), fl(head.n, "BEXTRA"), fl(head.n, "EXTRA")}}
	rd.frames = append(rd.frames, f)
	for _, o := range c[1:] {
		k, q := rd.pageAt(o)
		if q == nil {
			continue
		}
		rd.frames = append(rd.frames, layout.Frame{Name: frameName(o, 0, 1), Anchor: layout.AnchorPage, Page: k,
			X: units.Length(o.x - q.x), Y: units.Length(o.y - q.y), W: units.Length(o.w), H: units.Length(o.h), Flow: name})
	}
	rd.divs = append(rd.divs, &model.Block{Kind: model.Div, Attr: model.Attr{ID: name, KV: []model.KV{{Key: "frame", Value: name}}},
		Children: blocks})
}

// pagePicture is a picture frame on a page: an anchored frame holding
// the picture.
func (rd *reader) pagePicture(o *obj) {
	src := rd.picture(o)
	n, p := rd.pageAt(o)
	if src == "" || p == nil {
		return
	}
	name := frameName(o, 0, 1)
	rd.frames = append(rd.frames, layout.Frame{Name: name, Anchor: layout.AnchorPage, Page: n, X: units.Length(o.x - p.x),
		Y: units.Length(o.y - p.y), W: units.Length(o.w), H: units.Length(o.h)})
	img := model.Inline{Kind: model.Image, URL: src, Text: o.attrs[attrAlt][0]}
	if attr(o.n, "isInlineImage") != "1" {
		img.Attr.Set("linked", "true")
	}
	rd.divs = append(rd.divs, &model.Block{Kind: model.Div, Attr: model.Attr{ID: name, KV: []model.KV{{Key: "frame", Value: name}}},
		Children: []*model.Block{{Kind: model.Para, Inlines: []model.Inline{img}}}})
}

// pageTable is a table on a page: an anchored frame holding it.
func (rd *reader) pageTable(o *obj) {
	n, p := rd.pageAt(o)
	if p == nil {
		return
	}
	name := frameName(o, 0, 1)
	rd.frames = append(rd.frames, layout.Frame{Name: name, Anchor: layout.AnchorPage, Page: n, X: units.Length(o.x - p.x),
		Y: units.Length(o.y - p.y), W: units.Length(o.w), H: units.Length(o.h)})
	rd.divs = append(rd.divs, &model.Block{Kind: model.Div, Attr: model.Attr{ID: name, KV: []model.KV{{Key: "frame", Value: name}}},
		Children: []*model.Block{rd.table(o)}})
}

// picture is the file of a picture frame in the bundle: an embedded
// picture's bytes under assets/, a linked one by its path ("" when it
// has none).
func (rd *reader) picture(o *obj) string {
	if attr(o.n, "isInlineImage") == "1" {
		data, err := qUncompress(attr(o.n, "ImageData"))
		if err != nil || len(data) == 0 {
			return ""
		}
		rd.picN++
		name := fmt.Sprintf("assets/picture%d.%s", rd.picN, strings.ToLower(orDefault(attr(o.n, "inlineImageExt"), "png")))
		rd.files[name] = data
		if v, ok := o.attrs[attrFile]; ok && bundle.Inside(v[0]) && !strings.HasPrefix(v[0], "passthrough/") {
			rd.named[name] = v[0]
		}
		return name
	}
	return strings.ReplaceAll(attr(o.n, "PFILE"), "\\", "/")
}

func orDefault(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

// qUncompress reads Scribus's embedded picture: base64 of Qt's
// qCompress (the length, big-endian, then zlib).
func qUncompress(s string) ([]byte, error) {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(s))
	if err != nil {
		return nil, err
	}
	if len(raw) < 4 {
		return nil, io.ErrUnexpectedEOF
	}
	zr, err := zlib.NewReader(bytes.NewReader(raw[4:]))
	if err != nil {
		return nil, err
	}
	return io.ReadAll(zr)
}

// para is a paragraph of a story as read: its runs and its style.
type para struct {
	style   string
	node    *office.Node // its para or trail element
	inlines []model.Inline
	objs    []*obj     // the items set in it
	text    bool       // it holds text (not only items)
	lifted  model.Attr // what all its runs had, made its own
}

// paras reads a story's paragraphs.
//
//nolint:gocyclo,funlen // one case an element of a story
func (rd *reader) paras(st *office.Node) []*para {
	if st == nil {
		return nil
	}
	var out []*para
	var runs []office.Run
	var objs []*obj
	text := false
	var pending []uint16 // a surrogate's first half
	flush := func(n *office.Node) {
		p := &para{node: n, objs: objs, text: text}
		p.style = "Normal"
		if n != nil {
			p.style = styleIn(attr(n, "PARENT"))
		}
		p.lifted = rd.lift(runs, p.style)
		p.inlines = model.Joined(office.Inlines(runs))
		out = append(out, p)
		runs, objs, text = nil, nil, false
	}
	add := func(leaf model.Inline, marks []office.Mark) {
		if leaf.Kind == model.Text {
			if n := len(runs); n > 0 && runs[n-1].Leaf.Kind == model.Text && sameMarks(runs[n-1].Marks, marks) {
				runs[n-1].Leaf.Text += leaf.Text
				return
			}
		}
		runs = append(runs, office.Run{Marks: marks, Leaf: leaf})
	}
	for _, k := range st.Elements() {
		marks := rd.marks(k)
		switch k.Name.Local {
		case "ITEXT":
			if u := attr(k, "Unicode"); u != "" {
				v, _ := strconv.Atoi(u)
				switch {
				case v == 25 && attr(k, "COBJ") != "":
					if o := rd.d.inline[in(k, "COBJ", -1)]; o != nil {
						objs = append(objs, o)
						if o.ptype == ptImage {
							if src := rd.picture(o); src != "" {
								img := model.Inline{Kind: model.Image, URL: src, Text: o.attrs[attrAlt][0]}
								if o.w > 0 {
									img.Attr.Set("width", office.Pt(o.w))
								}
								add(img, marks)
								text = true
							}
						}
					}
				case v >= 0xd800 && v < 0xdc00:
					pending = []uint16{uint16(v)}
				case v >= 0xdc00 && v < 0xe000 && len(pending) == 1:
					add(model.T(string(utf16.Decode([]uint16{pending[0], uint16(v)}))), marks)
					pending = nil
					text = true
				case v >= 32:
					add(model.T(string(rune(v))), marks)
					text = true
				}
				continue
			}
			s := softHyphens(attr(k, "CH"))
			s = strings.NewReplacer("\r", "", "\n", "", "\u2028", "").Replace(s)
			if s != "" {
				add(model.T(s), marks)
				text = true
			}
		case "tab":
			add(model.T("\t"), marks)
		case "nbspace":
			add(model.T("\u00a0"), marks)
		case "nbhyphen":
			add(model.T("\u2011"), marks)
		case "zwspace":
			add(model.T("\u200b"), marks)
		case "zwnbspace":
			add(model.T("\u2060"), marks)
		case "breakline", "breakcol", "breakframe":
			add(model.Inline{Kind: model.HardBreak}, nil)
		case "var":
			f := "page"
			if attr(k, "name") == "pgco" {
				f = "pages"
			}
			add(model.Inline{Kind: model.Field, Text: f}, marks)
			text = true
		case "MARK":
			if attr(k, "type") == "4" {
				label := rd.note(attr(k, "label"))
				add(model.Inline{Kind: model.NoteRef, Text: label}, nil)
				text = true
			}
		case "para":
			flush(k)
		case "trail":
			flush(k)
		}
	}
	if len(runs) > 0 || len(objs) > 0 {
		flush(nil)
	}
	return out
}

func sameMarks(a, b []office.Mark) bool {
	return slices.EqualFunc(a, b, func(x, y office.Mark) bool { return x.Kind == y.Kind && x.Key == y.Key })
}

// softHyphens is a CH's text as Scribus means it: one soft hyphen is a
// break point Scribus found (left out), two are one the writer typed.
func softHyphens(s string) string {
	if !strings.ContainsRune(s, '\u00ad') {
		return s
	}
	var b strings.Builder
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		if rs[i] == '\u00ad' {
			if i+1 < len(rs) && rs[i+1] == '\u00ad' {
				b.WriteRune('\u00ad')
				i++
			}
			continue
		}
		b.WriteRune(rs[i])
	}
	return b.String()
}

// marks are what a run's attributes make of it over its paragraph:
// bold and italic faces, Scribus's features, a character style, a
// colour or size of its own.
//
//nolint:gocyclo // one case a feature of a run
func (rd *reader) marks(k *office.Node) []office.Mark {
	var ms []office.Mark
	p := rd.props(k)
	cs := attr(k, "CPARENT")
	if cs != "" && cs != defaultChar {
		st := styleIn(cs)
		switch st {
		case "CodeChar":
			ms = append(ms, office.Mark{Kind: model.Span, Key: "code", Attr: model.Attr{Classes: []string{"CodeChar"}}})
		default:
			ms = append(ms, office.Mark{Kind: model.Span, Key: "c:" + st, Attr: model.Attr{Classes: []string{st}}})
		}
		// what the character style says is not said again
		c := rd.sheet.Resolve(style.Character, st)
		if isTrue(c.Bold) {
			p.Bold = nil
		}
		if isTrue(c.Italic) {
			p.Italic = nil
		}
		if isTrue(c.Underline) {
			p.Underline = nil
		}
		if isTrue(c.Strike) {
			p.Strike = nil
		}
		if c.Color != nil && p.Color != nil && *c.Color == *p.Color {
			p.Color = nil
		}
		if c.Size != nil && p.Size != nil && *c.Size == *p.Size {
			p.Size = nil
		}
	}
	if isTrue(p.Bold) {
		ms = append(ms, office.Mark{Kind: model.Strong, Key: "b"})
	}
	if isTrue(p.Italic) {
		ms = append(ms, office.Mark{Kind: model.Emph, Key: "i"})
	}
	feats := strings.Fields(attr(k, "FEATURES"))
	if slices.Contains(feats, "superscript") {
		ms = append(ms, office.Mark{Kind: model.Sup, Key: "sup"})
	}
	if slices.Contains(feats, "subscript") {
		ms = append(ms, office.Mark{Kind: model.Sub, Key: "sub"})
	}
	if isTrue(p.Strike) {
		ms = append(ms, office.Mark{Kind: model.Strike, Key: "s"})
	}
	direct := func(k, v string) {
		ms = append(ms, office.Mark{Kind: model.Span, Key: k + ":" + v, Attr: model.Attr{KV: []model.KV{{Key: k, Value: v}}}})
	}
	if cs != "Link" {
		if p.Color != nil {
			direct("color", *p.Color)
		}
		if p.Size != nil {
			direct("size", office.Pt(p.Size.Pt()))
		}
		if isTrue(p.Underline) {
			direct("underline", "true")
		}
	}
	if p.Font != nil && strings.Contains(strings.ToLower(*p.Font), "mono") && cs == "" {
		ms = append(ms, office.Mark{Kind: model.Span, Key: "code", Attr: model.Attr{Classes: []string{"CodeChar"}}})
	}
	return ms
}

// lift drops what a paragraph's runs say that its style says already
// (bold in a bold heading, the style's size and colour), and makes a
// size or colour every run of text has the paragraph's own.
//
//nolint:gocyclo // one case a mark
func (rd *reader) lift(runs []office.Run, styleName string) model.Attr {
	res := rd.sheet.Resolve(style.Paragraph, styleName)
	same := map[string]string{"size": office.Pt(sizeOf(res)), "color": strOr(res.Color, "#000000")}
	keep := func(m office.Mark) bool {
		switch {
		case m.Kind == model.Strong:
			return !isTrue(res.Bold)
		case m.Kind == model.Emph:
			return !isTrue(res.Italic)
		case m.Kind == model.Span && len(m.Attr.KV) == 1 && len(m.Attr.Classes) == 0:
			kv := m.Attr.KV[0]
			if v, ok := same[kv.Key]; ok && v == kv.Value {
				return false
			}
			return kv.Key != "underline" || !isTrue(res.Underline)
		}
		return true
	}
	for i := range runs {
		runs[i].Marks = slices.DeleteFunc(slices.Clone(runs[i].Marks), func(m office.Mark) bool { return !keep(m) })
	}
	var a model.Attr
	for _, k := range []string{"size", "color"} {
		val, all := "", true
		for _, r := range runs {
			if r.Leaf.Kind != model.Text || strings.TrimSpace(r.Leaf.Text) == "" {
				continue
			}
			v := ""
			for _, m := range r.Marks {
				if m.Kind == model.Span && len(m.Attr.KV) == 1 && m.Attr.KV[0].Key == k {
					v = m.Attr.KV[0].Value
				}
			}
			if v == "" || val != "" && v != val {
				all = false
				break
			}
			val = v
		}
		if !all || val == "" {
			continue
		}
		a.Set(k, val)
		for i := range runs {
			runs[i].Marks = slices.DeleteFunc(runs[i].Marks, func(m office.Mark) bool {
				return m.Kind == model.Span && len(m.Attr.KV) == 1 && m.Attr.KV[0].Key == k
			})
		}
	}
	return a
}

// note reads a footnote's text (once) and gives its label.
func (rd *reader) note(mark string) string {
	label := strconv.Itoa(len(rd.notes) + 1)
	var kids []*model.Block
	if t, ok := rd.d.notes[mark]; ok {
		for _, p := range noteParas(t) {
			if strings.TrimSpace(p) != "" {
				kids = append(kids, &model.Block{Kind: model.Para, Inlines: []model.Inline{model.T(p)}})
			}
		}
	}
	if len(kids) == 0 {
		kids = []*model.Block{{Kind: model.Para, Inlines: []model.Inline{model.T(" ")}}}
	}
	rd.notes = append(rd.notes, &model.Block{Kind: model.Footnote, Label: label, Children: kids})
	return label
}

// noteParas are the paragraphs' text of a note as Scribus keeps it (its
// SCRIBUSTEXT: p elements of spans).
func noteParas(saxed string) []string {
	tree, err := office.Parse([]byte(saxed))
	if err != nil || tree.Root() == nil {
		return nil
	}
	var out []string
	for _, p := range tree.Root().Children("", "p") {
		var b strings.Builder
		for _, s := range p.Children("", "span") {
			for _, k := range s.Kids {
				if k.IsText() {
					b.WriteString(k.Text)
				}
			}
		}
		out = append(out, b.String())
	}
	return out
}
