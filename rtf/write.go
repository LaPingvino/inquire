package rtf

import (
	"bytes"
	le "encoding/binary"
	"encoding/hex"
	"image"
	_ "image/gif" // pictures' sizes
	"image/png"
	"io"
	"math"
	"strconv"
	"strings"

	_ "image/jpeg" // pictures' sizes

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/images"
	mf "github.com/LaPingvino/inquire/metafile"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/style"
)

// Options change how a document is written.
type Options struct {
	// ShowChanges keeps tracked changes as RTF revisions (\revised,
	// \deleted) and comments in brackets instead of accepting the
	// changes and leaving comments out.
	ShowChanges bool
}

// The fonts: the body's, and a fixed-width one for code.
const (
	monoFont = "Courier New"
	textW    = 9360 // twips: a letter page's text width, for table columns
)

type listDef struct {
	ordered [9]bool
	number  [9]string // model.Block.Number
	marker  [9]string
	start   [9]int
	bullet  [9]string // a bullet of its own ("" the usual)
	name    string    // a named list's name (\listname)
}

// bulletOr is level d's bullet: its own (a glyph that needs a symbol
// font InQuire does not write: the usual one), else •.
func (l *listDef) bulletOr(d int) string {
	if b := []rune(l.bullet[d]); len(b) == 1 {
		return string(b)
	}
	return "•"
}

// rtfNfc are the lists' numberings as \levelnfc.
var rtfNfc = map[string]string{model.Decimal: "0", model.UpperRoman: "1", model.LowerRoman: "2",
	model.UpperAlpha: "3", model.LowerAlpha: "4"}

type writer struct {
	b     *bundle.Bundle
	opt   Options
	out   []byte
	notes map[string]*model.Block
	fonts []string

	paraStyles []string // by number
	charStyles []string // by number - 10
	lists      []listDef
	// lsOf is each top-level list's \ls (from 0): a named list going on
	// from an earlier one takes that one's, so the numbering goes on
	lsOf map[*model.Block]int
	nums *model.Numbers
}

// Write writes the document as RTF.
func Write(b *bundle.Bundle, w io.Writer, opt Options) error {
	wr := &writer{b: b, opt: opt, notes: map[string]*model.Block{}, paraStyles: []string{"Normal"}}
	wr.fonts = []string{wr.fontOf(style.Paragraph, "Normal"), monoFont}
	model.Walk(b.Doc.Blocks, func(bl, _ *model.Block) bool {
		if bl.Kind == model.Footnote {
			wr.notes[bl.Label] = bl
		}
		return true
	})
	wr.blocks(b.Doc.Blocks, "")
	body := wr.out
	wr.out = nil
	wr.header()
	wr.out = append(wr.out, body...)
	wr.out = append(wr.out, "}\n"...)
	_, err := w.Write(wr.out)
	return err
}

func (wr *writer) s(parts ...string) {
	for _, p := range parts {
		wr.out = append(wr.out, p...)
	}
}

func (wr *writer) text(t string) { wr.out = appendText(wr.out, t) }

func (wr *writer) fontOf(fam, name string) string {
	if p := wr.b.Styles.Resolve(fam, name); p.Font != nil && *p.Font != "" {
		return *p.Font
	}
	return "Noto Sans"
}

func (wr *writer) font(name string) int {
	for i, f := range wr.fonts {
		if strings.EqualFold(f, name) {
			return i
		}
	}
	wr.fonts = append(wr.fonts, name)
	return len(wr.fonts) - 1
}

// header is everything before the text: the tables and the info.
func (wr *writer) header() {
	sheet := wr.stylesheet() // first: it may add fonts
	wr.s(`{\rtf1\ansi\ansicpg1252\deff0\uc1`, "\n", `{\fonttbl`)
	for i, f := range wr.fonts {
		fam := `\fswiss`
		if f == monoFont {
			fam = `\fmodern`
		}
		wr.s(`{\f`, strconv.Itoa(i), fam, `\fcharset0 `)
		wr.text(f)
		wr.s(";}")
	}
	wr.s("}\n", `{\colortbl;\red0\green0\blue0;\red5\green99\blue193;}`, "\n")
	wr.out = append(wr.out, sheet...)
	wr.listTables()
	m := wr.b.Meta
	if m.Title != "" || m.Author != "" {
		wr.s(`{\info`)
		if m.Title != "" {
			wr.s(`{\title `)
			wr.text(m.Title)
			wr.s("}")
		}
		if m.Author != "" {
			wr.s(`{\author `)
			wr.text(m.Author)
			wr.s("}")
		}
		wr.s("}\n")
	}
	wr.s(`\paperw12240\paperh15840\margl1440\margr1440\margt1440\margb1440\widowctrl`, "\n")
}

// stylesheet is the styles the text uses.
func (wr *writer) stylesheet() []byte {
	saved := wr.out
	wr.out = nil
	wr.s(`{\stylesheet`, "\n")
	for n, name := range wr.paraStyles {
		wr.s(`{\s`, strconv.Itoa(n))
		if n > 0 {
			wr.s(`\sbasedon0\snext0`)
		}
		wr.s(wr.paraProps(name), wr.charProps(style.Paragraph, name), " ")
		wr.text(styleTitle(name))
		wr.s(";}\n")
	}
	for n, name := range wr.charStyles {
		wr.s(`{\*\cs`, strconv.Itoa(n+10), `\additive`, wr.charProps(style.Character, name), " ")
		wr.text(name)
		wr.s(";}\n")
	}
	wr.s("}\n")
	out := wr.out
	wr.out = saved
	return out
}

// styleTitle is a style's name in the file: Word's for headings.
func styleTitle(name string) string {
	if n, ok := strings.CutPrefix(name, "Heading"); ok && len(n) == 1 && n[0] >= '1' && n[0] <= '6' {
		return "heading " + n
	}
	return name
}

func (wr *writer) listTables() {
	if len(wr.lists) == 0 {
		return
	}
	wr.s(`{\*\listtable`, "\n")
	for i, l := range wr.lists {
		id := strconv.Itoa(i + 1)
		wr.s(`{\list\listtemplateid`, id, `\listsimple0`)
		for d := 0; d < 9; d++ {
			start := max(l.start[d], 1)
			wr.s(`{\listlevel\levelnfc`)
			if l.ordered[d] {
				nfc := rtfNfc[l.number[d]]
				text := `{\leveltext\'02\'0` + strconv.Itoa(d) + `.;}{\levelnumbers\'01;}`
				switch l.marker[d] {
				case ")":
					text = `{\leveltext\'02\'0` + strconv.Itoa(d) + `);}{\levelnumbers\'01;}`
				case "()":
					text = `{\leveltext\'03(\'0` + strconv.Itoa(d) + `);}{\levelnumbers\'02;}`
				}
				wr.s(nfc, `\levelnfcn`, nfc, `\leveljc0\levelfollow0\levelstartat`, strconv.Itoa(start), text)
			} else {
				wr.s(`23\levelnfcn23\leveljc0\levelfollow0\levelstartat1{\leveltext\'01`, string(appendText(nil, l.bulletOr(d))), `;}{\levelnumbers;}`)
			}
			wr.s(`\fi-360\li`, strconv.Itoa(360*(d+1)), "}")
		}
		wr.s(`{\listname `, string(appendText(nil, strings.ReplaceAll(l.name, ";", "_"))), `;}\listid`, id, "}\n")
	}
	wr.s("}\n", `{\*\listoverridetable`)
	for i := range wr.lists {
		id := strconv.Itoa(i + 1)
		wr.s(`{\listoverride\listid`, id, `\listoverridecount0\ls`, id, "}")
	}
	wr.s("}\n")
}

func twips(pt float64) string { return strconv.Itoa(int(pt*20 + 0.5*sign(pt))) }

func sign(v float64) float64 {
	if v < 0 {
		return -1
	}
	return 1
}

// paraProps are a paragraph style's paragraph properties.
func (wr *writer) paraProps(name string) string {
	p := wr.b.Styles.Resolve(style.Paragraph, name)
	outline := ""
	if n, ok := strings.CutPrefix(name, "Heading"); ok && len(n) == 1 && n[0] >= '1' && n[0] <= '6' {
		outline = `\outlinelevel` + strconv.Itoa(int(n[0]-'1'))
	}
	return outline + paraWords(p)
}

// direct are the paragraph properties a block sets on itself, as
// attributes named as styles.toml's (align, space-before, indent-left,
// keep-with-next, page-break-before…), after its style's.
func direct(a model.Attr) string {
	p, _ := style.Direct(a, false)
	return paraWords(p)
}

// paraWords are paragraph properties as RTF's control words.
func paraWords(p style.Props) string {
	var sb strings.Builder
	if p.Align != nil {
		sb.WriteString(map[string]string{"center": `\qc`, "right": `\qr`, "justify": `\qj`}[*p.Align])
	}
	for _, l := range []struct {
		word string
		v    interface{ Pt() float64 }
		set  bool
	}{{`\sb`, p.SpaceBefore, p.SpaceBefore != nil}, {`\sa`, p.SpaceAfter, p.SpaceAfter != nil},
		{`\li`, p.IndentLeft, p.IndentLeft != nil}, {`\ri`, p.IndentRight, p.IndentRight != nil},
		{`\fi`, p.IndentFirst, p.IndentFirst != nil}} {
		if l.set {
			sb.WriteString(l.word + twips(l.v.Pt()))
		}
	}
	if p.KeepWithNext != nil && *p.KeepWithNext {
		sb.WriteString(`\keepn`)
	}
	if p.PageBreakBefore.On() { // (a side: a plain page break)
		sb.WriteString(`\pagebb`)
	}
	if p.Align != nil && *p.Align == "left" {
		sb.WriteString(`\ql`)
	}
	return sb.String()
}

// charProps are a style's character properties.
func (wr *writer) charProps(fam, name string) string {
	p := wr.b.Styles.Resolve(fam, name)
	var sb strings.Builder
	switch {
	case p.Mono != nil && *p.Mono:
		sb.WriteString(`\f1`)
	case p.Font != nil && *p.Font != "":
		sb.WriteString(`\f` + strconv.Itoa(wr.font(*p.Font)))
	}
	if p.Size != nil {
		sb.WriteString(`\fs` + strconv.Itoa(int(p.Size.Pt()*2+0.5)))
	}
	for _, f := range []struct {
		word string
		v    *bool
	}{{`\b`, p.Bold}, {`\i`, p.Italic}, {`\ul`, p.Underline}, {`\strike`, p.Strike}} {
		if f.v != nil && *f.v {
			sb.WriteString(f.word)
		}
	}
	return sb.String()
}

// paraStyle is a paragraph style's number, added when new.
func (wr *writer) paraStyle(name string) int {
	for i, n := range wr.paraStyles {
		if n == name {
			return i
		}
	}
	wr.paraStyles = append(wr.paraStyles, name)
	return len(wr.paraStyles) - 1
}

func (wr *writer) charStyle(name string) int {
	for i, n := range wr.charStyles {
		if n == name {
			return i + 10
		}
	}
	wr.charStyles = append(wr.charStyles, name)
	return len(wr.charStyles) - 1 + 10
}

// open starts a paragraph in a style, with more paragraph properties.
func (wr *writer) open(name, extra string) {
	n := wr.paraStyle(name)
	wr.s(`{\pard\plain\s`, strconv.Itoa(n), wr.paraProps(name), extra, wr.charProps(style.Paragraph, name), " ")
}

func (wr *writer) para(name, extra string, ins []model.Inline) {
	wr.open(name, extra)
	wr.inlines(ins)
	wr.s(`\par}`, "\n")
}

// blocks writes blocks; inQuote is the style quoted paragraphs take.
//
//nolint:gocyclo // one case a kind of block
func (wr *writer) blocks(bs []*model.Block, quote string) {
	for _, bl := range bs {
		switch bl.Kind {
		case model.Para:
			name := bl.Attr.Style()
			if name == "" {
				name = "Normal"
				if quote != "" {
					name = quote
				}
			}
			wr.para(name, direct(bl.Attr), bl.Inlines)
		case model.Heading:
			name := "Heading" + strconv.Itoa(min(max(bl.Level, 1), 6))
			extra := direct(bl.Attr)
			if c := bl.Attr.Style(); c != "" { // a heading of a style of its own keeps its level
				name, extra = c, `\outlinelevel`+strconv.Itoa(min(max(bl.Level, 1), 9)-1)+extra
			}
			wr.para(name, extra, bl.Inlines)
		case model.List:
			wr.list(bl, wr.lsFor(bl), 0)
		case model.Quote:
			wr.blocks(bl.Children, "Quote")
		case model.Code:
			if bl.Lang == "=rtf" {
				wr.s(bl.Text, "\n")
				continue
			}
			if strings.HasPrefix(bl.Lang, "=") {
				continue
			}
			for _, line := range strings.Split(strings.TrimSuffix(bl.Text, "\n"), "\n") {
				wr.open("Code", "")
				wr.text(line)
				wr.s(`\par}`, "\n")
			}
		case model.Raw:
			if bl.Lang == "rtf" {
				wr.s(bl.Text, "\n")
			}
		case model.Table:
			wr.table(bl)
		case model.Break:
			wr.para("Normal", `\qc`, []model.Inline{model.T("* * *")})
		case model.Div:
			wr.blocks(bl.Children, quote)
		case model.Footnote, model.Pause, model.Item:
		}
	}
}

// lsFor is the \ls (from 0) a top-level list is written with: a new
// one, or, for a named list going on from an earlier one of its name,
// that one's (docs/DESIGN.md §3.9).
func (wr *writer) lsFor(bl *model.Block) int {
	if wr.lsOf == nil {
		wr.lsOf, wr.nums = map[*model.Block]int{}, wr.b.Numbers()
	}
	if prev := wr.nums.Continues[bl]; prev != nil && bl.Start == wr.nums.Expected[bl] {
		if n, ok := wr.lsOf[prev]; ok {
			wr.lsOf[bl] = n
			return n
		}
	}
	wr.lsOf[bl] = len(wr.lists)
	return len(wr.lists)
}

// listDefOf is a top-level list's definition: each level as the first
// list at its depth says, and the list's name.
func listDefOf(bl *model.Block) listDef {
	var def listDef
	set := [9]bool{}
	var walk func(l *model.Block, d int)
	walk = func(l *model.Block, d int) {
		if d < 9 && !set[d] {
			set[d], def.ordered[d], def.number[d], def.marker[d], def.start[d] = true, l.Ordered, l.Number, l.Marker, l.Start
			if l.Attr.Get("bullet-font") == "" {
				def.bullet[d] = l.Attr.Get("bullet")
			}
		}
		for _, it := range l.Children {
			for _, c := range it.Children {
				if c.Kind == model.List {
					walk(c, d+1)
				}
			}
		}
	}
	walk(bl, 0)
	def.name = model.ListName(bl)
	return def
}

// list writes a list as \ls n (one a top-level list), its items'
// further paragraphs joined to their first by line breaks.
func (wr *writer) list(bl *model.Block, n, depth int) {
	if depth == 0 && n == len(wr.lists) {
		wr.lists = append(wr.lists, listDefOf(bl))
	}
	d := min(depth, 8)
	num := max(bl.Start, 1)
	for i, it := range bl.Children {
		mark := `\u8226 ?`
		if c := []rune(bl.Attr.Get("bullet")); len(c) == 1 && bl.Attr.Get("bullet-font") == "" {
			mark = string(appendText(nil, string(c)))
		}
		if bl.Ordered {
			mark = model.ListMark(bl, num+i)
		}
		extra := `\ls` + strconv.Itoa(n+1) + `\ilvl` + strconv.Itoa(d) + `\li` + strconv.Itoa(360*(d+1)) + `\fi-360`
		var ins []model.Inline
		var rest []*model.Block
		for _, c := range it.Children {
			switch {
			case c.Kind == model.List:
				rest = append(rest, c)
			case len(rest) == 0 && (c.Kind == model.Para || c.Kind == model.Heading):
				if len(ins) > 0 {
					ins = append(ins, model.Inline{Kind: model.HardBreak})
				}
				ins = append(ins, c.Inlines...)
			default:
				rest = append(rest, c)
			}
		}
		wr.open("Normal", extra)
		wr.s(`{\listtext\pard\plain `, mark, `\tab}`)
		wr.inlines(ins)
		wr.s(`\par}`, "\n")
		for _, c := range rest {
			if c.Kind == model.List {
				wr.list(c, n, depth+1)
			} else {
				wr.blocks([]*model.Block{c}, "")
			}
		}
	}
}

func (wr *writer) table(bl *model.Block) {
	cols := 0
	for _, r := range bl.Rows {
		cols = max(cols, len(r))
	}
	if cols == 0 {
		return
	}
	for ri, r := range bl.Rows {
		wr.s(`\trowd\trgaph108\trleft0`)
		if ri == 0 && bl.Header {
			wr.s(`\trhdr`)
		}
		for c := 1; c <= cols; c++ {
			wr.s(`\cellx`, strconv.Itoa(textW*c/cols))
		}
		wr.s("\n")
		for c := 0; c < cols; c++ {
			align := ""
			if c < len(bl.Align) {
				align = map[string]string{"center": `\qc`, "right": `\qr`}[bl.Align[c]]
			}
			wr.s(`\pard\plain\intbl`, align, " ")
			if c < len(r) {
				wr.inlines(r[c])
			}
			wr.s(`\cell`, "\n")
		}
		wr.s(`\row`, "\n")
	}
	wr.s(`\pard`, "\n")
}

// group writes inlines in a group that starts with control words.
func (wr *writer) group(words string, ins []model.Inline) {
	wr.s("{", words, " ")
	wr.inlines(ins)
	wr.s("}")
}

// inlines writes inlines.
//
//nolint:gocyclo,funlen // one case a kind of inline
func (wr *writer) inlines(ins []model.Inline) {
	for _, in := range ins {
		switch in.Kind {
		case model.Text:
			wr.text(in.Text)
		case model.SoftBreak:
			wr.s(" ")
		case model.HardBreak:
			wr.s(`\line `)
		case model.Emph:
			wr.group(`\i`, in.Children)
		case model.Strong:
			wr.group(`\b`, in.Children)
		case model.Strike:
			wr.group(`\strike`, in.Children)
		case model.Sub:
			wr.group(`\sub`, in.Children)
		case model.Sup:
			wr.group(`\super`, in.Children)
		case model.CodeSpan:
			wr.s(`{\f1 `)
			wr.text(in.Text)
			wr.s("}")
		case model.Span:
			switch c := in.Attr.Style(); {
			case c == "underline" || c == "ul":
				wr.group(`\ul`, in.Children)
			case c != "":
				wr.group(`\cs`+strconv.Itoa(wr.charStyle(c))+wr.charProps(style.Character, c), in.Children)
			default:
				wr.inlines(in.Children)
			}
		case model.Link:
			wr.link(in)
		case model.Image:
			wr.picture(in)
		case model.NoteRef:
			wr.note(in.Text)
		case model.Field:
			if v, ok := wr.b.Field(in.Text); ok {
				wr.text(v)
			} else {
				wr.text("{{" + in.Text + "}}")
			}
		case model.RawInline:
			if in.URL == "rtf" {
				wr.s(in.Text)
			}
		case model.Insert:
			if wr.opt.ShowChanges {
				wr.group(`\revised`, in.Children)
			} else {
				wr.inlines(in.Children)
			}
		case model.Delete:
			if wr.opt.ShowChanges {
				wr.group(`\deleted`, in.Children)
			}
		case model.Mark:
			wr.inlines(in.Children)
		case model.Comment:
			if wr.opt.ShowChanges {
				who := in.Attr.Get("author")
				if who != "" {
					who += ": "
				}
				wr.group(`\i`, []model.Inline{model.T("[" + who + in.Text + "]")})
			}
		}
	}
}

func (wr *writer) link(in model.Inline) {
	wr.s(`{\field{\*\fldinst{HYPERLINK `)
	if anchor, ok := strings.CutPrefix(in.URL, "#"); ok {
		wr.s(`\\l "`)
		wr.text(anchor)
	} else {
		wr.s(`"`)
		wr.text(in.URL)
	}
	wr.s(`"}}{\fldrslt{\ul\cf2 `)
	wr.inlines(in.Children)
	wr.s("}}}")
}

func (wr *writer) note(label string) {
	def := wr.notes[label]
	if def == nil {
		return
	}
	wr.s(`{\super\chftn}{\footnote\pard\plain{\super\chftn} `)
	saved := wr.out
	wr.out = nil
	wr.blocks(def.Children, "")
	body := bytes.TrimSuffix(wr.out, []byte("\n"))
	if b, ok := bytes.CutSuffix(body, []byte(`\par}`)); ok {
		body = append(b, '}') // no empty paragraph after the note's last
	}
	wr.out = append(saved, body...)
	wr.s("}")
}

// picture writes a picture: a PNG or JPEG as it is, an EMF or WMF as
// the metafile RTF takes, an SVM as its PNG drawing, another kind the raster path reads (GIF, SVG,
// …) as a PNG; one named by its address (not in the bundle) as an
// INCLUDEPICTURE field linking it, its description the field's result.
// Only one that cannot be read becomes its description.
func (wr *writer) picture(in model.Inline) {
	data, ok := wr.b.Files[in.URL]
	if !ok && images.IsRemote(in.URL) {
		wr.s(`{\field{\*\fldinst{INCLUDEPICTURE "`)
		wr.text(in.URL)
		wr.s(`" \\d}}{\fldrslt{`)
		wr.text(in.Text)
		wr.s("}}}")
		return
	}
	pict := rtfPict(data, in.URL)
	if pict.blip == "" {
		wr.text(model.PlainText(in.Children) + in.Text)
		return
	}
	wr.s(`{\*\shppict{\pict`, pict.blip, `\picw`, strconv.Itoa(pict.w), `\pich`, strconv.Itoa(pict.h),
		`\picwgoal`, strconv.Itoa(pict.wGoal), `\pichgoal`, strconv.Itoa(pict.hGoal), "\n")
	h := hex.EncodeToString(pict.data)
	for len(h) > 128 {
		wr.s(h[:128], "\n")
		h = h[128:]
	}
	wr.s(h, "}}")
}

// pict is a picture as RTF holds it: its blip keyword ("" if it cannot
// be written), its bytes, its size (\picw, \pich: pixels, or for a
// metafile hundredths of a millimetre) and its size shown, in twips.
type pict struct {
	blip         string
	data         []byte
	w, h         int
	wGoal, hGoal int
}

// rtfPict is a picture's bytes as RTF holds them.
func rtfPict(data []byte, name string) pict {
	if cfg, kind, err := image.DecodeConfig(bytes.NewReader(data)); err == nil && (kind == "png" || kind == "jpeg") {
		blip := map[string]string{"png": `\pngblip`, "jpeg": `\jpegblip`}[kind]
		return pict{blip, data, cfg.Width, cfg.Height, cfg.Width * 15, cfg.Height * 15}
	}
	if p, ok := metafile(data); ok {
		return p
	}
	if p, ok := metafilePNG(data); ok {
		return p
	}
	img, err := images.Decode(data, name) // GIF, SVG, BMP, …: drawn, as a PNG
	if err != nil {
		return pict{}
	}
	var buf bytes.Buffer
	if png.Encode(&buf, img) != nil {
		return pict{}
	}
	b := img.Bounds()
	return pict{`\pngblip`, buf.Bytes(), b.Dx(), b.Dy(), b.Dx() * 15, b.Dy() * 15}
}

// metafilePNG is a metafile RTF has no keyword for (an SVM, a WMF
// without its placeable header, an SVG) as its PNG drawing, shown at its own
// size.
func metafilePNG(data []byte) (pict, bool) {
	p := mf.Drawable(data)
	if p == nil {
		p = mf.DrawableSVG(data) // an SVG too: drawn with its text
	}
	if p == nil {
		return pict{}, false
	}
	drawing, err := p.StandIn(0)
	if err != nil {
		return pict{}, false
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(drawing))
	if err != nil {
		return pict{}, false
	}
	w, h := p.Bounds()
	return pict{`\pngblip`, drawing, cfg.Width, cfg.Height, int(math.Round(w * 20)), int(math.Round(h * 20))}, true
}

// metafile is an EMF (\emfblip) or a placeable WMF (\wmetafile8,
// without its placeable header, which RTF does not keep), sized from its
// header.
func metafile(data []byte) (pict, bool) {
	le32 := func(i int) int { return int(int32(le.LittleEndian.Uint32(data[i:]))) }
	le16 := func(i int) int { return int(int16(le.LittleEndian.Uint16(data[i:]))) }
	switch {
	case len(data) >= 88 && le32(0) == 1 && string(data[40:44]) == " EMF":
		// rclFrame: the picture's bounds in hundredths of a millimetre
		w, h := le32(32)-le32(24), le32(36)-le32(28)
		if w <= 0 || h <= 0 {
			return pict{}, false
		}
		return pict{`\emfblip`, data, w, h, w * 1440 / 2540, h * 1440 / 2540}, true
	case len(data) >= 22+18 && le.LittleEndian.Uint32(data) == 0x9AC6CDD7:
		inch := int(le.LittleEndian.Uint16(data[14:]))
		w, h := le16(10)-le16(6), le16(12)-le16(8)
		if inch <= 0 || w <= 0 || h <= 0 {
			return pict{}, false
		}
		// MM_ANISOTROPIC; \picw, \pich in hundredths of a millimetre
		return pict{`\wmetafile8`, data[22:], w * 2540 / inch, h * 2540 / inch, w * 1440 / inch, h * 1440 / inch}, true
	}
	return pict{}, false
}
