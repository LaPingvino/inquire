package office

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/style"
)

// PropPrefix starts the names of the custom document properties (DOCX
// docProps/custom.xml, ODT meta:user-defined) that carry the meta a
// package has no element of its own for (docs/DESIGN.md §1.7: the
// native equivalent first, else kept beside it).
const PropPrefix = "inquire:"

// Prop is one custom document property.
type Prop struct{ Name, Value string }

// Props are the custom properties a document's meta gives, in a fixed
// order.
func Props(b *bundle.Bundle) []Prop {
	var ps []Prop
	add := func(k, v string) {
		if v != "" {
			ps = append(ps, Prop{PropPrefix + k, v})
		}
	}
	m := b.Meta
	add("kind", m.Kind)
	add("paper", m.Paper)
	if m.SlideLevel != 0 {
		add("slide-level", strconv.Itoa(m.SlideLevel))
	}
	add("bibliography", m.Bibliography)
	add("csl", m.CSL)
	add("diagram-style", m.DiagramStyle)
	// the page settings of layout.toml a word processor has no word for,
	// always: they also say the file is InQuire's (PageFlags)
	pn, top := "auto", "false"
	if l := b.Layout; l != nil {
		if l.Page.PageNumbers != nil {
			pn = strconv.FormatBool(*l.Page.PageNumbers)
		}
		top = strconv.FormatBool(l.Page.SpaceAtTop)
	}
	ps = append(ps, Prop{PropPrefix + "page-numbers", pn}, Prop{PropPrefix + "space-at-top", top})
	if l := b.Layout; l != nil && l.Page.NumberFirstPage != nil { // InQuire's own numbers: no footer to say it in
		ps = append(ps, Prop{PropPrefix + "number-first-page", strconv.FormatBool(*l.Page.NumberFirstPage)})
	}
	if l := b.Layout; l != nil { // the name of page 1's master, when it has a background to carry
		if n := l.MasterOf(1); n != "" && n != "Default" && l.Masters[n] != nil && (l.Masters[n].Image != "" || l.Masters[n].Background != "") {
			add("master", n)
		}
	}
	model.Walk(b.Doc.Blocks, func(bl, _ *model.Block) bool { // a frame's id is not its name
		if f := bl.Attr.Get("frame"); f != "" && bl.Attr.ID != "" && (bl.Kind == model.Div || bl.Kind == model.Para) {
			ps = append(ps, Prop{FrameIDProp(f), bl.Attr.ID})
		}
		return true
	})
	return append(ps, TOCProps(b.Doc.Blocks)...)
}

// PageFlags are layout.toml's page-numbers and space-at-top as the
// custom properties give them; ok is false when they do not (a file
// InQuire did not write), and a reader goes by the word processor's
// ways.
func PageFlags(props map[string]string) (pageNumbers *bool, spaceAtTop, ok bool) {
	pn, ok := props[PropPrefix+"page-numbers"]
	if !ok {
		return nil, false, false
	}
	if v, err := strconv.ParseBool(pn); err == nil {
		pageNumbers = &v
	}
	return pageNumbers, props[PropPrefix+"space-at-top"] == "true", true
}

// NumberFirstPage is layout.toml's number-first-page as the custom
// properties give it (nil: not said). InQuire's own page numbers are
// not written into a word processor's footer, so whether page 1 has one
// travels as a property.
func NumberFirstPage(props map[string]string) *bool {
	v, err := strconv.ParseBool(props[PropPrefix+"number-first-page"])
	if err != nil {
		return nil
	}
	return &v
}

// StandIn is the block an element InQuire does not model becomes when
// its package is not kept (docs/DESIGN.md §1.7, a visual stand-in): its
// text as a paragraph, unmapped=kind saying what it was; nil when it
// has no text.
func StandIn(kind, text string) *model.Block {
	text = strings.Join(strings.Fields(text), " ")
	if text == "" {
		return nil
	}
	b := &model.Block{Kind: model.Para, Inlines: []model.Inline{model.T(text)}}
	b.Attr.Set("unmapped", kind)
	return b
}

// LeadingMarks are the custom properties naming the paragraph styles'
// exact line heights as InQuire's leading (style.WithExactLeading).
func LeadingMarks(s *style.Sheet) []Prop {
	var out []Prop
	for _, n := range s.Names(style.Paragraph) {
		if _, mark := s.WithExactLeading(n, s.Get(style.Paragraph, n)); mark != "" {
			out = append(out, Prop{Name: style.LeadingMarkProp(n), Value: mark})
		}
	}
	return out
}

// WidowsMarks are the custom properties keeping the paragraph styles'
// widows and orphans a word processor's single switch cannot say
// (style.WidowsMark: DOCX's w:widowControl is 2 lines or none).
func WidowsMarks(s *style.Sheet) []Prop {
	var out []Prop
	for _, n := range s.Names(style.Paragraph) {
		if p := s.Get(style.Paragraph, n); p != nil {
			if mark := style.WidowsMark(p); mark != "" {
				out = append(out, Prop{Name: style.WidowsMarkProp(n), Value: mark})
			}
		}
	}
	return out
}

// BoxMarks are the custom properties keeping the character styles'
// box (a pill's padding and radius), which neither ODF's nor Word's
// run shading can say (style.BoxMark); with tables, the table styles'
// padding too (ODF's table styles have none of their cells': each
// cell carries it).
func BoxMarks(s *style.Sheet, tables bool) []Prop {
	var out []Prop
	for _, n := range s.Names(style.Paragraph) { // a box: its radius, badge, exact borders and padding
		if p := s.Get(style.Paragraph, n); p != nil && s.Own[style.Paragraph][n] {
			if mark := style.BoxMarkText(*p); mark != "" {
				out = append(out, Prop{Name: style.BoxMarkProp(style.Paragraph, n), Value: mark})
			}
		}
	}
	fams := []string{style.Character}
	if tables {
		fams = append(fams, style.Table)
	}
	for _, fam := range fams {
		for _, n := range s.Names(fam) {
			if p := s.Get(fam, n); p != nil {
				q := *p
				if fam == style.Character {
					q.Border = nil // (table_only_property says it)
				}
				if mark := style.BoxMark(&q); mark != "" {
					out = append(out, Prop{Name: style.BoxMarkProp(fam, n), Value: mark})
				}
			}
		}
	}
	return out
}

// BoxLoss is the Lossy line for a character style's box (BoxLosses).
const BoxLoss = "a character style's background box (a pill's padding and rounded corners) is drawn square and tight " +
	"around its text, as a run's shading: kept as a custom property, read back"

// BoxLosses say the character styles whose background box (a pill: its
// padding, its rounded corners) an office document draws square and
// tight around the text, as a run's shading is: Word and LibreOffice have
// no padding or radius for it. A rounded inline shape holding the text
// would look the part, but it takes the text out of the line (no wrap,
// no style of its own, lost by readers that skip text boxes), so the
// shading stays and the box is kept in a custom property (BoxMarks).
func BoxLosses(s *style.Sheet, format string) []string {
	var out []string
	for _, n := range s.Names(style.Paragraph) {
		p := s.Get(style.Paragraph, n)
		if p == nil || !s.Own[style.Paragraph][n] {
			continue
		}
		var what []string
		if p.Radius != nil && style.HasBox(*p) {
			what = append(what, "its rounded corners")
		}
		if p.Badge != nil || p.BadgeImage != nil {
			what = append(what, "its badge")
		}
		if len(what) > 0 {
			out = append(out, fmt.Sprintf("paragraph style %s: %s, which %s's paragraph borders cannot draw, are left out "+
				"(its box is drawn with its borders, shading and padding); kept as the custom property %s, read back",
				n, strings.Join(what, " and "), format, style.BoxMarkProp(style.Paragraph, n)))
		}
	}
	for _, n := range s.Names(style.Character) {
		p := s.Get(style.Character, n)
		if p == nil || !s.Own[style.Character][n] || p.Padding == nil && p.Radius == nil {
			continue
		}
		var what []string
		if p.Padding != nil {
			what = append(what, "padding "+string(*p.Padding))
		}
		if p.Radius != nil {
			what = append(what, "radius "+style.Pt(*p.Radius))
		}
		out = append(out, fmt.Sprintf("character style %s: its background is drawn square and tight around the text in %s "+
			"(Word and LibreOffice give a run's shading no padding or rounded corners); %s kept as the custom property %s, read back",
			n, format, strings.Join(what, ", "), style.BoxMarkProp(style.Character, n)))
	}
	return out
}

// TableKeepMarks are the custom properties keeping the table styles'
// keeps, which a Word table style cannot say (its tables carry them,
// row by row): "together", "next" or both (style.TableKeepMark).
func TableKeepMarks(s *style.Sheet) []Prop {
	var out []Prop
	for _, n := range s.Names(style.Table) {
		if p := s.Get(style.Table, n); p != nil {
			if mark := style.TableKeepMark(p); mark != "" {
				out = append(out, Prop{Name: style.TableKeepMarkProp(n), Value: mark})
			}
		}
	}
	return out
}

// A div kept together has no element of its own in a word processor's
// body (its paragraphs stand there one after another): its keep is
// expanded on them, each kept together and with the next but the last
// (DivKeeps), which reads back as the same keeps on its paragraphs.
const (
	KeepInDiv     = "in"        // a paragraph before the div's last
	KeepLastInDiv = "last"      // its last paragraph
	KeepLastNext  = "last-next" // its last, the div kept with the next block too
)

// DivKeep is how the last of a div's paragraphs is kept ("" if the div
// is not kept together).
func DivKeep(div *model.Block) string {
	if div.Kind != model.Div || div.Attr.Get("keep-together") != "true" {
		return ""
	}
	if div.Attr.Get("keep-with-next") == "true" {
		return KeepLastNext
	}
	return KeepLastInDiv
}

// KeepAttr is a paragraph's attributes with its div's keep (DivKeep)
// expanded on it.
func KeepAttr(a model.Attr, keep string) model.Attr {
	if keep == "" {
		return a
	}
	a.KV = slices.Clone(a.KV) // (not the block's own)
	a.Set("keep-together", "true")
	if keep != KeepLastInDiv {
		a.Set("keep-with-next", "true")
	}
	return a
}

// FrameIDProp is the custom property that keeps the id of the block of
// the anchored frame named name.
func FrameIDProp(name string) string { return PropPrefix + "frame-id:" + name }

// PackageProps are a package's custom properties by name: DOCX
// docProps/custom.xml's, ODT meta.xml's meta:user-defined.
func PackageProps(p *Package) map[string]string {
	out := map[string]string{}
	if d, err := p.Read("docProps/custom.xml"); err == nil {
		if t, err := Parse(d); err == nil && t.Root() != nil {
			for _, k := range t.Root().Elements() {
				if v := k.Elements(); len(v) > 0 {
					out[k.Get("", "name")] = v[0].InnerText()
				}
			}
		}
	}
	if d, err := p.Read("meta.xml"); err == nil {
		if t, err := Parse(d); err == nil {
			if m := t.Find(nsOfficeODF, "meta"); m != nil {
				for _, u := range m.Children(nsMetaODF, "user-defined") {
					out[u.Get(nsMetaODF, "name")] = u.InnerText()
				}
			}
		}
	}
	return out
}

// the ODF namespaces PackageProps reads
const (
	nsOfficeODF = "urn:oasis:names:tc:opendocument:xmlns:office:1.0"
	nsMetaODF   = "urn:oasis:names:tc:opendocument:xmlns:meta:1.0"
)

// SetProp takes one custom property into the bundle; false when it is
// not one of InQuire's.
func SetProp(b *bundle.Bundle, name, value string) bool {
	k, ok := strings.CutPrefix(name, PropPrefix)
	if !ok {
		return false
	}
	value = strings.TrimSpace(value)
	m := &b.Meta
	switch k {
	case "kind":
		m.Kind = value
	case "paper":
		m.Paper = value
	case "slide-level":
		m.SlideLevel, _ = strconv.Atoi(value)
	case "bibliography":
		m.Bibliography = value
	case "csl":
		m.CSL = value
	case "diagram-style":
		m.DiagramStyle = value
	default:
		return false
	}
	return true
}

// LangTag splits a language tag ("pt-BR", "sr-Latn-RS") into its
// language, script and country, as ODF's fo:language, fo:script and
// fo:country have them.
func LangTag(tag string) (lang, script, country string) {
	parts := strings.Split(tag, "-")
	lang = strings.ToLower(parts[0])
	for _, p := range parts[1:] {
		switch {
		case len(p) == 2 || len(p) == 3 && p[0] >= '0' && p[0] <= '9':
			country = strings.ToUpper(p)
		case len(p) == 4:
			script = p
		}
	}
	return lang, script, country
}

// JoinLang is LangTag's reverse ("" for no language, or ODF's "none"
// and "zxx").
func JoinLang(lang, script, country string) string {
	if lang == "" || lang == "none" || lang == "zxx" {
		return ""
	}
	tag := lang
	if script != "" {
		tag += "-" + script
	}
	if country != "" && country != "none" {
		tag += "-" + country
	}
	return tag
}

// SourceStyle reports whether a paragraph style is a quote's source's
// (Attribution, "Quote Source"): based on a quote style, it is no quote.
func SourceStyle(name string) bool {
	n := strings.ToLower(name)
	return strings.Contains(n, "attribution") || strings.Contains(n, "source")
}

// LeadingAttr is a paragraph's attributes with the line height an office
// file gives it for its style's leading (style.DirectLeading) set
// directly: a size of its own, a picture in its lines, or (tall) a frame
// standing in them as a character.
func LeadingAttr(s *style.Sheet, st string, b *model.Block, tall bool) model.Attr {
	a := b.Attr
	d, _ := style.Direct(a, false)
	model.WalkInlines([]*model.Block{b}, func(in *model.Inline) { tall = tall || in.Kind == model.Image })
	lh := s.DirectLeading(st, d, tall)
	if lh == "" {
		return a
	}
	a.KV = append([]model.KV(nil), a.KV...)
	a.Set("line-height", lh)
	return a
}

// AsChar reports whether a frame written into a paragraph stands in its
// lines as a character (ODT as-char, DOCX wp:inline).
func AsChar(frames []string) bool {
	for _, x := range frames {
		if strings.Contains(x, `text:anchor-type="as-char"`) || strings.Contains(x, "<wp:inline") {
			return true
		}
	}
	return false
}

// DropLeadingAttrs takes back the line heights LeadingAttr gave the
// paragraphs of a file InQuire wrote (its styles' leading marks among
// props): a line height a paragraph has that is the one LeadingAttr
// gives it again (after a frame: as a tall one) was not the document's
// own.
func DropLeadingAttrs(s *style.Sheet, props map[string]string, blocks []*model.Block) {
	if !HasLeadingMarks(props) {
		return
	}
	var drop func(bs []*model.Block)
	drop = func(bs []*model.Block) {
		for i, b := range bs {
			drop(b.Children)
			lh := b.Attr.Get("line-height")
			if lh == "" || b.Kind != model.Para && b.Kind != model.Heading {
				continue
			}
			without := *b
			without.Attr.KV = append([]model.KV(nil), b.Attr.KV...)
			without.Attr.Delete("line-height")
			afterFrame := i > 0 && bs[i-1].Attr.Get("frame") != ""
			if sameLineHeight(LeadingAttr(s, b.Attr.Style(), &without, afterFrame).Get("line-height"), lh) {
				b.Attr.Delete("line-height")
			}
		}
	}
	drop(blocks)
}

// sameLineHeight reports whether two line heights are one, a DOCX's
// rounding to twentieths of a point aside.
func sameLineHeight(a, b string) bool {
	x, ok := style.ParseLineHeight(a)
	y, ok2 := style.ParseLineHeight(b)
	near := func(p, q float64) bool { return p-q < 0.06 && q-p < 0.06 }
	return ok && ok2 && (x.Exact > 0) == (y.Exact > 0) && (x.AtLeast > 0) == (y.AtLeast > 0) && x.Pct == y.Pct &&
		near(x.Exact, y.Exact) && near(x.AtLeast, y.AtLeast)
}

// HasLeadingMarks reports whether a package's custom properties mark
// its styles' exact lines as InQuire's leading (a file InQuire wrote
// so): only then do a patch's styles get their leading so (a foreign
// file's line heights stay as its program has them).
func HasLeadingMarks(props map[string]string) bool {
	for k := range props {
		if strings.HasPrefix(k, style.LeadingMarkProp("")) {
			return true
		}
	}
	return false
}

// PatchLeading is the paragraph style own as a patch writes it: its
// leading as an exact line (style.Sheet.WithExactLeading) in a file that
// marks leading, or where the edit gave the style a leading (an office
// file read has none: its line heights are the office's), or whose
// exact line the edit changed (LeadingLineChanged); a mark that is
// new or changed is added to marks. Other styles stay as they were.
func PatchLeading(was, s *style.Sheet, props map[string]string, name string, own *style.Props, marks *[]Prop) *style.Props {
	if own == nil || !HasLeadingMarks(props) && own.Leading == nil && !LeadingLineChanged(was, s, name) {
		return own
	}
	q, mark := s.WithExactLeading(name, own)
	if mark != "" && props[style.LeadingMarkProp(name)] != mark {
		*marks = append(*marks, Prop{Name: style.LeadingMarkProp(name), Value: mark})
	}
	return q
}

// LeadingLineChanged reports whether the exact line a paragraph style
// gets from its leading (style.ExactLeading: the leading it inherits
// times a size of its own) differs in now from was, the sheet the file
// was read as: an edit to a style it is based on changed it, and a
// patch rewrites it (else it would keep its parent's line, too short for
// a bigger size, and clip).
func LeadingLineChanged(was, now *style.Sheet, name string) bool {
	own := now.Get(style.Paragraph, name)
	if own == nil {
		return false
	}
	if own.LineHeight == nil && now.GrownLine(name) != was.GrownLine(name) {
		return true // the exact line over it, grown for its bigger size, changed (style.Sheet.GrownLine)
	}
	pt, ok := style.ExactLeading(*own, now.Resolve(style.Paragraph, name))
	if !ok {
		return false
	}
	old := was.Get(style.Paragraph, name)
	if old == nil {
		return true
	}
	wpt, wok := style.ExactLeading(*old, was.Resolve(style.Paragraph, name))
	return !wok || wpt != pt
}
