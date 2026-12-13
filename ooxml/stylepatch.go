package ooxml

import (
	"strings"

	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/style"
)

// A style a patch changes is changed in place (docs/DESIGN.md §7): of
// its w:style element only what the changed properties are written as
// changes (an attribute of w:spacing, w:rFonts, w:color…, an element of
// w:pPr or w:rPr), all else in it kept, what InQuire does not model
// (w:link, w:keepLines, w:uiPriority, theme fonts, a complex script's
// size) included. An attribute that would override the one set (a
// theme font over w:ascii, a theme colour over w:val, spacing in lines
// over w:before) goes with it; a complex script's twin (w:szCs, w:bCs,
// w:iCs) follows where the style has one.

// styleOrder is the order of w:style's children (CT_Style).
var styleOrder = func() map[string]int {
	m := map[string]int{}
	for i, n := range strings.Fields(`name aliases basedOn next link autoRedefine hidden uiPriority semiHidden
		unhideWhenUsed qFormat locked personal personalCompose personalReply rsid pPr rPr tblPr trPr tcPr tblStylePr`) {
		m[n] = i
	}
	return m
}()

// tblPrOrder is the order of w:tblPr's children (CT_TblPr).
var tblPrOrder = func() map[string]int {
	m := map[string]int{}
	for i, n := range strings.Fields(`tblStyle tblpPr tblOverlap bidiVisual tblStyleRowBandSize tblStyleColBandSize tblW
		jc tblCellSpacing tblInd tblBorders shd tblLayout tblCellMar tblLook tblCaption tblDescription`) {
		m[n] = i
	}
	return m
}()

// modelled are the attributes of an element InQuire writes a property
// as; an element not here is InQuire's in all its attributes.
var modelled = map[string][]string{
	"spacing": {"w:before", "w:after", "w:line", "w:lineRule"},
	"ind":     {"w:left", "w:right", "w:firstLine", "w:hanging", "w:start", "w:end"},
	"rFonts":  {"w:ascii", "w:hAnsi", "w:cs"},
	"color":   {"w:val"},
	"u":       {"w:val"},
	"shd":     {"w:val", "w:color", "w:fill"},
}

// shadows are the attributes that would override one InQuire sets: they
// go when it changes.
var shadows = map[string][]string{
	"w:before":    {"w:beforeAutospacing", "w:beforeLines"},
	"w:after":     {"w:afterAutospacing", "w:afterLines"},
	"w:left":      {"w:start", "w:leftChars", "w:startChars"},
	"w:right":     {"w:end", "w:rightChars", "w:endChars"},
	"w:firstLine": {"w:firstLineChars", "w:hanging", "w:hangingChars"},
	"w:hanging":   {"w:hangingChars", "w:firstLine", "w:firstLineChars"},
	"w:ascii":     {"w:asciiTheme"},
	"w:hAnsi":     {"w:hAnsiTheme"},
	"w:cs":        {"w:cstheme"},
	"w:val":       {"w:themeColor", "w:themeTint", "w:themeShade"},
	"w:fill":      {"w:themeFill", "w:themeFillTint", "w:themeFillShade"},
}

// twins are the complex script's elements that follow a property's.
var twins = map[string]string{"sz": "szCs", "b": "bCs", "i": "iCs"}

// patchStyle is a w:style element x with the properties InQuire writes
// changed from was to now in place (above); what cannot change so is
// named in lost (the caller writes the style anew, saying so).
func patchStyle(x, fam string, was, now *style.Props) (out string, lost []string) {
	if was == nil || !strings.HasPrefix(x, "<w:style") || strings.HasSuffix(office.StartTag(x), "/>") {
		return x, []string{"its element"}
	}
	val := func(name, v string) string {
		if v == "" {
			return ""
		}
		return `<w:` + name + ` w:val="` + office.Attr(v) + `"/>`
	}
	x = setChild(x, nil, styleOrder, "basedOn", val("basedOn", was.BasedOn), val("basedOn", now.BasedOn))
	x = setChild(x, nil, styleOrder, "next", val("next", was.Next), val("next", now.Next))
	rw, rn := style.Rounded(was), style.Rounded(now) // (as the index compares them)
	for _, pr := range props {
		if !pr.inRun && fam != style.Paragraph && fam != style.Table || pr.elem == "pBdr" && fam != style.Paragraph ||
			pr.put(rw) == pr.put(rn) {
			continue
		}
		old, cur := pr.put(was), pr.put(now)
		box, order := []string{"pPr"}, pPrOrder
		if pr.inRun {
			box, order = []string{"rPr"}, rPrOrder
		}
		x = setChild(x, box, order, pr.elem, old, cur)
		if tw := twins[pr.elem]; tw != "" && hasChild(x, append(box, tw)...) {
			rename := func(s string) string { // <w:sz w:val="24"/> → <w:szCs w:val="24"/>
				return strings.Replace(s, "<w:"+pr.elem, "<w:"+tw, 1)
			}
			x = setChild(x, box, order, tw, rename(old), rename(cur))
		}
	}
	if fam == style.Table {
		if b, c := tableStyleXML(was), tableStyleXML(now); tableStyleXML(rw) != tableStyleXML(rn) {
			inner := func(s string) string { // the w:tblBorders in a w:tblPr
				s = strings.TrimPrefix(s, "<w:tblPr>")
				return strings.TrimSuffix(s, "</w:tblPr>")
			}
			x = setChild(x, []string{"tblPr"}, tblPrOrder, "tblBorders", inner(b), inner(c))
		}
		if bold := now.HeaderBold != nil && *now.HeaderBold; (was.HeaderBold != nil && *was.HeaderBold) != bold {
			x = setHeaderBold(x, bold)
		}
	}
	return x, lost
}

// styleNode parses a w:style element alone: the element, and the offset
// its nodes' places are off by.
func styleNode(x string) (*office.Node, int) {
	const open = `<x xmlns:w="` + W + `">`
	t, err := office.Parse([]byte(open + x + "</x>"))
	if err != nil || t.Root() == nil {
		return nil, 0
	}
	els := t.Root().Elements()
	if len(els) != 1 {
		return nil, 0
	}
	return els[0], len(open)
}

// hasChild reports whether the style x has the element at path.
func hasChild(x string, path ...string) bool {
	n, _ := styleNode(x)
	for _, p := range path {
		n = n.Child(W, p)
	}
	return n != nil
}

// setChild is the style x with the element elem in the element at path
// (the style itself: none) changed from old (as InQuire writes what the
// file has) to cur ("": unset), in place: a new one put in its schema
// place (order; the elements around it made when missing), one there
// given cur's attributes over its own, the attributes InQuire writes
// it with that cur leaves out (and those that would override cur's)
// dropped, the element dropped when no attribute is left and cur is
// unset; one with children replaced whole.
func setChild(x string, path []string, order map[string]int, elem, old, cur string) string {
	if old == cur {
		return x
	}
	st, off := styleNode(x)
	if st == nil {
		return x
	}
	box := st
	for i, p := range path {
		k := box.Child(W, p)
		if k == nil {
			if cur == "" {
				return x
			}
			parentOrder := styleOrder
			if i > 0 && path[i-1] == "tblPr" {
				parentOrder = tblPrOrder
			}
			var made string
			if i == len(path)-1 {
				made = "<w:" + p + ">" + cur + "</w:" + p + ">"
			} else {
				made = "<w:" + p + "/>"
			}
			x = insertChild(x, box, off, parentOrder, p, made)
			if i == len(path)-1 {
				return x
			}
			return setChild(x, path, order, elem, old, cur)
		}
		box = k
	}
	el := box.Child(W, elem)
	if el == nil {
		if cur == "" {
			return x
		}
		return insertChild(x, box, off, order, elem, cur)
	}
	start, end := el.Start-off, el.End-off
	tag := office.StartTag(x[start:end])
	if modelled[elem] == nil || tag != x[start:end] {
		return x[:start] + cur + x[end:] // all InQuire's (or children): whole
	}
	nt := mergeTag(tag, elem, old, cur)
	if cur == "" && len(office.TagAttrs(nt)) == 0 {
		return x[:start] + x[end:]
	}
	return x[:start] + nt + x[end:]
}

// mergeTag is the start tag of elem with the attributes old changed to
// cur: those InQuire writes it with and those of old and cur dropped,
// cur's set, the attributes overriding a value that changed dropped.
func mergeTag(tag, elem, old, cur string) string {
	drop := map[string]bool{}
	for _, a := range modelled[elem] {
		drop[a] = true
	}
	have := map[string]string{}
	for _, a := range office.TagAttrs(tag) {
		have[a.Name] = a.Value
	}
	for _, s := range []string{old, cur} {
		for _, a := range office.TagAttrs(s) {
			drop[a.Name] = true
		}
	}
	add := office.TagAttrs(cur)
	set := map[string]string{}
	for _, a := range add {
		set[a.Name] = a.Value
	}
	for name := range drop {
		if v, ok := have[name]; ok && set[name] != v || !ok && set[name] != "" {
			for _, s := range shadows[name] {
				drop[s] = true
			}
		}
	}
	return office.SetTagAttrs(tag, func(n string) bool { return drop[n] }, add)
}

// insertChild puts el, the element name, among box's children in its
// schema place (order), box opened when written as an empty element.
func insertChild(x string, box *office.Node, off int, order map[string]int, name, el string) string {
	start, end := box.Start-off, box.End-off
	tag := office.StartTag(x[start:end])
	if strings.HasSuffix(tag, "/>") {
		open := strings.TrimSuffix(tag, "/>") + ">"
		return x[:start] + open + el + "</" + office.TagName(tag) + ">" + x[start+len(tag):]
	}
	want, ok := order[name]
	if !ok {
		want = len(order)
	}
	for _, k := range box.Elements() {
		if o, ok := order[k.Name.Local]; !ok || o > want {
			return x[:k.Start-off] + el + x[k.Start-off:]
		}
	}
	close := strings.LastIndex(x[:end], "</")
	return x[:close] + el + x[close:]
}

// setHeaderBold is the table style x with its first row's bold set
// (w:tblStylePr w:type="firstRow", its w:rPr's w:b), in place: the
// elements made when missing, in their schema place (pPr, rPr, …).
func setHeaderBold(x string, bold bool) string {
	b := "<w:b/>"
	if !bold {
		b = `<w:b w:val="0"/>`
	}
	st, off := styleNode(x)
	if st == nil {
		return x
	}
	var row *office.Node
	for _, c := range st.Children(W, "tblStylePr") {
		if c.Get(W, "type") == "firstRow" {
			row = c
		}
	}
	if row == nil {
		i := strings.LastIndex(x, "</w:style>")
		return x[:i] + `<w:tblStylePr w:type="firstRow"><w:rPr>` + b + `</w:rPr></w:tblStylePr>` + x[i:]
	}
	at := func(n *office.Node) (int, int) { return n.Start - off, n.End - off }
	if rp := row.Child(W, "rPr"); rp != nil {
		if el := rp.Child(W, "b"); el != nil {
			i, j := at(el)
			return x[:i] + b + x[j:]
		}
		i, j := at(rp)
		tag := office.StartTag(x[i:j])
		if strings.HasSuffix(tag, "/>") {
			return x[:i] + "<w:rPr>" + b + "</w:rPr>" + x[j:]
		}
		k := i + len(tag)
		for _, n := range []string{"rStyle", "rFonts"} { // (before w:b)
			if el := rp.Child(W, n); el != nil {
				_, k = at(el)
			}
		}
		return x[:k] + b + x[k:]
	}
	i, j := at(row)
	tag := office.StartTag(x[i:j])
	if strings.HasSuffix(tag, "/>") {
		return x[:i] + strings.TrimSuffix(tag, "/>") + "><w:rPr>" + b + "</w:rPr></w:tblStylePr>" + x[j:]
	}
	k := i + len(tag)
	if pp := row.Child(W, "pPr"); pp != nil {
		_, k = at(pp)
	}
	return x[:k] + "<w:rPr>" + b + "</w:rPr>" + x[k:]
}
