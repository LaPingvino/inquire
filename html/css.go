package html

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/style"
	"github.com/LaPingvino/inquire/units"
)

// elementStyles are the paragraph styles HTML elements print in without
// a class.
var elementStyles = []struct{ sel, style string }{
	{"p", "Body"},
	{"h1", "Heading1"}, {"h2", "Heading2"}, {"h3", "Heading3"},
	{"h4", "Heading4"}, {"h5", "Heading5"}, {"h6", "Heading6"},
	{"blockquote", "Quote"},
	{"pre", "Code"},
	{"ul > li", "ListBullet"},
	{"ol > li", "ListNumber"},
	{"figcaption", "Caption"},
	{".footnotes, .footnote", "FootnoteText"},
}

// baseSize is the size em lengths are counted from when a sheet has
// none: InQuire's default body size.
const baseSize = 11.0

// CSS is the style sheet for a document's styles: the base style
// (Normal) on body, the default styles on the elements that print in
// them, and a class for every named paragraph and character style.
// Sizes are in em of the reader's chosen size, so an e-reader's text
// size still works.
func CSS(sheet *style.Sheet) string {
	if sheet == nil {
		sheet = style.Default()
	}
	normal := sheet.Resolve(style.Paragraph, "Normal")
	base := baseSize
	if normal.Size != nil && normal.Size.Pt() > 0 {
		base = normal.Size.Pt()
	}
	var b strings.Builder
	var body []string
	if normal.Font != nil {
		body = append(body, "font-family: "+fontFamily(*normal.Font, normal.Mono != nil && *normal.Mono))
	}
	if normal.Leading != nil {
		body = append(body, "line-height: "+num(*normal.Leading))
	}
	if normal.Color != nil {
		body = append(body, "color: "+*normal.Color)
	}
	rule(&b, "body", body)
	for _, e := range elementStyles {
		if sheet.Has(style.Paragraph, e.style) {
			rule(&b, e.sel, decls(sheet.Resolve(style.Paragraph, e.style), normal, base))
		}
	}
	tbl := sheet.Resolve(style.Table, "Table")
	if tbl.Border != nil {
		rule(&b, "table", []string{"border-collapse: collapse"})
		rule(&b, "th, td", []string{"border: " + border(*tbl.Border), "padding: 0.2em 0.4em"})
	}
	if tbl.HeaderBold != nil && *tbl.HeaderBold {
		rule(&b, "th", []string{"font-weight: bold"})
	}
	for _, name := range sheet.Names(style.Paragraph) {
		if name == "Normal" {
			continue
		}
		rule(&b, "."+name, decls(sheet.Resolve(style.Paragraph, name), normal, base))
	}
	for _, name := range sheet.Names(style.Character) {
		rule(&b, "."+name, decls(sheet.Resolve(style.Character, name), style.Props{}, base))
	}
	for _, name := range sheet.Names(style.Table) {
		p := sheet.Resolve(style.Table, name)
		if p.Border != nil {
			rule(&b, "table."+name+", table."+name+" th, table."+name+" td", []string{"border: " + border(*p.Border)})
		}
	}
	rule(&b, ".footnote-ref", []string{"text-decoration: none"})
	rule(&b, "img", []string{"max-width: 100%"})
	// speaker notes: hidden, unless the page (html or body) has the class
	// print-notes
	rule(&b, "body aside.notes", []string{"display: none"})
	rule(&b, ".print-notes aside.notes", []string{"display: block", "border-left: 2px solid #888", "padding-left: 0.5em"})
	return b.String()
}

func rule(b *strings.Builder, sel string, ds []string) {
	if len(ds) == 0 {
		return
	}
	b.WriteString(sel + " { " + strings.Join(ds, "; ") + "; }\n")
}

func num(f float64) string { return strconv.FormatFloat(math.Round(f*1000)/1000, 'f', -1, 64) }

func fontFamily(font string, mono bool) string {
	generic := "sans-serif"
	if mono {
		generic = "monospace"
	}
	if font == "" {
		return generic
	}
	return `"` + strings.ReplaceAll(font, `"`, "") + `", ` + generic
}

// border is a style's border ("0.5pt #999999") as CSS.
func border(s string) string {
	f := strings.Fields(s)
	w, c := "1px", "#000000"
	for _, x := range f {
		if strings.HasPrefix(x, "#") {
			c = x
		} else if _, err := units.ParseLength(x); err == nil {
			w = x
		}
	}
	return w + " solid " + c
}

// decls are a resolved style's CSS declarations: what is inherited only
// where it differs from the base style, the rest wherever set. Lengths
// are em of the element's own size.
//
//nolint:gocyclo // one line a property
func decls(p, normal style.Props, base float64) []string {
	var out []string
	size := base
	if p.Size != nil && p.Size.Pt() > 0 {
		size = p.Size.Pt()
	}
	if p.Font != nil && (normal.Font == nil || *p.Font != *normal.Font) {
		out = append(out, "font-family: "+fontFamily(*p.Font, p.Mono != nil && *p.Mono))
	} else if p.Mono != nil && *p.Mono && (normal.Mono == nil || !*normal.Mono) {
		out = append(out, "font-family: monospace")
	}
	if p.Size != nil && (normal.Size == nil || p.Size.Pt() != normal.Size.Pt()) {
		out = append(out, "font-size: "+num(p.Size.Pt()/base)+"em")
	}
	if p.Leading != nil && (normal.Leading == nil || *p.Leading != *normal.Leading) {
		out = append(out, "line-height: "+num(*p.Leading))
	}
	flag := func(v, nv *bool, on, off string) {
		if v != nil && (nv == nil || *v != *nv) {
			if *v {
				out = append(out, on)
			} else {
				out = append(out, off)
			}
		}
	}
	flag(p.Bold, normal.Bold, "font-weight: bold", "font-weight: normal")
	if p.Weight != nil && (p.Bold == nil || !*p.Bold) {
		out = append(out, "font-weight: "+strconv.Itoa(int(*p.Weight)))
	}
	flag(p.Italic, normal.Italic, "font-style: italic", "font-style: normal")
	var deco []string
	if p.Underline != nil && *p.Underline {
		deco = append(deco, "underline")
	}
	if p.Strike != nil && *p.Strike {
		deco = append(deco, "line-through")
	}
	if len(deco) > 0 {
		out = append(out, "text-decoration: "+strings.Join(deco, " "))
	}
	if p.Color != nil && (normal.Color == nil || *p.Color != *normal.Color) {
		out = append(out, "color: "+*p.Color)
	}
	if p.Align != nil && (normal.Align == nil || *p.Align != *normal.Align) {
		out = append(out, "text-align: "+strings.ReplaceAll(*p.Align, "centre", "center"))
	}
	if p.Background != nil {
		out = append(out, "background-color: "+*p.Background)
	}
	em := func(prop string, l *units.Length) {
		if l != nil {
			out = append(out, prop+": "+num(l.Pt()/size)+"em")
		}
	}
	em("margin-top", p.SpaceBefore)
	em("margin-bottom", p.SpaceAfter)
	em("margin-left", p.IndentLeft)
	em("margin-right", p.IndentRight)
	em("text-indent", p.IndentFirst)
	em("letter-spacing", p.LetterSpacing)
	if p.KeepWithNext != nil && *p.KeepWithNext {
		out = append(out, "page-break-after: avoid", "break-after: avoid")
	}
	if p.PageBreakBefore != nil && *p.PageBreakBefore {
		out = append(out, "page-break-before: always", "break-before: page")
	}
	if p.Border != nil {
		out = append(out, "border: "+border(*p.Border))
	}
	return out
}

var classSel = regexp.MustCompile(`^(?:[a-zA-Z0-9]*)\.([A-Za-z_][\w-]*)$`)

// classRules reads a style sheet's rules for single classes (.Name,
// p.Name) as styles, by class name; what CSS cannot say in styles.toml
// is left out.
func classRules(css string) map[string]*style.Props {
	out := map[string]*style.Props{}
	css = regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(css, "")
	for _, chunk := range strings.Split(css, "}") {
		sels, body, ok := strings.Cut(chunk, "{")
		if !ok || strings.Contains(sels, "@") {
			continue
		}
		for _, sel := range strings.Split(sels, ",") {
			m := classSel.FindStringSubmatch(strings.TrimSpace(sel))
			if m == nil {
				continue
			}
			p := out[m[1]]
			if p == nil {
				p = &style.Props{}
				out[m[1]] = p
			}
			readDecls(p, body)
		}
	}
	return out
}

//nolint:gocyclo,funlen // one case a property
func readDecls(p *style.Props, body string) {
	var ds [][2]string
	for _, d := range strings.Split(body, ";") {
		k, v, ok := strings.Cut(d, ":")
		if !ok {
			continue
		}
		v = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(v), "!important"))
		ds = append(ds, [2]string{strings.ToLower(strings.TrimSpace(k)), v})
	}
	// the size first: em lengths count from it
	size := baseSize
	for _, d := range ds {
		if d[0] == "font-size" {
			if pt, ok := cssLength(d[1], baseSize); ok {
				size = pt
				l := units.Length(pt)
				p.Size = &l
			}
		}
	}
	t, f := true, false
	length := func(v string) *units.Length {
		if pt, ok := cssLength(v, size); ok {
			l := units.Length(pt)
			return &l
		}
		return nil
	}
	str := func(v string) *string { return &v }
	for _, d := range ds {
		k, v := d[0], d[1]
		switch k {
		case "font-family":
			fam := strings.Split(v, ",")
			first := strings.Trim(strings.TrimSpace(fam[0]), `"'`)
			if strings.Contains(v, "monospace") {
				p.Mono = &t
			}
			if first != "" && first != "monospace" && first != "sans-serif" && first != "serif" {
				p.Font = str(first)
			}
		case "font-weight":
			switch {
			case v == "bold" || v == "bolder" || v == "700":
				p.Bold = &t
			case v == "normal" || v == "400":
				p.Bold = &f
			default:
				if w, err := style.ParseWeight(v); err == nil {
					p.Weight = &w
				}
			}
		case "font-style":
			switch v {
			case "italic", "oblique":
				p.Italic = &t
			case "normal":
				p.Italic = &f
			}
		case "text-decoration", "text-decoration-line":
			if strings.Contains(v, "underline") {
				p.Underline = &t
			}
			if strings.Contains(v, "line-through") {
				p.Strike = &t
			}
		case "color":
			if c, ok := cssColor(v); ok {
				p.Color = &c
			}
		case "background-color", "background":
			if c, ok := cssColor(v); ok {
				p.Background = &c
			}
		case "text-align":
			if v == "left" || v == "right" || v == "center" || v == "justify" {
				p.Align = str(v)
			}
		case "line-height":
			if x, err := strconv.ParseFloat(v, 64); err == nil {
				p.Leading = &x
			}
		case "margin-top":
			p.SpaceBefore = length(v)
		case "margin-bottom":
			p.SpaceAfter = length(v)
		case "margin-left":
			p.IndentLeft = length(v)
		case "margin-right":
			p.IndentRight = length(v)
		case "text-indent":
			p.IndentFirst = length(v)
		case "letter-spacing":
			if v != "normal" {
				p.LetterSpacing = length(v)
			}
		case "page-break-after", "break-after":
			if v == "avoid" {
				p.KeepWithNext = &t
			}
		case "page-break-before", "break-before":
			if v == "always" || v == "page" {
				p.PageBreakBefore = &t
			}
		}
	}
}

// cssLength is a CSS length in points; em counts from size.
func cssLength(v string, size float64) (float64, bool) {
	v = strings.TrimSpace(strings.ToLower(v))
	round := func(f float64) float64 { return math.Round(f*100) / 100 }
	for _, u := range []struct {
		suffix string
		k      float64
	}{{"rem", baseSize}, {"em", size}, {"%", size / 100}} {
		if n, ok := strings.CutSuffix(v, u.suffix); ok {
			f, err := strconv.ParseFloat(n, 64)
			return round(f * u.k), err == nil
		}
	}
	if v == "0" {
		return 0, true
	}
	pt, err := units.ParseLength(v)
	return round(pt), err == nil
}

var namedColors = map[string]string{"black": "#000000", "white": "#ffffff", "red": "#ff0000", "green": "#008000",
	"blue": "#0000ff", "gray": "#808080", "grey": "#808080", "yellow": "#ffff00", "navy": "#000080",
	"maroon": "#800000", "purple": "#800080", "silver": "#c0c0c0", "teal": "#008080", "orange": "#ffa500"}

func cssColor(v string) (string, bool) {
	v = strings.ToLower(strings.TrimSpace(v))
	if c, ok := namedColors[v]; ok {
		return c, true
	}
	if strings.HasPrefix(v, "#") {
		h := v[1:]
		if len(h) == 3 {
			h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
		}
		if len(h) == 6 {
			if _, err := strconv.ParseUint(h, 16, 32); err == nil {
				return "#" + h, true
			}
		}
		return "", false
	}
	var r, g, b int
	if n, _ := fmt.Sscanf(strings.ReplaceAll(v, " ", ""), "rgb(%d,%d,%d)", &r, &g, &b); n == 3 {
		return fmt.Sprintf("#%02x%02x%02x", r, g, b), true
	}
	return "", false
}

// StylesFromCSS defines, in the sheet, the styles the document's classes
// name and its CSS describes, when the sheet has no such style yet: a
// block's class as a paragraph style, a span's as a character style.
// Properties equal to the base style's are left to inherit.
func StylesFromCSS(sheet *style.Sheet, css string, blockClasses, spanClasses map[string]bool) {
	rules := classRules(css)
	normal := sheet.Resolve(style.Paragraph, "Normal")
	add := func(fam string, used map[string]bool) {
		names := make([]string, 0, len(used))
		for n := range used {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			p := rules[n]
			if p == nil || sheet.Has(style.Paragraph, n) || sheet.Has(style.Character, n) {
				continue
			}
			q := *p
			if fam == style.Paragraph {
				dropInherited(&q, normal)
			}
			sheet.Set(fam, n, &q)
		}
	}
	add(style.Paragraph, blockClasses)
	add(style.Character, spanClasses)
}

// dropInherited unsets what a style says the same as the base style.
func dropInherited(p *style.Props, normal style.Props) {
	eqL := func(a, b *units.Length) bool { return a != nil && b != nil && math.Abs(a.Pt()-b.Pt()) < 0.05 }
	eqS := func(a, b *string) bool { return a != nil && b != nil && strings.EqualFold(*a, *b) }
	if eqL(p.Size, normal.Size) {
		p.Size = nil
	}
	if eqL(p.SpaceAfter, normal.SpaceAfter) {
		p.SpaceAfter = nil
	}
	if eqL(p.SpaceBefore, normal.SpaceBefore) {
		p.SpaceBefore = nil
	}
	if eqS(p.Color, normal.Color) {
		p.Color = nil
	}
	if eqS(p.Font, normal.Font) {
		p.Font = nil
	}
	if p.Leading != nil && normal.Leading != nil && *p.Leading == *normal.Leading {
		p.Leading = nil
	}
}
