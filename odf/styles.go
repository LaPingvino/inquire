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
	{false, putAlign, getAlign},
	boolProp(false, FO, "keep-with-next", "always", "auto", func(p *style.Props) **bool { return &p.KeepWithNext }),
	boolProp(false, FO, "break-before", "page", "auto", func(p *style.Props) **bool { return &p.PageBreakBefore }),
	strProp(false, FO, "background-color", func(p *style.Props) **string { return &p.Background }),
	{true, putFont, getFont},
	lenProp(true, FO, "font-size", func(p *style.Props) **units.Length { return &p.Size }),
	boolProp(true, FO, "font-weight", "bold", "normal", func(p *style.Props) **bool { return &p.Bold }),
	boolProp(true, FO, "font-style", "italic", "normal", func(p *style.Props) **bool { return &p.Italic }),
	boolProp(true, Style, "text-underline-style", "solid", "none", func(p *style.Props) **bool { return &p.Underline }),
	boolProp(true, Style, "text-line-through-style", "solid", "none", func(p *style.Props) **bool { return &p.Strike }),
	strProp(true, FO, "color", func(p *style.Props) **string { return &p.Color }),
}

func putLeading(p *style.Props) string {
	if p.Leading == nil {
		return ""
	}
	return fmt.Sprintf(` fo:line-height="%s%%"`, strconv.FormatFloat(math.Round(*p.Leading*1000)/10, 'f', -1, 64))
}

func getLeading(n *office.Node, p *style.Props) {
	v := n.Get(FO, "line-height")
	if pc, ok := strings.CutSuffix(v, "%"); ok {
		if f, err := strconv.ParseFloat(pc, 64); err == nil {
			l := math.Round(f*10) / 1000
			p.Leading = &l
		}
	}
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
	if v := n.Get(Style, "default-outline-level"); v != "" {
		if l, err := strconv.Atoi(v); err == nil {
			p.OutlineLevel = &l
		}
	}
}

// styleXML is one style:style element.
func styleXML(fam, name string, p *style.Props, display string) string {
	family := map[string]string{style.Paragraph: "paragraph", style.Character: "text", style.Table: "table"}[fam]
	var b strings.Builder
	fmt.Fprintf(&b, `<style:style style:name="%s" style:family="%s"`, office.Attr(name), family)
	if display != "" && display != name {
		fmt.Fprintf(&b, ` style:display-name="%s"`, office.Attr(display))
	}
	if p.BasedOn != "" {
		fmt.Fprintf(&b, ` style:parent-style-name="%s"`, office.Attr(p.BasedOn))
	}
	if p.Next != "" && fam == style.Paragraph {
		fmt.Fprintf(&b, ` style:next-style-name="%s"`, office.Attr(p.Next))
	}
	if p.OutlineLevel != nil && fam == style.Paragraph {
		fmt.Fprintf(&b, ` style:default-outline-level="%d"`, *p.OutlineLevel)
	}
	b.WriteString(">")
	if fam == style.Paragraph {
		if a := propsAttrs(p, false); a != "" {
			b.WriteString("<style:paragraph-properties" + a + "/>")
		}
	}
	if fam != style.Table {
		if a := propsAttrs(p, true); a != "" {
			b.WriteString("<style:text-properties" + a + "/>")
		}
	}
	b.WriteString("</style:style>")
	return b.String()
}

var displayNames = map[string]string{"Heading1": "Heading 1", "Heading2": "Heading 2", "Heading3": "Heading 3",
	"Heading4": "Heading 4", "Heading5": "Heading 5", "Heading6": "Heading 6", "ListBullet": "List Bullet",
	"ListNumber": "List Number", "FootnoteText": "Footnote Text", "CodeChar": "Code Char"}

// extraStyles are styles the writer uses that styles.toml has no word
// for.
const extraStyles = `<style:style style:name="HorizontalLine" style:display-name="Horizontal Line" style:family="paragraph">` +
	`<style:paragraph-properties fo:border-bottom="0.5pt solid #808080" fo:padding="0pt" fo:margin-bottom="6pt"/></style:style>`

// stylesXML is a fresh styles.xml: the sheet's styles, the page.
func stylesXML(s *style.Sheet, page, lang string) []byte {
	var b strings.Builder
	b.WriteString(xmlHeader + `<office:document-styles ` + rootNS + `><office:styles>`)
	if lang != "" { // the document's language (meta's)
		b.WriteString(`<style:default-style style:family="paragraph">` + langProps(lang) + `</style:default-style>`)
	}
	for _, fam := range []string{style.Paragraph, style.Character, style.Table} {
		for _, n := range s.Names(fam) {
			b.WriteString(styleXML(fam, n, s.Get(fam, n), displayNames[n]))
		}
	}
	b.WriteString(extraStyles)
	b.WriteString(`</office:styles><office:automatic-styles>` + page + `</office:automatic-styles>`)
	b.WriteString(`<office:master-styles><style:master-page style:name="Standard" style:page-layout-name="pm1"/></office:master-styles>`)
	b.WriteString(`</office:document-styles>`)
	return []byte(b.String())
}

// propsHash is a style's properties as the passthrough index knows them.
func propsHash(p *style.Props) string {
	if p == nil {
		return ""
	}
	s := style.Sheet{Paragraph: map[string]*style.Props{"x": p}, Own: map[string]map[string]bool{style.Paragraph: {"x": true}}}
	t, _ := s.Encode()
	return office.Key(t)
}
