package odf

import (
	"archive/zip"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/layout"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/render"
	"github.com/LaPingvino/inquire/style"
	"github.com/LaPingvino/inquire/units"
)

// Source is where an imported ODT is kept in a bundle.
const Source = office.SourcePrefix + "odt"

// writer is the state of one export.
type writer struct {
	gradients *[]string // draw:gradient of styles.xml's, made by fill (shared with the headers' writer)
	// tocs counts the tables of contents written; tocPages are the
	// headings' pages they show (render.TOCPages), laid out once
	tocs     int
	tocPages map[string]string
	// tocLinks: links are written in IndexLink (a table of contents'
	// entries: plain, as LibreOffice's own)
	tocLinks bool
	// lifted are the frames written as a character in a paragraph of
	// their own (liftedFrame), by name
	lifted []string
	b      *bundle.Bundle
	sheet  *style.Sheet
	nums   *model.Numbers // the document's named lists and counters
	// listXMLIDs are the named lists' xml:ids, listLevels their levels
	listXMLIDs map[*model.Block]string
	listLevels map[*model.Block][10]listLevel
	// outline is the counter the chapter numbering is (nil: not
	// decided yet); seqCount the captions of each sequence so far
	outline  *string
	seqCount map[string]int
	seqNames []string
	notes    map[string]*model.Block // footnotes by label

	prefix string // automatic style names start with it
	// sections: a fresh document's (office.Sections, running.go); pnCount
	// the paragraph styles made to start a master page; running the
	// running heads' and feet's frames, by name
	sections []office.Section
	pnCount  int
	running  map[string]layout.Frame
	auto     map[string]string // automatic style by its definition
	autoXML  []string
	changes  []string // text:changed-region elements
	nextID   int
	noteN    int
	tableN   int
	picN     int
	fieldN   int
	media    map[string]string // asset → Pictures/…
	newMedia []office.Part
	used     map[string]bool // styles used, "family/name"
	quietIDs map[string]bool
	grids    int // grid tables written without a name
	existing map[string]bool
	// openLists are the lists being written, outermost first
	openLists []*openList
	// frames: in a fresh document, those anchored to a paragraph wait
	// for the next one (holdFrames, pending); when patching, the frames
	// that stand in a host paragraph are written with it (hostedNames),
	// and a frame of its own is patched over its original (frameOver)
	// keepPics are the picture frames of the paragraph written over its
	// original, by asset: a picture still there keeps its frame
	keepPics    map[string][]string
	holdFrames  bool
	pending     []string
	hostedNames map[string]bool
	// inLine are the frames, in a fresh document, a paragraph sets as
	// characters where its []{frame=Name} marks them, by name
	inLine    map[string]*model.Block
	frameOver func(b *model.Block, n *office.Node) string
	picOf     func(f *office.Node) (model.Inline, bool) // a picture frame as the import read it
	// keepRegions: a patched package keeps its headers and footers
	keepRegions bool
	// regions: a fresh document's header and footer frames, written into
	// its master pages (mastersXML); movedMargins, the page's margins
	// when a header or footer moved a page layout's
	regions      []*model.Block
	movedMargins string
	// stdNormal: the package's default paragraph style "Standard" is
	// styles.toml's Normal
	stdNormal bool
}

// xname is a style's name in the package: Normal is "Standard" where
// the package has that for it.
func (w *writer) xname(fam, name string) string {
	if w.stdNormal && fam == style.Paragraph && name == "Normal" {
		return "Standard"
	}
	return name
}

// numbers are the document's named lists and counters.
func (w *writer) numbers() *model.Numbers {
	if w.nums == nil {
		w.nums = w.b.Numbers()
	}
	return w.nums
}

func newWriter(b *bundle.Bundle) *writer {
	sheet := b.Styles
	if sheet == nil {
		sheet = style.Default()
	}
	w := &writer{gradients: new([]string), b: b, sheet: sheet, notes: map[string]*model.Block{}, auto: map[string]string{},
		nextID: 1,
		media:  map[string]string{}, used: map[string]bool{}, quietIDs: map[string]bool{}, existing: map[string]bool{}}
	for _, bl := range b.Doc.Blocks {
		if bl.Kind == model.Footnote {
			w.notes[bl.Label] = bl
		}
	}
	return w
}

// Export writes a bundle as ODT: the imported package patched when the
// bundle came from one (docs/DESIGN.md §7), else a fresh package.
func Export(b *bundle.Bundle, out io.Writer) error { return ExportWarn(b, out, nil) }

// ExportWarn is Export, warn hearing what a patch loses (a style it
// cannot change in place, written anew); nil: not said.
func ExportWarn(b *bundle.Bundle, out io.Writer, warn func(loss string)) error {
	if src, ok := b.Files[Source]; ok {
		if idxData, ok := b.Files[office.IndexFile]; ok {
			if idx, err := office.ReadIndex(idxData); err == nil && idx.Format == "odt" {
				return patch(office.PageBreaksOut(render.FitWritingLines(b)), src, idx, out, warn) // (a {.PageBreak} added: a real break)
			}
		}
	}
	return fresh(office.View(render.FitWritingLines(b)), out)
}

// WriteLosses are what Export loses of b, to be said (convert's
// warnings): its frame chain's limits.
func WriteLosses(b *bundle.Bundle) []string {
	patched := false
	if _, ok := b.Files[Source]; ok {
		if idxData, ok := b.Files[office.IndexFile]; ok {
			idx, err := office.ReadIndex(idxData)
			patched = err == nil && idx.Format == "odt"
		}
	}
	regions := false
	if b.Layout != nil {
		for _, f := range b.Layout.AnchoredFrames {
			regions = regions || f.Region != ""
		}
	}
	return slices.Concat(office.ChainLosses(b, patched, false), office.MarginLosses(b, patched), office.RunningLosses(b, regions, patched),
		office.TurnLosses(b), render.WritingLineLosses(b),
		office.ClipLosses(b.Layout, "an ODF frame cuts its text at its edges (kept as a custom property, read back)"),
		office.ColorLosses(b, "ODT"), office.BoxLosses(b.Styles, "ODT"), office.CalloutLosses(b, "ODT"))
}

func (w *writer) useStyle(fam, name string) {
	if name != "" {
		w.used[fam+"/"+name] = true
	}
}

// autoStyle is the name of an automatic style with this definition
// (family and inner XML), made once.
func (w *writer) autoStyle(family, attrs, inner string) string {
	k := family + "|" + attrs + "|" + inner
	if n, ok := w.auto[k]; ok {
		return n
	}
	letter := map[string]string{"text": "T", "paragraph": "P", "table-cell": "TC", "list": "L", "graphic": "fr",
		"table": "Ta", "table-column": "co"}[family]
	n := fmt.Sprintf("%s%s%d", w.prefix, letter, len(w.autoXML)+1)
	w.auto[k] = n
	if family == "list" {
		w.autoXML = append(w.autoXML, `<text:list-style style:name="`+n+`">`+inner+`</text:list-style>`)
	} else {
		w.autoXML = append(w.autoXML, `<style:style style:name="`+n+`" style:family="`+family+`"`+attrs+`>`+inner+`</style:style>`)
	}
	return n
}

// markedFrames are the frames a paragraph marks with []{frame=Name}, by
// name: written there, as characters.
func markedFrames(bs []*model.Block) map[string]*model.Block {
	names := map[string]bool{}
	model.WalkInlines(bs, func(in *model.Inline) {
		if in.Kind == model.Span && len(in.Children) == 0 && in.Attr.Get("frame") != "" {
			names[in.Attr.Get("frame")] = true
		}
	})
	out := map[string]*model.Block{}
	model.Walk(bs, func(b, _ *model.Block) bool {
		if n := layout.FrameOf(b); n != "" && names[n] {
			out[n] = b
		}
		return true
	})
	return out
}

// body is the fresh document's body. Frames anchored to a page come
// first, before its first paragraph, where office:text holds them
// (LibreOffice drops one that stands after the paragraphs), in the order
// they stack (z; the document's order among equals: stackRanks).
func (w *writer) body() string {
	var s strings.Builder
	type pageFrame struct {
		z int
		x string
	}
	var pages []pageFrame
	starts := map[int]int{} // where each section after the first starts in the flow
	for i, top := range w.b.Doc.Blocks {
		if top.Kind == model.Footnote {
			continue
		}
		if _, ok := office.SectionAt(w.sections, i); ok {
			s.WriteString(w.flushPending())
			starts[i] = s.Len()
		}
		for _, u := range unitsOf(top) {
			if f := w.frameOf(u.b); isFrame(u.b) && f.Anchor == layout.AnchorPage {
				pages = append(pages, pageFrame{f.Z, w.unitXML(u, nil)})
				continue
			}
			if s.Len() == 0 && len(w.pending) == 0 && isFrame(u.b) && w.liftable(u.b) {
				s.WriteString(w.liftedFrame(u.b))
				continue
			}
			if !isFrame(u.b) && u.b.Kind != model.Para && u.b.Kind != model.Heading {
				s.WriteString(w.flushPending())
			}
			s.WriteString(w.unitXML(u, nil))
		}
	}
	s.WriteString(w.flushPending())
	slices.SortStableFunc(pages, func(a, b pageFrame) int { return a.z - b.z })
	var p strings.Builder
	for _, f := range pages {
		p.WriteString(f.x)
	}
	flow := s.String()
	for k := len(w.sections) - 1; k > 0; k-- { // (from the end: the earlier starts stay where they are)
		sec := w.sections[k]
		if at, ok := starts[sec.Block]; ok {
			flow = restyleFirst(flow, at, func(name string) string { return w.pageNumbered(name, sec.Restart, w.sectionMaster(k)) })
		}
	}
	flow = w.numberedFrom(flow)
	if chain := w.chainXML(flow); chain != "" {
		return p.String() + chain
	}
	return p.String() + flow
}

// numberedFrom gives the flow's first paragraph (not one in a frame)
// the page number the first page counts as ([page] first-number): ODF
// says it as style:page-number on the paragraph that starts the page
// style (Standard, named on it), LibreOffice's "change page number". A
// document of sections (office.Sections) starts its first one so.
func (w *writer) numberedFrom(flow string) string {
	lay := w.b.Layout
	if len(w.sections) > 0 {
		s := w.sections[0]
		if master := w.sectionMaster(0); master != "Standard" || s.Restart != nil {
			return restyleFirst(flow, 0, func(name string) string { return w.pageNumbered(name, s.Restart, master) })
		}
		return flow
	}
	if lay == nil || lay.Page.FirstNumber == nil {
		return flow
	}
	return restyleFirst(flow, 0, func(name string) string { return w.pageNumbered(name, lay.Page.FirstNumber, "Standard") })
}

// restyleFirst gives the first paragraph of the flow from byte from on
// (not one in a frame) the style restyle makes of its own.
func restyleFirst(flow string, from int, restyle func(name string) string) string {
	depth := 0
	for i := from; i < len(flow); i++ {
		if flow[i] != '<' {
			continue
		}
		rest := flow[i:]
		switch {
		case strings.HasPrefix(rest, "<draw:frame"):
			depth++
		case strings.HasPrefix(rest, "</draw:frame>"):
			depth--
		case depth == 0 && (strings.HasPrefix(rest, "<text:p ") || strings.HasPrefix(rest, "<text:h ")):
			end := strings.IndexByte(rest, '>')
			tag := rest[:end]
			const attr = `text:style-name="`
			at := strings.Index(tag, attr)
			if at < 0 {
				return flow
			}
			name := tag[at+len(attr):]
			name = name[:strings.IndexByte(name, '"')]
			tag = tag[:at+len(attr)] + restyle(name) + tag[at+len(attr)+len(name):]
			return flow[:i] + tag + rest[end:]
		}
	}
	return flow
}

// pageNumbered is a paragraph style like name (an automatic style
// copied, a named one its parent) that starts a master page (Standard),
// counting from n (nil: going on).
func (w *writer) pageNumbered(name string, n *int, master string) string {
	props := ""
	if n != nil {
		props = fmt.Sprintf(` style:page-number="%d"`, *n)
	}
	w.pnCount++
	for _, x := range w.autoXML {
		if !strings.HasPrefix(x, `<style:style style:name="`+name+`" style:family="paragraph"`) {
			continue
		}
		nn := fmt.Sprintf("%sPN%d", w.prefix, w.pnCount)
		x = strings.Replace(x, `style:name="`+name+`"`, `style:name="`+nn+`" style:master-page-name="`+office.Attr(master)+`"`, 1)
		if i := strings.Index(x, "<style:paragraph-properties"); i >= 0 {
			i += len("<style:paragraph-properties")
			x = x[:i] + props + x[i:]
		} else {
			i := strings.IndexByte(x, '>') + 1
			x = x[:i] + "<style:paragraph-properties" + props + "/>" + x[i:]
		}
		w.autoXML = append(w.autoXML, x)
		return nn
	}
	return w.autoStyle("paragraph", ` style:parent-style-name="`+name+`" style:master-page-name="`+office.Attr(master)+`"`,
		"<style:paragraph-properties"+props+"/>")
}

func fresh(b *bundle.Bundle, out io.Writer) error {
	b, colorProps := office.ColorsOut(b)
	w := newWriter(b)
	w.holdFrames = true
	w.inLine = markedFrames(b.Doc.Blocks)
	w.regions = []*model.Block{}
	w.sections = office.Sections(w.b, w.sheet)
	body := w.body()
	layouts, masters, regionAutos, regionMedia, regionProps := w.mastersXML()
	stacked := stackRanks(&masters, &body)
	var c strings.Builder
	c.WriteString(xmlHeader + `<office:document-content ` + rootNS + `><office:automatic-styles>`)
	c.WriteString(strings.Join(w.autoXML, ""))
	c.WriteString(`</office:automatic-styles><office:body><office:text>` + w.sequenceDecls())
	if len(w.changes) > 0 {
		c.WriteString("<text:tracked-changes>" + strings.Join(w.changes, "") + "</text:tracked-changes>")
	}
	c.WriteString(body + `</office:text></office:body></office:document-content>`)
	parts := []office.Part{
		{Name: "content.xml", Data: []byte(c.String())},
		{Name: "styles.xml", Data: stylesXML(w.sheet, layouts+regionAutos, w.b.Meta.Lang, masters,
			w.outlineXML()+strings.Join(*w.gradients, ""))},
		{Name: "meta.xml", Data: metaXML(b.Meta,
			slices.Concat(office.Props(b), regionProps, office.LeadingMarks(w.sheet), office.BoxMarks(w.sheet, true),
				office.LiftedProps(w.lifted), stacked, office.RunningOut(b, w.sheet), clipProps(b.Layout), colorProps))},
	}
	parts = append(parts, w.newMedia...)
	parts = append(parts, regionMedia...)
	var names []string
	for _, p := range parts {
		names = append(names, p.Name)
	}
	parts = append(parts, office.Part{Name: "META-INF/manifest.xml", Data: manifestXML(names)})
	z := zip.NewWriter(out)
	if err := office.AddPart(z, "mimetype", []byte(mimeODT), true); err != nil {
		return err
	}
	for _, p := range parts {
		if err := office.AddPart(z, p.Name, p.Data, false); err != nil {
			return err
		}
	}
	return z.Close()
}

// pageLayout is a page layout: the page's size and margins (office.Page:
// layout.toml's [page], styles.toml's, the document's paper), its
// columns and the master's background, and the header and footer the
// master page that uses it has (regions), placed as their frames are.
func (w *writer) pageLayout(name string, g regions) string { return w.pageLayoutAs(name, g, "", "") }

// pageLayoutAs is a page layout for pages of a side ("right", "left";
// "": every page, or mirrored), its numbers in a form (office's:
// "lower-roman"…; "": decimal).
func (w *writer) pageLayoutAs(name string, g regions, side, numFormat string) string {
	pw, ph, m := office.Page(w.b, w.sheet)
	l := func(f float64) string { x := units.Length(f); return ptLen(&x) }
	bgAttrs, inner := w.pageBackground()
	if lay := w.b.Layout; lay != nil && lay.Page.Columns > 1 {
		gap := lay.Page.ColumnGap
		inner += fmt.Sprintf(`<style:columns fo:column-count="%d" fo:column-gap="%s"/>`, lay.Page.Columns, ptLen(&gap))
	}
	var hf strings.Builder
	for _, region := range []string{layout.RegionHeader, layout.RegionFooter} {
		if b := g.of(region); b != nil {
			hf.WriteString(w.regionStyle(region, w.frameOf(b), &m, pw, ph))
		}
	}
	if _, _, was := office.Page(w.b, w.sheet); was != m {
		w.movedMargins = office.Margins(was[0], was[1], was[2], was[3])
	}
	end := "/>"
	if inner != "" {
		end = ">" + inner + "</style:page-layout-properties>"
	}
	usage := ""
	if lay := w.b.Layout; lay != nil {
		if lay.Page.MirrorMargins { // margin-left the inside, margin-right the outside
			usage = ` style:page-usage="mirrored"`
		}
		if side != "" {
			usage = ` style:page-usage="` + side + `"`
		}
		if f := odfNumFormats[numFormat]; f != "" {
			bgAttrs += ` style:num-format="` + f + `"`
		}
		if g := lay.Page.Gutter; g > 0 { // LibreOffice's margin-left holds the gutter, which it names beside
			bgAttrs += ` loext:margin-gutter="` + ptLen(&g) + `"`
			m[3] += g.Pt()
		}
	}
	return fmt.Sprintf(`<style:page-layout style:name="%s"%s><style:page-layout-properties fo:page-width="%s" fo:page-height="%s" `+
		`fo:margin-top="%s" fo:margin-right="%s" fo:margin-bottom="%s" fo:margin-left="%s"%s%s%s</style:page-layout>`,
		name, usage, l(pw), l(ph), l(m[0]), l(m[1]), l(m[2]), l(m[3]), bgAttrs, end, hf.String())
}

// regionStyle is a header's or footer's style (style:header-style,
// style:footer-style) placing it as its frame is: its height, its sides
// from the page's margins, the room between it and the text; the page's
// margin to its top (foot) moved to the frame's (m), so the text keeps
// to the page's margin or the frame's, whichever leaves it less room.
// LibreOffice counts that room in the region's height (its box is the
// height less the room): the height written is the frame's and the
// room's together, a least one (fo:min-height), so a frame whose text
// runs taller in an office's lines grows rather than losing its text.
func (w *writer) regionStyle(region string, f layout.Frame, m *units.Box, pw, ph float64) string {
	l := func(f float64) string { x := units.Length(f); return ptLen(&x) }
	var gap [4]float64
	if box, err := units.ParseBox(f.Margin); err == nil && f.Margin != nil {
		gap = box
	}
	h := max(f.H.Pt(), 0)
	var a strings.Builder
	if f.W > 0 && f.HPos == "" { // its sides from the margins'
		a.WriteString(` fo:margin-left="` + l(f.X.Pt()-m[3]) + `" fo:margin-right="` + l(pw-m[1]-f.X.Pt()-f.W.Pt()) + `"`)
	}
	placed := f.VPos == "" && f.Y > 0
	var room float64
	switch {
	case region == layout.RegionHeader && placed:
		top := f.Y.Pt()
		body := max(m[0], top+h+gap[2])
		m[0] = top
		room = body - top - h
		a.WriteString(` fo:margin-bottom="` + l(room) + `"`)
	case region == layout.RegionHeader:
		room = gap[2]
		a.WriteString(` fo:margin-bottom="` + l(room) + `"`)
	case placed:
		body := min(ph-m[2], f.Y.Pt()-gap[0])
		m[2] = ph - f.Y.Pt() - h
		room = f.Y.Pt() - body
		a.WriteString(` fo:margin-top="` + l(room) + `"`)
	default:
		room = gap[0]
		a.WriteString(` fo:margin-top="` + l(room) + `"`)
	}
	a.WriteString(` fo:min-height="` + l(h+room) + `"`)
	if f.Radius <= 0 { // (a rounded one's look is its shape's)
		if f.Background != "" {
			a.WriteString(w.fill(f.Background))
		}
		if f.Border != "" {
			a.WriteString(` fo:border="` + office.Attr(borderSpec(f.Border)) + `"`)
		}
		if !f.Padding.Zero() {
			a.WriteString(paddingOut(f.Padding))
		}
	}
	return `<style:` + region + `-style><style:header-footer-properties` + a.String() + `/></style:` + region + `-style>`
}

// unit is what one body element holds: a paragraph, heading, code
// block, break, table, list or raw block; a quote is one unit a
// paragraph.
type unit struct {
	b     *model.Block
	top   *model.Block
	quote bool
	id    string
	code  *string // a code block's line: ODT has a paragraph a line
	keep  string  // the keep of the div it is in (office.DivKeep)
	// qstyle is the style of the quote the unit is in, when it has one
	qstyle string
}

func unitsOf(top *model.Block) []unit {
	var out []unit
	var walk func(b *model.Block, quote bool)
	qstyle := "" // a quote's own style (its class), for its paragraphs
	walk = func(b *model.Block, quote bool) {
		switch {
		case isFrame(b), isGrid(b), model.IsTOC(b):
			out = append(out, unit{b: b, top: top, quote: quote, id: b.Attr.ID})
			return
		}
		switch b.Kind {
		case model.Quote, model.Div:
			saved := qstyle
			if b.Kind == model.Quote && b.Attr.Style() != "" {
				qstyle = b.Attr.Style()
			}
			start := len(out)
			for _, c := range b.Children {
				walk(c, quote || b.Kind == model.Quote)
			}
			if k := office.DivKeep(b); k != "" && len(out) > start {
				for i := start; i < len(out)-1; i++ {
					out[i].keep = office.KeepInDiv
				}
				out[len(out)-1].keep = k
			}
			qstyle = saved
		case model.Footnote, model.Pause:
		case model.Code:
			if strings.HasPrefix(b.Lang, "=") { // raw content: one unit, written or left out whole
				out = append(out, unit{b: b, top: top, quote: quote, id: b.Attr.ID})
				return
			}
			for i, l := range codeLines(b.Text) {
				u := unit{b: b, top: top, quote: quote, code: &l}
				if i == 0 {
					u.id = b.Attr.ID
				}
				out = append(out, u)
			}
		case model.Heading: // (its id a bookmark: a table of contents links to it)
			out = append(out, unit{b: b, top: top, quote: quote, qstyle: qstyle, id: b.ID()})
		default:
			out = append(out, unit{b: b, top: top, quote: quote, qstyle: qstyle, id: b.Attr.ID})
		}
	}
	walk(top, false)
	if len(out) > 0 && (out[0].id == "" || out[0].b == top) {
		out[0].id = top.ID()
	}
	return out
}

// key is the hash a unit's text is known by: its canonical text, its
// footnotes' (they stand inside the paragraph in ODF) and the values its
// fields show.
func key(u unit, b *bundle.Bundle, notes map[string]*model.Block) string {
	text := djot.WriteBlock(u.b)
	if u.code != nil {
		text = u.b.Attr.Style() + "\n" + *u.code
	}
	if u.b.Kind == model.Raw {
		text = u.b.Attr.ID
	}
	var extra []string
	model.WalkInlines([]*model.Block{u.b}, func(in *model.Inline) {
		switch in.Kind {
		case model.Field:
			v, _ := b.Field(in.Text)
			extra = append(extra, in.Text+"="+v)
		case model.NoteRef:
			if n := notes[in.Text]; n != nil {
				extra = append(extra, djot.WriteBlock(n))
			}
		}
	})
	return office.Key(fmt.Sprintf("%s|%v", u.b.Kind, u.quote), text, strings.Join(extra, "\x01"))
}

// codeLines are a code block's lines.
func codeLines(text string) []string {
	return strings.Split(strings.TrimSuffix(text, "\n"), "\n")
}
