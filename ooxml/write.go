package ooxml

import (
	"archive/zip"
	"fmt"
	"io"
	"slices"
	"sort"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/internal/metaview"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/layout"
	"github.com/LaPingvino/inquire/metafile"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/render"
	"github.com/LaPingvino/inquire/style"
)

// Source is where an imported DOCX is kept in a bundle.
const Source = office.SourcePrefix + "docx"

// writer is the state of one export.
type writer struct {
	// tocPages are the headings' pages tables of contents show
	// (render.TOCPages), laid out once
	tocPages map[string]string
	// plainLinks: links are written without the Hyperlink style (a table
	// of contents' entries, as Word writes them)
	plainLinks bool
	// lifted are the frames written as a character in a paragraph of
	// their own (liftedFrame), by name
	lifted  []string
	liftedZ []office.Prop // their z (an inline drawing has none)
	b       *bundle.Bundle
	sheet   *style.Sheet
	docRels, noteRels,
	cur *rels // the relationships of the part being written
	num     *numbering
	listNum map[*model.Block]int
	nums    *model.Numbers // the document's named lists and counters
	// counterNum is each counter's numId (its headings' numbering)
	counterNum map[string]int
	seqCount   map[string]int // captions of each counter written so far

	notes    map[string]*model.Block // footnotes by label
	noteIDs  map[string]int          // label → w:id written
	noteXML  map[string]string       // label → the w:footnote written
	noteList []string                // labels in the order written
	nextNote int

	comments    []string // w:comment elements written
	pairIDs     map[int]int
	nextID      int // bookmarks, changes and comments
	docPr       int
	fieldN      int
	media       map[string]string // asset → part name
	mediaParts  []office.Part
	usedStyles  map[string]bool // "family/name"
	reuseNote   func(label string, bl *model.Block) (int, bool)
	reuseComent func(in *model.Inline) (int, bool)
	tmplRun     string // the template run's look (rPr children) for regenerated text
	lang        string // the language of the paragraph being written (lang=), w:lang on its runs
	// quietIDs are ids an import made up (p12): no bookmark is written
	quietIDs map[string]bool
	// existing are the parts a patched package has
	existing map[string]bool
	// frames (frames.go): in a fresh document those waiting for the next
	// paragraph; when patching, those a host paragraph writes and how a
	// frame is written over its original
	holdFrames  bool
	pending     []string
	hostedNames map[string]bool
	// regions: a fresh document's header and footer frames, written as
	// its header and footer parts (nil: patching, the package keeps its own)
	regions []*model.Block
	// sections (running.go): a fresh document's (office.Sections; nil
	// none but the body's own); sectStart: the next paragraph starts one
	sections  []office.Section
	sectStart bool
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
	w := &writer{b: b, sheet: sheet, docRels: newRels("rId"), noteRels: newRels("rId"), num: &numbering{next: 1},
		listNum: map[*model.Block]int{}, notes: map[string]*model.Block{}, noteIDs: map[string]int{},
		noteXML: map[string]string{}, nextNote: 1, pairIDs: map[int]int{}, media: map[string]string{},
		usedStyles: map[string]bool{}, nextID: 1, docPr: 1}
	w.cur = w.docRels
	for _, bl := range b.Doc.Blocks {
		if bl.Kind == model.Footnote {
			w.notes[bl.Label] = bl
		}
	}
	return w
}

// Export writes a bundle as DOCX: the imported package patched when the
// bundle came from one (docs/DESIGN.md §7), else a fresh package.
func Export(b *bundle.Bundle, out io.Writer) error { return ExportWarn(b, out, nil) }

// ExportWarn is Export, warn hearing what a patch loses (a style it
// cannot change in place, written anew); nil: not said.
func ExportWarn(b *bundle.Bundle, out io.Writer, warn func(loss string)) error {
	if src, ok := b.Files[Source]; ok {
		if idxData, ok := b.Files[office.IndexFile]; ok {
			if idx, err := office.ReadIndex(idxData); err == nil && idx.Format == "docx" {
				return patch(office.PageBreaksOut(render.FitWritingLines(b)), src, idx, out, warn) // (a {.PageBreak} added: a real break)
			}
		}
	}
	return fresh(metaview.View(office.View(render.FitWritingLines(b)), isSVM), out) // Word shows WMF and EMF, not SVM: its PNG drawing
}

// WriteLosses are what Export loses of b, to be said (convert's
// warnings): its frame chain's limits.
func WriteLosses(b *bundle.Bundle) []string {
	out := slices.Concat(office.ChainLosses(b, patchable(b), true), office.MarginLosses(b, patchable(b)),
		office.RunningLosses(b, hasRegions(b), patchable(b)), office.TurnLosses(b), render.WritingLineLosses(b),
		office.ClipLosses(b.Layout, `written as DrawingML's vertOverflow="overflow"; LibreOffice cuts it at the frame's edges all the same`),
		office.ColorLosses(b, "DOCX"), pageGradientLosses(b), office.BoxLosses(b.Styles, "DOCX"),
		office.CalloutLosses(b, "DOCX"))
	if office.HasMainFlow(b.Layout) && len(office.Sections(b, b.Styles)) > 1 {
		out = append(out, "the text runs in a frame chain: its sections (parts, recto and verso starts, openings) are not written")
	}
	for _, fam := range []string{style.Paragraph, style.Character} {
		for _, n := range b.Styles.Names(fam) {
			p := b.Styles.Get(fam, n)
			if p == nil || p.Weight == nil || *p.Weight == 400 || *p.Weight == 700 {
				continue
			}
			if r := b.Styles.Resolve(fam, n); r.Font == nil {
				out = append(out, fmt.Sprintf("style %s's weight %d: Word has bold only, and the style names no font "+
					"whose face at that weight could stand for it; written as %s", n, *p.Weight, boldOrNot(*p.Weight)))
			}
		}
	}
	out = append(out, widowsLosses(b)...)
	seen := map[style.Weight]bool{}
	model.WalkInlines(b.Doc.Blocks, func(in *model.Inline) { // a span's weight with no font of its own
		w, err := style.ParseWeight(in.Attr.Get("weight"))
		if in.Kind != model.Span || err != nil || w == 400 || w == 700 || in.Attr.Get("font") != "" || seen[w] {
			return
		}
		seen[w] = true
		out = append(out, fmt.Sprintf("a span's weight %d: Word has bold only, and the span names no font whose face "+
			"at that weight could stand for it; written as %s", w, boldOrNot(w)))
	})
	return out
}

// widowsLosses are the widows and orphans Word's single switch cannot
// say (2 lines each, or none): a paragraph's own, and a style's in a
// patched file (a fresh one keeps them as inquire:widows properties).
func widowsLosses(b *bundle.Bundle) []string {
	var out []string
	onOff := func(p *style.Props) string {
		if style.WidowControl(p) {
			return "on (2 lines)"
		}
		return "off"
	}
	if patchable(b) {
		for _, n := range b.Styles.Names(style.Paragraph) {
			if p := b.Styles.Get(style.Paragraph, n); p != nil && style.WidowsMark(p) != "" {
				out = append(out, fmt.Sprintf("style %s's widows and orphans (%s): Word's widow control is 2 lines or "+
					"none; written as %s", n, style.WidowsMark(p), onOff(p)))
			}
		}
	}
	said := false
	model.Walk(b.Doc.Blocks, func(x, _ *model.Block) bool {
		if d, ok := style.Direct(x.Attr, false); ok && !said && style.WidowsMark(&d) != "" {
			said = true
			out = append(out, fmt.Sprintf("a paragraph's own widows and orphans (%s): Word's widow control is 2 lines or "+
				"none; written as %s", style.WidowsMark(&d), onOff(&d)))
		}
		return true
	})
	return out
}

// boldOrNot is how a weight Word cannot name is written: bold from 600.
func boldOrNot(w style.Weight) string {
	if w >= 600 {
		return "bold"
	}
	return "regular"
}

// patchable reports whether Export patches b's own DOCX.
func patchable(b *bundle.Bundle) bool {
	if _, ok := b.Files[Source]; ok {
		if idxData, ok := b.Files[office.IndexFile]; ok {
			idx, err := office.ReadIndex(idxData)
			return err == nil && idx.Format == "docx"
		}
	}
	return false
}

func isSVM(k metafile.Kind) bool { return k == metafile.SVM }

// body is the document's blocks as body elements.
//
// When the layout's masters have flow frames, the text goes in a chain
// of text boxes (chainBody), the frames anchored to a page beside the
// page's boxes.
func (w *writer) body() string {
	boxes, pages := w.chainBoxes()
	pageFrames := map[int][]string{}
	var s strings.Builder
	k := 0 // the section the text is in
	for i, top := range w.b.Doc.Blocks {
		if top.Kind == model.Footnote {
			continue
		}
		if _, ok := office.SectionAt(w.sections, i); ok && boxes == nil {
			s.WriteString(w.flushPending())
			s.WriteString(w.sectionBreak(k))
			k++
			w.sectStart = true
		}
		for _, u := range unitsOf(top) {
			if boxes != nil && isFrame(u.b) {
				if f := w.frameOf(u.b); f.Anchor == layout.AnchorPage && f.Region == "" {
					waiting := w.pending
					w.pending = nil
					w.unitXML(u, nil)
					page := min(max(f.Page, 1), pages)
					pageFrames[page] = append(pageFrames[page], w.pending...)
					w.pending = waiting
					continue
				}
			}
			if boxes == nil && s.Len() == 0 && isFrame(u.b) && office.Liftable(w.b, w.sheet, w.frameOf(u.b)) {
				if x := w.liftedFrame(u.b); x != "" {
					s.WriteString(x)
					continue
				}
			}
			if !isFrame(u.b) && u.b.Kind != model.Para && u.b.Kind != model.Heading {
				s.WriteString(w.flushPending())
			}
			s.WriteString(w.unitXML(u, nil))
		}
		w.sectStart = false // (a section starting with a table: no later paragraph's)
	}
	s.WriteString(w.flushPending())
	if boxes != nil {
		return w.chainBody(boxes, pages, s.String(), pageFrames)
	}
	return s.String()
}

func fresh(b *bundle.Bundle, out io.Writer) error {
	b, colorProps := office.ColorsOut(b)
	w := newWriter(b)
	w.holdFrames = true
	w.regions = []*model.Block{}
	w.sections = office.Sections(w.b, w.sheet)
	body := w.body()
	pw, ph, _ := office.Page(w.b, w.sheet)
	var hdrRef string
	var titlePg, sided bool
	var hdrParts []office.Part
	if w.b.Layout != nil && w.b.Layout.Page.Running() { // (the region frames give way: office.RunningLosses)
		n := 0
		hdrRef, sided, hdrParts = w.runningParts(pw, ph, &n)
		hdrRef = sortRefs(hdrRef)
	} else {
		hdrRef, titlePg, hdrParts = w.regionParts(pw, ph)
	}
	last := max(len(w.sections)-1, 0)
	// every section names the parts (inherited, said Word; LibreOffice reads a section's own)
	body = strings.ReplaceAll(body, sectRefs, hdrRef)
	bg := w.masterBackground()
	doc := xmlHeader + `<w:document ` + docNS + `>` + bg + `<w:body>` + body + w.sectPr(hdrRef, titlePg, last) + `</w:body></w:document>`
	parts := []office.Part{{Name: "word/document.xml", Data: []byte(doc)}}
	parts = append(parts, hdrParts...)
	w.docRels.id(relStyles, "styles.xml", false)
	ink := needsInk(w.b.Layout)
	hyph := hyphenates(w.b)
	parts = append(parts, office.Part{Name: "word/styles.xml", Data: stylesXML(weighted(w.sheet), w.b.Meta.Lang, ink, hyph)})
	w.docRels.id(relSettings, "settings.xml", false)
	mirror := w.b.Layout != nil && w.b.Layout.Page.MirrorMargins
	parts = append(parts, office.Part{Name: "word/settings.xml", Data: settingsXML(w.b.Meta.Lang, bg != "", mirror, sided, hyph)})
	if len(w.num.nums) > 0 {
		w.docRels.id(relNumbering, "numbering.xml", false)
		parts = append(parts, office.Part{Name: "word/numbering.xml", Data: w.num.xml()})
	}
	if len(w.noteList) > 0 {
		w.docRels.id(relNotes, "footnotes.xml", false)
		parts = append(parts, office.Part{Name: "word/footnotes.xml", Data: w.footnotesXML()})
		if len(w.noteRels.added) > 0 {
			parts = append(parts, office.Part{Name: "word/_rels/footnotes.xml.rels", Data: w.noteRels.xml()})
		}
	}
	if len(w.comments) > 0 {
		w.docRels.id(relComments, "comments.xml", false)
		parts = append(parts, office.Part{Name: "word/comments.xml", Data: commentsXML(w.comments)})
	}
	if src := sourcesPart(b); src != nil { // the bibliography, as Word keeps its sources
		w.docRels.id(relCustomXML, "../customXml/item1.xml", false)
		parts = append(parts, src...)
	}
	parts = append(parts, office.Part{Name: "word/_rels/document.xml.rels", Data: w.docRels.xml()})
	parts = append(parts, w.mediaParts...)
	pkgRels := newRels("rId")
	pkgRels.id(relDoc, "word/document.xml", false)
	pkgRels.id(relCore, "docProps/core.xml", false)
	pkgRels.id(relApp, "docProps/app.xml", false)
	props := slices.Concat(office.Props(b), office.LeadingMarks(w.sheet), office.WidowsMarks(w.sheet),
		office.BoxMarks(w.sheet, false), office.TableKeepMarks(w.sheet),
		office.RunningOut(b, w.sheet), colorProps)
	if ink {
		props = append(props, office.Prop{Name: inkProp, Value: inkColor})
	}
	if len(props)+len(w.lifted) > 0 {
		props = append(props, office.LiftedProps(w.lifted)...)
		props = append(props, w.liftedZ...)
		pkgRels.id(relCustom, "docProps/custom.xml", false)
		parts = append(parts, office.Part{Name: "docProps/custom.xml", Data: customXML(props)})
	}
	parts = append(parts, office.Part{Name: "_rels/.rels", Data: pkgRels.xml()},
		office.Part{Name: "docProps/core.xml", Data: coreXML(b.Meta)},
		office.Part{Name: "docProps/app.xml", Data: []byte(appXML())})
	var names []string
	for _, p := range parts {
		names = append(names, p.Name)
	}
	z := zip.NewWriter(out)
	if err := office.AddPart(z, "[Content_Types].xml", contentTypes(names), false); err != nil {
		return err
	}
	for _, p := range parts {
		if err := office.AddPart(z, p.Name, p.Data, false); err != nil {
			return err
		}
	}
	return z.Close()
}

// sectPr is the page: its size and margins (office.Page: layout.toml's
// [page], styles.toml's, the document's paper), its header.
func (w *writer) sectPr(hdrRef string, titlePg bool, k int) string {
	pw, ph, m := office.Page(w.b, w.sheet)
	tw := func(pt float64) int { return int(pt*20 + 0.5) }
	typ, num, title := w.sectExtra(k)
	titlePg = titlePg || title
	rest := "" // in the schema's order: pgNumType, cols, titlePg
	switch lay := w.b.Layout; {
	case num != "":
		rest += num
	case len(w.sections) == 0 && lay != nil && lay.Page.FirstNumber != nil:
		rest += fmt.Sprintf(`<w:pgNumType w:start="%d"/>`, *lay.Page.FirstNumber)
	}
	if lay := w.b.Layout; lay != nil && lay.Page.Columns > 1 {
		rest += fmt.Sprintf(`<w:cols w:num="%d" w:space="%d"/>`, lay.Page.Columns, tw(lay.Page.ColumnGap.Pt()))
	}
	if titlePg {
		rest += "<w:titlePg/>"
	}
	gutter := 0
	if lay := w.b.Layout; lay != nil {
		gutter = tw(lay.Page.Gutter.Pt())
	}
	hdr, ftr := w.regionDistances(ph)
	return fmt.Sprintf(`<w:sectPr>`+hdrRef+typ+`<w:pgSz w:w="%d" w:h="%d"/><w:pgMar w:top="%d" w:right="%d" w:bottom="%d" w:left="%d" `+
		`w:header="%d" w:footer="%d" w:gutter="%d"/>%s</w:sectPr>`, tw(pw), tw(ph), tw(m[0]), tw(m[1]), tw(m[2]), tw(m[3]),
		tw(hdr), tw(ftr), gutter, rest)
}

// regionDistances are the header's distance from the page's top and the
// footer's from its foot (points): where the header's and footer's own
// frames stand (their y; the room under the footer's), as the reader
// takes them back; Word's 35.4pt where none says.
func (w *writer) regionDistances(ph float64) (hdr, ftr float64) {
	hdr, ftr = 35.4, 35.4
	for _, b := range w.regions {
		f := w.frameOf(b)
		if f.Anchor != layout.AnchorPage || f.VPos != "" || regionLook(f) {
			continue
		}
		switch {
		case f.Region == layout.RegionHeader && f.Y > 0:
			hdr = f.Y.Pt()
		case f.Region == layout.RegionFooter && f.H > 0 && ph-f.Y.Pt()-f.H.Pt() > 0:
			ftr = ph - f.Y.Pt() - f.H.Pt()
		}
	}
	return hdr, ftr
}

// footnotesXML is the footnotes part: the separators and the notes.
func (w *writer) footnotesXML() []byte {
	var b strings.Builder
	b.WriteString(xmlHeader + `<w:footnotes ` + docNS + `>`)
	b.WriteString(`<w:footnote w:type="separator" w:id="-1"><w:p><w:r><w:separator/></w:r></w:p></w:footnote>`)
	b.WriteString(`<w:footnote w:type="continuationSeparator" w:id="0"><w:p><w:r><w:continuationSeparator/></w:r></w:p></w:footnote>`)
	for _, l := range w.noteList {
		b.WriteString(w.noteXML[l])
	}
	b.WriteString("</w:footnotes>")
	return []byte(b.String())
}

func commentsXML(cs []string) []byte {
	return []byte(xmlHeader + `<w:comments ` + docNS + `>` + strings.Join(cs, "") + `</w:comments>`)
}

// footnote is a note's w:footnote element.
func (w *writer) footnote(id int, bl *model.Block) string {
	saved := w.cur
	w.cur = w.noteRels
	defer func() { w.cur = saved }()
	var b strings.Builder
	fmt.Fprintf(&b, `<w:footnote w:id="%d">`, id)
	first := true
	var kids []*model.Block
	if bl != nil {
		kids = bl.Children
	}
	if len(kids) == 0 {
		kids = []*model.Block{{Kind: model.Para}}
	}
	for _, c := range kids {
		for _, u := range unitsOf(c) {
			if first && u.b.Kind == model.Para {
				b.WriteString(w.para(u, `<w:pStyle w:val="FootnoteText"/>`,
					`<w:r><w:rPr><w:rStyle w:val="FootnoteReference"/></w:rPr><w:footnoteRef/></w:r>`+
						`<w:r><w:t xml:space="preserve"> </w:t></w:r>`))
				first = false
				continue
			}
			b.WriteString(w.unitXML(u, nil))
		}
	}
	b.WriteString("</w:footnote>")
	return b.String()
}

// noteRef is the run that refers to a footnote; the note is written the
// first time.
func (w *writer) noteRef(label string) string {
	id, ok := w.noteIDs[label]
	if !ok {
		bl := w.notes[label]
		reused := false
		if w.reuseNote != nil {
			id, reused = w.reuseNote(label, bl)
		}
		if !reused {
			id = w.nextNote
			w.nextNote++
			w.noteXML[label] = w.footnote(id, bl)
			w.noteList = append(w.noteList, label)
		}
		w.noteIDs[label] = id
	}
	w.useStyle(style.Character, "FootnoteReference")
	return fmt.Sprintf(`<w:r><w:rPr><w:rStyle w:val="FootnoteReference"/></w:rPr><w:footnoteReference w:id="%d"/></w:r>`, id)
}

// comment registers a comment; its id.
func (w *writer) comment(in *model.Inline, pair int) int {
	if pair > 0 {
		if id, ok := w.pairIDs[pair]; ok {
			return id
		}
	}
	id, reused := 0, false
	if w.reuseComent != nil && in != nil {
		id, reused = w.reuseComent(in)
	}
	if !reused {
		id = w.nextID
		w.nextID++
		w.comments = append(w.comments, commentXML(id, in))
	}
	if pair > 0 {
		w.pairIDs[pair] = id
	}
	return id
}

func commentXML(id int, in *model.Inline) string {
	author := in.Attr.Get("author")
	if author == "" {
		author = "InQuire"
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<w:comment w:id="%d" w:author="%s"`, id, office.Attr(author))
	if d := in.Attr.Get("date"); d != "" {
		fmt.Fprintf(&b, ` w:date="%s"`, office.Attr(dateTime(d)))
	}
	if ini := in.Attr.Get("initials"); ini != "" {
		fmt.Fprintf(&b, ` w:initials="%s"`, office.Attr(ini))
	}
	b.WriteString(">")
	for _, line := range strings.Split(in.Text, "\n") {
		b.WriteString(`<w:p><w:r><w:t xml:space="preserve">` + office.Esc(line) + `</w:t></w:r></w:p>`)
	}
	b.WriteString("</w:comment>")
	return b.String()
}

// useStyle notes that a style is used (so a patched styles.xml gets it).
func (w *writer) useStyle(fam, name string) {
	if name != "" {
		w.usedStyles[fam+"/"+name] = true
	}
}

func sortedKeys(m map[string]bool) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// hyphenates reports whether a document asks for hyphenation anywhere: a
// paragraph style or a block's own hyphenation = true.
func hyphenates(b *bundle.Bundle) bool {
	for name := range b.Styles.Paragraph {
		if h := b.Styles.Resolve(style.Paragraph, name).Hyphenation; h != nil && *h {
			return true
		}
	}
	found := false
	model.Walk(b.Doc.Blocks, func(bl, _ *model.Block) bool {
		found = found || bl.Attr.Get("hyphenation") == "true"
		return !found
	})
	return found
}
