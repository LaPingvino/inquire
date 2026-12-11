package odf

import (
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/style"
)

// A style a patch changes is changed in place (docs/DESIGN.md §7): of
// its style:style element only the attributes the changed properties
// are written as change (on the element, its
// style:paragraph-properties and style:text-properties; its tab stops
// replaced whole), all else kept, what InQuire does not model
// (loext:linked-style-name, fo:keep-together, orphans and widows, the
// fonts of Asian and complex scripts) included. An attribute that would
// override the one set goes with it (style:font-name over
// fo:font-family, style:use-window-font-color over fo:color, the other
// forms of a line height); the Asian and complex scripts' size, weight
// and posture follow where the style has them.

// odfGroups are attributes that are one property in several forms: one
// set or dropped, all go.
var odfGroups = [][]string{{"fo:line-height", "style:line-height-at-least", "style:line-spacing"}}

// odfShadows are the attributes that would override one InQuire sets.
var odfShadows = map[string][]string{
	"fo:font-family": {"style:font-name", "style:font-family-generic", "style:font-pitch", "style:font-charset"},
	"fo:color":       {"style:use-window-font-color"},
}

// odfTwins are the Asian and complex scripts' attributes that follow
// one.
var odfTwins = map[string][]string{
	"fo:font-size":   {"style:font-size-asian", "style:font-size-complex"},
	"fo:font-weight": {"style:font-weight-asian", "style:font-weight-complex"},
	"fo:font-style":  {"style:font-style-asian", "style:font-style-complex"},
}

// patchStyle is a style:style element x with the properties InQuire
// writes changed from was to now in place (above), xname naming styles
// as the file does; what cannot change so is named in lost (the caller
// writes the style anew, saying so).
func patchStyle(x, fam string, was, now *style.Props, xname func(fam, name string) string) (string, []string) {
	if was == nil || !strings.HasPrefix(x, "<style:style") {
		return x, []string{"its element"}
	}
	ref := func(n string) string {
		if n == "" {
			return ""
		}
		return office.Attr(xname(fam, n))
	}
	head := map[string][2]string{"style:parent-style-name": {ref(was.BasedOn), ref(now.BasedOn)}}
	if fam == style.Paragraph {
		head["style:next-style-name"] = [2]string{ref(was.Next), ref(now.Next)}
		lvl := func(p *style.Props) string {
			if p.OutlineLevel == nil {
				return ""
			}
			return strconv.Itoa(*p.OutlineLevel)
		}
		head["style:default-outline-level"] = [2]string{lvl(was), lvl(now)}
	}
	for name, v := range head {
		if v[0] == v[1] {
			continue
		}
		tag := office.StartTag(x)
		var add []office.TagAttr
		if v[1] != "" {
			add = append(add, office.TagAttr{Name: name, Value: v[1]})
		}
		x = office.SetTagAttrs(tag, func(n string) bool { return n == name }, add) + x[len(tag):]
	}
	rw, rn := style.Rounded(was), style.Rounded(now) // (as the index compares them: 6pt read as 0.0835in is 6pt)
	for _, pr := range props {
		if !pr.inText && fam != style.Paragraph || pr.inText && fam == style.Table || pr.put(rw) == pr.put(rn) {
			continue
		}
		box := "style:paragraph-properties"
		if pr.inText {
			box = "style:text-properties"
		}
		x = setProps(x, box, pr.put(was), pr.put(now))
	}
	if fam == style.Paragraph && tabStopsXML(rw) != tabStopsXML(rn) {
		x = setTabs(x, tabStopsXML(now))
	}
	return x, nil
}

// child is the place of x's child element named name (its start, its
// end; -1 when it has none): x's own elements, not theirs.
func child(x, name string) (int, int) {
	start := len(office.StartTag(x))
	if strings.HasSuffix(office.StartTag(x), "/>") {
		return -1, -1
	}
	depth := 0
	for i := start; i < len(x); {
		j := strings.IndexByte(x[i:], '<')
		if j < 0 {
			break
		}
		i += j
		tag := office.StartTag(x[i:])
		switch {
		case strings.HasPrefix(tag, "</"):
			if depth == 0 {
				return -1, -1
			}
			depth--
		case strings.HasPrefix(tag, "<?"), strings.HasPrefix(tag, "<!"):
		case depth == 0 && office.TagName(tag) == name:
			if strings.HasSuffix(tag, "/>") {
				return i, i + len(tag)
			}
			end := strings.Index(x[i:], "</"+name+">")
			if end < 0 {
				return -1, -1
			}
			return i, i + end + len("</"+name+">")
		case !strings.HasSuffix(tag, "/>"):
			depth++
		}
		i += len(tag)
	}
	return -1, -1
}

// opened is the element x opened when written empty (<a/> → <a></a>).
func opened(x string) string {
	tag := office.StartTag(x)
	if !strings.HasSuffix(tag, "/>") {
		return x
	}
	return strings.TrimSuffix(tag, "/>") + "></" + office.TagName(tag) + ">" + x[len(tag):]
}

// setProps is the style x with the attributes old (as InQuire writes
// what the file has) changed to cur on its child box, in place (above):
// the box made when missing.
func setProps(x, box, old, cur string) string {
	if old == cur {
		return x
	}
	i, j := child(x, box)
	if i < 0 {
		if cur == "" {
			return x
		}
		return insertProps(x, box, "<"+box+cur+"/>")
	}
	tag := office.StartTag(x[i:j])
	return x[:i] + mergeProps(tag, old, cur) + x[i+len(tag):]
}

// mergeProps is the start tag of a style's properties with the
// attributes old changed to cur: those of old and cur (with their line
// height forms) dropped, cur's set, the attributes overriding a value
// that changed dropped, the scripts' twins following.
func mergeProps(tag, old, cur string) string {
	have := map[string]string{}
	for _, a := range office.TagAttrs(tag) {
		have[a.Name] = a.Value
	}
	add := office.Attrs(cur)
	set := map[string]string{}
	for _, a := range add {
		set[a.Name] = a.Value
	}
	drop := map[string]bool{}
	for _, s := range []string{old, cur} {
		for _, a := range office.Attrs(s) {
			drop[a.Name] = true
		}
	}
	for _, g := range odfGroups {
		for _, n := range g {
			if drop[n] {
				for _, m := range g {
					drop[m] = true
				}
				break
			}
		}
	}
	for name := range drop {
		if v, ok := have[name]; ok && set[name] != v || !ok && set[name] != "" {
			for _, s := range odfShadows[name] {
				drop[s] = true
			}
		}
		for _, tw := range odfTwins[name] {
			if _, ok := have[tw]; ok {
				drop[tw] = true
				if v, ok := set[name]; ok {
					add = append(add, office.TagAttr{Name: tw, Value: v})
				}
			}
		}
	}
	return office.SetTagAttrs(tag, func(n string) bool { return drop[n] }, add)
}

// setTabs is the style x with its paragraph's tab stops tabs ("": none),
// whole.
func setTabs(x, tabs string) string {
	const pp = "style:paragraph-properties"
	i, j := child(x, pp)
	if i < 0 {
		if tabs == "" {
			return x
		}
		return insertProps(x, pp, "<"+pp+">"+tabs+"</"+pp+">")
	}
	el := opened(x[i:j])
	start := len(office.StartTag(el))
	if k, l := child(el, "style:tab-stops"); k >= 0 {
		el = el[:k] + tabs + el[l:]
	} else {
		el = el[:start] + tabs + el[start:]
	}
	return x[:i] + el + x[j:]
}

// insertProps puts el, the style's child box, in its place: the
// paragraph's properties before the text's.
func insertProps(x, box, el string) string {
	x = opened(x)
	at := strings.LastIndex(x, "</")
	if box == "style:paragraph-properties" {
		if k, _ := child(x, "style:text-properties"); k >= 0 {
			at = k
		}
	}
	return x[:at] + el + x[at:]
}
