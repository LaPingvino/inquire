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
					case prop == "header-background":
						msg = prop + " is a table style's header row's fill: on a " + fam + " style it does nothing"
					case prop == "drop-cap":
						msg = prop + " is a paragraph style's initial letter: on a " + fam + " style it does nothing"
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
	ps = append(ps, pictureFitProblems(b)...)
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
	ps = append(ps, unknownMasters(b)...)
	ps = append(ps, unknownFrames(b)...)
	ps = append(ps, unknownAnchors(b)...)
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

// unknownMasters are the masters named where layout.toml has none: a
// block's {master=name} binding (a slide's too, when the layout
// defines masters of its own: without any, the default Title,
// Section and Content are the layout's), a part's master, a sequence
// step's, a master's based-on. Each is ignored where it is named, so
// each is said: an opener silently on the sequence's master is the
// misalignment binding exists to prevent.
func unknownMasters(b *bundle.Bundle) []Problem {
	if b.Layout == nil {
		return nil
	}
	var ps []Problem
	known := func(name string) bool { _, ok := b.Layout.Masters[name]; return ok }
	say := func(where, name, instead string) {
		if name != "" && !known(name) {
			ps = append(ps, Problem{Severity: Warning, Code: CodeUnknownMaster, Address: where,
				Message: where + ": layout.toml has no master " + fmt.Sprintf("%q", name) + ": " + instead})
		}
	}
	for _, name := range slices.Sorted(maps.Keys(b.Layout.Masters)) {
		if m := b.Layout.Masters[name]; m != nil {
			say("master "+name+" based-on", m.BasedOn, "it inherits nothing")
		}
	}
	for _, s := range b.Layout.Sequence {
		say("sequence", s.Master, "those pages flow in the page's margins")
	}
	for _, name := range slices.Sorted(maps.Keys(b.Layout.Parts)) {
		if p := b.Layout.Parts[name]; p != nil {
			say("[parts."+name+"] master", p.Master, "the part's first page uses the sequence's master")
			say("[parts."+name+"] master-rest", p.MasterRest, "the part's later pages use the sequence's master")
		}
	}
	if b.Doc != nil && (!b.Meta.Slides() || len(b.Layout.Masters) > 0) {
		seen := map[string]bool{}
		model.Walk(b.Doc.Blocks, func(bl, _ *model.Block) bool {
			if name := bl.Attr.Get("master"); name != "" && !seen[name] {
				seen[name] = true
				instead := "the page uses the sequence's master instead"
				if b.Meta.Slides() {
					instead = "the slide uses another master instead"
				}
				say("{master="+name+"}", name, instead)
			}
			if name := bl.Attr.Get("master-rest"); name != "" && !seen["rest:"+name] {
				seen["rest:"+name] = true
				say("{master-rest="+name+"}", name, "the later pages use the sequence's master instead")
			}
			return true
		})
	}
	return ps
}

// unknownAnchors are the page frames whose anchor-to names no block
// id in the document: the frame stands on its page number instead of
// following a block, so it is said (furniture silently on the wrong
// page is the misalignment anchor-to exists to prevent).
func unknownAnchors(b *bundle.Bundle) []Problem {
	if b.Layout == nil || b.Doc == nil {
		return nil
	}
	ids := map[string]bool{}
	model.Walk(b.Doc.Blocks, func(bl, _ *model.Block) bool {
		if id := bl.ID(); id != "" {
			ids[id] = true
		}
		return true
	})
	var ps []Problem
	for _, f := range b.Layout.AnchoredFrames {
		if f.AnchorTo != "" && !ids[f.AnchorTo] {
			where := "frame " + f.Name + " anchor-to"
			ps = append(ps, Problem{Severity: Warning, Code: CodeUnknownAnchor, Address: where,
				Message: where + ": no block has id " + fmt.Sprintf("%q", f.AnchorTo) +
					": the frame stands on its page number instead of following a block"})
		}
	}
	return ps
}

// unknownFrames are the frames named where layout.toml has none: a
// block's {frame=name} with no anchored frame of that name and no
// master flow frame of that name. It is ignored where it is named
// (the block flows where it is), so it is said: a column assignment
// silently in the first frame is the misalignment naming exists to
// prevent. A deck's frame= is its slide columns, not this.
func unknownFrames(b *bundle.Bundle) []Problem {
	if b.Doc == nil || b.Meta.Slides() {
		return nil
	}
	var ps []Problem
	seen := map[string]bool{}
	model.Walk(b.Doc.Blocks, func(bl, _ *model.Block) bool {
		name := layout.FrameOf(bl)
		if name == "" || seen[name] {
			return true
		}
		seen[name] = true
		anchored := false
		if b.Layout != nil {
			_, anchored = b.Layout.Anchored(name)
		}
		if anchored || b.Layout.HasFlowFrame(name) {
			return true
		}
		where := "{frame=" + name + "}"
		ps = append(ps, Problem{Severity: Warning, Code: CodeUnknownFrame, Address: where,
			Message: where + ": layout.toml has no anchored frame and no master flow frame " +
				fmt.Sprintf("%q", name) + ": the block flows where it is instead"})
		return true
	})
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

// pictureFitProblems are a picture's fit and focal point as InQuire
// cannot use them (picture_fit): a fit neither cover nor contain, a
// focal point it cannot read, or a fit with no slot height to crop or
// letterbox into — a block picture without height=, a picture in a
// line without both sides, a frame without h. Said where each is
// written: a style, a frame, a picture; a fit a style gives a picture
// is said at the picture, which is where its slot is missing.
func pictureFitProblems(b *bundle.Bundle) []Problem {
	var ps []Problem
	say := func(where, msg string) {
		ps = append(ps, Problem{Severity: Warning, Code: CodePictureFit, Address: where, Message: msg})
	}
	values := func(where, fit, focal string) (valid bool) {
		if fit != "" && style.FitOf(fit) == "" {
			say(where, fmt.Sprintf("fit = %q: neither cover nor contain: the picture prints stretched to its slot", fit))
		}
		if focal != "" {
			if _, _, ok := style.ParseFocal(focal); !ok {
				say(where, fmt.Sprintf("focal = %q: not a focal point (\"30%% 70%%\", \"left top\"): the crop is centred", focal))
			}
		}
		return style.FitOf(fit) != ""
	}
	if b.Styles != nil {
		for _, n := range b.Styles.Names(style.Paragraph) {
			if !b.Styles.Own[style.Paragraph][n] {
				continue
			}
			p := b.Styles.Get(style.Paragraph, n)
			fit, focal := "", ""
			if p.Fit != nil {
				fit = *p.Fit
			}
			if p.Focal != nil {
				focal = *p.Focal
			}
			values("styles paragraph."+n, fit, focal)
		}
	}
	if b.Layout != nil {
		frame := func(where string, f layout.Frame, picture bool) {
			if values(where, f.Fit, f.Focal) && picture && f.H == 0 {
				say(where, fmt.Sprintf("fit = %q with no h: the frame gives the picture no slot height to crop or letterbox into: it prints at the frame's height as it grows, stretched", f.Fit))
			}
		}
		for _, f := range b.Layout.AnchoredFrames {
			frame("layout frame "+f.Name, f, true)
		}
		for _, name := range slices.Sorted(maps.Keys(b.Layout.Masters)) {
			if m := b.Layout.Masters[name]; m != nil {
				for _, f := range m.Frames {
					frame("layout master "+name+" frame "+f.Name, f, f.Image != "")
				}
			}
		}
	}
	if b.Doc == nil {
		return ps
	}
	// a picture's properties as render merges them: its paragraph's
	// style and attributes (a picture alone in it) under its own
	props := func(bl *model.Block, in *model.Inline) style.Props {
		var p style.Props
		if layout.FramePicture(bl) == in && b.Styles != nil {
			name := bl.Attr.Style()
			if name == "" || !b.Styles.Has(style.Paragraph, name) {
				name = "Body"
			}
			p = b.Styles.Resolve(style.Paragraph, name)
			if d, ok := style.Direct(bl.Attr, false); ok {
				p = style.Over(p, d)
			}
		}
		var own style.Props
		if s := in.Attr.Style(); s != "" && b.Styles != nil && b.Styles.Has(style.Paragraph, s) {
			own = b.Styles.Resolve(style.Paragraph, s)
		}
		if d, ok := style.Direct(in.Attr, false); ok {
			own = style.Over(own, d)
		}
		return style.Over(p, own)
	}
	model.Walk(b.Doc.Blocks, func(bl, parent *model.Block) bool {
		var walk func(ins []model.Inline)
		walk = func(ins []model.Inline) {
			for i := range ins {
				in := &ins[i]
				if in.Kind == model.Image {
					p := props(bl, in)
					fit := ""
					if p.Fit != nil {
						fit = *p.Fit
					}
					where := "picture " + in.URL
					// a style's bad value is said at the style; the
					// picture's and its paragraph's own attributes here
					ownFit, ownFocal := in.Attr.Get("fit"), in.Attr.Get("focal")
					if layout.FramePicture(bl) == in {
						if ownFit == "" {
							ownFit = bl.Attr.Get("fit")
						}
						if ownFocal == "" {
							ownFocal = bl.Attr.Get("focal")
						}
					}
					values(where, ownFit, ownFocal)
					framed := layout.FrameOf(bl) != "" || parent != nil && layout.FrameOf(parent) != ""
					if style.FitOf(fit) != "" && !framed {
						switch {
						case layout.FramePicture(bl) == in && in.Attr.Get("height") == "":
							say(where, fmt.Sprintf("fit = %q with no height=: the picture has no slot height to crop or letterbox into: give height= (width= alone sets its proportions)", fit))
						case layout.FramePicture(bl) != in && (in.Attr.Get("width") == "" || in.Attr.Get("height") == ""):
							say(where, fmt.Sprintf("fit = %q in a line with no slot: give both width= and height= to crop or letterbox into", fit))
						}
					}
				}
				walk(in.Children)
			}
		}
		walk(bl.Inlines)
		return true
	})
	return ps
}
