package ooxml

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/style"
	"github.com/LaPingvino/inquire/units"
)

// A paragraph's and a run's own properties (w:pPr, w:rPr) over their
// styles' are their direct formatting: attributes with the styles.toml
// keys (style.Direct), as ODT's automatic styles are.

// leaders are tab leaders as w:tab has them and as tabs writes them.
var leaderIn = map[string]string{"dot": ".", "hyphen": "-", "underscore": "_", "heavy": "_", "middleDot": "·"}
var leaderOut = map[string]string{".": "dot", "-": "hyphen", "_": "underscore", "·": "middleDot"}

func putTabs(p *style.Props) string {
	if p.Tabs == nil {
		return ""
	}
	var b strings.Builder
	b.WriteString("<w:tabs>")
	for _, t := range style.ParseTabs(*p.Tabs) {
		pos := units.Length(t.Pos)
		fmt.Fprintf(&b, `<w:tab w:val="%s" w:pos="%s"`, t.Align, twips(&pos))
		if l := leaderOut[t.Leader]; l != "" {
			b.WriteString(` w:leader="` + l + `"`)
		}
		b.WriteString("/>")
	}
	b.WriteString("</w:tabs>")
	return b.String()
}

func getTabs(n *office.Node, p *style.Props) {
	ts := n.Child(W, "tabs")
	if ts == nil {
		return
	}
	var out []style.Tab
	for _, t := range ts.Children(W, "tab") {
		pos, ok := twipsPt(t.Get(W, "pos"))
		if !ok {
			continue
		}
		tab := style.Tab{Pos: pos, Align: "left"}
		switch v := t.Get(W, "val"); v {
		case "clear", "bar":
			continue
		case "center", "right", "decimal":
			tab.Align = v
		case "end":
			tab.Align = "right"
		}
		if tab.Align == "decimal" {
			tab.Char = "."
		}
		tab.Leader = leaderIn[t.Get(W, "leader")]
		out = append(out, tab)
	}
	tabs := style.FormatTabs(out)
	p.Tabs = &tabs
}

// lineSpacing is w:spacing's line and lineRule for a line height that is
// not a multiple of the leading ("" when none).
func lineSpacing(p *style.Props) string {
	if p.LineHeight == nil {
		return ""
	}
	lh, ok := style.ParseLineHeight(*p.LineHeight)
	switch {
	case !ok:
		return ""
	case lh.Pct > 0:
		return fmt.Sprintf(`w:line="%d" w:lineRule="auto"`, int(math.Round(lh.Pct*240)))
	case lh.Exact > 0:
		return fmt.Sprintf(`w:line="%d" w:lineRule="exact"`, int(math.Round(lh.Exact*20)))
	}
	return fmt.Sprintf(`w:line="%d" w:lineRule="atLeast"`, int(math.Round(lh.AtLeast*20)))
}

// readLineHeight reads an exact or least line height from w:spacing.
func readLineHeight(s *office.Node, p *style.Props) {
	pt, ok := twipsPt(s.Get(W, "line"))
	if !ok || pt <= 0 {
		return
	}
	v := strconv.FormatFloat(math.Round(pt*100)/100, 'f', -1, 64) + "pt"
	switch s.Get(W, "lineRule") {
	case "exact":
		p.LineHeight = &v
	case "atLeast":
		v = "at-least " + v
		p.LineHeight = &v
	}
}

// pPrOrder is the order of w:pPr's children (CT_PPr).
var pPrOrder = func() map[string]int {
	m := map[string]int{}
	for i, n := range strings.Fields(`pStyle keepNext keepLines pageBreakBefore framePr widowControl numPr
		suppressLineNumbers pBdr shd tabs suppressAutoHyphens kinsoku wordWrap overflowPunct topLinePunct autoSpaceDE
		autoSpaceDN bidi adjustRightInd snapToGrid spacing ind contextualSpacing mirrorIndents suppressOverlap jc
		textDirection textAlignment textboxTightWrap outlineLvl divId cnfStyle rPr sectPr pPrChange`) {
		m[n] = i
	}
	return m
}()

// directPPr are the w:pPr children direct formatting gives (keyed by
// their local names).
var directPPr = map[string]bool{"pBdr": true, "shd": true, "tabs": true, "spacing": true, "ind": true, "jc": true,
	"keepLines": true, "widowControl": true, "suppressAutoHyphens": true, "pageBreakBefore": true}

// directElements are the w:pPr children a block's direct formatting
// gives, by local name.
func directElements(a model.Attr) map[string]string {
	els := map[string]string{}
	p, ok := style.Direct(a, false)
	if !ok {
		return els
	}
	for _, pr := range props {
		if !pr.inRun && directPPr[pr.elem] {
			if x := pr.put(&p); x != "" {
				els[pr.elem] = x
			}
		}
	}
	return els
}

// sortedPPr is a w:pPr of elements by local name, in schema order (""
// when none).
func sortedPPr(els map[string]string) string {
	if len(els) == 0 {
		return ""
	}
	names := make([]string, 0, len(els))
	for n := range els {
		names = append(names, n)
	}
	sort.Slice(names, func(i, j int) bool {
		oi, iok := pPrOrder[names[i]]
		oj, jok := pPrOrder[names[j]]
		if !iok {
			oi = 100
		}
		if !jok {
			oj = 100
		}
		return oi < oj || oi == oj && names[i] < names[j]
	})
	var b strings.Builder
	b.WriteString("<w:pPr>")
	for _, n := range names {
		b.WriteString(els[n])
	}
	b.WriteString("</w:pPr>")
	return b.String()
}

// pPrElements are a w:pPr's children's XML by local name.
func pPrElements(s string) map[string]string {
	els := map[string]string{}
	if s == "" {
		return els
	}
	src := "<x xmlns:w=\"" + W + "\">" + s + "</x>"
	t, err := office.Parse([]byte(src))
	if err != nil || t.Root() == nil {
		return els
	}
	pPr := t.Root().Child(W, "pPr")
	if pPr == nil {
		return els
	}
	for _, k := range pPr.Elements() {
		els[k.Name.Local] = src[k.Start:k.End]
	}
	return els
}

// directKey is what a block's direct formatting is known by.
func directKey(a model.Attr) string {
	var b strings.Builder
	for _, k := range style.DirectKeys(false) {
		if v := a.Get(k); v != "" {
			b.WriteString(k + "=" + v + "\x00")
		}
	}
	return b.String()
}

// paraBase is the resolved style a paragraph with style id sid has.
func (r *reader) paraBase(sid string) style.Props {
	if sid == "" {
		sid = r.defPara
	}
	if sid == "" || r.sheet.Get(style.Paragraph, sid) == nil {
		sid = "Normal"
	}
	return r.sheet.Resolve(style.Paragraph, sid)
}

// direct sets a paragraph's direct formatting as its attributes: its
// w:pPr's properties over its style's, and for an empty one its mark's
// run properties (its line's font and size).
func (r *reader) direct(b *model.Block, pPr *office.Node, sid string, empty bool) {
	if pPr == nil {
		return
	}
	var p style.Props
	readProps(pPr, nil, &p)
	if empty {
		var m style.Props
		readProps(nil, pPr.Child(W, "rPr"), &m)
		p.Font, p.Size = m.Font, m.Size
	}
	base := r.paraBase(sid)
	style.SetDirect(&b.Attr, style.DirectOnly(p, base), false)
	if p.PageBreakBefore.On() && !base.PageBreakBefore.On() {
		b.Attr.Set("page-break-before", "true")
	}
	if p.KeepWithNext != nil && *p.KeepWithNext && (base.KeepWithNext == nil || !*base.KeepWithNext) {
		b.Attr.Set("keep-with-next", "true")
	}
}

// runDirect is a run's direct formatting (font, size, colour, underline,
// shading) over its paragraph's and character style's look, as a span's
// mark (none when it has none).
func (ps *pstate) runDirect(rPr *office.Node) []office.Mark {
	if rPr == nil {
		return nil
	}
	var p style.Props
	readProps(nil, rPr, &p)
	if s := rPr.Child(W, "shd"); s != nil {
		p.Background = getShd(rPr)
	}
	if p.Mono != nil && *p.Mono {
		p.Font = nil // (a code span)
	}
	base := ps.base
	if cs := office.StyleName(rPr.Child(W, "rStyle").Get(W, "val")); cs != "" {
		base = style.Over(base, ps.r.sheet.Resolve(style.Character, cs))
	}
	var d model.Attr
	style.SetDirect(&d, style.DirectOnly(p, base), true)
	if len(d.KV) == 0 {
		return nil
	}
	var key strings.Builder
	for _, kv := range d.KV {
		key.WriteString(kv.Key + "=" + kv.Value + "\x00")
	}
	return []office.Mark{{Kind: model.Span, Key: "d" + key.String(), Attr: d}}
}

// runDirectXML adds a span's direct formatting to a run's properties.
func runDirectXML(els map[string]string, a model.Attr) {
	p, ok := style.Direct(a, true)
	if !ok {
		return
	}
	for _, pr := range props {
		if pr.inRun {
			if x := pr.put(&p); x != "" {
				els[pr.elem] = x
			}
		}
	}
	if p.Size != nil {
		els["szCs"] = strings.Replace(els["sz"], "<w:sz ", "<w:szCs ", 1)
	}
	if p.Background != nil {
		els["shd"] = shd(p.Background)
	}
}

// paraRunLook is the run properties a paragraph's own font, size,
// colour, bold, italic give each of its runs (a fresh paragraph's).
func paraRunLook(a model.Attr) string {
	els := map[string]string{}
	runDirectXML(els, a)
	for k, el := range map[string]string{"bold": "<w:b/>", "italic": "<w:i/>", "strike": "<w:strike/>"} {
		if a.Get(k) == "true" {
			els[map[string]string{"bold": "b", "italic": "i", "strike": "strike"}[k]] = el
		}
	}
	if len(els) == 0 {
		return ""
	}
	names := make([]string, 0, len(els))
	for n := range els {
		names = append(names, n)
	}
	sort.Slice(names, func(i, j int) bool { return rPrOrder[names[i]] < rPrOrder[names[j]] })
	var b strings.Builder
	for _, n := range names {
		b.WriteString(els[n])
	}
	return b.String()
}

// liftDirect moves a span's direct formatting that covers a whole
// paragraph to the paragraph.
func liftDirect(b *model.Block) {
	if len(b.Inlines) != 1 || b.Inlines[0].Kind != model.Span {
		return
	}
	sp := b.Inlines[0]
	if sp.Attr.ID != "" || len(sp.Attr.Classes) > 0 {
		return
	}
	for _, kv := range sp.Attr.KV {
		if !office.DirectSpanKey[kv.Key] {
			return
		}
	}
	for _, kv := range sp.Attr.KV {
		b.Attr.Set(kv.Key, kv.Value)
	}
	b.Inlines = sp.Children
}
