package odf

import (
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/model"
)

// pstate is one paragraph being read.
type pstate struct {
	r       *reader
	runs    []office.Run
	active  []office.Mark
	bm      string
	opaque  []string
	content bool
	sawText bool
	pending map[string]model.Inline // comments whose range is open, by name

	field      string
	fieldKey   string
	fieldMarks []office.Mark
	fieldText  strings.Builder
}

func (r *reader) inlinesOf(p *office.Node) *pstate {
	ps := &pstate{r: r, pending: map[string]model.Inline{}}
	ps.walk(p, nil)
	for _, name := range sortedKeys(ps.pending) { // ranges that end in another paragraph
		ps.end("a" + name)
		ps.leaf(ps.pending[name], nil)
	}
	return ps
}

func (ps *pstate) inlines() []model.Inline {
	return office.Tidy(office.Inlines(ps.runs))
}

func (ps *pstate) leaf(in model.Inline, marks []office.Mark) {
	if ps.field != "" {
		if in.Kind == model.Text || in.Kind == model.CodeSpan {
			ps.fieldText.WriteString(in.Text)
		}
		return
	}
	var all []office.Mark
	for _, m := range append(append([]office.Mark{}, marks...), ps.active...) {
		if m.Kind != model.CodeSpan { // a code style: the text is code
			all = append(all, m)
		}
	}
	ps.runs = append(ps.runs, office.Run{Marks: all, Leaf: in})
	ps.sawText = true
}

func (ps *pstate) skip(what string) { ps.opaque = append(ps.opaque, what) }

func (ps *pstate) end(key string) {
	for i, m := range ps.active {
		if m.Key == key {
			ps.active = append(ps.active[:i], ps.active[i+1:]...)
			return
		}
	}
}

var spaceRE = regexp.MustCompile(`[ \t\r\n]+`)

//nolint:gocyclo,funlen // one case an element
func (ps *pstate) walk(n *office.Node, marks []office.Mark) {
	for _, k := range n.Kids {
		if k.IsText() {
			ps.text(spaceRE.ReplaceAllString(k.Text, " "), marks)
			continue
		}
		switch {
		case k.Is(Text, "span"):
			ps.walk(k, append(marks, ps.r.spanMarks(k.Get(Text, "style-name"))...))
		case k.Is(Text, "a"):
			m := office.Mark{Kind: model.Link, URL: k.Get(XLink, "href"), Key: "a" + strconv.Itoa(k.Start)}
			if t := k.Get(Office, "title"); t != "" {
				m.Attr.Set("title", t)
			}
			ps.walk(k, append(marks, m))
		case k.Is(Text, "s"):
			ps.text(strings.Repeat(" ", max(atoi(k.Get(Text, "c")), 1)), marks)
		case k.Is(Text, "tab"):
			ps.text("\t", marks)
		case k.Is(Text, "line-break"):
			ps.leaf(model.Inline{Kind: model.HardBreak}, marks)
		case k.Is(Text, "soft-page-break"):
		case k.Is(Text, "bookmark-end"):
			ps.bookmarkEnd(k)
		case k.Is(Text, "bookmark"), k.Is(Text, "bookmark-start"):
			ps.bookmarkStart(k, marks)
		case k.Is(Text, "note"):
			ps.note(k, marks)
		case k.Is(Text, "change-start"):
			ps.active = append(ps.active, ps.r.changeMark(k.Get(Text, "change-id")))
		case k.Is(Text, "change-end"):
			ps.end("c" + k.Get(Text, "change-id"))
		case k.Is(Text, "change"):
			ps.deletion(k.Get(Text, "change-id"), marks)
		case k.Is(Office, "annotation"):
			ps.annotation(k, marks)
		case k.Is(Office, "annotation-end"):
			name := k.Get(Office, "name")
			if c, ok := ps.pending[name]; ok {
				delete(ps.pending, name)
				ps.end("a" + name)
				ps.leaf(c, marks)
			}
		case k.Is(Draw, "frame"):
			ps.frame(k, marks)
		case k.Is(Text, "page-number"):
			ps.leaf(model.Inline{Kind: model.Field, Text: "page"}, marks)
		case k.Is(Text, "page-count"):
			ps.leaf(model.Inline{Kind: model.Field, Text: "pages"}, marks)
		case k.Is(Text, "title"):
			ps.leaf(model.Inline{Kind: model.Field, Text: "title"}, marks)
		case k.Is(Text, "initial-creator"), k.Is(Text, "author-name"):
			ps.leaf(model.Inline{Kind: model.Field, Text: "author"}, marks)
		default:
			ps.skip(prefixes[k.Name.Space] + k.Name.Local)
			ps.walk(k, marks)
		}
	}
}

func (ps *pstate) text(s string, marks []office.Mark) {
	if s == "" {
		return
	}
	code := false
	for _, m := range marks {
		if m.Kind == model.CodeSpan {
			code = true
		}
	}
	kind := model.Text
	if code {
		kind = model.CodeSpan
	}
	ps.leaf(model.Inline{Kind: kind, Text: s}, marks)
}

// named text styles that stand for a kind of inline
var namedMarks = map[string]model.InlineKind{"Emphasis": model.Emph, "Strong_20_Emphasis": model.Strong, "Strong": model.Strong,
	"Source_20_Text": model.CodeSpan, "Source_Text": model.CodeSpan, "CodeChar": model.CodeSpan, "Subscript": model.Sub,
	"Superscript": model.Sup, "Strikeout": model.Strike, "Strikethrough": model.Strike}

// styles that only dress links or notes
var linkStyles = map[string]bool{"Internet_20_link": true, "Visited_20_Internet_20_Link": true, "Definition": true,
	"Footnote_20_anchor": true, "Footnote_20_Symbol": true, "Footnote_20_Characters": true}

// spanMarks are the marks a text style gives: its properties when it is
// automatic, and its parent (or itself) when named.
func (r *reader) spanMarks(name string) []office.Mark {
	var ms []office.Mark
	named := name
	if a := r.autos["text/"+name]; a != nil {
		ms = append(ms, propMarks(a.Child(Style, "text-properties"))...)
		named = a.Get(Style, "parent-style-name")
	}
	switch {
	case named == "" || linkStyles[named]:
	case namedMarks[named] != 0:
		ms = append(ms, office.Mark{Kind: namedMarks[named]})
	default:
		ms = append(ms, office.Mark{Kind: model.Span, Key: "s" + named, Attr: model.Attr{Classes: []string{office.StyleName(named)}}})
	}
	return ms
}

func propMarks(tp *office.Node) []office.Mark {
	var ms []office.Mark
	if tp == nil {
		return nil
	}
	if w := tp.Get(FO, "font-weight"); w == "bold" || w == "700" || w == "800" || w == "900" {
		ms = append(ms, office.Mark{Kind: model.Strong})
	}
	if s := tp.Get(FO, "font-style"); s == "italic" || s == "oblique" {
		ms = append(ms, office.Mark{Kind: model.Emph})
	}
	if s := tp.Get(Style, "text-line-through-style"); s != "" && s != "none" {
		ms = append(ms, office.Mark{Kind: model.Strike})
	}
	pos := strings.Fields(tp.Get(Style, "text-position"))
	if len(pos) > 0 {
		switch {
		case pos[0] == "super" || strings.HasSuffix(pos[0], "%") && !strings.HasPrefix(pos[0], "-") && pos[0] != "0%":
			ms = append(ms, office.Mark{Kind: model.Sup})
		case pos[0] == "sub" || strings.HasPrefix(pos[0], "-"):
			ms = append(ms, office.Mark{Kind: model.Sub})
		}
	}
	if f := strings.Trim(tp.Get(FO, "font-family"), "'\""); monoFonts[f] || monoFonts[tp.Get(Style, "font-name")] {
		ms = append(ms, office.Mark{Kind: model.CodeSpan})
	}
	return ms
}

func (ps *pstate) bookmarkStart(k *office.Node, marks []office.Mark) {
	name := k.Get(Text, "name")
	point := k.Is(Text, "bookmark")
	switch {
	case strings.HasPrefix(name, fieldPrefix) && !point:
		if _, f, ok := strings.Cut(strings.TrimPrefix(name, fieldPrefix), "_"); ok && f != "" {
			ps.field, ps.fieldMarks = f, append(append([]office.Mark{}, marks...), ps.active...)
			ps.fieldText.Reset()
			ps.fieldKey = name
			return
		}
	case !ps.sawText && ps.bm == "" && validID(name):
		ps.bm = name
		return
	case validID(name) && !point:
		ps.active = append(ps.active, office.Mark{Kind: model.Span, Key: "b" + name, Attr: model.Attr{ID: name}})
		return
	}
	ps.skip("bookmark:" + name)
}

// bookmarkEnd ends a field's or a span's bookmark.
func (ps *pstate) bookmarkEnd(k *office.Node) {
	name := k.Get(Text, "name")
	switch {
	case ps.field != "" && name == ps.fieldKey:
		f := ps.field
		ps.field = ""
		ps.r.data[f] = ps.fieldText.String()
		ps.leaf(model.Inline{Kind: model.Field, Text: f}, ps.fieldMarks)
	case name == ps.bm:
	default:
		ps.end("b" + name)
	}
}

func (r *reader) changeMark(id string) office.Mark {
	rg := r.regions[id]
	m := office.Mark{Kind: model.Insert, Key: "c" + id}
	if rg.author != "" && rg.author != "InQuire" {
		m.Attr.Set("author", rg.author)
	}
	if rg.date != "" {
		m.Attr.Set("date", rg.date)
	}
	return m
}

func (ps *pstate) deletion(id string, marks []office.Mark) {
	rg, ok := ps.r.regions[id]
	if !ok || rg.kind != "deletion" {
		ps.skip("text:change")
		return
	}
	m := office.Mark{Kind: model.Delete, Key: "c" + id}
	if rg.author != "" && rg.author != "InQuire" {
		m.Attr.Set("author", rg.author)
	}
	if rg.date != "" {
		m.Attr.Set("date", rg.date)
	}
	ps.leaf(model.Inline{Kind: model.Text, Text: rg.text}, append(append([]office.Mark{}, marks...), m))
}

func (ps *pstate) annotation(k *office.Node, marks []office.Mark) {
	c := model.Inline{Kind: model.Comment}
	var paras []string
	for _, p := range k.Children(Text, "p") {
		paras = append(paras, p.InnerText())
	}
	c.Text = strings.Join(paras, "\n")
	if a := k.Child(DC, "creator").InnerText(); a != "" && a != "InQuire" {
		c.Attr.Set("author", a)
	}
	if d := k.Child(DC, "date").InnerText(); d != "" {
		c.Attr.Set("date", plainDate(d))
	}
	if name := k.Get(Office, "name"); name != "" {
		ps.pending[name] = c
		ps.active = append(ps.active, office.Mark{Kind: model.Mark, Key: "a" + name})
		return
	}
	ps.leaf(c, marks)
}

// note reads a footnote: its reference here, its text a footnote block.
func (ps *pstate) note(k *office.Node, marks []office.Mark) {
	if k.Get(Text, "note-class") == "endnote" {
		ps.skip("text:note endnote")
		return
	}
	label := strconv.Itoa(len(ps.r.notes) + 1)
	fb := &model.Block{Kind: model.Footnote, Label: label}
	ps.r.notes = append(ps.r.notes, fb)
	for _, p := range k.Path(Text, "note-body").Children(Text, "p") {
		ins := ps.r.inlinesOf(p).inlines()
		if len(ins) > 0 {
			fb.Children = append(fb.Children, &model.Block{Kind: model.Para, Inlines: ins})
		}
	}
	ps.leaf(model.Inline{Kind: model.NoteRef, Text: label}, marks)
}

// frame reads a picture; other frames are kept opaque.
func (ps *pstate) frame(k *office.Node, marks []office.Mark) {
	img := k.Child(Draw, "image")
	if img == nil || len(k.Children(Draw, "image")) != 1 {
		ps.skip("draw:frame")
		ps.content = true
		return
	}
	asset, ok := ps.r.asset(img.Get(XLink, "href"))
	if !ok {
		ps.skip("draw:frame")
		ps.content = true
		return
	}
	in := model.Inline{Kind: model.Image, URL: asset, Text: k.Child(SVG, "desc").InnerText(), Title: k.Child(SVG, "title").InnerText()}
	if in.Text == "" {
		in.Text = k.Get(SVG, "title")
	}
	if w := readLen(k.Get(SVG, "width")); w != nil {
		nw, _ := naturalSize(ps.r.files[asset])
		if math.Abs(w.Pt()-nw.Pt()) > nw.Pt()/100 {
			in.Attr.Set("width", strconv.FormatFloat(math.Round(w.Pt()/72*2.54*100)/100, 'f', -1, 64)+"cm")
		}
	}
	if k.Get(Text, "anchor-type") != "as-char" {
		ps.skip("draw:frame anchor")
	}
	ps.leaf(in, marks)
}
