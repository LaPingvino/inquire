package markdown

import (
	"io"
	"regexp"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/model"
)

// WriteOptions are how a document is written as Markdown.
type WriteOptions struct {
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
}

// Write writes a document as Markdown: CommonMark with pandoc's
// extensions where the content needs them (footnotes, pipe tables,
// fenced divs, heading and picture attributes, ~sub~ and ^super^, raw
// blocks), the metadata as YAML front matter. The pictures it names are
// the bundle's assets/… paths; the registry hands them out beside the
// file.
func Write(b *bundle.Bundle, w io.Writer, opt WriteOptions) error {
	mw := &mdWriter{b: b, opt: opt}
	var out strings.Builder
	out.WriteString(mw.front())
	bs := b.Doc.Blocks
	if b.Meta.Slides() {
		bs = mw.skipTitleSlide(bs)
	}
	out.WriteString(mw.blocks(bs))
	_, err := io.WriteString(w, out.String())
	return err
}

type mdWriter struct {
	b   *bundle.Bundle
	opt WriteOptions
}

// front is the YAML front matter ("" when there is no metadata).
func (mw *mdWriter) front() string {
	m := mw.b.Meta
	var lines []string
	add := func(k, v string) {
		if v != "" {
			lines = append(lines, k+": "+yamlString(v))
		}
	}
	add("title", m.Title)
	add("author", m.Author)
	add("date", m.Date)
	add("lang", m.Lang)
	add("bibliography", m.Bibliography) // pandoc --citeproc reads [@key] with these
	add("csl", m.CSL)
	if m.Slides() {
		switch {
		case m.SlideLevel > 0:
			lines = append(lines, "slide-level: "+strconv.Itoa(m.SlideLevel))
		case m.SlideLevel < 0:
			lines = append(lines, "marp: true")
		default:
			lines = append(lines, "kind: slides")
		}
	}
	if len(lines) == 0 {
		return ""
	}
	return "---\n" + strings.Join(lines, "\n") + "\n---\n\n"
}

// yamlString is a value for the front matter, quoted when YAML would
// read it otherwise.
func yamlString(s string) string {
	if yamlPlain.MatchString(s) && !strings.Contains(s, ": ") && !strings.Contains(s, " #") {
		return s
	}
	return strconv.Quote(s)
}

var yamlPlain = regexp.MustCompile(`^[\p{L}\p{N}(][^\n"']*[^\s:]$|^[\p{L}\p{N}]$`)

// skipTitleSlide leaves out the title slide the reader makes from the
// metadata (the front matter says it again).
func (mw *mdWriter) skipTitleSlide(bs []*model.Block) []*model.Block {
	m := mw.b.Meta
	if len(bs) == 0 || m.Title == "" || bs[0].Kind != model.Heading || bs[0].Attr.Get("master") != "Title" ||
		model.PlainText(bs[0].Inlines) != m.Title {
		return bs
	}
	bs = bs[1:]
	var by []string
	for _, s := range []string{m.Author, m.Date} {
		if s != "" {
			by = append(by, s)
		}
	}
	if len(bs) > 0 && len(by) > 0 && bs[0].Kind == model.Para && model.PlainText(bs[0].Inlines) == strings.Join(by, " · ") {
		bs = bs[1:]
	}
	return bs
}

// blocks are blocks with a blank line between them, each ending in a
// newline.
func (mw *mdWriter) blocks(bs []*model.Block) string {
	var parts []string
	for _, bl := range bs {
		if s := mw.block(bl); s != "" {
			parts = append(parts, s)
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
	case model.Raw, model.Item:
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
	text := strings.ReplaceAll(mw.inlines(bl.Inlines), "\n", " ")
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
		if bl.Lang == "=html" || bl.Lang == "=markdown" {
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
	var seps []string
	for c := 0; c < cols; c++ {
		a := ""
		if c < len(bl.Align) {
			a = bl.Align[c]
		}
		seps = append(seps, map[string]string{"": "---", "left": ":--", "right": "--:", "center": ":-:"}[a])
	}
	out.WriteString("|" + strings.Join(seps, "|") + "|\n")
	for _, r := range rows {
		out.WriteString(row(r))
	}
	return out.String()
}

// cell is a table cell's inlines on one line, | escaped.
func (mw *mdWriter) cell(ins []model.Inline) string {
	var flat []model.Inline
	for _, in := range ins {
		switch in.Kind {
		case model.SoftBreak:
			flat = append(flat, model.T(" "))
		case model.HardBreak:
			flat = append(flat, model.Inline{Kind: model.RawInline, URL: "html", Text: "<br>"})
		default:
			flat = append(flat, in)
		}
	}
	return strings.ReplaceAll(mw.inlines(flat), "|", `\|`)
}
