package odf

import (
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/images"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/style"
)

// pstate is one paragraph being read.
type pstate struct {
	r       *reader
	runs    []office.Run
	active  []office.Mark
	bm      string
	opaque  []string
	carried []string // the pieces carried as opaque inlines (their labels)
	// carriedBM are the bookmark names whose start was carried (their
	// end is carried too, under the same name).
	carriedBM map[string]bool
	content   bool
	sawText   bool
	pending   map[string]model.Inline // comments whose range is open, by name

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

// fragPrefixes are the namespace prefixes a carried fragment is
// written with (content.xml's root declares them; a piece in a
// namespace outside this table is named, not carried).
var fragPrefixes = map[string]string{
	Office: "office", Style: "style", Text: "text", Table: "table",
	Draw: "draw", FO: "fo", XLink: "xlink", DC: "dc", Meta: "meta",
	SVG: "svg", LOExt: "loext",
	"urn:oasis:names:tc:opendocument:xmlns:chart:1.0":                     "chart",
	"urn:oasis:names:tc:opendocument:xmlns:datastyle:1.0":                 "number",
	"urn:oasis:names:tc:opendocument:xmlns:form:1.0":                      "form",
	"urn:oasis:names:tc:opendocument:xmlns:presentation:1.0":              "presentation",
	"urn:oasis:names:tc:opendocument:xmlns:dr3d:1.0":                      "dr3d",
	"urn:oasis:names:tc:opendocument:xmlns:script:1.0":                    "script",
	"urn:oasis:names:tc:opendocument:xmlns:animation:1.0":                 "anim",
	"urn:oasis:names:tc:opendocument:xmlns:smil-compatible:1.0":           "smil",
	"urn:oasis:names:tc:opendocument:xmlns:config:1.0":                    "config",
	"http://schemas.openxmlformats.org/drawingml/2006/chart":              "c",
	"http://schemas.openxmlformats.org/officeDocument/2006/relationships": "r",
}

// carry keeps a piece of the source (a field, a bookmark's marks, a
// frame) as an opaque inline at this place in the paragraph: an
// export to this format writes it back where it stood, and check
// names it if an edit drops it. False when a piece uses a namespace
// with no prefix here: the caller names it instead, as before.
func (ps *pstate) carry(name string, marks []office.Mark, nodes ...*office.Node) bool {
	var sb strings.Builder
	for _, n := range nodes {
		s, ok := office.WriteNode(n, fragPrefixes)
		if !ok {
			return false
		}
		sb.WriteString(s)
	}
	return ps.carryText(name, marks, sb.String())
}

// carryText is carry for a fragment already written (a field's open
// tag, its close).
func (ps *pstate) carryText(name string, marks []office.Mark, fragment string) bool {
	ps.carried = append(ps.carried, office.PieceLabel(name))
	in := model.Inline{Kind: model.RawInline, URL: "odt", Text: office.PieceFragment(name, fragment)}
	all := append(append([]office.Mark{}, marks...), ps.active...)
	ps.runs = append(ps.runs, office.Run{Marks: all, Leaf: in})
	return true
}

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
		case (k.Is(Draw, "frame") || k.Is(Draw, "custom-shape")) && ps.r.hosted[k] != "": // a block of its own, before the paragraph's
			// set as a character: where it stands in the line (not a paragraph frame lifted so)
			if k.Get(Text, "anchor-type") == "as-char" && !office.Lifted(ps.r.props, k.Get(Draw, "name")) {
				in := model.Inline{Kind: model.Span}
				in.Attr.Set("frame", ps.r.hosted[k])
				ps.leaf(in, nil)
			}
		case k.Is(Draw, "frame"):
			ps.frame(k, marks)
		case k.Is(Text, "sequence") && k.Get(Text, "name") != "": // a caption's number: its counter's
			name := k.Get(Text, "name")
			if ps.r.seqStyles == nil {
				ps.r.seqStyles = map[string]string{}
			}
			for st, v := range odfStyles {
				if v == k.Get(Style, "num-format") {
					ps.r.seqStyles[name] = st
				}
			}
			ps.leaf(model.Inline{Kind: model.Field, Text: model.SeqField + name}, marks)
		case k.Is(Text, "page-number"):
			ps.leaf(model.Inline{Kind: model.Field, Text: "page"}, marks)
		case k.Is(Text, "page-count"):
			ps.leaf(model.Inline{Kind: model.Field, Text: "pages"}, marks)
		case k.Is(Text, "chapter") && (k.Get(Text, "outline-level") == "1" || k.Get(Text, "outline-level") == "2") &&
			(k.Get(Text, "display") == "name" || k.Get(Text, "display") == ""):
			ps.leaf(model.Inline{Kind: model.Field, Text: map[string]string{"1": "section", "2": "subsection"}[k.Get(Text, "outline-level")]}, marks)
		case k.Is(Text, "title"):
			ps.leaf(model.Inline{Kind: model.Field, Text: "title"}, marks)
		case k.Is(Text, "initial-creator"), k.Is(Text, "author-name"):
			ps.leaf(model.Inline{Kind: model.Field, Text: "author"}, marks)
		default:
			name := prefixes[k.Name.Space] + k.Name.Local
			switch {
			case len(k.Kids) == 0:
				// a leaf piece (a field, a reference mark): carried whole
				if !ps.carry(name, marks, k) {
					ps.skip(name)
				}
			case k.Name.Space == Text && onlyText(k):
				// a field whose result is its text (a date, a sender):
				// its open and close carried around the result
				if end, ok := ps.carryFieldStart(k, marks); ok {
					ps.walk(k, marks)
					if end != "" {
						ps.carryText(name+" (end)", marks, end)
					}
				} else {
					ps.skip(name)
					ps.walk(k, marks)
				}
			default:
				ps.skip(name)
				ps.walk(k, marks)
			}
		}
	}
}

// onlyText reports whether an element holds text alone.
func onlyText(k *office.Node) bool {
	for _, c := range k.Kids {
		if !c.IsText() {
			return false
		}
	}
	return len(k.Kids) > 0
}

// carryFieldStart carries a field element's open tag as an opaque
// inline before its result, and returns its close tag (the caller
// carries that after the result). False when it cannot be written.
func (ps *pstate) carryFieldStart(k *office.Node, marks []office.Mark) (string, bool) {
	name := prefixes[k.Name.Space] + k.Name.Local
	shallow := *k
	shallow.Kids = nil
	open, ok := office.WriteNode(&shallow, fragPrefixes)
	if !ok || !strings.HasSuffix(open, "/>") {
		return "", false
	}
	if !ps.carryText(name+" (start)", marks, strings.TrimSuffix(open, "/>")+">") {
		return "", false
	}
	p, ok := fragPrefixes[k.Name.Space]
	if !ok {
		return "</" + k.Name.Local + ">", true
	}
	return "</" + p + ":" + k.Name.Local + ">", true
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
var linkStyles = map[string]bool{"Internet_20_link": true, "Visited_20_Internet_20_Link": true, "Definition": true, indexLink: true,
	"Footnote_20_anchor": true, "Footnote_20_Symbol": true, "Footnote_20_Characters": true}

// spanMarks are the marks a text style gives: its properties when it is
// automatic, and its parent (or itself) when named.
func (r *reader) spanMarks(name string) []office.Mark {
	var ms []office.Mark
	named := name
	if a := r.auto("text/" + name); a != nil {
		ms = append(ms, office.ODFPropMarks(a.Child(Style, "text-properties"))...)
		named = a.Get(Style, "parent-style-name")
		var p style.Props
		readProps(a, &p)
		r.family(&p)
		if p.Mono != nil && *p.Mono {
			p.Font = nil // (a code span)
		}
		var d model.Attr
		style.SetDirect(&d, p, true)
		if len(d.KV) > 0 {
			ms = append(ms, office.Mark{Kind: model.Span, Key: "d" + name, Attr: d})
		}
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
	// a bookmark InQuire cannot name (a descriptive name, with
	// spaces), or a point bookmark away from its paragraph's start:
	// carried (a point as one piece, a pair as two, at its marks)
	if strings.Contains(name, " ") || point {
		if point {
			if ps.carry("bookmark:"+name, marks, k) {
				return
			}
		} else if ps.carry("bookmark:"+name+" (start)", marks, k) {
			if ps.carriedBM == nil {
				ps.carriedBM = map[string]bool{}
			}
			ps.carriedBM[name] = true
			return
		}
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
	case ps.carriedBM[name]:
		delete(ps.carriedBM, name)
		if !ps.carry("bookmark:"+name+" (end)", nil, k) {
			ps.skip("bookmark:" + name + " (end)")
		}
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

// frame reads a picture; a frame that is no picture (a chart, an
// OLE object) is carried whole, where it stood.
func (ps *pstate) frame(k *office.Node, marks []office.Mark) {
	in, ok := ps.r.pictureOf(k)
	if !ok {
		if ps.carry("draw:frame", marks, k) {
			return
		}
		ps.skip("draw:frame")
		ps.content = true
		return
	}
	ps.leaf(in, marks) // (anchored to the paragraph, in a frame's text: an edit keeps its frame)
}

// pictureOf is a frame's picture as an inline: its size when it is not
// the picture's own (width, and height when the proportions differ).
func (r *reader) pictureOf(k *office.Node) (model.Inline, bool) {
	img := k.Child(Draw, "image")
	if img == nil || len(k.Children(Draw, "image")) != 1 {
		return model.Inline{}, false
	}
	href := img.Get(XLink, "href")
	asset, ok := r.asset(href)
	if !ok && images.IsRemote(href) {
		asset, ok = href, true // a picture linked by its address
	}
	if rel, beside := strings.CutPrefix(href, "../"); !ok && beside && rel != "" {
		asset, ok = rel, true // a picture linked beside the document
	}
	if !ok {
		return model.Inline{}, false
	}
	in := model.Inline{Kind: model.Image, URL: asset, Text: k.Child(SVG, "desc").InnerText(), Title: k.Child(SVG, "title").InnerText()}
	if strings.HasPrefix(href, "../") && asset == strings.TrimPrefix(href, "../") {
		in.Attr.Set("linked", "true") // a file beside the document: kept a link
	}
	if in.Text == "" {
		in.Text = k.Get(SVG, "title")
	}
	if w := readLen(k.Get(SVG, "width")); w != nil {
		nw, nh := naturalSize(r.files[asset])
		if math.Abs(w.Pt()-nw.Pt()) > nw.Pt()/100 {
			in.Attr.Set("width", cmLen(w.Pt()))
		}
		if h := readLen(k.Get(SVG, "height")); h != nil && nw > 0 && math.Abs(h.Pt()-w.Pt()*nh.Pt()/nw.Pt()) > h.Pt()/50 {
			in.Attr.Set("height", cmLen(h.Pt()))
		}
	}
	if a := k.Get(Text, "anchor-type"); a == "paragraph" || a == "char" { // where it is drawn, the text not moved for it
		in.Attr.Set("anchor", "paragraph")
		in.Attr.Set("x", cmLen(readLenOr0(k.Get(SVG, "x"))))
		in.Attr.Set("y", cmLen(readLenOr0(k.Get(SVG, "y"))))
		if r.graphic(k.Get(Draw, "style-name"), Style, "wrap") == "run-through" {
			in.Attr.Set("wrap", "through") // the text runs over it, not under it
		}
	}
	return in, true
}

func readLenOr0(s string) float64 {
	if l := readLen(s); l != nil {
		return l.Pt()
	}
	return 0
}

// cmLen is a length in points written in centimetres.
func cmLen(pt float64) string {
	return strconv.FormatFloat(math.Round(pt/72*2.54*100)/100, 'f', -1, 64) + "cm"
}
