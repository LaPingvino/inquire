package sile

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/layout"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/style"
)

// ReadOptions are how a document is read.
type ReadOptions struct {
	// Passthrough has no use for SIL (what InQuire has no model for is
	// kept in the text as SILE source); it is there as the other formats
	// have it.
	Passthrough bool
}

type reader struct {
	src    []byte
	b      *bundle.Bundle
	styles map[string]map[string]*node // declared styles by family and name
	order  [][2]string                 // and their order
	lay    *layout.Layout
	paper  [2]float64
	notes  []*model.Block
	raw    int // commands kept as SILE source
	frames map[string]*node
	// dataTOML is the document's data as the file keeps it
	dataTOML string
	// page is styles.toml's [page]
	page map[string]any
}

// Read reads a SIL document (or SILE's XML form): its text as InQuire's
// blocks, the styles and masters InQuire wrote back as styles and
// layout, commands InQuire has no model for kept as SILE source.
func Read(data []byte, _ ReadOptions) (*bundle.Bundle, error) {
	nodes, err := parse(data)
	if err != nil {
		return nil, err
	}
	doc := findDocument(nodes)
	if doc == nil {
		return nil, ErrNotSILE
	}
	b := bundle.New("document")
	b.Meta.Kind = "" // a document: as one without a kind is
	rd := &reader{src: data, b: b, styles: map[string]map[string]*node{style.Paragraph: {},
		style.Character: {}, style.Table: {}}, lay: &layout.Layout{Masters: map[string]*layout.Master{}}, frames: map[string]*node{}}
	if ps := doc.opt("papersize"); ps != "" {
		rd.paper = paperSize(ps)
	}
	blocks := rd.blocks(doc.kids, "")
	blocks = append(blocks, rd.notes...)
	if err := rd.finishStyles(); err != nil {
		return nil, err
	}
	if err := rd.finishLayout(); err != nil {
		return nil, err
	}
	if rd.dataTOML != "" {
		rd.b.DataTOML = rd.dataTOML
	}
	rd.b.SetBlocks(blocks)
	if rd.raw > 0 {
		rd.b.Notes = append(rd.b.Notes, "sile: "+strconv.Itoa(rd.raw)+
			" commands InQuire has no model for kept as SILE source (raw sile content, written back to .sil only)")
	}
	return rd.b, nil
}

// findDocument is the document: \begin{document}, <document> or <sile>,
// else all of it.
func findDocument(nodes []*node) *node {
	for _, n := range nodes {
		if n.cmd == "document" || n.cmd == "sile" {
			return n
		}
	}
	for _, n := range nodes {
		if n.cmd != "" && n.cmd != "?xml" {
			return &node{kids: nodes}
		}
		if n.cmd == "" && strings.TrimSpace(n.text) != "" {
			return &node{kids: nodes}
		}
	}
	return nil
}

// source is a node as it is in the file.
func (rd *reader) source(n *node) string {
	if n.end > n.start && n.end <= len(rd.src) && n.start >= 0 && n.cmd != "" {
		return string(rd.src[n.start:n.end])
	}
	return rebuild(n)
}

// rebuild is a node as SIL, for one read from XML.
func rebuild(n *node) string {
	if n.cmd == "" {
		return Escape(n.text)
	}
	var kvs []string
	for _, o := range n.opts {
		kvs = append(kvs, o.k, o.v)
	}
	s := `\` + n.cmd + params(kvs...)
	switch {
	case n.raw:
		s += "{" + n.text + "}"
	case len(n.kids) > 0:
		s += "{"
		for _, k := range n.kids {
			s += rebuild(k)
		}
		s += "}"
	}
	return s
}

var blankLine = regexp.MustCompile(`\n[ \t]*\n`)

// ignored are commands of InQuire's own support that say nothing of the
// document, and what SILE needs that InQuire writes anew.
var ignored = map[string]bool{"nofolios": true, "inquire:start": true, "inquire:end": true,
	"font:add-fallback": true, "pdf:bookmark": true}

// blockCmds are the commands that are blocks of their own.
var blockCmds = map[string]bool{"itemize": true, "enumerate": true, "blockquote": true, "verbatim": true, "raw": true,
	"center": true, "inquire:table": true, "table": true, "inquire:div": true, "chapter": true, "section": true,
	"subsection": true, "subsubsection": true, "par": true, "define": true, "set": true, "lua": true, "script": true,
	"define-master-template": true, "inquire:style": true, "inquire:frame": true, "inquire:background": true,
	"inquire:sequence": true, "inquire:page-frame": true, "pdf:metadata": true, "language": true, "font": true,
	"skip": true, "smallskip": true, "medskip": true, "bigskip": true, "vfill": true, "eject": true, "supereject": true,
	"pagebreak": true, "framebreak": true, "img": true, "svg": true, "pdf:destination": true}

// blocks reads nodes as blocks, their paragraphs in style def ("":
// Normal).
//
//nolint:gocyclo // one case a command
func (rd *reader) blocks(nodes []*node, def string) []*model.Block {
	var out []*model.Block
	var cur []*node
	flush := func() {
		if b := rd.para(cur, def); b != nil {
			out = append(out, b)
		}
		cur = nil
	}
	for _, n := range nodes {
		if n.cmd == "" {
			parts := blankLine.Split(n.text, -1)
			for i, p := range parts {
				if i > 0 {
					flush()
				}
				if p != "" {
					cur = append(cur, &node{text: p})
				}
			}
			continue
		}
		if ignored[n.cmd] || n.cmd == "lua" && strings.Contains(n.text, "InQuire's support") ||
			n.cmd == "use" && slices.Contains(ownPackages, strings.TrimPrefix(n.opt("module"), "packages.")) {
			continue
		}
		if n.cmd == "lua" && strings.HasPrefix(strings.TrimSpace(n.text), "inquire.") && !strings.Contains(n.text, "\n") {
			continue
		}
		if n.cmd == "raw" && n.opt("inline") == "true" {
			cur = append(cur, n)
			continue
		}
		// a command that is inline unless it has no content (img, font)
		switch n.cmd {
		case "img", "svg", "font", "pdf:destination":
			if n.cmd == "font" && len(n.kids) > 0 || n.cmd != "font" {
				cur = append(cur, n)
				continue
			}
		}
		if !blockCmds[n.cmd] && !strings.HasPrefix(n.cmd, "style:") && (n.cmd != "style" || !n.has("name")) {
			cur = append(cur, n)
			continue
		}
		flush()
		out = append(out, rd.block(n, def)...)
	}
	flush()
	return out
}

// para is a paragraph of nodes: nil when it has nothing; SILE source
// when it has nothing but commands InQuire has no model for.
func (rd *reader) para(nodes []*node, def string) *model.Block {
	id, ins := takeID(rd.inlines(nodes))
	ins = trimInlines(ins)
	if len(ins) == 0 {
		return nil
	}
	raw := true
	for _, in := range ins {
		if (in.Kind != model.RawInline || in.URL != "sile") && (in.Kind != model.Text || strings.TrimSpace(in.Text) != "") &&
			in.Kind != model.SoftBreak {
			raw = false
		}
	}
	if raw {
		var s strings.Builder
		for _, in := range ins {
			if in.Kind == model.RawInline {
				s.WriteString(in.Text)
			} else {
				s.WriteString(" ")
			}
		}
		return &model.Block{Kind: model.Code, Lang: "=sile", Text: strings.TrimSpace(s.String()) + "\n"}
	}
	b := &model.Block{Kind: model.Para, Inlines: ins}
	b.Attr.ID = id
	if def != "" && def != "Normal" {
		b.Attr.Classes = []string{def}
	}
	return b
}

// trimInlines drops the space at a paragraph's ends.
func trimInlines(ins []model.Inline) []model.Inline {
	for len(ins) > 0 {
		f := &ins[0]
		if f.Kind == model.SoftBreak {
			ins = ins[1:]
			continue
		}
		if f.Kind == model.Text {
			f.Text = strings.TrimLeft(f.Text, " \t\r\n")
			if f.Text == "" {
				ins = ins[1:]
				continue
			}
		}
		break
	}
	for len(ins) > 0 {
		l := &ins[len(ins)-1]
		if l.Kind == model.SoftBreak {
			ins = ins[:len(ins)-1]
			continue
		}
		if l.Kind == model.Text {
			l.Text = strings.TrimRight(l.Text, " \t\r\n")
			if l.Text == "" {
				ins = ins[:len(ins)-1]
				continue
			}
		}
		break
	}
	return ins
}

// keep is a command kept as SILE source.
func (rd *reader) keep(n *node) []*model.Block {
	rd.raw++
	return []*model.Block{{Kind: model.Code, Lang: "=sile", Text: rd.source(n) + "\n"}}
}

var headingStyle = regexp.MustCompile(`^Heading([1-6])$`)

//nolint:gocyclo,funlen // one case a command
func (rd *reader) block(n *node, def string) []*model.Block {
	switch {
	case strings.HasPrefix(n.cmd, "style:"):
		return rd.styled(n, strings.TrimPrefix(n.cmd, "style:"))
	case n.cmd == "style" && n.has("name"):
		return rd.styled(n, n.opt("name"))
	}
	switch n.cmd {
	case "par":
		return nil
	case "chapter", "section", "subsection", "subsubsection":
		lvl := map[string]int{"chapter": 1, "section": 2, "subsection": 3, "subsubsection": 4}[n.cmd]
		return []*model.Block{{Kind: model.Heading, Level: lvl, Inlines: trimInlines(rd.inlines(n.kids))}}
	case "itemize", "enumerate":
		return []*model.Block{rd.list(n)}
	case "blockquote":
		return []*model.Block{{Kind: model.Quote, Children: rd.blocks(n.kids, "")}}
	case "verbatim":
		var s strings.Builder
		for _, k := range n.kids {
			if k.cmd == "" {
				s.WriteString(k.text)
			}
		}
		return []*model.Block{{Kind: model.Code, Lang: n.opt("lang"), Text: codeText(s.String())}}
	case "raw":
		switch {
		case n.opt("type") == "verbatim":
			return []*model.Block{{Kind: model.Code, Lang: n.opt("lang"), Text: codeText(n.text)}}
		case n.opt("type") == "inquire":
			return rd.carried(n)
		}
		return rd.keep(n)
	case "center":
		kids := rd.blocks(n.kids, def)
		if len(kids) == 1 && kids[0].Kind == model.Para && strings.TrimSpace(model.PlainText(kids[0].Inlines)) == "* * *" {
			return []*model.Block{{Kind: model.Break}}
		}
		return []*model.Block{{Kind: model.Div, Attr: model.Attr{Classes: []string{"center"}}, Children: kids}}
	case "inquire:table", "table":
		t := rd.table(n)
		t.Attr.ID = n.opt("id")
		t.Attr.Classes = strings.Fields(n.opt("class"))
		return []*model.Block{t}
	case "inquire:div":
		b := &model.Block{Kind: model.Div, Children: rd.blocks(n.kids, def)}
		if c := n.opt("class"); c != "" {
			b.Attr.Classes = strings.Fields(c)
		}
		for _, o := range n.opts {
			switch o.k {
			case "class":
			case "id":
				b.Attr.ID = o.v
			default:
				b.Attr.Set(o.k, o.v)
			}
		}
		return []*model.Block{b}
	case "inquire:style":
		fam := style.Paragraph
		switch n.opt("family") {
		case style.Character, style.Table:
			fam = n.opt("family")
		}
		name := n.opt("name")
		if _, ok := rd.styles[fam][name]; !ok {
			rd.order = append(rd.order, [2]string{fam, name})
		}
		rd.styles[fam][name] = n
		return nil
	case "define-master-template", "inquire:frame", "inquire:background", "inquire:sequence":
		if !rd.layoutCmd(n) {
			return rd.keep(n)
		}
		return nil
	case "inquire:page-frame":
		return rd.pageFrame(n)
	case "pdf:metadata":
		switch n.opt("key") {
		case "Title":
			rd.b.Meta.Title = n.opt("value")
		case "Author":
			rd.b.Meta.Author = n.opt("value")
		default:
			return rd.keep(n)
		}
		return nil
	case "language":
		if len(n.kids) == 0 && n.opt("main") != "" && rd.b.Meta.Lang == "" {
			rd.b.Meta.Lang = n.opt("main")
			return nil
		}
	}
	return rd.keep(n)
}

// carried is what InQuire kept in the file that SILE has no use for:
// raw content for other formats, the metadata and data.
func (rd *reader) carried(n *node) []*model.Block {
	text := strings.TrimPrefix(strings.TrimSuffix(n.text, "\n"), "\n")
	switch {
	case n.opt("part") == "meta":
		m := rd.b.Meta
		if _, err := toml.Decode(text, &m); err == nil {
			m.Title, m.Author = rd.b.Meta.Title, rd.b.Meta.Author
			if m.Lang == "" {
				m.Lang = rd.b.Meta.Lang
			}
			rd.b.Meta = m
		}
		return nil
	case n.opt("part") == "styles-page":
		page := map[string]any{}
		if _, err := toml.Decode(text, &page); err == nil {
			rd.page = page
		}
		return nil
	case n.opt("part") == "data":
		data := map[string]any{}
		if _, err := toml.Decode(text, &data); err == nil {
			rd.b.Data = data
			rd.dataTOML = text + "\n" // as a file keeps it: its last line ended
		}
		return nil
	case n.opt("block") == "raw":
		b := &model.Block{Kind: model.Raw, Lang: n.opt("format"), Text: text}
		b.Attr.ID = n.opt("id")
		for _, o := range n.opts {
			if k, ok := strings.CutPrefix(o.k, "attr-"); ok {
				b.Attr.Set(k, o.v)
			}
		}
		return []*model.Block{b}
	}
	return []*model.Block{{Kind: model.Code, Lang: "=" + n.opt("format"), Text: text + "\n"}}
}

// codeText is a verbatim block's lines: the line break after \begin and
// before \end are the environment's.
func codeText(s string) string {
	s = strings.TrimPrefix(s, "\n")
	s = strings.TrimSuffix(s, "\n")
	return s + "\n"
}

// styled is a paragraph in a style: a heading in a heading's.
func (rd *reader) styled(n *node, name string) []*model.Block {
	kids := rd.blocks(n.kids, name)
	var a model.Attr
	var classes []string
	for _, o := range n.opts {
		switch {
		case o.k == "class":
			classes = strings.Fields(o.v)
		case o.k == "name" && n.cmd == "style":
		default:
			a.Set(o.k, o.v)
		}
	}
	if len(kids) == 0 { // an empty paragraph
		b := &model.Block{Kind: model.Raw, Lang: "sile", Text: ""}
		b.Attr = a
		b.Attr.Set("kind", "para")
		if name != "Normal" {
			b.Attr.Classes = []string{name}
		}
		return []*model.Block{b}
	}
	for _, b := range kids {
		if b.Kind != model.Para {
			continue
		}
		for _, k := range a.KV {
			b.Attr.Set(k.Key, k.Value)
		}
		b.Attr.Classes = append(b.Attr.Classes, classes...)
		if m := headingStyle.FindStringSubmatch(name); m != nil {
			b.Kind = model.Heading
			b.Level, _ = strconv.Atoi(m[1])
			b.Attr.Classes = slices.DeleteFunc(b.Attr.Classes, func(c string) bool { return c == name })
		} else if lvl := rd.outlineLevel(name); lvl > 0 {
			b.Kind, b.Level = model.Heading, lvl
		}
	}
	return kids
}

// outlineLevel is the outline level a declared paragraph style has.
func (rd *reader) outlineLevel(name string) int {
	seen := map[string]bool{}
	for name != "" && !seen[name] {
		seen[name] = true
		n := rd.styles[style.Paragraph][name]
		if n == nil {
			if d := style.Default().Get(style.Paragraph, name); d != nil && d.OutlineLevel != nil {
				return *d.OutlineLevel
			}
			return 0
		}
		if l, err := strconv.Atoi(n.opt("outline-level")); err == nil {
			return l
		}
		name = n.opt("based-on")
	}
	return 0
}

func (rd *reader) list(n *node) *model.Block {
	b := &model.Block{Kind: model.List, Ordered: n.cmd == "enumerate"}
	if b.Ordered {
		b.Start = 1
		if s, err := strconv.Atoi(n.opt("start")); err == nil {
			b.Start = s
		}
		b.Number = map[string]string{"alpha": model.LowerAlpha, "Alpha": model.UpperAlpha, "roman": model.LowerRoman,
			"Roman": model.UpperRoman}[n.opt("display")]
		b.Marker = "."
		switch {
		case n.opt("before") == "(" && n.opt("after") == ")":
			b.Marker = "()"
		case n.opt("after") == ")":
			b.Marker = ")"
		}
	} else {
		b.Marker = "-"
	}
	for _, k := range n.kids {
		if k.cmd != "item" {
			continue
		}
		b.Children = append(b.Children, &model.Block{Kind: model.Item, Children: rd.blocks(k.kids, "")})
	}
	return b
}

func (rd *reader) table(n *node) *model.Block {
	b := &model.Block{Kind: model.Table}
	rowCmd, cellCmd := "inquire:row", "inquire:cell"
	if n.cmd == "table" {
		rowCmd, cellCmd = "tr", "td"
	}
	cols := 0
	for _, r := range n.kids {
		if r.cmd != rowCmd {
			continue
		}
		var row [][]model.Inline
		for _, c := range r.kids {
			if c.cmd == cellCmd {
				row = append(row, trimInlines(rd.inlines(c.kids)))
			}
		}
		if len(b.Rows) == 0 && r.opt("header") == "true" {
			b.Header = true
		}
		cols = max(cols, len(row))
		b.Rows = append(b.Rows, row)
	}
	if a := strings.Fields(n.opt("align")); len(a) > 0 {
		b.Align = make([]string, cols)
		for i := range min(cols, len(a)) {
			if a[i] != "default" {
				b.Align[i] = a[i]
			}
		}
	}
	return b
}
