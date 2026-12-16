package odf

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/style"
	"github.com/LaPingvino/inquire/units"
)

// prop is one row of docs/DESIGN.md §4.1 for ODF: the attributes a style
// property is written as on style:paragraph-properties or
// style:text-properties, and how it is read back.
type prop struct {
	inText bool
	put    func(p *style.Props) string
	get    func(n *office.Node, p *style.Props)
}

func ptLen(l *units.Length) string {
	return strconv.FormatFloat(math.Round(l.Pt()*100)/100, 'f', -1, 64) + "pt"
}

func readLen(s string) *units.Length {
	if s == "" {
		return nil
	}
	f, err := units.ParseLength(s)
	if err != nil {
		return nil
	}
	l := units.Length(math.Round(f*100) / 100)
	return &l
}

func lenProp(inText bool, space, attr string, f func(p *style.Props) **units.Length) prop {
	return prop{inText,
		func(p *style.Props) string {
			if v := *f(p); v != nil {
				return fmt.Sprintf(` %s:%s="%s"`, prefix(space), attr, ptLen(v))
			}
			return ""
		},
		func(n *office.Node, p *style.Props) {
			if v := readLen(n.Get(space, attr)); v != nil {
				*f(p) = v
			}
		}}
}

// intProp is a property written as a whole number.
func intProp(space, attr string, f func(p *style.Props) **int) prop {
	return prop{false,
		func(p *style.Props) string {
			if v := *f(p); v != nil {
				return fmt.Sprintf(` %s:%s="%d"`, prefix(space), attr, *v)
			}
			return ""
		},
		func(n *office.Node, p *style.Props) {
			if v, err := strconv.Atoi(n.Get(space, attr)); err == nil && v >= 0 {
				*f(p) = &v
			}
		}}
}

// boolProp is a property written as attr="on" when true and attr="off"
// when false.
func boolProp(inText bool, space, attr, on, off string, f func(p *style.Props) **bool) prop {
	return prop{inText,
		func(p *style.Props) string {
			v := *f(p)
			if v == nil {
				return ""
			}
			val := off
			if *v {
				val = on
			}
			return fmt.Sprintf(` %s:%s="%s"`, prefix(space), attr, val)
		},
		func(n *office.Node, p *style.Props) {
			if n.Has(space, attr) {
				v := n.Get(space, attr) == on
				*f(p) = &v
			}
		}}
}

func strProp(inText bool, space, attr string, f func(p *style.Props) **string) prop {
	return prop{inText,
		func(p *style.Props) string {
			if v := *f(p); v != nil {
				return fmt.Sprintf(` %s:%s="%s"`, prefix(space), attr, office.Attr(*v))
			}
			return ""
		},
		func(n *office.Node, p *style.Props) {
			if v := n.Get(space, attr); v != "" && v != "transparent" {
				*f(p) = &v
			}
		}}
}

func prefix(space string) string {
	return map[string]string{FO: "fo", Style: "style"}[space]
}

var monoFonts = office.MonoFonts

const monoFont = "Courier New"

var props = []prop{
	lenProp(false, FO, "margin-top", func(p *style.Props) **units.Length { return &p.SpaceBefore }),
	lenProp(false, FO, "margin-bottom", func(p *style.Props) **units.Length { return &p.SpaceAfter }),
	lenProp(false, FO, "margin-left", func(p *style.Props) **units.Length { return &p.IndentLeft }),
	lenProp(false, FO, "margin-right", func(p *style.Props) **units.Length { return &p.IndentRight }),
	lenProp(false, FO, "text-indent", func(p *style.Props) **units.Length { return &p.IndentFirst }),
	{false, putLeading, getLeading},
	lenProp(false, Style, "tab-stop-distance", func(p *style.Props) **units.Length { return &p.TabDistance }),
	{false, putAlign, getAlign},
	boolProp(false, FO, "keep-with-next", "always", "auto", func(p *style.Props) **bool { return &p.KeepWithNext }),
	boolProp(false, FO, "keep-together", "always", "auto", func(p *style.Props) **bool { return &p.KeepTogether }),
	intProp(FO, "widows", func(p *style.Props) **int { return &p.Widows }),
	intProp(FO, "orphans", func(p *style.Props) **int { return &p.Orphans }),
	{false, func(p *style.Props) string { // a side as a page break (the side: the paragraph's master page)
		if p.PageBreakBefore == nil {
			return ""
		}
		if p.PageBreakBefore.On() {
			return ` fo:break-before="page"`
		}
		return ` fo:break-before="auto"`
	}, func(n *office.Node, p *style.Props) {
		if n.Has(FO, "break-before") {
			p.PageBreakBefore = style.BreakOf(n.Get(FO, "break-before") == "page")
		}
	}},
	strProp(false, FO, "background-color", func(p *style.Props) **string { return &p.Background }),
	{false, putBox, getBox},
	{true, putFont, getFont},
	lenProp(true, FO, "font-size", func(p *style.Props) **units.Length { return &p.Size }),
	{true, putWeight, getWeight},
	boolProp(true, FO, "font-style", "italic", "normal", func(p *style.Props) **bool { return &p.Italic }),
	boolProp(true, Style, "text-underline-style", "solid", "none", func(p *style.Props) **bool { return &p.Underline }),
	boolProp(true, Style, "text-line-through-style", "solid", "none", func(p *style.Props) **bool { return &p.Strike }),
	boolProp(true, FO, "font-variant", "small-caps", "normal", func(p *style.Props) **bool { return &p.SmallCaps }),
	strProp(true, FO, "color", func(p *style.Props) **string { return &p.Color }),
	lenProp(true, FO, "letter-spacing", func(p *style.Props) **units.Length { return &p.LetterSpacing }),
	boolProp(true, FO, "hyphenate", "true", "false", func(p *style.Props) **bool { return &p.Hyphenation }),
	{true, func(p *style.Props) string { // a style's language (fo:language, fo:country, fo:script)
		if p.Lang == nil || *p.Lang == "" {
			return ""
		}
		return langAttrs(*p.Lang)
	}, func(n *office.Node, p *style.Props) {
		if l := office.JoinLang(n.Get(FO, "language"), n.Get(FO, "script"), n.Get(FO, "country")); l != "" {
			p.Lang = &l
		}
	}},
}

// putWeight writes bold and a weight as fo:font-weight: a weight as its
// number (bold over it the heavier one, as InQuire prints it), bold
// alone as "bold" or "normal".
func putWeight(p *style.Props) string {
	if p.Weight != nil {
		w := int(*p.Weight)
		if p.Bold != nil && *p.Bold {
			w = 700
			if *p.Weight >= 600 {
				w = 900
			}
		}
		switch w {
		case 400:
			return ` fo:font-weight="normal"`
		case 700:
			return ` fo:font-weight="bold"`
		}
		return fmt.Sprintf(` fo:font-weight="%d"`, w)
	}
	if p.Bold == nil {
		return ""
	}
	if *p.Bold {
		return ` fo:font-weight="bold"`
	}
	return ` fo:font-weight="normal"`
}

// getWeight reads fo:font-weight: bold, normal (and 700, 400) as bold;
// another number as the weight.
func getWeight(n *office.Node, p *style.Props) {
	v := n.Get(FO, "font-weight")
	switch v {
	case "":
		return
	case "bold", "700":
		b := true
		p.Bold = &b
		return
	case "normal", "400":
		b := false
		p.Bold = &b
		return
	}
	if w, err := style.ParseWeight(v); err == nil {
		p.Weight = &w
	}
}

// putLeading writes an office line height, else InQuire's leading as a
// share of the font's line.
func putLeading(p *style.Props) string {
	if p.LineHeight != nil {
		lh, ok := style.ParseLineHeight(*p.LineHeight)
		switch {
		case !ok:
		case lh.Pct > 0:
			return fmt.Sprintf(` fo:line-height="%s%%"`, strconv.FormatFloat(math.Round(lh.Pct*1000)/10, 'f', -1, 64))
		case lh.Exact > 0:
			return ` fo:line-height="` + ptLen(lenOf(lh.Exact)) + `"`
		case lh.AtLeast > 0:
			return ` style:line-height-at-least="` + ptLen(lenOf(lh.AtLeast)) + `"`
		}
	}
	if p.Leading == nil {
		return ""
	}
	return fmt.Sprintf(` fo:line-height="%s%%"`, strconv.FormatFloat(math.Round(*p.Leading*1000)/10, 'f', -1, 64))
}

func lenOf(pt float64) *units.Length { l := units.Length(pt); return &l }

// getLeading reads fo:line-height (a share of the font's line, or a
// height) and style:line-height-at-least as an office line height.
func getLeading(n *office.Node, p *style.Props) {
	v := n.Get(FO, "line-height")
	if pc, ok := strings.CutSuffix(v, "%"); ok {
		if f, err := strconv.ParseFloat(pc, 64); err == nil {
			lh := strconv.FormatFloat(math.Round(f*10)/10, 'f', -1, 64) + "%"
			p.LineHeight = &lh
		}
		return
	}
	if l := readLen(v); l != nil && v != "normal" {
		lh := ptLen(l)
		p.LineHeight = &lh
		return
	}
	if l := readLen(n.Get(Style, "line-height-at-least")); l != nil {
		lh := "at-least " + ptLen(l)
		p.LineHeight = &lh
	}
}

// tabStopsXML is a paragraph's tab stops as style:tab-stops ("": none).
func tabStopsXML(p *style.Props) string {
	if p.Tabs == nil {
		return ""
	}
	var b strings.Builder
	b.WriteString("<style:tab-stops>")
	for _, t := range style.ParseTabs(*p.Tabs) {
		fmt.Fprintf(&b, `<style:tab-stop style:position="%s"`, style.Cm(t.Pos))
		if t.Align != "left" {
			fmt.Fprintf(&b, ` style:type="%s"`, t.Align)
		}
		if t.Align == "decimal" {
			fmt.Fprintf(&b, ` style:char="%s"`, office.Attr(t.Char))
		}
		if t.Leader != "" {
			fmt.Fprintf(&b, ` style:leader-style="solid" style:leader-text="%s"`, office.Attr(t.Leader))
		}
		b.WriteString("/>")
	}
	b.WriteString("</style:tab-stops>")
	return b.String()
}

// readTabs reads style:tab-stops.
func readTabs(pp *office.Node, p *style.Props) {
	ts := pp.Child(Style, "tab-stops")
	if ts == nil {
		return
	}
	var out []style.Tab
	for _, t := range ts.Children(Style, "tab-stop") {
		pos := readLen(t.Get(Style, "position"))
		if pos == nil {
			continue
		}
		tab := style.Tab{Pos: pos.Pt(), Align: "left"}
		switch typ := t.Get(Style, "type"); typ {
		case "center", "right":
			tab.Align = typ
		case "char":
			tab.Align, tab.Char = "decimal", cmpOr(t.Get(Style, "char"), ".")
		}
		if lt := t.Get(Style, "leader-text"); lt != "" && lt != " " {
			tab.Leader = lt
		} else if ls := t.Get(Style, "leader-style"); ls != "" && ls != "none" {
			tab.Leader = map[string]string{"dotted": ".", "dash": "-", "solid": "_"}[ls]
		}
		out = append(out, tab)
	}
	tabs := style.FormatTabs(out)
	p.Tabs = &tabs
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

var alignOut = map[string]string{"left": "start", "center": "center", "right": "end", "justify": "justify"}
var alignIn = map[string]string{"start": "left", "left": "left", "center": "center", "end": "right", "right": "right", "justify": "justify"}

func putAlign(p *style.Props) string {
	if p.Align == nil || alignOut[*p.Align] == "" {
		return ""
	}
	return ` fo:text-align="` + alignOut[*p.Align] + `"`
}

func getAlign(n *office.Node, p *style.Props) {
	if a := alignIn[n.Get(FO, "text-align")]; a != "" {
		p.Align = &a
	}
}

func putFont(p *style.Props) string {
	switch {
	case p.Font != nil:
		return ` fo:font-family="` + office.Attr(*p.Font) + `"`
	case p.Mono != nil && *p.Mono:
		return ` fo:font-family="` + monoFont + `"`
	}
	return ""
}

func getFont(n *office.Node, p *style.Props) {
	name := strings.Trim(n.Get(FO, "font-family"), "'\"")
	if name == "" {
		name = n.Get(Style, "font-name")
	}
	if name == "" {
		return
	}
	if monoFonts[name] {
		t := true
		p.Mono = &t
		return
	}
	p.Font = &name
}

func propsAttrs(p *style.Props, inText bool) string {
	var b strings.Builder
	for _, pr := range props {
		if pr.inText == inText {
			b.WriteString(pr.put(p))
		}
	}
	return b.String()
}

// paraPropsXML is style:paragraph-properties for p ("": none set).
func paraPropsXML(p *style.Props) string {
	a, tabs := propsAttrs(p, false), tabStopsXML(p)
	switch {
	case tabs != "":
		return "<style:paragraph-properties" + a + ">" + tabs + "</style:paragraph-properties>"
	case a != "":
		return "<style:paragraph-properties" + a + "/>"
	}
	return ""
}

// textBackground is a text style's background (its spans'), as
// style:text-properties' fo:background-color ("" none).
func textBackground(p *style.Props) string {
	if p.Background == nil {
		return ""
	}
	return ` fo:background-color="` + office.Attr(*p.Background) + `"`
}

// readTableKeeps reads a table's keeps from its style:table-properties.
func readTableKeeps(t *office.Node, p *style.Props) {
	if v := t.Get(Style, "may-break-between-rows"); v != "" {
		b := v == "false"
		p.KeepTogether = &b
	}
	if v := t.Get(FO, "keep-with-next"); v != "" {
		b := v == "always"
		p.KeepWithNext = &b
	}
}

// readProps reads a style's paragraph and text properties.
func readProps(n *office.Node, p *style.Props) {
	pp, tp := n.Child(Style, "paragraph-properties"), n.Child(Style, "text-properties")
	for _, pr := range props {
		x := pp
		if pr.inText {
			x = tp
		}
		if x != nil {
			pr.get(x, p)
		}
	}
	if pp != nil {
		readTabs(pp, p)
	}
	if bg := tp.Get(FO, "background-color"); pp == nil && tp != nil && bg != "" && bg != "transparent" {
		p.Background = &bg // a text style's (a span's) background
	}
	if t := n.Child(Style, "table-properties"); t != nil {
		readTableKeeps(t, p)
	}
	if v := n.Get(Style, "default-outline-level"); v != "" {
		if l, err := strconv.Atoi(v); err == nil {
			p.OutlineLevel = &l
		}
	}
}

// styleXML is one style:style element.
func styleXML(fam, name string, p *style.Props, display string, xname func(fam, name string) string) string {
	if xname == nil {
		xname = func(_, n string) string { return n }
	}
	family := map[string]string{style.Paragraph: "paragraph", style.Character: "text", style.Table: "table"}[fam]
	var b strings.Builder
	fmt.Fprintf(&b, `<style:style style:name="%s" style:family="%s"`, office.Attr(xname(fam, name)), family)
	if display != "" && display != name {
		fmt.Fprintf(&b, ` style:display-name="%s"`, office.Attr(display))
	}
	if p.BasedOn != "" {
		fmt.Fprintf(&b, ` style:parent-style-name="%s"`, office.Attr(xname(fam, p.BasedOn)))
	}
	if p.Next != "" && fam == style.Paragraph {
		fmt.Fprintf(&b, ` style:next-style-name="%s"`, office.Attr(xname(fam, p.Next)))
	}
	if p.OutlineLevel != nil && fam == style.Paragraph {
		fmt.Fprintf(&b, ` style:default-outline-level="%d"`, *p.OutlineLevel)
	}
	b.WriteString(">")
	if fam == style.Paragraph {
		b.WriteString(paraPropsXML(p))
	}
	if a := tableKeepAttrs(p); fam == style.Table && a != "" {
		b.WriteString("<style:table-properties" + a + "/>")
	}
	if fam != style.Table {
		a := propsAttrs(p, true)
		if fam == style.Character {
			a += textBackground(p)
		}
		if a != "" {
			b.WriteString("<style:text-properties" + a + "/>")
		}
	}
	b.WriteString("</style:style>")
	return b.String()
}

var displayNames = map[string]string{"Heading1": "Heading 1", "Heading2": "Heading 2", "Heading3": "Heading 3",
	"Heading4": "Heading 4", "Heading5": "Heading 5", "Heading6": "Heading 6", "ListBullet": "List Bullet",
	"ListNumber": "List Number", "FootnoteText": "Footnote Text", "CodeChar": "Code Char",
	"TOCHeading": "Contents Heading", "TOC1": "Contents 1", "TOC2": "Contents 2", "TOC3": "Contents 3", "TOC4": "Contents 4",
	"TOC5": "Contents 5", "TOC6": "Contents 6"}

// extraStyles are styles the writer uses that styles.toml has no word
// for.
const extraStyles = `<style:style style:name="HorizontalLine" style:display-name="Horizontal Line" style:family="paragraph">` +
	`<style:paragraph-properties fo:border-bottom="0.5pt solid #808080" fo:padding="0pt" fo:margin-bottom="6pt"/></style:style>` +
	`<style:style style:name="` + indexLink + `" style:display-name="Index Link" style:family="text"/>`

// indexLink is the text style of a table of contents' links: none of
// its own, so they print as the entry around them (LibreOffice's "Index
// Link"; without it a link prints as an Internet link, blue).
const indexLink = "Index_20_Link"

// stylesXML is a fresh styles.xml: the sheet's styles, the page.
func stylesXML(s *style.Sheet, page, lang, masters, outline string) []byte {
	var b strings.Builder
	b.WriteString(xmlHeader + `<office:document-styles ` + rootNS + `><office:styles>`)
	if lang != "" { // the document's language (meta's)
		b.WriteString(`<style:default-style style:family="paragraph">` + langProps(lang) + `</style:default-style>`)
	}
	for _, fam := range []string{style.Paragraph, style.Character, style.Table} {
		for _, n := range s.Names(fam) {
			own := s.Get(fam, n)
			if fam == style.Paragraph {
				own, _ = s.WithExactLeading(n, own)
			}
			b.WriteString(styleXML(fam, n, own, displayNames[n], nil))
		}
	}
	b.WriteString(extraStyles + outline)
	b.WriteString(`</office:styles><office:automatic-styles>` + page + `</office:automatic-styles>`)
	b.WriteString(`<office:master-styles>` + masters + `</office:master-styles>`)
	b.WriteString(`</office:document-styles>`)
	return []byte(b.String())
}

// propsHash is a style's properties as the passthrough index knows them.
func propsHash(p *style.Props) string {
	if p == nil {
		return ""
	}
	s := style.Sheet{Paragraph: map[string]*style.Props{"x": p}, Own: map[string]map[string]bool{style.Paragraph: {"x": true}}}
	t, _ := s.HashText()
	return office.Key(t)
}

var boxSides = [4]string{"top", "right", "bottom", "left"}

// putBox writes a paragraph style's box's borders and padding
// (docs/DESIGN.md §4.4) as fo:border-* and fo:padding-* (LibreOffice
// joins the borders of paragraphs alike into one box); its radius and
// badge are a custom property's (office.BoxMarks).
func putBox(p *style.Props) string {
	var b strings.Builder
	for i, v := range style.BoxBorders(*p) {
		switch {
		case v == "none":
			b.WriteString(` fo:border-` + boxSides[i] + `="none"`)
		case v != "":
			w, c := 0.5, "#000000"
			for _, f := range strings.Fields(v) {
				if strings.HasPrefix(f, "#") {
					c = f
				} else if l, err := units.ParseLength(f); err == nil {
					w = l
				}
			}
			fmt.Fprintf(&b, ` fo:border-%s="%s solid %s"`, boxSides[i], ptLen(lenOf(w)), office.Attr(c))
		}
	}
	if style.Padded(*p) {
		for i, v := range style.BoxPadding(*p) {
			b.WriteString(` fo:padding-` + boxSides[i] + `="` + ptLen(lenOf(v)) + `"`)
		}
	}
	return b.String()
}

// getBox reads fo:border(-*) and fo:padding(-*) as a box's: a border
// alike on all sides as border, else each side's.
func getBox(n *office.Node, p *style.Props) {
	getBorders(n, p)
	getPadding(n, p)
}

// getBorders reads fo:border(-*) as a box's borders.
func getBorders(n *office.Node, p *style.Props) {
	var sides [4]string
	for i, s := range boxSides {
		v := n.Get(FO, "border-"+s)
		if v == "" {
			v = n.Get(FO, "border")
		}
		if v == "" {
			continue
		}
		if strings.TrimSpace(v) == "none" {
			sides[i] = "none"
			continue
		}
		var out []string
		for _, f := range strings.Fields(v) {
			if strings.HasPrefix(f, "#") {
				out = append(out, f)
			} else if l := readLen(f); l != nil {
				out = append(out, ptLen(l))
			}
		}
		sides[i] = strings.Join(out, " ")
	}
	if sides[0] != "" && sides[0] != "none" && sides[0] == sides[1] && sides[0] == sides[2] && sides[0] == sides[3] {
		v := sides[0]
		p.Border = &v
	} else {
		for i, dst := range []**string{&p.BorderTop, &p.BorderRight, &p.BorderBottom, &p.BorderLeft} {
			if sides[i] != "" && sides[i] != "none" {
				v := sides[i]
				*dst = &v
			}
		}
	}
}

// getPadding reads fo:padding(-*) as a box's padding.
func getPadding(n *office.Node, p *style.Props) {
	var pad [4]string
	padded := false
	for i, s := range boxSides {
		v := n.Get(FO, "padding-"+s)
		if v == "" {
			v = n.Get(FO, "padding")
		}
		if l := readLen(v); l != nil {
			pad[i], padded = ptLen(l), padded || l.Pt() > 0
		} else {
			pad[i] = "0pt"
		}
	}
	if padded {
		v := style.Padding(strings.Join(pad[:], " "))
		p.Padding = &v
	}
}
