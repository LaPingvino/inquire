package ooxml

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/layout"
	"github.com/LaPingvino/inquire/style"
	"github.com/LaPingvino/inquire/units"
)

// prop is one row of docs/DESIGN.md §4.1 for OOXML: how a style property
// is written into w:pPr or w:rPr (put, "" when unset) and read back.
type prop struct {
	inRun bool
	elem  string // the element's local name, for schema order
	put   func(p *style.Props) string
	get   func(n *office.Node, p *style.Props)
}

func twips(l *units.Length) string { return strconv.Itoa(int(math.Round(l.Pt() * 20))) }

func fromTwips(s string) *units.Length {
	f, ok := twipsPt(s)
	if !ok {
		return nil
	}
	l := units.Length(math.Round(f*100) / 100)
	return &l
}

// twipsPt reads a twips measure as points: a number of twips, or (as
// ISO Strict writes them) a length with its unit, "36pt", "1in".
func twipsPt(s string) (float64, bool) {
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		return f / 20, true
	}
	if f, err := units.ParseLength(s); err == nil && s != "" && (s[len(s)-1] < '0' || s[len(s)-1] > '9') {
		return f, true
	}
	return 0, false
}

func onOff(n *office.Node) *bool {
	if n == nil {
		return nil
	}
	v := n.Get(W, "val")
	b := v == "" || v == "1" || v == "true" || v == "on"
	return &b
}

func flagProp(inRun bool, elem string, f func(p *style.Props) **bool) prop {
	return prop{inRun, elem,
		func(p *style.Props) string {
			v := *f(p)
			if v == nil {
				return ""
			}
			if *v {
				return "<w:" + elem + "/>"
			}
			return `<w:` + elem + ` w:val="0"/>`
		},
		func(n *office.Node, p *style.Props) {
			if b := onOff(n.Child(W, elem)); b != nil {
				*f(p) = b
			}
		}}
}

var monoFonts = map[string]bool{"Courier New": true, "Consolas": true, "Courier": true, "Liberation Mono": true,
	"DejaVu Sans Mono": true, "Noto Sans Mono": true, "Menlo": true, "Monaco": true}

const monoFont = "Courier New"

var props = []prop{
	flagProp(false, "keepNext", func(p *style.Props) **bool { return &p.KeepWithNext }),
	flagProp(false, "keepLines", func(p *style.Props) **bool { return &p.KeepTogether }),
	{false, "pageBreakBefore", func(p *style.Props) string { // a side as a page break (the side: a section's)
		if p.PageBreakBefore == nil {
			return ""
		}
		on := p.PageBreakBefore.On()
		return flagProp(false, "pageBreakBefore", func(*style.Props) **bool { b := &on; return &b }).put(p)
	}, func(n *office.Node, p *style.Props) {
		if b := onOff(n.Child(W, "pageBreakBefore")); b != nil {
			p.PageBreakBefore = style.BreakOf(*b)
		}
	}},
	{false, "widowControl", putWidows, getWidows},
	{false, "pBdr", putPBdr, getPBdr},
	{false, "shd", func(p *style.Props) string { return shd(p.Background) },
		func(n *office.Node, p *style.Props) { p.Background = getShd(n) }},
	{false, "tabs", putTabs, getTabs},
	{false, "spacing", putSpacing, getSpacing},
	{false, "ind", putInd, getInd},
	{false, "suppressAutoHyphens", func(p *style.Props) string { // hyphenation: w:autoHyphenation on, this off
		if p.Hyphenation == nil {
			return ""
		}
		if *p.Hyphenation {
			return `<w:suppressAutoHyphens w:val="0"/>`
		}
		return "<w:suppressAutoHyphens/>"
	}, func(n *office.Node, p *style.Props) {
		if b := onOff(n.Child(W, "suppressAutoHyphens")); b != nil {
			h := !*b
			p.Hyphenation = &h
		}
	}},
	{false, "jc", putJc, getJc},
	{false, "outlineLvl", func(p *style.Props) string {
		if p.OutlineLevel == nil {
			return ""
		}
		return fmt.Sprintf(`<w:outlineLvl w:val="%d"/>`, *p.OutlineLevel-1)
	}, func(n *office.Node, p *style.Props) {
		if o := n.Child(W, "outlineLvl"); o != nil {
			if v, err := strconv.Atoi(o.Get(W, "val")); err == nil && v < 9 {
				v++
				p.OutlineLevel = &v
			}
		}
	}},
	{true, "rFonts", putFonts, getFonts},
	{true, "b", func(p *style.Props) string {
		b := p.Bold
		if b == nil && p.Weight != nil && (*p.Weight == 700 || p.Font == nil && *p.Weight >= 600) {
			t := true // bold itself, or a weight with no face to name: bold
			b = &t
		}
		return flagProp(true, "b", func(*style.Props) **bool { return &b }).put(p)
	}, flagProp(true, "b", func(p *style.Props) **bool { return &p.Bold }).get},
	flagProp(true, "i", func(p *style.Props) **bool { return &p.Italic }),
	{true, "lang", func(p *style.Props) string { // a style's language
		if p.Lang == nil || *p.Lang == "" {
			return ""
		}
		return `<w:lang w:val="` + office.Attr(*p.Lang) + `"/>`
	}, func(n *office.Node, p *style.Props) {
		if l := n.Child(W, "lang").Get(W, "val"); l != "" {
			p.Lang = &l
		}
	}},
	flagProp(true, "smallCaps", func(p *style.Props) **bool { return &p.SmallCaps }),
	flagProp(true, "strike", func(p *style.Props) **bool { return &p.Strike }),
	{true, "color", func(p *style.Props) string {
		if p.Color == nil {
			return ""
		}
		return `<w:color w:val="` + strings.TrimPrefix(*p.Color, "#") + `"/>`
	}, func(n *office.Node, p *style.Props) {
		if c := n.Child(W, "color"); c != nil && c.Get(W, "val") != "auto" && c.Get(W, "val") != "" {
			s := "#" + c.Get(W, "val")
			p.Color = &s
		}
	}},
	{true, "spacing", func(p *style.Props) string { // in w:rPr: letter spacing, in twips
		if p.LetterSpacing == nil {
			return ""
		}
		return `<w:spacing w:val="` + twips(p.LetterSpacing) + `"/>`
	}, func(n *office.Node, p *style.Props) {
		if s := n.Child(W, "spacing"); s != nil && s.Get(W, "val") != "" {
			p.LetterSpacing = fromTwips(s.Get(W, "val"))
		}
	}},
	{true, "sz", func(p *style.Props) string {
		if p.Size == nil {
			return ""
		}
		return `<w:sz w:val="` + strconv.Itoa(int(math.Round(p.Size.Pt()*2))) + `"/>`
	}, func(n *office.Node, p *style.Props) {
		if s := n.Child(W, "sz"); s != nil {
			if f, err := strconv.ParseFloat(s.Get(W, "val"), 64); err == nil {
				l := units.Length(f / 2)
				p.Size = &l
			}
		}
	}},
	{true, "u", func(p *style.Props) string {
		if p.Underline == nil {
			return ""
		}
		if *p.Underline {
			return `<w:u w:val="single"/>`
		}
		return `<w:u w:val="none"/>`
	}, func(n *office.Node, p *style.Props) {
		if u := n.Child(W, "u"); u != nil {
			b := u.Get(W, "val") != "none"
			p.Underline = &b
		}
	}},
}

// putWidows writes widows and orphans as w:widowControl: Word's is on
// (2 lines each) or off; other numbers travel beside it as the style's
// inquire:widows property (office.WidowMarks).
func putWidows(p *style.Props) string {
	if p.Widows == nil && p.Orphans == nil {
		return ""
	}
	if style.WidowControl(p) {
		return "<w:widowControl/>"
	}
	return `<w:widowControl w:val="0"/>`
}

// getWidows reads w:widowControl: on is 2 lines each, off none (1).
func getWidows(n *office.Node, p *style.Props) {
	if b := onOff(n.Child(W, "widowControl")); b != nil {
		v := 1
		if *b {
			v = 2
		}
		w, o := v, v
		p.Widows, p.Orphans = &w, &o
	}
}

func shd(c *string) string {
	if c == nil {
		return ""
	}
	return `<w:shd w:val="clear" w:color="auto" w:fill="` + strings.TrimPrefix(*c, "#") + `"/>`
}

func getShd(n *office.Node) *string {
	s := n.Child(W, "shd")
	if s == nil || s.Get(W, "fill") == "" || s.Get(W, "fill") == "auto" {
		return nil
	}
	c := "#" + s.Get(W, "fill")
	return &c
}

func putSpacing(p *style.Props) string {
	var a []string
	if p.SpaceBefore != nil {
		a = append(a, `w:before="`+twips(p.SpaceBefore)+`"`)
	}
	if p.SpaceAfter != nil {
		a = append(a, `w:after="`+twips(p.SpaceAfter)+`"`)
	}
	if l := lineSpacing(p); l != "" { // an office line height first, as the ODT has it
		a = append(a, l)
	} else if p.Leading != nil {
		a = append(a, fmt.Sprintf(`w:line="%d" w:lineRule="auto"`, int(math.Round(*p.Leading*240))))
	}
	if len(a) == 0 {
		return ""
	}
	return "<w:spacing " + strings.Join(a, " ") + "/>"
}

func getSpacing(n *office.Node, p *style.Props) {
	s := n.Child(W, "spacing")
	if s == nil {
		return
	}
	if v := s.Get(W, "before"); v != "" {
		p.SpaceBefore = fromTwips(v)
	}
	if v := s.Get(W, "after"); v != "" {
		p.SpaceAfter = fromTwips(v)
	}
	readLineHeight(s, p)
	// Word's auto line is a share of the font's own line (its ascent,
	// descent and line gap), as ODT's percent: an office line height
	if v := s.Get(W, "line"); v != "" && (s.Get(W, "lineRule") == "auto" || s.Get(W, "lineRule") == "") {
		if f, err := strconv.ParseFloat(v, 64); err == nil && f > 0 {
			lh := strconv.FormatFloat(math.Round(f/240*1000)/10, 'f', -1, 64) + "%"
			p.LineHeight = &lh
		}
	}
}

func putInd(p *style.Props) string {
	var a []string
	if p.IndentLeft != nil {
		a = append(a, `w:left="`+twips(p.IndentLeft)+`"`)
	}
	if p.IndentRight != nil {
		a = append(a, `w:right="`+twips(p.IndentRight)+`"`)
	}
	if p.IndentFirst != nil {
		// a negative first line is a hanging indent: Word has its own
		// attribute for it (w:firstLine is unsigned in the schema)
		if t := twips(p.IndentFirst); strings.HasPrefix(t, "-") {
			a = append(a, `w:hanging="`+t[1:]+`"`)
		} else {
			a = append(a, `w:firstLine="`+t+`"`)
		}
	}
	if len(a) == 0 {
		return ""
	}
	return "<w:ind " + strings.Join(a, " ") + "/>"
}

func getInd(n *office.Node, p *style.Props) {
	s := n.Child(W, "ind")
	if s == nil {
		return
	}
	for _, k := range [][2]string{{"left", "start"}, {"right", "end"}} {
		v := s.Get(W, k[0])
		if v == "" {
			v = s.Get(W, k[1])
		}
		if v != "" {
			if k[0] == "left" {
				p.IndentLeft = fromTwips(v)
			} else {
				p.IndentRight = fromTwips(v)
			}
		}
	}
	if v := s.Get(W, "firstLine"); v != "" {
		p.IndentFirst = fromTwips(v)
	} else if v := s.Get(W, "hanging"); v != "" {
		if l := fromTwips(v); l != nil {
			neg := -*l
			p.IndentFirst = &neg
		}
	}
}

var jcOut = map[string]string{"left": "left", "center": "center", "right": "right", "justify": "both"}
var jcIn = map[string]string{"left": "left", "start": "left", "center": "center", "right": "right", "end": "right", "both": "justify",
	"distribute": "justify"}

func putJc(p *style.Props) string {
	if p.Align == nil || jcOut[*p.Align] == "" {
		return ""
	}
	return `<w:jc w:val="` + jcOut[*p.Align] + `"/>`
}

func getJc(n *office.Node, p *style.Props) {
	if j := n.Child(W, "jc"); j != nil && jcIn[j.Get(W, "val")] != "" {
		a := jcIn[j.Get(W, "val")]
		p.Align = &a
	}
}

func putFonts(p *style.Props) string {
	f := ""
	switch {
	case p.Font != nil:
		f = *p.Font
		if p.Weight != nil { // Word's name of the family's face at the weight ("Lato Light")
			f = p.Weight.FaceName(f)
		}
	case p.Mono != nil && *p.Mono:
		f = monoFont
	default:
		return ""
	}
	a := office.Attr(f)
	return `<w:rFonts w:ascii="` + a + `" w:hAnsi="` + a + `" w:cs="` + a + `"/>`
}

func getFonts(n *office.Node, p *style.Props) {
	f := n.Child(W, "rFonts")
	if f == nil {
		return
	}
	name := f.Get(W, "ascii")
	if name == "" {
		name = f.Get(W, "hAnsi")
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

// pPrXML and rPrXML are a style's properties as w:pPr / w:rPr children,
// in schema order.
func propsXML(p *style.Props, inRun bool) string {
	var b strings.Builder
	for _, pr := range props {
		if pr.inRun == inRun {
			b.WriteString(pr.put(p))
		}
	}
	return b.String()
}

// readProps reads a style's (or paragraph's) w:pPr and w:rPr.
func readProps(pPr, rPr *office.Node, p *style.Props) {
	for _, pr := range props {
		n := pPr
		if pr.inRun {
			n = rPr
		}
		if n != nil {
			pr.get(n, p)
		}
	}
}

// styleXML is one w:style element.
func styleXML(fam, name string, p *style.Props, isDefault bool, display string) string {
	typ := map[string]string{style.Paragraph: "paragraph", style.Character: "character", style.Table: "table"}[fam]
	var b strings.Builder
	fmt.Fprintf(&b, `<w:style w:type="%s" w:styleId="%s"`, typ, office.Attr(name))
	if isDefault {
		b.WriteString(` w:default="1"`)
	}
	if display == "" {
		display = name
	}
	fmt.Fprintf(&b, `><w:name w:val="%s"/>`, office.Attr(display))
	if p.BasedOn != "" {
		fmt.Fprintf(&b, `<w:basedOn w:val="%s"/>`, office.Attr(p.BasedOn))
	}
	if p.Next != "" {
		fmt.Fprintf(&b, `<w:next w:val="%s"/>`, office.Attr(p.Next))
	}
	b.WriteString(`<w:qFormat/>`)
	if fam == style.Paragraph {
		if x := propsXML(p, false); x != "" {
			b.WriteString("<w:pPr>" + x + "</w:pPr>")
		}
	}
	x := propsXML(p, true)
	if fam == style.Character && p.Background != nil { // a character style's shading is its runs' (after w:u, in schema order)
		x += shd(p.Background)
	}
	if x != "" {
		b.WriteString("<w:rPr>" + x + "</w:rPr>")
	}
	if fam == style.Table {
		b.WriteString(tableStyleXML(p))
	}
	if fam == style.Table && p.HeaderIsBold() {
		b.WriteString(`<w:tblStylePr w:type="firstRow"><w:rPr><w:b/></w:rPr></w:tblStylePr>`)
	}
	b.WriteString("</w:style>")
	return b.String()
}

func tableStyleXML(p *style.Props) string {
	if p.Border == nil && p.Padding == nil {
		return ""
	}
	var b strings.Builder
	b.WriteString("<w:tblPr>")
	if p.Border != nil {
		sz, color := borderSpec(*p.Border)
		b.WriteString("<w:tblBorders>")
		for _, side := range []string{"top", "left", "bottom", "right", "insideH", "insideV"} {
			fmt.Fprintf(&b, `<w:%s w:val="single" w:sz="%d" w:space="0" w:color="%s"/>`, side, sz, color)
		}
		b.WriteString("</w:tblBorders>")
	}
	if p.Padding != nil { // the cells' padding: their margins
		box := p.Padding.Box()
		b.WriteString("<w:tblCellMar>")
		for i, side := range []string{"top", "left", "bottom", "right"} {
			fmt.Fprintf(&b, `<w:%s w:w="%d" w:type="dxa"/>`, side, int(box[[4]int{0, 3, 2, 1}[i]]*20+0.5))
		}
		b.WriteString("</w:tblCellMar>")
	}
	b.WriteString("</w:tblPr>")
	return b.String()
}

// readCellMar reads a table style's cells' margins as its padding (nil:
// none).
func readCellMar(tp *office.Node) *style.Padding {
	m := tp.Child(W, "tblCellMar")
	if m == nil {
		return nil
	}
	var box [4]float64
	for i, side := range []string{"top", "right", "bottom", "left"} {
		e := m.Child(W, side)
		if e == nil {
			e = m.Child(W, map[string]string{"left": "start", "right": "end"}[side])
		}
		if e != nil && (e.Get(W, "type") == "dxa" || e.Get(W, "type") == "") {
			if f, ok := twipsPt(e.Get(W, "w")); ok {
				box[i] = f
			}
		}
	}
	pad := style.Padding(units.Readable(box[0]) + " " + units.Readable(box[1]) + " " + units.Readable(box[2]) + " " + units.Readable(box[3]))
	if box[0] == box[1] && box[1] == box[2] && box[2] == box[3] {
		pad = style.Padding(units.Readable(box[0]))
	} else if box[0] == box[2] && box[1] == box[3] {
		pad = style.Padding(units.Readable(box[0]) + " " + units.Readable(box[1]))
	}
	return &pad
}

// borderSpec reads "0.5pt #888888": eighths of a point and the colour.
func borderSpec(s string) (int, string) {
	sz, color := 4, "auto"
	for _, f := range strings.Fields(s) {
		if strings.HasPrefix(f, "#") {
			color = f[1:]
		} else if pt, err := units.ParseLength(f); err == nil {
			sz = max(2, int(math.Round(pt*8)))
		}
	}
	return sz, color
}

func readBorder(tblPr *office.Node) *string {
	top := tblPr.Path(W, "tblBorders", "top")
	if top == nil || top.Get(W, "val") == "nil" || top.Get(W, "val") == "none" {
		return nil
	}
	sz, _ := strconv.ParseFloat(top.Get(W, "sz"), 64)
	s := strconv.FormatFloat(sz/8, 'f', -1, 64) + "pt"
	if c := top.Get(W, "color"); c != "" && c != "auto" {
		s += " #" + c
	}
	return &s
}

// displayNames are Word's names for the default styles, which other
// readers (pandoc) go by.
var displayNames = map[string]string{"Heading1": "heading 1", "Heading2": "heading 2", "Heading3": "heading 3",
	"Heading4": "heading 4", "Heading5": "heading 5", "Heading6": "heading 6", "Code": "Source Code",
	"CodeChar": "Verbatim Char", "FootnoteText": "footnote text", "Caption": "caption", "ListBullet": "List Bullet",
	"ListNumber": "List Number", "TOCHeading": "TOC Heading", "TOC1": "toc 1", "TOC2": "toc 2", "TOC3": "toc 3",
	"TOC4": "toc 4", "TOC5": "toc 5", "TOC6": "toc 6"}

// plumbing styles the writer adds for links, notes and comments; they are
// not listed in styles.toml on import
var plumbing = map[string]bool{"Hyperlink": true, "FootnoteReference": true, "CommentReference": true,
	"DefaultParagraphFont": true, "TableNormal": true, "NoList": true, "FootnoteTextChar": true}

// plumbingXML are the plumbing styles' definitions.
var plumbingXML = map[string]string{
	"Hyperlink": `<w:style w:type="character" w:styleId="Hyperlink"><w:name w:val="Hyperlink"/><w:rPr><w:color w:val="0563C1"/>` +
		`<w:u w:val="single"/></w:rPr></w:style>`,
	"FootnoteReference": `<w:style w:type="character" w:styleId="FootnoteReference"><w:name w:val="footnote reference"/>` +
		`<w:rPr><w:vertAlign w:val="superscript"/></w:rPr></w:style>`,
}

// InQuire has no automatic colour: text whose styles give it none is
// black. In a DOCX such text has Word's automatic colour, which a word
// processor may draw white on a dark fill (LibreOffice 24.2 did, in a
// header's text box with a fill, the root style without a colour). A
// fresh DOCX with a frame with a fill says black in docDefaults
// (inkColor), a custom property saying so (inkProp), and reading back
// leaves that colour out of the styles while it is still the one
// InQuire wrote.
const inkColor = "000000"

// inkProp is the custom property saying docDefaults' colour is InQuire's
// black for text without one.
var inkProp = office.PropPrefix + "ink"

// needsInk reports whether a layout has a frame with a fill.
func needsInk(l *layout.Layout) bool {
	if l == nil {
		return false
	}
	for _, f := range l.AnchoredFrames {
		if f.Background != "" {
			return true
		}
	}
	return false
}

func plumbingStyles() string { return plumbingXML["Hyperlink"] + plumbingXML["FootnoteReference"] }

// stylesXML is a fresh styles.xml from a sheet; lang (meta's) is the
// document's language; ink: text without a colour of its own black
// (inkProp), not Word's automatic colour; hyphenate: hyphenation is on
// in settings.xml, suppressed in docDefaults (a style asking for it says
// w:suppressAutoHyphens w:val="0").
func stylesXML(s *style.Sheet, lang string, ink, hyphenate bool) []byte {
	var b strings.Builder
	b.WriteString(xmlHeader + `<w:styles xmlns:w="` + W + `">`)
	rPr := ""
	if ink {
		rPr += `<w:color w:val="` + inkColor + `"/>`
	}
	if lang != "" {
		rPr += `<w:lang w:val="` + office.Attr(lang) + `"/>`
	}
	rPr = `<w:rPr>` + rPr + `</w:rPr>`
	if rPr == `<w:rPr></w:rPr>` {
		rPr = `<w:rPr/>`
	}
	pPr := `<w:pPr/>`
	if hyphenate {
		pPr = `<w:pPr><w:suppressAutoHyphens/></w:pPr>`
	}
	b.WriteString(`<w:docDefaults><w:rPrDefault>` + rPr + `</w:rPrDefault><w:pPrDefault>` + pPr + `</w:pPrDefault></w:docDefaults>`)
	for _, fam := range []string{style.Paragraph, style.Character, style.Table} {
		names := s.Names(fam)
		sort.Strings(names)
		for _, n := range names {
			own := s.Get(fam, n)
			if fam == style.Paragraph {
				own, _ = s.WithExactLeading(n, own)
			}
			b.WriteString(styleXML(fam, n, own, fam == style.Paragraph && n == "Normal", displayNames[n]))
		}
	}
	b.WriteString(plumbingStyles())
	b.WriteString(`</w:styles>`)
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

// weighted is the sheet as Word is given it: a style with a weight and
// a font it inherits names that font itself, so its face at the weight
// can be named ("Lato Light": putFonts). The sheet itself is not
// changed.
func weighted(s *style.Sheet) *style.Sheet {
	type fill struct {
		fam, name string
		font      string
	}
	var fills []fill
	for _, fam := range []string{style.Paragraph, style.Character} {
		for _, n := range s.Names(fam) {
			p := s.Get(fam, n)
			if p == nil || p.Weight == nil || p.Font != nil {
				continue
			}
			if r := s.Resolve(fam, n); r.Font != nil {
				fills = append(fills, fill{fam, n, *r.Font})
			}
		}
	}
	if len(fills) == 0 {
		return s
	}
	text, err := s.Encode()
	if err != nil {
		return s
	}
	c, err := style.Parse(text)
	if err != nil {
		return s
	}
	for _, f := range fills {
		p := *c.Get(f.fam, f.name)
		font := f.font
		p.Font = &font
		c.Set(f.fam, f.name, &p)
	}
	return c
}

// putPBdr writes a paragraph style's box's borders (docs/DESIGN.md
// §4.4) as w:pBdr, each side's padding its w:space (Word joins the
// borders of paragraphs alike into one box); a side padded but not
// bordered has a border of no width (w:val="none") to carry its space.
// The radius, the badge and padding past Word's 31 pt are a custom
// property's (office.BoxMarks).
func putPBdr(p *style.Props) string {
	borders, pad := style.BoxBorders(*p), style.BoxPadding(*p)
	var b strings.Builder
	for _, i := range []int{0, 3, 2, 1} { // Word's order: top, left, bottom, right
		v, name := borders[i], [4]string{"top", "right", "bottom", "left"}[i]
		space := strconv.Itoa(min(int(math.Round(pad[i])), 31))
		if v == "" || v == "none" {
			if pad[i] > 0 {
				b.WriteString(`<w:` + name + ` w:val="none" w:sz="0" w:space="` + space + `" w:color="auto"/>`)
			}
			continue
		}
		sz, color := borderSpec(v)
		fmt.Fprintf(&b, `<w:%s w:val="single" w:sz="%d" w:space="%s" w:color="%s"/>`, name, sz, space, color)
	}
	if b.Len() == 0 {
		return ""
	}
	return "<w:pBdr>" + b.String() + "</w:pBdr>"
}

// getPBdr reads w:pBdr as a box's borders (alike on all sides: border)
// and its spaces as its padding.
func getPBdr(n *office.Node, p *style.Props) {
	bdr := n.Child(W, "pBdr")
	if bdr == nil {
		return
	}
	var sides [4]string
	var pad [4]float64
	padded := false
	for i, name := range []string{"top", "right", "bottom", "left"} {
		e := bdr.Child(W, name)
		if e == nil {
			continue
		}
		if sp, err := strconv.ParseFloat(e.Get(W, "space"), 64); err == nil && sp > 0 {
			pad[i], padded = sp, true
		}
		if v := e.Get(W, "val"); v == "" || v == "none" || v == "nil" {
			continue
		}
		sz, _ := strconv.ParseFloat(e.Get(W, "sz"), 64)
		s := strconv.FormatFloat(sz/8, 'f', -1, 64) + "pt"
		if c := e.Get(W, "color"); c != "" && c != "auto" {
			s += " #" + c
		}
		sides[i] = s
	}
	if sides[0] != "" && sides[0] == sides[1] && sides[0] == sides[2] && sides[0] == sides[3] {
		v := sides[0]
		p.Border = &v
	} else {
		for i, dst := range []**string{&p.BorderTop, &p.BorderRight, &p.BorderBottom, &p.BorderLeft} {
			if sides[i] != "" {
				v := sides[i]
				*dst = &v
			}
		}
	}
	if padded {
		v := style.Padding(fmt.Sprintf("%spt %spt %spt %spt", num(pad[0]), num(pad[1]), num(pad[2]), num(pad[3])))
		p.Padding = &v
	}
}

func num(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }
