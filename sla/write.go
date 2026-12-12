package sla

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"fmt"
	"io"
	"maps"
	"math"
	"slices"
	"strconv"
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

// Options are how a document is written.
type Options struct {
	// ShowChanges keeps tracked insertions and deletions as text (an
	// SLA has no tracked changes); otherwise they are accepted.
	ShowChanges bool
	// Original is the document as it is before the registry's view of it
	// for this format (citations resolved, languages handed down, a
	// title page made): what the file keeps as InQuire's document, and
	// what a patch compares with what was read (nil: the one written).
	Original *bundle.Bundle
}

// Version is the Scribus version written into the files.
const Version = "1.6.7"

// Where Scribus puts pages on its canvas: the scratch space around
// them and the gap between pages, in points.
const (
	scratchLeft = 100.0
	scratchTop  = 20.0
	pageGap     = 40.0
)

// The names of the document's default styles in Scribus.
const (
	defaultPara = "Default Paragraph Style"
	defaultChar = "Default Character Style"
)

// The attributes an InQuire-written frame carries: the document as
// InQuire had it (the text InQuire writes into the frames cannot say
// all of it: ids, grid tables, comments), with a fingerprint of the
// frames' text, so a file Scribus has not changed reads back as it was
// written (docs/DESIGN.md §1.7, step 2).
const (
	attrDoc         = "inquire"
	attrFile        = "inquire-file" // an embedded picture's name in the bundle
	attrAlt         = "alt"          // a picture's alternative text
	fingerprintStub = "INQUIRE-FINGERPRINT"
)

// Write writes the bundle as a Scribus 1.6 document. A bundle read from
// an .sla with its source kept (passthrough) is written by patching that
// source: what InQuire did not change keeps its bytes.
func Write(b *bundle.Bundle, w io.Writer, o Options) error {
	if src, ok := b.Files[Source]; ok {
		out, err := patch(b, src, o)
		if err == nil {
			_, err = w.Write(out)
			return err
		}
		b.Notes = append(b.Notes, fmt.Sprintf("sla: the source could not be patched (%v): written anew", err))
	}
	out, err := fresh(b, o)
	if err != nil {
		return err
	}
	_, err = w.Write(out)
	return err
}

// writer writes a document anew.
type writer struct {
	b      *bundle.Bundle
	sheet  *style.Sheet
	o      Options
	pw, ph float64
	margin units.Box // top, right, bottom, left

	colors   []string // #rrggbb in the order first used
	fonts    []string
	id       int
	inline   []string // FRAMEOBJECTs
	inID     int
	notes    []string // Note elements
	marks    []string // Mark elements
	noteDefs map[string]*model.Block
	divs     map[string]*model.Block // the blocks of anchored frames, by name
	warned   map[string]bool

	// writing into an existing document (patch)
	src          *doc
	names        map[string]string // InQuire's paragraph style names → the document's
	cnames       map[string]string // and character styles'
	known        map[string]string // colours the document has: #rrggbb → name
	notesN       int               // the notes it has
	usedP, usedC map[string]bool   // the styles the text written uses
}

func newWriter(b *bundle.Bundle, o Options) *writer {
	sheet := b.Styles
	if sheet == nil {
		sheet = style.Default()
	}
	w := &writer{b: b, sheet: withOwn(sheet), o: o, noteDefs: map[string]*model.Block{}, divs: map[string]*model.Block{},
		warned: map[string]bool{}, id: 1000, names: map[string]string{}, cnames: map[string]string{},
		known: map[string]string{}, usedP: map[string]bool{}, usedC: map[string]bool{}}
	w.pw, w.ph, w.margin = office.Page(b, sheet)
	model.Walk(b.Doc.Blocks, func(bl, _ *model.Block) bool {
		if bl.Kind == model.Footnote {
			w.noteDefs[bl.Label] = bl
		}
		return true
	})
	return w
}

// pname is a paragraph style's name in the document written.
func (w *writer) pname(n string) string {
	if v, ok := w.names[n]; ok {
		return v
	}
	return styleName(n)
}

// cname is a character style's name in the document written.
func (w *writer) cname(n string) string {
	if v, ok := w.cnames[n]; ok {
		return v
	}
	return n
}

//nolint:gocyclo,funlen // one step a part of the document, in its order
func fresh(b *bundle.Bundle, o Options) ([]byte, error) {
	w := newWriter(b, o)
	lay := b.Layout
	if lay == nil {
		lay = &layout.Layout{Masters: map[string]*layout.Master{}}
	}
	var main []*model.Block
	for _, bl := range b.Doc.Blocks {
		switch {
		case bl.Kind == model.Footnote:
			continue
		case bl.Kind == model.Div && bl.Attr.Get("frame") != "":
			if f, ok := lay.Anchored(bl.Attr.Get("frame")); ok && f.Anchor == layout.AnchorPage {
				w.divs[f.Name] = bl
				continue
			}
		}
		main = append(main, bl)
	}
	w.color("#000000")
	w.color("#ffffff")

	// the main story, then the pages its frames are on
	st := w.newStory()
	// what is set in the text fits the smallest of the flow's frames
	for _, m := range append(slices.Sorted(maps.Keys(lay.Masters)), "Normal") {
		for _, f := range w.flowFrames(lay, m) {
			st.width = min(st.width, f.w/float64(max(f.cols, 1))-f.gap*float64(f.cols-1)/float64(max(f.cols, 1)))
			st.height = min(st.height, f.h)
		}
	}
	st.blocks(main, ctx{})
	story := st.text()
	pages := w.pageCount(lay)

	masters, masterObjs := w.masters(lay)
	var pageEls, pageObjs []string
	var chain []frameSpec
	for n := 1; n <= pages; n++ {
		m := masterName(lay, n)
		pageEls = append(pageEls, w.pageEl("PAGE", n-1, m, scratchLeft, w.pageY(n-1)))
		for _, f := range w.flowFrames(lay, m) {
			f.page = n - 1
			chain = append(chain, f)
		}
	}
	ids := make([]int, len(chain))
	for i := range chain {
		ids[i] = w.nextID()
	}
	for i, f := range chain {
		next, back := -1, -1
		if i+1 < len(chain) {
			next = ids[i+1]
		}
		if i > 0 {
			back = ids[i-1]
		}
		inner := ""
		if i == 0 {
			inner = story + w.intention()
		}
		pageObjs = append(pageObjs, w.textObj("PAGEOBJECT", ids[i], f.page, scratchLeft+f.x, w.pageY(f.page)+f.y, f.w, f.h,
			f.name, next, back, f.cols, f.gap, "", inner))
	}
	type pageFrame struct {
		obj    string
		inline bool // it holds items set in its text
	}
	var framed []pageFrame
	for _, f := range lay.AnchoredFrames {
		bl := w.divs[f.Name]
		if bl == nil || f.Anchor != layout.AnchorPage {
			continue
		}
		if f.Pages != "" || f.Region != "" { // on every page (or after one): on the masters
			for i, m := range masters {
				masterObjs = append(masterObjs, w.frameObj("MASTEROBJECT", i, scratchLeft, scratchTop, m, f, bl))
			}
			continue
		}
		p := min(max(f.Page, 1), pages) - 1
		n := len(w.inline)
		obj := w.frameObj("PAGEOBJECT", p, scratchLeft, w.pageY(p), "", f, bl)
		framed = append(framed, pageFrame{obj, len(w.inline) > n})
	}
	// a page's frames lie over the flow, which goes around them; but
	// Scribus 1.6 crashes loading a document with notes whose frame
	// over the flow holds items set in its text: those lie under it
	var under, over []string
	for _, f := range framed {
		if f.inline && len(w.notes) > 0 {
			under = append(under, f.obj)
			continue
		}
		over = append(over, strings.Replace(f.obj, ` LAYER="0"`, ` TEXTFLOWMODE="1" LAYER="0"`, 1))
	}
	if len(under) > 0 {
		w.b.Notes = append(w.b.Notes, "sla: frames holding tables or pictures lie under the text in a document with notes "+
			"(Scribus 1.6 cannot load them over it): the text does not go around them")
	}
	pageObjs = append(append(under, pageObjs...), over...)

	var out strings.Builder
	out.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n")
	out.WriteString(newEl("SCRIBUSUTF8NEW").a("Version", Version).open() + "\n")
	out.WriteString(" " + w.documentEl(pages) + "\n")
	styles := w.styles() // before the colours and fonts: they add theirs
	for _, c := range w.colors {
		if cy, m, y, k, ok := units.CMYK(c); ok { // a press's inks, as Scribus keeps them
			pc := func(v float64) string { return strconv.FormatFloat(math.Round(v*10000)/100, 'f', -1, 64) }
			out.WriteString("  " + newEl("COLOR").a("NAME", colorName(c)).a("SPACE", "CMYK").
				a("C", pc(cy)).a("M", pc(m)).a("Y", pc(y)).a("K", pc(k)).empty() + "\n")
			continue
		}
		r, g, bl, _ := units.Color(c)
		out.WriteString("  " + newEl("COLOR").a("NAME", colorName(c)).a("SPACE", "RGB").
			i("R", int(r)).i("G", int(g)).i("B", int(bl)).empty() + "\n")
	}
	out.WriteString(styles)
	out.WriteString("  " + newEl("LAYERS").a("NUMMER", "0").a("LEVEL", "0").a("NAME", "Background").a("SICHTBAR", "1").
		a("DRUCKEN", "1").a("EDIT", "1").a("SELECT", "0").a("FLOW", "1").a("TRANS", "1").a("BLEND", "0").
		a("OUTL", "0").a("LAYERC", "#000000").empty() + "\n")
	out.WriteString("  " + w.pdfEl() + "\n")
	if len(w.notes) > 0 {
		out.WriteString("  <NotesStyles>\n   " + newEl("notesStyle").a("Name", "Default").a("Start", "1").a("Endnotes", "0").
			a("Type", "Type_1_2_3").a("Range", "0").a("Prefix", "").a("Suffix", "").a("AutoHeight", "1").
			a("AutoWidth", "1").a("AutoRemove", "1").a("AutoWeld", "1").a("SuperNote", "1").a("SuperMaster", "1").
			a("MarksStyle", "").a("NotesStyle", "FootnoteText").empty() + "\n  </NotesStyles>\n")
		out.WriteString("  <Marks>\n" + strings.Join(w.marks, "") + "  </Marks>\n")
		out.WriteString("  <Notes>\n" + strings.Join(w.notes, "") + "  </Notes>\n")
	}
	for i, m := range masters {
		out.WriteString("  " + w.pageEl("MASTERPAGE", i, m, scratchLeft, scratchTop) + "\n")
	}
	for _, p := range pageEls {
		out.WriteString("  " + p + "\n")
	}
	for _, x := range w.inline {
		out.WriteString(x)
	}
	for _, x := range masterObjs {
		out.WriteString(x)
	}
	for _, x := range pageObjs {
		out.WriteString(x)
	}
	out.WriteString(" </DOCUMENT>\n</SCRIBUSUTF8NEW>\n")
	return stamp([]byte(out.String()))
}

// stamp puts the fingerprint of the frames' text where the stub is.
func stamp(data []byte) ([]byte, error) {
	d, err := parse(data)
	if err != nil {
		return nil, fmt.Errorf("sla: the document written does not parse: %w", err)
	}
	return bytes.Replace(data, []byte(fingerprintStub), []byte(d.fingerprint()), 1), nil
}

// intention is the document as InQuire has it (its text, metadata and
// data), for the head of the main story.
func (w *writer) intention() string {
	b := w.b
	if w.o.Original != nil {
		b = w.o.Original
	}
	nb := bundle.New(b.Meta.Kind)
	nb.Meta = b.Meta
	nb.Data, nb.DataTOML = b.Data, b.DataTOML
	nb.StylesTOML, nb.LayoutTOML = b.StylesTOML, b.LayoutTOML
	nb.SetBlocks(model.CloneBlocks(b.Doc.Blocks))
	text := nb.Text()
	return "\n    <PageItemAttributes>\n     " + newEl("ItemAttribute").a("Name", attrDoc).a("Type", "string").
		a("Value", text).a("Parameter", fingerprintStub).a("Relationship", "none").a("RelationshipTo", "").
		a("AutoAddTo", "none").empty() + "\n    </PageItemAttributes>"
}

func (w *writer) nextID() int { w.id++; return w.id }

func (w *writer) pageY(i int) float64 { return scratchTop + float64(i)*(w.ph+pageGap) }

// pageCount is how many pages the main story needs: as many as InQuire
// lays it out on, and a few more, since Scribus's lines are not
// InQuire's (Scribus adds no pages for text that runs over; extra empty
// pages can be deleted there).
func (w *writer) pageCount(lay *layout.Layout) int {
	n := 0
	if res, err := render.PDF(w.b, io.Discard, render.Options{Final: !w.o.ShowChanges}); err == nil {
		n = len(res.Pages)
		if w.b.Meta.Slides() {
			n = len(res.Slides)
		}
	}
	if n == 0 {
		words := 0
		model.Walk(w.b.Doc.Blocks, func(bl, _ *model.Block) bool {
			words += len(strings.Fields(model.BlockText(bl)))
			return false
		})
		n = 1 + words/400
	}
	for _, f := range lay.AnchoredFrames {
		n = max(n, f.Page)
	}
	return n + 1 + n/8
}

// masterName is the master page n uses.
func masterName(lay *layout.Layout, n int) string {
	if m := lay.MasterOf(n); m != "" && lay.Masters[m] != nil {
		return m
	}
	return "Normal"
}

type frameSpec struct {
	name       string
	page       int
	x, y, w, h float64
	cols       int
	gap        float64
}

// flowFrames are the main flow's frames on a page of the master: the
// layout's, else the area inside the margins in its columns.
func (w *writer) flowFrames(lay *layout.Layout, master string) []frameSpec {
	var out []frameSpec
	for _, f := range lay.FlowFrames(master, "main") {
		out = append(out, frameSpec{name: f.Name, x: f.X.Pt(), y: f.Y.Pt(), w: f.W.Pt(), h: f.H.Pt(), cols: 1})
	}
	if len(out) > 0 {
		return out
	}
	m := w.margin
	cols, gap := max(lay.Page.Columns, 1), lay.Page.ColumnGap.Pt()
	if cols > 1 && gap == 0 {
		gap = 12
	}
	return []frameSpec{{x: m[3], y: m[0], w: w.pw - m[1] - m[3], h: w.ph - m[0] - m[2], cols: cols, gap: gap}}
}

// masters are the master pages (the layout's, else one, Normal) and
// their objects: fixed text, pictures, fills.
func (w *writer) masters(lay *layout.Layout) ([]string, []string) {
	var names []string
	for name := range lay.Masters {
		names = append(names, name)
	}
	slices.Sort(names)
	if !slices.ContainsFunc(names, func(n string) bool { return lay.MasterOf(1) == n }) || len(names) == 0 {
		names = append([]string{"Normal"}, names...)
	}
	var objs []string
	for i, name := range names {
		m := lay.Masters[name]
		if m == nil { // Normal: InQuire's page numbers at the foot, as its PDF has them
			if lay.Page.PageNumbers == nil || *lay.Page.PageNumbers {
				mg := w.margin
				objs = append(objs, w.fixedObj(i, name, layout.Frame{X: units.Length(mg[3]),
					Y: units.Length(w.ph - mg[2] + mg[2]/2 - 10), W: units.Length(w.pw - mg[1] - mg[3]), H: 20,
					Text: "{{page}}", Style: "Footer"}))
			}
			continue
		}
		if c := m.Background; c != "" {
			objs = append(objs, w.shapeObj(i, name, 0, 0, w.pw, w.ph, c))
		}
		if m.Image != "" {
			objs = append(objs, w.imageObj("MASTEROBJECT", w.nextID(), i, scratchLeft, scratchTop, w.pw, w.ph, name, m.Image, "", false))
		}
		for _, f := range lay.Frames(name) {
			if f.Flow != "" {
				continue
			}
			if f.Background != "" {
				objs = append(objs, w.shapeObj(i, name, f.X.Pt(), f.Y.Pt(), f.W.Pt(), f.H.Pt(), f.Background))
			}
			if f.Image != "" {
				objs = append(objs, w.imageObj("MASTEROBJECT", w.nextID(), i, scratchLeft+f.X.Pt(), scratchTop+f.Y.Pt(),
					f.W.Pt(), f.H.Pt(), name, f.Image, "", false))
			}
			if f.Text != "" {
				objs = append(objs, w.fixedObj(i, name, f))
			}
		}
	}
	return names, objs
}

// fixedObj is a master's frame of fixed text (fields as Scribus's page
// number and count).
func (w *writer) fixedObj(i int, master string, f layout.Frame) string {
	st := w.newStory()
	sty := f.Style
	if sty == "" {
		sty = "Footer"
	}
	st.para(&model.Block{Kind: model.Para, Attr: model.Attr{Classes: []string{sty}}, Inlines: djot.ParseInlines(f.Text)}, sty, ctx{})
	return w.textObj("MASTEROBJECT", w.nextID(), i, scratchLeft+f.X.Pt(), scratchTop+f.Y.Pt(), f.W.Pt(), f.H.Pt(),
		f.Name, -1, -1, 1, 0, master, st.text())
}

// frameObj is an anchored frame of the layout placed on a page or a
// master: a picture, or a text frame holding its blocks.
func (w *writer) frameObj(kind string, page int, ox, oy float64, master string, f layout.Frame, bl *model.Block) string {
	x, y, fw, fh := ox+f.X.Pt(), oy+f.Y.Pt(), f.W.Pt(), f.H.Pt()
	if fh == 0 {
		fh = 72
	}
	if img := layout.FramePicture(bl); img != nil {
		return w.imageObj(kind, w.nextID(), page, x, y, fw, fh, master, img.URL, img.Text, img.Linked(), f.Name)
	}
	st := w.newStory()
	st.width, st.height = fw-max(4, f.Padding.Horizontal()), fh-f.Padding.Vertical() // a frame's insets aside
	st.blocks(bl.Children, ctx{})
	extra := ""
	if f.Background != "" {
		extra = w.color(f.Background)
	}
	return padded(w.textObj(kind, w.nextID(), page, x, y, fw, fh, f.Name, -1, -1, 1, 0, master, st.text(), extra), f.Padding)
}

// padded gives a text frame its padding: Scribus's distances of the
// text from its edges (EXTRA left, TEXTRA top, BEXTRA bottom, REXTRA
// right).
func padded(obj string, p units.Box) string {
	if p.Zero() {
		return obj
	}
	n := func(v float64) string { return strconv.FormatFloat(math.Round(v*1000)/1000, 'f', -1, 64) }
	return strings.Replace(obj, ` EXTRA="0" TEXTRA="0" BEXTRA="0" REXTRA="0"`,
		` EXTRA="`+n(p[3])+`" TEXTRA="`+n(p[0])+`" BEXTRA="`+n(p[2])+`" REXTRA="`+n(p[1])+`"`, 1)
}

// textObj is a text frame.
func (w *writer) textObj(kind string, id, page int, x, y, fw, fh float64, name string, next, back, cols int, gap float64,
	master, inner string, fill ...string) string {
	e := newEl(kind).f("XPOS", x).f("YPOS", y).i("OwnPage", page).i("ItemID", id).a("PTYPE", "4").
		f("WIDTH", fw).f("HEIGHT", fh).a("FRTYPE", "0").a("CLIPEDIT", "0").a("PWIDTH", "1")
	if len(fill) > 0 && fill[0] != "" {
		e.a("PCOLOR", fill[0])
	}
	e.a("PLINEART", "1").a("LOCALSCX", "1").a("LOCALSCY", "1").a("LOCALX", "0").a("LOCALY", "0").
		a("LOCALROT", "0").a("PICART", "1").a("SCALETYPE", "1").a("RATIO", "1").i("COLUMNS", max(cols, 1)).
		f("COLGAP", gap).a("AUTOTEXT", "0").a("EXTRA", "0").a("TEXTRA", "0").a("BEXTRA", "0").a("REXTRA", "0").
		a("VAlign", "0").a("FLOP", "0").a("PLTSHOW", "0").a("BASEOF", "0").a("textPathType", "0").
		a("textPathFlipped", "0").a("path", rect(fw, fh)).a("copath", rect(fw, fh))
	if name != "" {
		e.a("ANNAME", name)
	}
	if master != "" {
		e.a("OnMasterPage", master)
	}
	e.a("LAYER", "0").i("NEXTITEM", next).i("BACKITEM", back)
	if back != -1 || inner == "" {
		return "  " + e.empty() + "\n"
	}
	return "  " + e.open() + "\n" + inner + "\n  </" + kind + ">\n"
}

// shapeObj is a filled rectangle on a master (a background).
func (w *writer) shapeObj(i int, master string, x, y, fw, fh float64, c string) string {
	e := newEl("MASTEROBJECT").f("XPOS", scratchLeft+x).f("YPOS", scratchTop+y).i("OwnPage", i).i("ItemID", w.nextID()).
		a("PTYPE", "6").f("WIDTH", fw).f("HEIGHT", fh).a("FRTYPE", "0").a("CLIPEDIT", "0").a("PWIDTH", "0").
		a("PCOLOR", w.color(c)).a("PLINEART", "1").a("path", rect(fw, fh)).a("copath", rect(fw, fh)).
		a("OnMasterPage", master).a("LAYER", "0")
	return "  " + e.empty() + "\n"
}

// imageObj is a picture frame: the picture embedded, or linked by its
// path when it is a linked picture (or the bundle does not hold it).
func (w *writer) imageObj(kind string, id, page int, x, y, fw, fh float64, master, src, alt string, linked bool, name ...string) string {
	e := newEl(kind)
	if kind == "FRAMEOBJECT" {
		e.i("InID", page)
		page = 0
	}
	e.f("XPOS", x).f("YPOS", y).i("OwnPage", page).i("ItemID", id).a("PTYPE", "2").f("WIDTH", fw).f("HEIGHT", fh).
		a("FRTYPE", "0").a("CLIPEDIT", "0").a("PWIDTH", "1").a("PLINEART", "1").a("LOCALSCX", "1").
		a("LOCALSCY", "1").a("LOCALX", "0").a("LOCALY", "0").a("LOCALROT", "0").a("PICART", "1").
		a("SCALETYPE", "0").a("RATIO", "1").a("Pagenumber", "0")
	data, have := w.b.Files[src]
	var attrs []string
	item := func(name, v string) {
		attrs = append(attrs, newEl("ItemAttribute").a("Name", name).a("Type", "string").a("Value", v).a("Parameter", "").
			a("Relationship", "none").a("RelationshipTo", "").a("AutoAddTo", "none").empty())
	}
	if alt != "" { // Scribus has no alternative text of its own
		item(attrAlt, alt)
	}
	if have && !linked {
		e.a("PFILE", "").a("isInlineImage", "1").a("inlineImageExt", ext(src)).a("ImageData", qCompress(data))
		item(attrFile, src)
	} else {
		e.a("PFILE", src).a("EMBEDDED", "0")
	}
	e.a("path", rect(fw, fh)).a("copath", rect(fw, fh))
	if len(name) > 0 && name[0] != "" {
		e.a("ANNAME", name[0])
	}
	if master != "" {
		e.a("OnMasterPage", master)
	}
	if kind == "FRAMEOBJECT" {
		e.a("isInline", "1")
	}
	e.a("LAYER", "0").a("NEXTITEM", "-1").a("BACKITEM", "-1")
	if len(attrs) > 0 {
		return "  " + e.open() + "\n    <PageItemAttributes>\n     " + strings.Join(attrs, "\n     ") +
			"\n    </PageItemAttributes>\n  </" + kind + ">\n"
	}
	return "  " + e.empty() + "\n"
}

// ext is a file name's extension without its dot, lower case.
func ext(name string) string {
	i := strings.LastIndexByte(name, '.')
	if i < 0 || strings.ContainsRune(name[i:], '/') {
		return "png"
	}
	return strings.ToLower(name[i+1:])
}

// qCompress is data as Qt's qCompress writes it (its length, big-endian,
// then zlib), in base64: how Scribus embeds a picture.
func qCompress(data []byte) string {
	var b bytes.Buffer
	n := len(data)
	b.Write([]byte{byte(n >> 24), byte(n >> 16), byte(n >> 8), byte(n)})
	zw := zlib.NewWriter(&b)
	_, _ = zw.Write(data)
	_ = zw.Close()
	return base64.StdEncoding.EncodeToString(b.Bytes())
}

func (w *writer) pageEl(kind string, n int, master string, x, y float64) string {
	m := w.margin
	e := newEl(kind).f("PAGEXPOS", x).f("PAGEYPOS", y).f("PAGEWIDTH", w.pw).f("PAGEHEIGHT", w.ph).
		f("BORDERLEFT", m[3]).f("BORDERRIGHT", m[1]).f("BORDERTOP", m[0]).f("BORDERBOTTOM", m[2]).i("NUM", n)
	if kind == "MASTERPAGE" {
		e.a("NAM", master).a("MNAM", "")
	} else {
		e.a("NAM", "").a("MNAM", master)
	}
	return e.a("Size", "Custom").a("Orientation", "0").a("LEFT", "0").a("PRESET", "0").
		a("VerticalGuides", "").a("HorizontalGuides", "").empty()
}

func (w *writer) documentEl(pages int) string {
	m := w.margin
	n := w.sheet.Resolve(style.Paragraph, "Normal")
	e := newEl("DOCUMENT").i("ANZPAGES", pages).f("PAGEWIDTH", w.pw).f("PAGEHEIGHT", w.ph).
		f("BORDERLEFT", m[3]).f("BORDERRIGHT", m[1]).f("BORDERTOP", m[0]).f("BORDERBOTTOM", m[2]).
		a("PRESET", "0").a("BleedTop", "0").a("BleedLeft", "0").a("BleedRight", "0").a("BleedBottom", "0").
		a("ORIENTATION", "0").a("PAGESIZE", "Custom").a("FIRSTNUM", "1").a("BOOK", "0").a("UNITS", "0").
		a("DFONT", w.font(fontOf(n), false, false)).f("DSIZE", sizeOf(n)).a("DCOL", "1").a("DGAP", "0").
		a("AUTHOR", w.b.Meta.Author).a("TITLE", w.b.Meta.Title).a("DOCDATE", w.b.Meta.Date).
		a("DOCLANGINFO", w.b.Meta.Lang).a("LANGUAGE", strings.ReplaceAll(w.b.Meta.Lang, "-", "_")).
		f("ScratchLeft", scratchLeft).f("ScratchRight", scratchLeft).f("ScratchTop", scratchTop).
		f("ScratchBottom", scratchTop).f("GapHorizontal", 0).f("GapVertical", pageGap).
		a("PEN", "Black").a("BRUSH", "None").a("PENLINE", "Black").a("PENTEXT", "Black").a("StrokeText", "Black").
		a("TextBackGround", "None").a("TextLineColor", "None").a("PAGEC", "#ffffff").a("AUTOL", "100").
		a("ALAYER", "0").a("AUTOMATIC", "1").a("AUTOCHECK", "0")
	return e.open()
}

// pdfEl are the PDF export's settings: the fonts embedded (Scribus
// embeds none it is not told of when exporting from a script).
func (w *writer) pdfEl() string {
	var b strings.Builder
	b.WriteString(newEl("PDF").a("firstUse", "1").a("Thumbnails", "0").a("Articles", "0").a("Bookmarks", "1").
		a("Compress", "1").a("CMethod", "0").a("Quality", "0").a("FontEmbedding", "0").a("Version", "14").
		a("PicRes", "300").a("Resolution", "300").a("Permissions", "-4").a("UseLayers", "0").a("Grayscale", "0").
		a("RGBMode", "1").a("UseProfiles", "0").a("UseProfiles2", "0").open())
	for _, f := range w.fonts {
		b.WriteString(newEl("Fonts").a("Name", f).empty())
	}
	for _, f := range w.fonts {
		b.WriteString(newEl("Subset").a("Name", f).empty())
	}
	b.WriteString("</PDF>")
	return b.String()
}

// color is a colour's name in the document, adding it to its list.
func (w *writer) color(c string) string {
	r, g, b, ok := units.Color(c)
	if !ok {
		return "Black"
	}
	h := fmt.Sprintf("#%02x%02x%02x", r, g, b)
	if cy, m, y, k, isCMYK := units.CMYK(c); isCMYK { // kept as its inks (one name for one colour however it is spelled)
		h = units.CMYKString(cy, m, y, k)
	}
	if !slices.Contains(w.colors, h) {
		w.colors = append(w.colors, h)
	}
	if n, ok := w.known[h]; ok {
		return n
	}
	return colorName(h)
}

// colorName is the name a colour has in the files InQuire writes:
// Black and White by those names, others by their value.
func colorName(h string) string {
	switch h {
	case "#000000":
		return "Black"
	case "#ffffff":
		return "White"
	}
	return h
}

// font is the face of a family, added to the fonts the PDF embeds.
func (w *writer) font(family string, bold, italic bool) string {
	f := faceName(family, bold, italic)
	if !slices.Contains(w.fonts, f) {
		w.fonts = append(w.fonts, f)
	}
	return f
}

// fontOf is a style's family: a monospaced one for code.
func fontOf(p style.Props) string {
	if p.Mono != nil && *p.Mono { // as InQuire's PDF has it: over the font
		return "Liberation Mono"
	}
	if p.Font != nil && *p.Font != "" {
		return *p.Font
	}
	return "Noto Sans"
}

func sizeOf(p style.Props) float64 {
	if p.Size != nil {
		return p.Size.Pt()
	}
	return 11
}

func isTrue(b *bool) bool { return b != nil && *b }

// lineSpacing is a style's line height in points.
func lineSpacing(p style.Props) float64 {
	size := sizeOf(p)
	if p.LineHeight != nil {
		if lh, ok := style.ParseLineHeight(*p.LineHeight); ok {
			switch {
			case lh.Pct > 0:
				return math.Round(size*1.17*lh.Pct*100) / 100
			case lh.Exact > 0:
				return lh.Exact
			case lh.AtLeast > 0:
				return max(lh.AtLeast, math.Round(size*1.2*100)/100)
			}
		}
	}
	lead := 1.2
	if p.Leading != nil {
		lead = *p.Leading
	}
	return math.Round(size*lead*100) / 100
}
