package check

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/internal/tomlkeys"
	"github.com/LaPingvino/inquire/layout"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/style"
	"github.com/LaPingvino/inquire/units"
)

// LayerKeys are the keys of a document's styles and layout that
// InQuire does not read, each with the key meant where one is near (a
// typo, CSS's or Word's name for a property), and the table styles'
// properties a paragraph or character style sets, where they do
// nothing. render says them too: a property that is ignored is never
// ignored silently.
func LayerKeys(b *bundle.Bundle) []Problem {
	var ps []Problem
	if b.Styles != nil {
		for _, k := range b.Styles.Unknown {
			ps = append(ps, Problem{Severity: Warning, Code: CodeUnknownProperty, Address: styleWhere(k),
				Message: unknownMsg(k, "style property")})
		}
		for _, fam := range []string{style.Paragraph, style.Character, style.Table} {
			for _, n := range b.Styles.Names(fam) {
				if !b.Styles.Own[fam][n] {
					continue
				}
				for _, prop := range style.TableOnly(fam, b.Styles.Get(fam, n)) {
					msg := prop + " is drawn by table styles only: on a " + fam + " style it does nothing"
					switch {
					case fam == style.Table:
						msg = prop + " is a paragraph style's box's: on a table style it does nothing; a table style's cells take " +
							"its background, border (all sides) and padding"
					case prop != "header-bold":
						msg = prop + " is a paragraph style's box's (a callout's: docs/DESIGN.md §4.4): on a character style it " +
							"does nothing; a character style's box is its background, padding and radius (a pill)"
					}
					ps = append(ps, Problem{Severity: Warning, Code: CodeTableOnlyProperty, Address: "styles " + fam + "." + n,
						Message: msg})
				}
			}
		}
	}
	ps = append(ps, boxProblems(b)...)
	if b.Layout != nil {
		for _, k := range b.Layout.Unknown {
			ps = append(ps, Problem{Severity: Warning, Code: CodeUnknownLayoutKey, Address: "layout " + k.Table,
				Message: unknownMsg(k, "layout key")})
		}
		for _, v := range b.Layout.BadValues() {
			ps = append(ps, Problem{Severity: Warning, Code: CodeLayoutValue, Address: "layout", Message: v})
		}
	}
	ps = append(ps, frontTables(b)...)
	if b.Doc != nil {
		model.Walk(b.Doc.Blocks, func(bl, _ *model.Block) bool {
			if name := bl.Attr.Get("part"); name != "" && (b.Layout == nil || b.Layout.Parts[name] == nil) {
				ps = append(ps, Problem{Severity: Warning, Code: CodeUnknownPart, Address: "part " + name,
					Message: "{part=" + name + "}: layout.toml has no [parts." + name + "]: it starts where the text is, its numbers going on"})
			}
			return true
		})
	}
	return ps
}

// frontTables are the tables at the top of a single file's front matter
// named as a layout's or the styles' ([master.X] for [layout.master.X],
// [paragraph.Body] for [styles.paragraph.Body]): read as data, so a
// layout written one level too high would do nothing, silently.
func frontTables(b *bundle.Bundle) []Problem {
	if b.Front == "" {
		return nil
	}
	var all map[string]any
	if _, err := toml.Decode(b.Front, &all); err != nil {
		return nil
	}
	lay := tomlkeys.Known(reflect.TypeOf(layout.Layout{}), nil)
	sty := tomlkeys.Known(reflect.TypeOf(style.Sheet{}), nil)
	var ps []Problem
	for _, k := range slices.Sorted(maps.Keys(all)) {
		tbl, ok := all[k].(map[string]any)
		if !ok {
			if _, list := all[k].([]map[string]any); !list {
				continue
			}
		}
		layer := ""
		switch {
		case k == "check": // ([check] belongs at the top)
			continue
		case slices.Contains(lay, k):
			layer = "layout"
		case slices.Contains(sty, k):
			layer = "styles"
		default:
			continue
		}
		name := "[" + k + "]"
		right := "[" + layer + "." + k + "]"
		if len(tbl) == 1 { // [master.X]: the table as written
			for sub, v := range tbl {
				if _, deeper := v.(map[string]any); deeper {
					name, right = "["+k+"."+sub+"]", "["+layer+"."+k+"."+sub+"]"
				}
			}
		}
		ps = append(ps, Problem{Severity: Warning, Code: CodeFrontMatterTable, Address: "front matter " + k,
			Message: name + " at the top of the front matter is read as data, not as the " + layer + ": write " + right})
	}
	return ps
}

func styleWhere(k tomlkeys.Key) string {
	if k.Table == "" {
		return "styles"
	}
	return "styles " + k.Table
}

func unknownMsg(k tomlkeys.Key, what string) string {
	var b strings.Builder
	b.WriteString(k.Key + " is no " + what + ": it is ignored")
	if k.Suggest != "" {
		b.WriteString(" (did you mean " + k.Suggest + "?)")
	}
	if h := style.Hint(k.Key); h != "" && what == "style property" {
		b.WriteString("; " + h)
	}
	return b.String()
}

// boxProblems are the boxes' properties (docs/DESIGN.md §4.4) InQuire
// cannot read or draw as written: a paragraph style's, a block's own.
func boxProblems(b *bundle.Bundle) []Problem {
	var ps []Problem
	say := func(where string, p style.Props) {
		for _, msg := range boxIssues(b, p) {
			ps = append(ps, Problem{Severity: Warning, Code: CodeBoxProperty, Address: where, Message: msg})
		}
	}
	if b.Styles != nil {
		for _, n := range b.Styles.Names(style.Paragraph) {
			if b.Styles.Own[style.Paragraph][n] {
				say("styles paragraph."+n, *b.Styles.Get(style.Paragraph, n))
			}
		}
	}
	if b.Doc != nil {
		model.Walk(b.Doc.Blocks, func(bl, _ *model.Block) bool {
			if bl.Kind != model.Div && bl.Kind != model.Para && bl.Kind != model.Heading {
				return true
			}
			raw := style.Props{}
			for _, k := range style.BoxKeys() { // as written: a value Direct cannot read is said, not dropped
				if v := bl.Attr.Get(k); v != "" {
					s := v
					switch k {
					case "border", "border-top", "border-right", "border-bottom", "border-left", "badge-corner", "badge-image",
						"padding":
						if k == "padding" {
							pd := style.Padding(v)
							raw.Padding = &pd
						} else {
							*boxField(&raw, k) = &s
						}
					}
				}
			}
			where := "block"
			if bl.Attr.ID != "" {
				where = "block #" + bl.Attr.ID
			}
			say(where, raw)
			return true
		})
	}
	return ps
}

// boxField is the string property k of a box's in p.
func boxField(p *style.Props, k string) **string {
	return map[string]**string{"border": &p.Border, "border-top": &p.BorderTop, "border-right": &p.BorderRight,
		"border-bottom": &p.BorderBottom, "border-left": &p.BorderLeft, "badge-corner": &p.BadgeCorner,
		"badge-image": &p.BadgeImage}[k]
}

// boxIssues are what is wrong with a box's properties p.
func boxIssues(b *bundle.Bundle, p style.Props) []string {
	var out []string
	sides := []struct {
		k string
		v *string
	}{{"border", p.Border}, {"border-top", p.BorderTop}, {"border-right", p.BorderRight}, {"border-bottom", p.BorderBottom},
		{"border-left", p.BorderLeft}}
	set := 0
	for _, s := range sides {
		if s.v == nil {
			continue
		}
		set++
		v := strings.TrimSpace(*s.v)
		if v == "none" {
			continue
		}
		ok := false
		for _, f := range strings.Fields(v) {
			if _, err := units.ParseLength(f); err == nil || strings.HasPrefix(f, "#") && len(f) == 7 {
				ok = true
			}
		}
		if !ok {
			out = append(out, fmt.Sprintf("%s = %q: no width (12pt) or colour (#rrggbb) in it: a 0.5pt black line is drawn", s.k, v))
		}
	}
	if p.Padding != nil {
		if _, err := units.ParseBox(string(*p.Padding)); err != nil {
			out = append(out, fmt.Sprintf("padding = %q: not one to four lengths: no padding", string(*p.Padding)))
		}
	}
	if p.BadgeCorner != nil {
		switch strings.ToLower(strings.TrimSpace(*p.BadgeCorner)) {
		case "top-left", "top-right", "bottom-left", "bottom-right":
		default:
			out = append(out, fmt.Sprintf("badge-corner = %q: not top-left, top-right, bottom-left or bottom-right: drawn top-left",
				*p.BadgeCorner))
		}
	}
	if p.BadgeImage != nil && b.Files[*p.BadgeImage] == nil && !strings.HasPrefix(*p.BadgeImage, "data:") {
		out = append(out, fmt.Sprintf("badge-image = %q: the bundle has no such file: a grey box is drawn", *p.BadgeImage))
	}
	if p.Radius != nil && p.Radius.Pt() > 0 && set > 0 && !evenBorder(p) {
		out = append(out, "radius with a border on some sides only: the fill's corners are rounded, the border bars drawn square "+
			"(a border alike on all four sides is drawn round)")
	}
	return out
}

// evenBorder reports whether a box's border is alike on all four sides.
func evenBorder(p style.Props) bool {
	if p.Border == nil {
		return false
	}
	for _, s := range []*string{p.BorderTop, p.BorderRight, p.BorderBottom, p.BorderLeft} {
		if s != nil && *s != *p.Border {
			return false
		}
	}
	return true
}
