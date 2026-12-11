package sla

import (
	"bytes"
	"image"
	_ "image/gif"  // picture sizes
	_ "image/jpeg" // picture sizes
	_ "image/png"  // picture sizes
	"math"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/internal/scripts"
	"github.com/LaPingvino/inquire/layout"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/style"
	"github.com/LaPingvino/inquire/units"
)

// story writes one story's text: a StoryText's ITEXT runs and paragraph
// ends.
type story struct {
	w     *writer
	items []string
	ends  []int // the items that end a paragraph
	width float64
	// height is the frames' (the least of them; 0: unknown)
	height float64
	last   string // the style of the paragraph written last
}

// ctx is what a block is written in: the paragraph style its
// paragraphs take when they have none (a quote's), the list level.
type ctx struct {
	style string
	level int
	ind   float64 // the indent of a list item's further paragraphs
}

func (w *writer) newStory() *story {
	m := w.margin
	return &story{w: w, width: w.pw - m[1] - m[3], height: w.ph - m[0] - m[2]}
}

// text is the StoryText element: the last paragraph's end is its trail.
func (s *story) text() string {
	if n := len(s.ends); n > 0 && s.ends[n-1] == len(s.items)-1 {
		last := s.items[len(s.items)-1]
		s.items[len(s.items)-1] = "<trail" + strings.TrimPrefix(last, "<para")
	} else {
		s.items = append(s.items, "<trail/>")
	}
	return "    <StoryText>\n     <DefaultStyle/>\n     " + strings.Join(s.items, "\n     ") + "\n    </StoryText>"
}

func (s *story) add(x string) { s.items = append(s.items, x) }

// end ends a paragraph in a style, with direct formatting.
func (s *story) end(name string, direct style.Props, extra func(*el)) {
	s.w.usedP[name] = true
	e := newEl("para").a("PARENT", s.w.pname(name))
	s.w.paraAttrs(e, direct, s.w.sheet.Resolve(style.Paragraph, name), false)
	if extra != nil {
		extra(e)
	}
	s.ends = append(s.ends, len(s.items))
	s.add(e.empty())
	s.last = name
}

// styleName is a paragraph style's name in Scribus.
func styleName(n string) string {
	if n == "" || n == "Normal" {
		return defaultPara
	}
	return n
}

func (s *story) blocks(bs []*model.Block, c ctx) {
	for _, b := range bs {
		s.block(b, c)
	}
}

func (s *story) block(b *model.Block, c ctx) {
	w := s.w
	switch b.Kind {
	case model.Para:
		s.para(b, w.paraStyle(b, c.style, "Normal"), c)
	case model.Heading:
		s.para(b, w.paraStyle(b, "", "Heading"+strconv.Itoa(min(max(b.Level, 1), 6))), c)
	case model.List:
		s.list(b, c)
	case model.Quote:
		c.style = "Quote"
		s.blocks(b.Children, c)
	case model.Code:
		if strings.HasPrefix(b.Lang, "=") { // raw content for another format
			w.warn("raw content for other formats")
			return
		}
		lines := strings.Split(strings.TrimSuffix(b.Text, "\n"), "\n")
		for i, l := range lines {
			if i > 0 {
				s.add("<breakline/>")
			}
			s.run(l, runLook{}, w.sheet.Resolve(style.Paragraph, "Code"))
		}
		s.end(w.paraStyle(b, "", "Code"), indentOf(c), nil)
	case model.Table:
		s.table(pipeCells(b), nil, b.Header, c)
	case model.Break:
		s.run("* * *", runLook{}, w.sheet.Resolve(style.Paragraph, "HorizontalRule"))
		s.end("HorizontalRule", style.Props{}, nil)
	case model.Div:
		s.div(b, c)
	case model.Raw:
		if b.Attr.Get("kind") == "para" { // an empty paragraph read from an .sla
			direct, _ := style.Direct(b.Attr, false)
			s.end(w.paraStyle(b, c.style, "Normal"), direct, nil)
			return
		}
		w.warn("passthrough blocks of another format")
	case model.Footnote, model.Pause:
	}
}

func (w *writer) warn(what string) {
	if !w.warned[what] {
		w.warned[what] = true
		w.b.Notes = append(w.b.Notes, "sla: "+what+" left out (Scribus has no place for them)")
	}
}

// paraStyle is a block's paragraph style: its own, else the one it is
// in, else def.
func (w *writer) paraStyle(b *model.Block, in, def string) string {
	if st := b.Attr.Style(); st != "" && w.sheet.Has(style.Paragraph, st) {
		return st
	}
	if in != "" {
		return in
	}
	return def
}

func indentOf(c ctx) style.Props {
	if c.ind == 0 {
		return style.Props{}
	}
	l := units.Length(c.ind)
	return style.Props{IndentLeft: &l}
}

// para writes a paragraph or heading in a style.
func (s *story) para(b *model.Block, name string, c ctx) {
	direct, _ := style.Direct(b.Attr, false)
	if c.ind != 0 && direct.IndentLeft == nil {
		direct.IndentLeft = indentOf(c).IndentLeft
	}
	s.inlines(b.Inlines, s.w.sheet.Resolve(style.Paragraph, name))
	s.end(name, direct, nil)
}

// list writes a list's items: their first paragraph with Scribus's
// bullet or number, the rest indented.
func (s *story) list(b *model.Block, c ctx) {
	w := s.w
	level := c.level + 1
	name := "ListBullet"
	if b.Ordered {
		name = "ListNumber"
	}
	first := ""
	for i, it := range b.Children {
		kids := it.Children
		// each item says its number: Scribus counts on from the item
		// before only while the paragraph before is numbered too (its
		// style's NumerationOther), and starts again at the item's own
		// number after anything else, as after a nested list
		extra := func(e *el) {
			if b.Ordered {
				e.a("NumerationFormat", numberFormat(b.Number)).i("NumerationStart", max(b.Start, 1)+i)
				switch b.Marker {
				case ")":
					e.a("NumerationSuffix", ")")
				case "()":
					e.a("NumerationPrefix", "(").a("NumerationSuffix", ")")
				}
			}
		}
		lst := name
		if level > 1 {
			lst += strconv.Itoa(min(level, 9))
		}
		if b.Ordered && i == 0 && s.last == lst { // right after a list of its level: a numbering
			lst += "Again" // of its own, else Scribus counts on
		} else if b.Ordered && i > 0 && strings.HasSuffix(first, "Again") {
			lst += "Again"
		}
		if i == 0 {
			first = lst
		}
		if len(kids) > 0 && (kids[0].Kind == model.Para || kids[0].Kind == model.Heading) {
			direct, _ := style.Direct(kids[0].Attr, false)
			s.inlines(kids[0].Inlines, w.sheet.Resolve(style.Paragraph, lst))
			s.end(lst, direct, extra)
			kids = kids[1:]
		} else {
			s.end(lst, style.Props{}, extra)
		}
		s.blocks(kids, ctx{style: c.style, level: level, ind: listIndent(level)})
	}
}

// listIndent is where a list item's text starts at a level.
func listIndent(level int) float64 { return 18 * float64(level) }

// numberFormat is Scribus's numbering type: 0 1,2,3; 1 i,ii; 2 I,II; 3
// a,b; 4 A,B.
func numberFormat(n string) string {
	switch n {
	case "i":
		return "1"
	case "I":
		return "2"
	case "a":
		return "3"
	case "A":
		return "4"
	}
	return "0"
}

// div writes a div: a grid table, an anchored frame set in the text
// (as an inline frame), else its blocks.
func (s *story) div(b *model.Block, c ctx) {
	w := s.w
	switch {
	case b.Attr.Get("table") == "grid":
		s.grid(b, c)
		return
	case b.Attr.Get("frame") != "":
		name := b.Attr.Get("frame")
		var f layout.Frame
		ok := false
		if w.b.Layout != nil {
			f, ok = w.b.Layout.Anchored(name)
		}
		if ok {
			s.inlineFrame(b, f)
			s.end(w.paraStyle(b, c.style, "Normal"), style.Props{}, nil)
			return
		}
	}
	if st := b.Attr.Style(); st != "" && w.sheet.Has(style.Paragraph, st) && c.style == "" {
		c.style = st
	}
	s.blocks(b.Children, c)
}

// inlineFrame sets an anchored frame in the text, as Scribus anchors
// frames: a picture or a text frame inline.
func (s *story) inlineFrame(b *model.Block, f layout.Frame) {
	w := s.w
	fw, fh := f.W.Pt(), f.H.Pt()
	if fw == 0 {
		fw = s.width
	}
	if fh == 0 {
		fh = 72
	}
	w.inID++
	id := w.inID
	if img := layout.FramePicture(b); img != nil {
		w.inline = append(w.inline, w.imageObj("FRAMEOBJECT", w.nextID(), id, 0, 0, fw, fh, "", img.URL, img.Text, img.Linked(), f.Name))
	} else {
		st := w.newStory()
		st.width = fw
		st.blocks(b.Children, ctx{})
		obj := w.textObj("FRAMEOBJECT", w.nextID(), 0, 0, 0, fw, fh, f.Name, -1, -1, 1, 0, "", st.text())
		obj = strings.Replace(obj, "<FRAMEOBJECT ", `<FRAMEOBJECT InID="`+strconv.Itoa(id)+`" `, 1)
		obj = strings.Replace(obj, ` LAYER="0"`, ` isInline="1" LAYER="0"`, 1)
		w.inline = append(w.inline, obj)
	}
	s.add(newEl("ITEXT").a("Unicode", "25").i("COBJ", id).empty())
}

// runLook is what a run's marks make of it.
type runLook struct {
	bold, italic, mono, under, strike, sub, sup bool
	charStyle                                   string
	direct                                      style.Props
	link                                        bool
	family                                      string // a script's font ("-": the run's own)
}

// inlines writes a paragraph's inlines.
func (s *story) inlines(ins []model.Inline, para style.Props) {
	w := s.w
	for _, p := range office.Flatten(ins) {
		if p.Leaf == nil {
			continue
		}
		in := p.Leaf
		look := lookOf(p.Marks)
		if office.Innermost(p.Marks, model.Delete) != nil && !w.o.ShowChanges {
			continue
		}
		switch in.Kind {
		case model.Text:
			s.run(in.Text, look, para)
		case model.CodeSpan:
			look.mono = true
			look.charStyle = "CodeChar"
			s.run(in.Text, look, para)
		case model.SoftBreak:
			s.run(" ", look, para)
		case model.HardBreak:
			s.add("<breakline/>")
		case model.Image:
			s.picture(in)
		case model.NoteRef:
			s.note(in.Text, look, para)
		case model.Field:
			switch in.Text {
			case "page":
				s.add(newEl("var").a("name", "pgno").empty())
			case "pages":
				s.add(newEl("var").a("name", "pgco").empty())
			default:
				if v, ok := w.b.Field(in.Text); ok {
					s.run(v, look, para)
				} else {
					s.run("{{"+in.Text+"}}", look, para)
				}
			}
		case model.Comment, model.RawInline:
		}
	}
}

func lookOf(marks []office.Mark) runLook {
	var l runLook
	for _, m := range marks {
		switch m.Kind {
		case model.Strong:
			l.bold = true
		case model.Emph:
			l.italic = true
		case model.Strike:
			l.strike = true
		case model.Sub:
			l.sub = true
		case model.Sup:
			l.sup = true
		case model.Link:
			l.link = true
		case model.Span:
			if st := m.Attr.Style(); st != "" {
				l.charStyle = st
			}
			if d, ok := style.Direct(m.Attr, true); ok {
				l.direct = style.Over(l.direct, d)
			}
		}
	}
	return l
}

// run writes text in a look over the paragraph's: the font's face, size
// and colour where they differ from the paragraph's, Scribus's features.
func (s *story) run(text string, l runLook, para style.Props) {
	if text == "" {
		return
	}
	if l.family == "" { // text in scripts the font has not: a font that has them
		if segs := scripts.Segments(text); len(segs) > 1 || segs[0].Family != "" {
			for _, sg := range segs {
				l2 := l
				l2.family = sg.Family
				if l2.family == "" {
					l2.family = "-"
				}
				s.run(sg.Text, l2, para)
			}
			return
		}
	}
	s.emit(text, s.runAttrs(l, para))
}

// runAttrs are an ITEXT's attributes for a look over the paragraph's.
//
//nolint:gocyclo // one case an attribute
func (s *story) runAttrs(l runLook, para style.Props) string {
	w := s.w
	var p style.Props
	if l.charStyle != "" && w.sheet.Has(style.Character, l.charStyle) {
		p = w.sheet.Resolve(style.Character, l.charStyle)
	}
	p = style.Over(p, l.direct)
	base := style.Over(para, p)
	bold := isTrue(base.Bold) || l.bold
	italic := isTrue(base.Italic) || l.italic
	family := fontOf(para)
	if p.Font != nil || isTrue(p.Mono) || l.mono {
		family = fontOf(style.Props{Font: p.Font, Mono: boolPtr(isTrue(p.Mono) || l.mono)})
	}
	if l.family != "" && l.family != "-" {
		family, italic = l.family, false
	}
	e := newEl("ITEXT")
	switch {
	case l.charStyle != "" && w.sheet.Has(style.Character, l.charStyle):
		w.usedC[l.charStyle] = true
		e.a("CPARENT", w.cname(l.charStyle))
	case l.link:
		w.usedC["Link"] = true
		e.a("CPARENT", w.cname("Link"))
	}
	if f := w.font(family, bold, italic); f != w.font(fontOf(para), isTrue(para.Bold), isTrue(para.Italic)) {
		e.a("FONT", f)
	}
	if p.Size != nil && p.Size.Pt() != sizeOf(para) {
		e.f("FONTSIZE", p.Size.Pt())
	}
	if p.Color != nil {
		e.a("FCOLOR", w.color(*p.Color))
	}
	if p.Background != nil {
		e.a("BGCOLOR", w.color(*p.Background))
	}
	var feats []string
	if isTrue(p.Underline) || l.under {
		feats = append(feats, "underline")
	}
	if isTrue(p.Strike) || l.strike {
		feats = append(feats, "strike")
	}
	if l.sup {
		feats = append(feats, "superscript")
	}
	if l.sub {
		feats = append(feats, "subscript")
	}
	if len(feats) > 0 {
		e.a("FEATURES", "inherit "+strings.Join(feats, " "))
	}
	return strings.TrimPrefix(e.b.String(), "<ITEXT")
}

// emit writes text with an ITEXT's attributes.
func (s *story) emit(text, attrs string) {
	// Scribus writes a character outside the BMP as its UTF-16 halves,
	// each an ITEXT of its own, and a soft hyphen twice (once is one it
	// found itself)
	var plain strings.Builder
	flush := func() {
		if plain.Len() > 0 {
			s.add("<ITEXT" + attrs + ` CH="` + office.Attr(plain.String()) + `"/>`)
			plain.Reset()
		}
	}
	for _, r := range text {
		switch {
		case r == '\u00ad':
			plain.WriteString("\u00ad\u00ad")
		case r == '\t':
			flush()
			s.add("<tab" + attrs + "/>")
		case r == '\u00a0':
			flush()
			s.add("<nbspace" + attrs + "/>")
		case r < 32 || r == 0xfffe || r == 0xffff:
		case r > 0xffff:
			flush()
			hi, lo := utf16.EncodeRune(r)
			s.add("<ITEXT" + attrs + ` Unicode="` + strconv.Itoa(int(hi)) + `"/>`)
			s.add("<ITEXT" + attrs + ` Unicode="` + strconv.Itoa(int(lo)) + `"/>`)
		default:
			plain.WriteRune(r)
		}
	}
	flush()
}

func boolPtr(v bool) *bool { return &v }

func orNormal(s string) string {
	if s == "" {
		return "Normal"
	}
	return s
}

// note writes a footnote's mark; its text goes to the document's notes.
func (s *story) note(label string, l runLook, para style.Props) {
	w := s.w
	def := w.noteDefs[label]
	if def == nil {
		s.run("["+label+"]", runLook{sup: true}, para)
		return
	}
	n := w.notesN + len(w.notes) + 1
	mark := "NoteMark_Default_" + strconv.Itoa(n)
	w.marks = append(w.marks, "   "+newEl("Mark").a("label", mark).a("type", "4").empty()+"\n")
	var text strings.Builder
	text.WriteString("<SCRIBUSTEXT>")
	model.Walk(def.Children, func(b, _ *model.Block) bool {
		switch b.Kind {
		case model.Para, model.Heading, model.Code:
			text.WriteString("<p><span>" + office.Esc(strings.TrimSpace(model.BlockText(b))) + "</span></p>")
			return false
		case model.Table:
			text.WriteString("<p><span>" + office.Esc(model.BlockText(b)) + "</span></p>")
			return false
		}
		return true
	})
	text.WriteString("</SCRIBUSTEXT>")
	w.notes = append(w.notes, "   "+newEl("Note").a("Master", mark).a("NStyle", "Default").a("Text", text.String()).empty()+"\n")
	s.add(newEl("MARK").a("label", mark).a("type", "4").empty())
}

// picture sets a picture in the text: an inline picture frame.
func (s *story) picture(in *model.Inline) {
	w := s.w
	fw, fh := s.pictureSize(in)
	w.inID++
	w.inline = append(w.inline, w.imageObj("FRAMEOBJECT", w.nextID(), w.inID, 0, 0, fw, fh, "", in.URL, in.Text, in.Linked()))
	s.add(newEl("ITEXT").a("Unicode", "25").i("COBJ", w.inID).empty())
}

// pictureSize is the size a picture is set at: its width= (and
// height=), else its own size at 96 pixels an inch; never wider than
// the frame.
func (s *story) pictureSize(in *model.Inline) (float64, float64) {
	pw, ph := 200.0, 150.0
	if data, ok := s.w.b.Files[in.URL]; ok {
		if cfg, _, err := image.DecodeConfig(bytes.NewReader(data)); err == nil && cfg.Width > 0 {
			pw, ph = float64(cfg.Width)*0.75, float64(cfg.Height)*0.75
		}
	}
	ratio := ph / pw
	if v := in.Attr.Get("width"); v != "" {
		if strings.HasSuffix(v, "%") {
			if f, err := strconv.ParseFloat(strings.TrimSuffix(v, "%"), 64); err == nil {
				pw = s.width * f / 100
				ph = pw * ratio
			}
		} else if f, err := units.ParseLength(v); err == nil && f > 0 {
			pw = f
			ph = pw * ratio
		}
	}
	if v := in.Attr.Get("height"); v != "" {
		if f, err := units.ParseLength(v); err == nil && f > 0 {
			ph = f
		}
	}
	if room := s.width - 4; pw > room && room > 0 { // as tables: what does not fit stops the frame
		ph = ph * room / pw
		pw = room
	}
	return math.Round(pw*100) / 100, math.Round(ph*100) / 100
}

// cell is a table cell: its blocks, and how far it spans.
type cell struct {
	blocks           []*model.Block
	colspan, rowspan int
	covered          bool
	background       string
}

func pipeCells(b *model.Block) [][]cell {
	var rows [][]cell
	for r, row := range b.Rows {
		var cs []cell
		for k, c := range row {
			p := &model.Block{Kind: model.Para, Inlines: c}
			if k < len(b.Align) && b.Align[k] != "" {
				p.Attr.Set("align", b.Align[k])
			}
			if r == 0 && b.Header {
				p.Attr.Classes = []string{"TableHeading"}
			}
			cs = append(cs, cell{blocks: []*model.Block{p}, colspan: 1, rowspan: 1})
		}
		rows = append(rows, cs)
	}
	return rows
}

// grid writes a grid table: cells that hold blocks and span.
func (s *story) grid(b *model.Block, c ctx) {
	var rows [][]cell
	var widths []float64
	for _, v := range strings.Fields(b.Attr.Get("columns")) {
		if f, err := units.ParseLength(v); err == nil {
			widths = append(widths, f)
		}
	}
	occupied := map[[2]int]bool{}
	for r, row := range b.Children {
		var cs []cell
		col := 0
		for _, k := range row.Children {
			for occupied[[2]int{r, col}] {
				cs = append(cs, cell{covered: true})
				col++
			}
			cl := cell{blocks: k.Children, colspan: atoi(k.Attr.Get("colspan"), 1), rowspan: atoi(k.Attr.Get("rowspan"), 1),
				background: k.Attr.Get("background")}
			for dr := 0; dr < cl.rowspan; dr++ {
				for dc := 0; dc < cl.colspan; dc++ {
					if dr > 0 || dc > 0 {
						occupied[[2]int{r + dr, col + dc}] = true
					}
				}
			}
			cs = append(cs, cl)
			for dc := 1; dc < cl.colspan; dc++ {
				cs = append(cs, cell{covered: true})
			}
			col += cl.colspan
		}
		for occupied[[2]int{r, col}] {
			cs = append(cs, cell{covered: true})
			col++
		}
		rows = append(rows, cs)
	}
	s.table(rows, widths, atoi(b.Attr.Get("header-rows"), 0) > 0, c)
}

func atoi(s string, def int) int {
	if n, err := strconv.Atoi(s); err == nil && n > 0 {
		return n
	}
	return def
}

// table sets a table in the text: Scribus's table, an inline frame, its
// rows as tall as their text needs. A table taller than a frame is set
// as several, split between rows (Scribus does not break a table across
// frames, and sets nothing more once an item does not fit).
func (s *story) table(rows [][]cell, widths []float64, header bool, c ctx) {
	w := s.w
	ncol := 0
	for _, r := range rows {
		ncol = max(ncol, len(r))
	}
	if ncol == 0 {
		return
	}
	// a little narrower than the frame: what does not fit its width
	// stops it too
	total := s.width - c.ind - 4
	sum := 0.0
	for _, x := range widths {
		sum += x
	}
	switch {
	case len(widths) != ncol:
		widths = make([]float64, ncol)
		for i := range widths {
			widths[i] = math.Floor(total/float64(ncol)*100) / 100
		}
	case sum > total:
		for i := range widths {
			widths[i] = math.Floor(widths[i]*total/sum*100) / 100
		}
	}
	body := w.sheet.Resolve(style.Paragraph, "Normal")
	line := lineSpacing(body)
	heights := make([]float64, len(rows))
	reach := make([]int, len(rows)) // the last row a row's spans reach
	for r, row := range rows {
		h := line + 4
		reach[r] = r
		for k, cl := range row {
			if cl.covered {
				continue
			}
			cw := 0.0
			for d := 0; d < cl.colspan && k+d < ncol; d++ {
				cw += widths[k+d]
			}
			h = max(h, textHeight(cl.blocks, cw-4, sizeOf(body), line)/float64(cl.rowspan)+5)
			reach[r] = max(reach[r], r+cl.rowspan-1)
		}
		heights[r] = math.Ceil(h)
	}
	room := s.height * 0.9
	for start := 0; start < len(rows); {
		end, h, far := start, 0.0, start
		for end < len(rows) {
			far = max(far, reach[end])
			h += heights[end]
			end++
			if far < end && end < len(rows) && room > 0 && h+heights[end] > room {
				break
			}
		}
		s.tablePart(rows[start:end], heights[start:end], widths, ncol)
		start = end
	}
	s.end(orNormal(c.style), indentOf(c), nil)
	_ = header
}

// tablePart writes rows as one Scribus table set in the text.
func (s *story) tablePart(rows [][]cell, heights, widths []float64, ncol int) {
	w := s.w
	var cells strings.Builder
	var areas []string
	for r, row := range rows {
		for k, cl := range row {
			if cl.covered {
				continue
			}
			cw := 0.0
			for d := 0; d < cl.colspan && k+d < ncol; d++ {
				cw += widths[k+d]
			}
			if cl.colspan > 1 || cl.rowspan > 1 {
				areas = append(areas, strconv.Itoa(r), strconv.Itoa(k), strconv.Itoa(min(cl.rowspan, len(rows)-r)),
					strconv.Itoa(cl.colspan))
			}
			st := w.newStory()
			st.width = cw - 4
			st.blocks(cl.blocks, ctx{})
			e := newEl("Cell").i("Row", r).i("Column", k).a("Style", "").a("TextColumns", "1").a("TextColGap", "0").
				a("TextDistLeft", "0").a("TextDistTop", "0").a("TextDistBottom", "0").a("TextDistRight", "0").
				a("TextVertAlign", "0").a("Flop", "0")
			if cl.background != "" {
				e.a("FillColor", w.color(cl.background)).a("FillShade", "100")
			} else {
				e.a("FillColor", "None").a("FillShade", "100")
			}
			e.a("LeftPadding", "2").a("RightPadding", "2").a("TopPadding", "2").a("BottomPadding", "2")
			cells.WriteString("    " + e.open() + "\n" + border() + st.text() + "\n    </Cell>\n")
		}
	}
	tw, th := 0.0, 0.0
	var ws, hs []string
	for _, x := range widths {
		tw += x
		ws = append(ws, num(x))
	}
	for _, x := range heights {
		th += x
		hs = append(hs, num(x))
	}
	w.inID++
	e := newEl("FRAMEOBJECT").i("InID", w.inID).a("XPOS", "0").a("YPOS", "0").a("OwnPage", "0").i("ItemID", w.nextID()).
		a("PTYPE", "16").f("WIDTH", tw).f("HEIGHT", th).a("FRTYPE", "0").a("CLIPEDIT", "0").a("PWIDTH", "0").
		i("Rows", len(rows)).i("Columns", ncol).a("RowHeights", strings.Join(hs, " ")).
		a("ColumnWidths", strings.Join(ws, " ")).a("CellAreas", strings.Join(areas, " ")).a("TableStyle", "").
		a("path", rect(tw, th)).a("copath", rect(tw, th)).a("isInline", "1").a("LAYER", "0")
	w.inline = append(w.inline, "  "+e.open()+"\n   "+newEl("TableData").a("Style", "").a("FillColor", "None").
		a("FillShade", "100").open()+"\n"+cells.String()+"   </TableData>\n  </FRAMEOBJECT>\n")
	s.add(newEl("ITEXT").a("Unicode", "25").i("COBJ", w.inID).empty())
}

// border is a cell's thin grey border on each side.
func border() string {
	var b strings.Builder
	for _, side := range []string{"TableBorderLeft", "TableBorderRight", "TableBorderTop", "TableBorderBottom"} {
		b.WriteString("     " + newEl(side).a("Width", "0.5").open() + newEl("TableBorderLine").a("Width", "0.5").
			a("PenStyle", "1").a("Color", "Black").a("Shade", "60").empty() + "</" + side + ">\n")
	}
	return b.String()
}

// textHeight guesses how tall blocks are set in a width: half an em a
// character.
func textHeight(bs []*model.Block, width, size, line float64) float64 {
	h := 0.0
	model.Walk(bs, func(b *model.Block, _ *model.Block) bool {
		switch b.Kind {
		case model.Para, model.Heading:
			chars := float64(len([]rune(model.PlainText(b.Inlines))))
			h += math.Max(1, math.Ceil(chars*size*0.55/math.Max(width, 10))) * line
			return false
		case model.Code:
			h += float64(strings.Count(b.Text, "\n")+1) * line
			return false
		case model.Table:
			h += float64(len(b.Rows)) * line * 1.5
			return false
		}
		return true
	})
	return h
}
