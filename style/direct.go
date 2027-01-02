package style

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/units"
)

// Direct formatting (docs/DESIGN.md §4.2): what a paragraph or a span
// sets for itself over its style, as an office file's automatic styles
// and pPr/rPr have it, is written on the block or span as attributes
// named as styles.toml's properties: {.Header color="#ffffff" size=10pt}.

// paraKeys are the properties a paragraph may set directly, in the order
// they are written; spanKeys those a span may.
var (
	paraKeys = []string{"font", "size", "weight", "bold", "italic", "underline", "strike", "color", "background", "align",
		"space-before", "space-after", "indent-left", "indent-right", "indent-first", "line-height", "tabs", "tab-distance",
		"letter-spacing", "small-caps", "keep-with-next", "keep-together", "widows", "orphans", "page-break-before", "hyphenation",
		"border", "border-top", "border-right", "border-bottom", "border-left", "padding", "padding-top", "padding-right",
		"padding-bottom", "padding-left", "radius", "badge", "badge-image", "badge-size", "badge-fill", "badge-color",
		"badge-corner", "fit", "focal", "drop-cap"}
	spanKeys = []string{"font", "size", "weight", "underline", "small-caps", "color", "background", "letter-spacing"}
)

// DirectKeys are the attribute keys of direct formatting a block (span
// false) or a span (span true) takes.
func DirectKeys(span bool) []string {
	if span {
		return spanKeys
	}
	return paraKeys
}

// Direct is the direct formatting attributes give (ok false: none).
func Direct(a model.Attr, span bool) (p Props, ok bool) {
	for _, k := range DirectKeys(span) {
		v := a.Get(k)
		if v == "" {
			continue
		}
		if setDirect(&p, k, v) {
			ok = true
		}
	}
	return p, ok
}

func setDirect(p *Props, k, v string) bool {
	length := func(dst **units.Length) bool {
		f, err := units.ParseLength(v)
		if err != nil {
			return false
		}
		l := units.Length(f)
		*dst = &l
		return true
	}
	flag := func(dst **bool) bool {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return false
		}
		*dst = &b
		return true
	}
	str := func(dst **string) bool { s := v; *dst = &s; return true }
	flags := map[string]**bool{"bold": &p.Bold, "italic": &p.Italic, "underline": &p.Underline, "strike": &p.Strike,
		"keep-with-next": &p.KeepWithNext, "keep-together": &p.KeepTogether, "hyphenation": &p.Hyphenation, "small-caps": &p.SmallCaps}
	if dst, ok := flags[k]; ok {
		return flag(dst)
	}
	switch k {
	case "font":
		return str(&p.Font)
	case "size":
		return length(&p.Size)
	case "color":
		return str(&p.Color)
	case "background":
		return str(&p.Background)
	case "align":
		return str(&p.Align)
	case "space-before":
		return length(&p.SpaceBefore)
	case "space-after":
		return length(&p.SpaceAfter)
	case "indent-left":
		return length(&p.IndentLeft)
	case "indent-right":
		return length(&p.IndentRight)
	case "indent-first":
		return length(&p.IndentFirst)
	case "line-height":
		return str(&p.LineHeight)
	case "tabs":
		return str(&p.Tabs)
	case "tab-distance":
		return length(&p.TabDistance)
	case "letter-spacing":
		return length(&p.LetterSpacing)
	case "border":
		return str(&p.Border)
	case "border-top":
		return str(&p.BorderTop)
	case "border-right":
		return str(&p.BorderRight)
	case "border-bottom":
		return str(&p.BorderBottom)
	case "border-left":
		return str(&p.BorderLeft)
	case "padding":
		if _, err := units.ParseBox(v); err != nil {
			return false
		}
		pd := Padding(v)
		p.Padding = &pd
		return true
	case "padding-top":
		return length(&p.PaddingTop)
	case "padding-right":
		return length(&p.PaddingRight)
	case "padding-bottom":
		return length(&p.PaddingBottom)
	case "padding-left":
		return length(&p.PaddingLeft)
	case "radius":
		return length(&p.Radius)
	case "badge":
		return str(&p.Badge)
	case "badge-image":
		return str(&p.BadgeImage)
	case "badge-size":
		return length(&p.BadgeSize)
	case "badge-fill":
		return str(&p.BadgeFill)
	case "badge-color":
		return str(&p.BadgeColor)
	case "badge-corner":
		return str(&p.BadgeCorner)
	case "fit":
		return str(&p.Fit)
	case "focal":
		return str(&p.Focal)
	case "page-break-before":
		b, ok := ParseBreak(v)
		if ok {
			p.PageBreakBefore = &b
		}
		return ok
	case "drop-cap":
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return false
		}
		p.DropCap = &n
		return true
	case "widows", "orphans":
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return false
		}
		if k == "widows" {
			p.Widows = &n
		} else {
			p.Orphans = &n
		}
		return true
	case "weight":
		w, err := ParseWeight(v)
		if err != nil {
			return false
		}
		p.Weight = &w
		return true
	}
	return false
}

// SetDirect writes p's properties on a as direct formatting (those
// DirectKeys has), after what a has.
func SetDirect(a *model.Attr, p Props, span bool) {
	for _, k := range DirectKeys(span) {
		if v := directValue(p, k); v != "" {
			a.Set(k, v)
		}
	}
}

// DirectOnly is top's properties that differ from base's: what a
// paragraph sets over its style.
func DirectOnly(top, base Props) Props {
	var out Props
	for _, k := range paraKeys {
		if v := directValue(top, k); v != "" && v != directValue(base, k) {
			setDirect(&out, k, v)
		}
	}
	return out
}

func directValue(p Props, k string) string {
	lengths := map[string]*units.Length{"size": p.Size, "space-before": p.SpaceBefore, "space-after": p.SpaceAfter,
		"indent-left": p.IndentLeft, "indent-right": p.IndentRight, "indent-first": p.IndentFirst, "tab-distance": p.TabDistance,
		"letter-spacing": p.LetterSpacing, "padding-top": p.PaddingTop, "padding-right": p.PaddingRight,
		"padding-bottom": p.PaddingBottom, "padding-left": p.PaddingLeft, "radius": p.Radius, "badge-size": p.BadgeSize}
	bools := map[string]*bool{"bold": p.Bold, "italic": p.Italic, "underline": p.Underline, "strike": p.Strike,
		"keep-with-next": p.KeepWithNext, "keep-together": p.KeepTogether, "hyphenation": p.Hyphenation, "small-caps": p.SmallCaps}
	strs := map[string]*string{"font": p.Font, "color": p.Color, "background": p.Background, "align": p.Align,
		"line-height": p.LineHeight, "tabs": p.Tabs, "border": p.Border, "border-top": p.BorderTop,
		"border-right": p.BorderRight, "border-bottom": p.BorderBottom, "border-left": p.BorderLeft, "badge": p.Badge,
		"badge-image": p.BadgeImage, "badge-fill": p.BadgeFill, "badge-color": p.BadgeColor, "badge-corner": p.BadgeCorner,
		"fit": p.Fit, "focal": p.Focal}
	if k == "padding" && p.Padding != nil {
		return string(*p.Padding)
	}
	if v, ok := lengths[k]; ok && v != nil {
		return Pt(*v)
	}
	if v, ok := bools[k]; ok && v != nil {
		return strconv.FormatBool(*v)
	}
	if v, ok := strs[k]; ok && v != nil {
		return *v
	}
	if k == "page-break-before" && p.PageBreakBefore != nil {
		return p.PageBreakBefore.String()
	}
	if k == "drop-cap" && p.DropCap != nil {
		return strconv.Itoa(*p.DropCap)
	}
	if k == "widows" && p.Widows != nil {
		return strconv.Itoa(*p.Widows)
	}
	if k == "orphans" && p.Orphans != nil {
		return strconv.Itoa(*p.Orphans)
	}
	if k == "weight" && p.Weight != nil {
		return strconv.Itoa(int(*p.Weight))
	}
	return ""
}

// Pt writes a length in points, to a hundredth.
func Pt(l units.Length) string {
	return strconv.FormatFloat(math.Round(l.Pt()*100)/100, 'f', -1, 64) + "pt"
}

// Cm writes a length in centimetres, to a thousandth.
func Cm(pt float64) string {
	return strconv.FormatFloat(math.Round(pt/72*2.54*1000)/1000, 'f', -1, 64) + "cm"
}

// LineHeight is a line-height value read: a share of the font's own
// line (pct, 1 for "100%"), or a height in points exactly or at least.
type LineHeight struct {
	Pct, Exact, AtLeast float64
}

// ParseLineHeight reads "150%", "12pt", "at-least 12pt" (ok false: none
// of them).
func ParseLineHeight(s string) (LineHeight, bool) {
	s = strings.TrimSpace(s)
	if pc, ok := strings.CutSuffix(s, "%"); ok {
		f, err := strconv.ParseFloat(strings.TrimSpace(pc), 64)
		return LineHeight{Pct: f / 100}, err == nil && f > 0
	}
	if rest, ok := strings.CutPrefix(s, "at-least"); ok {
		f, err := units.ParseLength(rest)
		return LineHeight{AtLeast: f}, err == nil && f > 0
	}
	f, err := units.ParseLength(s)
	return LineHeight{Exact: f}, err == nil && f > 0
}

// Tab is a tab stop: its position from the text's left edge in points,
// its alignment ("left", "center", "right", "decimal"), the decimal
// character a decimal stop aligns on, the leader filling up to it ("":
// none).
type Tab struct {
	Pos    float64
	Align  string
	Char   string
	Leader string
}

// ParseTabs reads tabs ("8.5cm center; 17cm right ."); stops it cannot
// read are left out.
func ParseTabs(s string) []Tab {
	var out []Tab
	for _, part := range strings.Split(s, ";") {
		f := strings.Fields(part)
		if len(f) == 0 {
			continue
		}
		pos, err := units.ParseLength(f[0])
		if err != nil {
			continue
		}
		t := Tab{Pos: pos, Align: "left"}
		for _, w := range f[1:] {
			switch {
			case w == "left" || w == "center" || w == "right":
				t.Align = w
			case strings.HasPrefix(w, "decimal"):
				t.Align, t.Char = "decimal", "."
				if c := strings.TrimPrefix(w, "decimal"); len(c) > 2 && c[0] == '(' && c[len(c)-1] == ')' {
					t.Char = c[1 : len(c)-1]
				}
			default:
				t.Leader = w
			}
		}
		out = append(out, t)
	}
	return out
}

// FormatTabs writes tab stops as tabs reads them, positions in cm.
func FormatTabs(ts []Tab) string {
	var parts []string
	for _, t := range ts {
		p := Cm(t.Pos)
		switch t.Align {
		case "center", "right":
			p += " " + t.Align
		case "decimal":
			p += " decimal"
			if t.Char != "" && t.Char != "." {
				p += "(" + t.Char + ")"
			}
		}
		if t.Leader != "" {
			p += " " + t.Leader
		}
		parts = append(parts, p)
	}
	return strings.Join(parts, "; ")
}

// WidowControl reports whether a style's widows and orphans are on as a
// word processor's single switch has it (either more than one line).
func WidowControl(p *Props) bool {
	return p.Widows != nil && *p.Widows > 1 || p.Orphans != nil && *p.Orphans > 1
}

// WidowsMark is the custom property value keeping a style's widows and
// orphans where a word processor's switch cannot say them ("3 2"; ""
// when it can: none, or 2 and 2).
func WidowsMark(p *Props) string {
	if p.Widows == nil && p.Orphans == nil {
		return ""
	}
	w, o := 0, 0
	if p.Widows != nil {
		w = *p.Widows
	}
	if p.Orphans != nil {
		o = *p.Orphans
	}
	if w == o && (w == 2 || w <= 1) || w == 0 && o <= 1 || o == 0 && w <= 1 {
		return ""
	}
	return strconv.Itoa(w) + " " + strconv.Itoa(o)
}

// WidowsMarkProp is the custom property keeping a paragraph style's
// widows and orphans (WidowsMark).
func WidowsMarkProp(name string) string { return "inquire:widows:" + name }

// ReadWidowsMark sets the widows and orphans a mark keeps, while the
// style's switch is still as the mark was written (an office edit to it
// wins).
func ReadWidowsMark(p *Props, mark string) {
	var w, o int
	if _, err := fmt.Sscanf(mark, "%d %d", &w, &o); err != nil {
		return
	}
	q := Props{Widows: &w, Orphans: &o}
	if p.Widows == nil || WidowControl(p) != WidowControl(&q) {
		return
	}
	if w > 0 {
		p.Widows = &w
	} else {
		p.Widows = nil
	}
	if o > 0 {
		p.Orphans = &o
	} else {
		p.Orphans = nil
	}
}
