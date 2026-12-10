package doc

import (
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/style"
	"github.com/LaPingvino/inquire/units"
)

// ctx is where blocks are written: the style plain paragraphs take, and
// whether they are in a table's cell.
type ctx struct {
	plain  string
	inCell bool
}

// cstate are the properties a run of text gets from the inlines around it.
type cstate struct {
	bold, italic, strike, under bool
	iss                         byte // 1 superscript, 2 subscript
	cstyle                      int  // a character style's istd (0: none)
	mono                        bool
	font, color                 string
	size                        float64
}

// chpx is a run's properties as sprms.
func (w *writer) chpx(c cstate) []byte {
	var g grpprl
	if c.cstyle != 0 {
		g.w(sprmCIstd, c.cstyle)
	}
	switch {
	case c.mono:
		ftc(&g, w.font(monoFont))
	case c.font != "":
		ftc(&g, w.font(c.font))
	}
	if c.size > 0 {
		g.w(sprmCHps, int(c.size*2+0.5))
	}
	for _, f := range []struct {
		op uint16
		on bool
	}{{sprmCFBold, c.bold}, {sprmCFItalic, c.italic}, {sprmCFStrike, c.strike}, {sprmCKul, c.under}} {
		if f.on {
			g.b(f.op, 1)
		}
	}
	if c.iss != 0 {
		g.b(sprmCIss, c.iss)
	}
	if c.color != "" {
		color(&g, c.color)
	}
	return g
}

// paraStyle is the istd of a paragraph's style: a heading's its
// level's, or its class's (with the level as its outline level, see
// direct).
func (w *writer) paraStyle(bl *model.Block, c ctx) int {
	if bl.Kind == model.Heading && bl.Attr.Style() == "" {
		return w.styles.para("Heading" + strconv.Itoa(min(max(bl.Level, 1), 9)))
	}
	if s := bl.Attr.Style(); s != "" {
		return w.styles.para(s)
	}
	if c.plain != "" {
		return w.styles.para(c.plain)
	}
	return 0
}

// direct are a block's own paragraph properties, from its attributes
// (named as styles.toml's properties).
func (w *writer) direct(bl *model.Block) []byte {
	var p style.Props
	a := bl.Attr
	if v := a.Get("align"); v != "" {
		p.Align = &v
	}
	for _, l := range []struct {
		key string
		dst **units.Length
	}{{"space-before", &p.SpaceBefore}, {"space-after", &p.SpaceAfter}, {"indent-left", &p.IndentLeft},
		{"indent-right", &p.IndentRight}, {"indent-first", &p.IndentFirst}} {
		if v := a.Get(l.key); v != "" {
			if f, err := units.ParseLength(v); err == nil {
				x := units.Length(f)
				*l.dst = &x
			}
		}
	}
	for _, f := range []struct {
		key string
		dst **bool
	}{{"keep-with-next", &p.KeepWithNext}, {"page-break-before", &p.PageBreakBefore}} {
		if v, err := strconv.ParseBool(a.Get(f.key)); err == nil {
			*f.dst = &v
		}
	}
	if bl.Kind == model.Heading && a.Style() != "" {
		lvl := min(max(bl.Level, 1), 9)
		p.OutlineLevel = &lvl
	}
	var g grpprl
	paraSprms(&g, p)
	return g
}

// para writes a paragraph.
func (w *writer) para(istd int, g []byte, ins []model.Inline, c ctx) {
	w.inlines(ins, cstate{})
	w.endPara(istd, g, c)
}

func (w *writer) endPara(istd int, g []byte, c ctx) {
	if c.inCell {
		var t grpprl
		t.b(sprmPFInTable, 1)
		g = append(t, g...)
	}
	w.mark(chPara, istd, g)
}

// blocks writes blocks.
//
//nolint:gocyclo // one case a kind of block
func (w *writer) blocks(bs []*model.Block, c ctx) {
	for _, bl := range bs {
		switch bl.Kind {
		case model.Para, model.Heading:
			w.para(w.paraStyle(bl, c), w.direct(bl), bl.Inlines, c)
		case model.List:
			w.list(bl, nil, 0, c)
		case model.Quote:
			w.blocks(bl.Children, ctx{plain: "Quote", inCell: c.inCell})
		case model.Code:
			if strings.HasPrefix(bl.Lang, "=") {
				continue
			}
			code := w.styles.para("Code")
			for _, line := range strings.Split(strings.TrimSuffix(bl.Text, "\n"), "\n") {
				w.str(line, nil)
				w.endPara(code, nil, c)
			}
		case model.Table:
			w.table(bl, c)
		case model.Break:
			var g grpprl
			g.b(sprmPJc80, 1)
			w.para(w.paraStyle(bl, c), g, []model.Inline{model.T("* * *")}, c)
		case model.Div:
			switch {
			case w.isRegion(bl):
			case bl.Attr.Get("table") == "grid":
				w.grid(bl, c)
			default:
				w.blocks(bl.Children, c)
			}
		case model.Footnote, model.Pause, model.Item, model.Raw:
		}
	}
}

// inlines writes inlines with the run properties around them.
//
//nolint:gocyclo,funlen // one case a kind of inline
func (w *writer) inlines(ins []model.Inline, c cstate) {
	for _, in := range ins {
		switch in.Kind {
		case model.Text:
			w.str(in.Text, w.chpx(c))
		case model.SoftBreak:
			w.str(" ", w.chpx(c))
		case model.HardBreak:
			w.put([]uint16{chLineBreak}, w.chpx(c))
		case model.Emph:
			d := c
			d.italic = true
			w.inlines(in.Children, d)
		case model.Strong:
			d := c
			d.bold = true
			w.inlines(in.Children, d)
		case model.Strike:
			d := c
			d.strike = true
			w.inlines(in.Children, d)
		case model.Sub, model.Sup:
			d := c
			d.iss = map[bool]byte{true: 2, false: 1}[in.Kind == model.Sub]
			w.inlines(in.Children, d)
		case model.CodeSpan:
			d := c
			d.mono = true
			w.str(in.Text, w.chpx(d))
		case model.Span:
			w.inlines(in.Children, w.span(in, c))
		case model.Link:
			w.link(in, c)
		case model.Image:
			w.picture(in, c)
		case model.NoteRef:
			w.noteRef(in.Text, c)
		case model.Field:
			w.fieldInline(in.Text, c)
		case model.Insert, model.Mark:
			w.inlines(in.Children, c)
		case model.Delete:
			if w.opt.ShowChanges {
				d := c
				d.strike = true
				w.inlines(in.Children, d)
			}
		case model.Comment:
			if w.opt.ShowChanges {
				who := in.Attr.Get("author")
				if who != "" {
					who += ": "
				}
				d := c
				d.italic = true
				w.str("["+who+in.Text+"]", w.chpx(d))
			}
		case model.RawInline:
		}
	}
}

// span is the run properties a span gives: its class a character style
// (underline as underlining), its attributes direct formatting.
func (w *writer) span(in model.Inline, c cstate) cstate {
	switch cl := in.Attr.Style(); cl {
	case "":
	case "underline", "ul":
		c.under = true
	default:
		c.cstyle = w.styles.char(cl)
	}
	a := in.Attr
	if v := a.Get("font"); v != "" {
		c.font, c.mono = v, false
	}
	if v := a.Get("size"); v != "" {
		if f, err := units.ParseLength(v); err == nil {
			c.size = f
		}
	}
	if v := a.Get("color"); v != "" {
		c.color = v
	}
	if v, err := strconv.ParseBool(a.Get("underline")); err == nil {
		c.under = v
	}
	return c
}

// link writes a HYPERLINK field, its text the result.
func (w *writer) link(in model.Inline, c cstate) {
	code := `HYPERLINK "` + strings.ReplaceAll(in.URL, `"`, "%22") + `"`
	if anchor, ok := strings.CutPrefix(in.URL, "#"); ok {
		code = `HYPERLINK \l "` + anchor + `"`
	}
	w.field(code, 88, w.chpx(c), func() {
		d := c
		d.cstyle = w.styles.char("Hyperlink")
		w.inlines(in.Children, d)
	})
}

// noteRef writes a footnote's reference mark (in the main text; its
// label elsewhere).
func (w *writer) noteRef(label string, c cstate) {
	if _, ok := w.notes[label]; !ok || w.story != storyMain {
		w.str(label, w.chpx(c))
		return
	}
	w.noteOrder = append(w.noteOrder, label)
	w.noteRefs = append(w.noteRefs, w.cp())
	d := c
	d.cstyle, d.iss = w.styles.char("FootnoteReference"), 1
	w.special(chNoteRef, w.chpx(d))
}

// fieldInline writes the page number and page count as fields, other
// fields as their values.
func (w *writer) fieldInline(name string, c cstate) {
	switch name {
	case "page":
		w.field("PAGE", 33, w.chpx(c), func() { w.str("1", w.chpx(c)) })
	case "pages":
		w.field("NUMPAGES", 26, w.chpx(c), func() { w.str("1", w.chpx(c)) })
	default:
		if v, ok := w.b.Field(name); ok {
			w.str(v, w.chpx(c))
		} else {
			w.str("{{"+name+"}}", w.chpx(c))
		}
	}
}

// listDef is a list as LST and LFO: its levels' kinds, its start.
type listDef struct {
	ordered [9]bool
	start   int
}

// list writes a list: its items' first paragraphs numbered (ilfo from 1,
// one a top-level list), their other blocks indented with them.
func (w *writer) list(bl *model.Block, def *listDef, depth int, c ctx) {
	if def == nil {
		def = &listDef{start: max(bl.Start, 1)}
		var walk func(l *model.Block, d int)
		seen := [9]bool{}
		walk = func(l *model.Block, d int) {
			if d < 9 && !seen[d] {
				seen[d], def.ordered[d] = true, l.Ordered
			}
			for _, it := range l.Children {
				for _, k := range it.Children {
					if k.Kind == model.List {
						walk(k, d+1)
					}
				}
			}
		}
		walk(bl, 0)
		w.lists = append(w.lists, def)
	}
	ilfo := 0
	for i, d := range w.lists {
		if d == def {
			ilfo = i + 1
		}
	}
	lvl := min(depth, 8)
	indent := 720 * (lvl + 1)
	for _, it := range bl.Children {
		numbered := false
		for _, k := range it.Children {
			switch {
			case k.Kind == model.List:
				w.list(k, def, depth+1, c)
			case !numbered && (k.Kind == model.Para || k.Kind == model.Heading):
				numbered = true
				var g grpprl
				g.b(sprmPIlvl, byte(lvl)) // the level first: LibreOffice takes the list at the level it has
				g.w(sprmPIlfo, ilfo)
				g.w(sprmPDxaLeft80, indent)
				g.w(sprmPDxaLeft180, -360)
				g = append(g, w.direct(k)...)
				w.para(w.paraStyle(k, c), g, k.Inlines, c)
			case k.Kind == model.Para:
				var g grpprl
				g.w(sprmPDxaLeft80, indent)
				w.para(w.paraStyle(k, c), g, k.Inlines, c)
			default:
				w.blocks([]*model.Block{k}, c)
			}
		}
		if !numbered && len(it.Children) == 0 {
			var g grpprl
			g.b(sprmPIlvl, byte(lvl))
			g.w(sprmPIlfo, ilfo)
			w.para(0, g, nil, c)
		}
	}
}
