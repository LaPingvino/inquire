package mdtext

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/syntax"
)

// WriteOptions are how blocks are written as Markdown.
type WriteOptions struct {
	// Twin is the Markdown twin of Djot: everything kept (attributes,
	// tracked changes and comments as CriticMarkup, fields as {{name}},
	// raw blocks), so that it reads back to the same blocks.
	Twin bool
	// Attributes keeps every attribute: a paragraph's style and id on
	// an attribute line over it ({.Style #id}), a span's as
	// [text]{.Style}. Without it the Markdown is portable (CommonMark
	// with pandoc's extensions) and only headings, divs, pictures and
	// links keep theirs.
	Attributes bool
	// ShowChanges writes tracked changes and comments as CriticMarkup
	// ({++ ++}, {-- --}, {>> <<}) instead of accepting the changes and
	// leaving comments out.
	ShowChanges bool
	// Field is a field's value, written in its place (nil, or not
	// known: the field is written as {{name}}).
	Field func(name string) (string, bool)
}

// Write is blocks as the Markdown twin of their Djot text: the
// canonical form InQuire writes a .md in.
func Write(bs []*model.Block) string {
	out := strings.TrimRight(WriteWith(bs, WriteOptions{Twin: true}), "\n")
	if out == "" {
		return ""
	}
	return out + "\n"
}

// WriteBlock is one block as Markdown twin text, without a final
// newline.
func WriteBlock(bl *model.Block) string {
	return strings.TrimRight(Write([]*model.Block{bl}), "\n")
}

// WriteInlines is inlines as Markdown twin text.
func WriteInlines(ins []model.Inline) string {
	mw := &mdWriter{opt: WriteOptions{Twin: true, Attributes: true, ShowChanges: true}}
	return syntax.ResolveBrackets(mw.inlines(ins))
}

// WriteWith is blocks as Markdown written with options.
func WriteWith(bs []*model.Block, opt WriteOptions) string {
	if opt.Twin {
		opt.Attributes, opt.ShowChanges = true, true
	}
	mw := &mdWriter{opt: opt}
	return syntax.ResolveBrackets(mw.blocks(bs))
}

type mdWriter struct {
	opt WriteOptions
}

// blocks are blocks with a blank line between them, each ending in a
// newline.
func (mw *mdWriter) blocks(bs []*model.Block) string {
	var parts []string
	for _, bl := range bs {
		attr := ""
		if mw.opt.Twin && bl.Kind == model.List && bl.Ordered && (bl.Number != model.Decimal || bl.Marker == "()") {
			c := *bl // what CommonMark's marks cannot say goes on its attribute line (conv.go: listLook)
			c.Attr.KV = append([]model.KV{}, c.Attr.KV...)
			if bl.Number != model.Decimal {
				c.Attr.Set("number", bl.Number)
			}
			if bl.Marker == "()" {
				c.Attr.Set("marker", "()")
			}
			bl = &c
		}
		if bl.Kind == model.Table && mw.dashesSay(bl) { // its widths are its dashes': not on an attribute line too
			c := *bl
			c.Attr.KV = slices.DeleteFunc(slices.Clone(c.Attr.KV), func(kv model.KV) bool { return kv.Key == "columns" })
			c.Attr.Set("dash-columns", bl.Attr.Get("columns")) // (for table: taken off again)
			bl = &c
		}
		if mw.opt.Twin && !onlyDashes(bl.Attr) && bl.Kind != model.Heading && bl.Kind != model.Raw && bl.Kind != model.Div &&
			bl.Kind != model.Diagram {
			attr = bl.Attr.String() + "\n" // on the line over the block, as in Djot
			if bl.Kind == model.List && bl.Ordered && bl.Start > 1 {
				attr += "\n" // a list from 2 on cannot interrupt the line's paragraph
			}
			c := *bl
			c.Attr = model.Attr{}
			if w := cmp.Or(bl.Attr.Get("dash-columns"), bl.Attr.Get("columns")); w != "" && bl.Kind == model.Table {
				c.Attr.Set("dash-columns", w)
			}
			bl = &c
		}
		if s := mw.block(bl); s != "" {
			parts = append(parts, attr+s)
		}
	}
	return strings.Join(parts, "\n")
}

// indent prefixes every line but the first with pad (blank lines stay
// blank).
func indent(s, first, pad string) string {
	lines := strings.Split(strings.TrimSuffix(s, "\n"), "\n")
	for i, l := range lines {
		switch {
		case i == 0:
			lines[i] = first + l
		case l == "":
		default:
			lines[i] = pad + l
		}
	}
	return strings.Join(lines, "\n") + "\n"
}

//nolint:gocyclo // one case a kind of block
func (mw *mdWriter) block(bl *model.Block) string {
	switch bl.Kind {
	case model.Para:
		text := mw.attrLine(bl.Attr) + escapeLines(mw.inlines(bl.Inlines))
		if strings.TrimSpace(text) == "" {
			return ""
		}
		return text + "\n"
	case model.Heading:
		return mw.heading(bl)
	case model.List:
		return mw.list(bl)
	case model.Quote:
		inner := mw.blocks(bl.Children)
		var out strings.Builder
		for _, l := range strings.Split(strings.TrimSuffix(inner, "\n"), "\n") {
			out.WriteString(strings.TrimRight("> "+l, " ") + "\n")
		}
		return out.String()
	case model.Code:
		return mw.code(bl)
	case model.Diagram:
		c := *bl
		if bl.DiagramFromFile() { // ::: {.diagram spec="…"}
			c.Kind = model.Div
			c.Attr.Classes = append([]string{model.DiagramClass}, bl.Attr.Classes...)
			return mw.div(&c)
		}
		c.Kind = model.Code // ```{.dot #deps caption="…"}
		return mw.code(&c)
	case model.Table:
		return mw.table(bl)
	case model.Break:
		return "* * *\n"
	case model.Pause:
		return ". . .\n"
	case model.Div:
		return mw.div(bl)
	case model.Footnote:
		inner := mw.blocks(bl.Children)
		if inner == "" {
			inner = "\n"
		}
		return indent(inner, "[^"+bl.Label+"]: ", "    ")
	case model.Raw:
		if mw.opt.Twin { // {=fmt #id text="…"}: passthrough kept from an import
			a := bl.Attr
			a.KV = append([]model.KV{}, a.KV...)
			if bl.Text != "" {
				a.Set("text", bl.Text)
			}
			s := a.String()
			if s == "" {
				s = "{}"
			}
			return "{=" + bl.Lang + " " + strings.TrimPrefix(s, "{") + "\n"
		}
	case model.Item:
	}
	return ""
}

// attrLine is a paragraph's attributes on a line over it (with the
// Attributes option only).
func (mw *mdWriter) attrLine(a model.Attr) string {
	if !mw.opt.Attributes || a.Empty() {
		return ""
	}
	return a.String() + "\n"
}

func (mw *mdWriter) heading(bl *model.Block) string {
	text := strings.ReplaceAll(mw.inlines(onOneLine(bl.Inlines, model.T(" "))), "\n", " ")
	h := strings.Repeat("#", min(max(bl.Level, 1), 6)) + " " + text
	a := bl.Attr
	if !mw.opt.Attributes && a.ID != "" && a.ID == model.Slug(model.PlainText(bl.Inlines)) {
		a.ID = "" // the reader finds it again
	}
	if !a.Empty() {
		h += " " + a.String()
	}
	return strings.TrimRight(h, " ") + "\n"
}

func (mw *mdWriter) list(bl *model.Block) string {
	var out strings.Builder
	n := bl.Start
	if n == 0 {
		n = 1
	}
	for i, it := range bl.Children {
		mark := "-"
		if bl.Marker == "*" || bl.Marker == "+" {
			mark = bl.Marker
		}
		if bl.Ordered {
			d := "."
			if bl.Marker == ")" {
				d = ")"
			}
			mark = strconv.Itoa(n+i) + d
		}
		mark += " "
		if i > 0 && bl.Loose {
			out.WriteString("\n")
		}
		inner := mw.blocks(it.Children)
		if inner == "" {
			out.WriteString(strings.TrimRight(mark, " ") + "\n")
			continue
		}
		if !bl.Loose {
			inner = tighten(inner)
		}
		out.WriteString(indent(inner, mark, strings.Repeat(" ", len(mark))))
	}
	return out.String()
}

// tighten drops the blank line between a tight item's paragraph and the
// list nested in it.
func tighten(s string) string {
	lines := strings.Split(s, "\n")
	var out []string
	for i, l := range lines {
		if l == "" && i > 0 && i+1 < len(lines) && listStart.MatchString(lines[i+1]) {
			continue
		}
		out = append(out, l)
	}
	return strings.Join(out, "\n")
}

var listStart = regexp.MustCompile(`^([-*+]|\d+[.)]) `)

func (mw *mdWriter) code(bl *model.Block) string {
	text := bl.Text
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	if strings.HasPrefix(bl.Lang, "=") {
		if !mw.opt.Twin && (bl.Lang == "=html" || bl.Lang == "=markdown") {
			return text
		}
		return fence(text) + "{" + bl.Lang + "}\n" + text + fence(text) + "\n"
	}
	info := bl.Lang
	if !bl.Attr.Empty() {
		a := bl.Attr
		if info != "" {
			a.Classes = append([]string{info}, a.Classes...)
		}
		info = a.String()
	}
	return fence(text) + info + "\n" + text + fence(text) + "\n"
}

func fence(text string) string {
	f := "```"
	for strings.Contains(text, f) {
		f += "`"
	}
	return f
}

func (mw *mdWriter) div(bl *model.Block) string {
	colons := ":::" + strings.Repeat(":", divDepth(bl.Children))
	a := bl.Attr
	h := colons
	if name := a.Style(); name != "" && len(a.Classes) == 1 && a.ID == "" && len(a.KV) == 0 {
		h += " " + name
	} else if !a.Empty() {
		h += " " + a.String()
	}
	inner := mw.blocks(bl.Children)
	return h + "\n" + inner + colons + "\n"
}

// divDepth is how deep divs nest inside blocks.
func divDepth(bs []*model.Block) int {
	d := 0
	for _, b := range bs {
		if b.Kind == model.Div {
			d = max(d, 1+divDepth(b.Children))
		}
	}
	return d
}

func (mw *mdWriter) table(bl *model.Block) string {
	cols := 0
	for _, r := range bl.Rows {
		cols = max(cols, len(r))
	}
	if cols == 0 {
		return ""
	}
	row := func(cells [][]model.Inline) string {
		var cs []string
		for c := 0; c < cols; c++ {
			t := ""
			if c < len(cells) {
				t = mw.cell(cells[c])
			}
			cs = append(cs, t)
		}
		return "| " + strings.Join(cs, " | ") + " |\n"
	}
	var out strings.Builder
	rows := bl.Rows
	if bl.Header && len(rows) > 0 {
		out.WriteString(row(rows[0]))
		rows = rows[1:]
	} else {
		out.WriteString(row(nil))
	}
	widths := dashCounts(cmp.Or(bl.Attr.Get("dash-columns"), bl.Attr.Get("columns")), cols)
	var seps []string
	for c := 0; c < cols; c++ {
		a := ""
		if c < len(bl.Align) {
			a = bl.Align[c]
		}
		sep := map[string]string{"": "---", "left": ":--", "right": "--:", "center": ":-:"}[a]
		if widths != nil { // the columns' weights as the dashes pandoc reads them as
			sep = sep[:1] + strings.Repeat("-", widths[c]-2) + sep[2:]
		}
		seps = append(seps, sep)
	}
	out.WriteString("|" + strings.Join(seps, "|") + "|\n")
	for _, r := range rows {
		out.WriteString(row(r))
	}
	return out.String()
}

// dashCounts are a columns attribute's widths as delimiter dashes: when
// it is a whole weight (at least 3) for each of the cols columns
// ("10* 30*"), those; nil otherwise.
func dashCounts(columns string, cols int) []int {
	f := strings.Fields(columns)
	if len(f) != cols {
		return nil
	}
	out := make([]int, cols)
	for i, w := range f {
		n, err := strconv.Atoi(strings.TrimSuffix(w, "*"))
		if !strings.HasSuffix(w, "*") || err != nil || n < 3 {
			return nil
		}
		out[i] = n
	}
	return out
}

// dashesSay reports whether a table's columns attribute is said by its
// delimiter row's dashes alone: weights dashCounts writes that a reader
// takes as widths (mdtext's dashWidths: a line past dashLine, not every
// column at the fewest).
func (mw *mdWriter) dashesSay(bl *model.Block) bool {
	cols := 0
	for _, r := range bl.Rows {
		cols = max(cols, len(r))
	}
	w := dashCounts(bl.Attr.Get("columns"), cols)
	if w == nil || !slices.ContainsFunc(w, func(n int) bool { return n > 3 }) {
		return false
	}
	c := *bl
	c.Attr = model.Attr{KV: []model.KV{{Key: "dash-columns", Value: bl.Attr.Get("columns")}}}
	for _, l := range strings.Split(mw.table(&c), "\n") {
		if utf8.RuneCountInString(l) > dashLine {
			return true
		}
	}
	return false
}

// onlyDashes reports whether an attribute set is empty but for the
// dash-columns the writer passes itself.
func onlyDashes(a model.Attr) bool {
	return len(a.Classes) == 0 && a.ID == "" && !slices.ContainsFunc(a.KV, func(kv model.KV) bool { return kv.Key != "dash-columns" })
}

// cell is a table cell's inlines on one line, | escaped: a line break
// in it, at any depth, is <br>.
func (mw *mdWriter) cell(ins []model.Inline) string {
	return strings.ReplaceAll(mw.inlines(onOneLine(ins, model.Inline{Kind: model.RawInline, URL: "html", Text: "<br>"})), "|", `\|`)
}

// onOneLine is inlines with their soft breaks spaces and their hard
// breaks hard, at any depth: for what Markdown writes on one line.
func onOneLine(ins []model.Inline, hard model.Inline) []model.Inline {
	out := make([]model.Inline, len(ins))
	for i, in := range ins {
		switch in.Kind {
		case model.SoftBreak:
			in = model.T(" ")
		case model.HardBreak:
			in = hard
		}
		in.Children = onOneLine(in.Children, hard)
		out[i] = in
	}
	return out
}
