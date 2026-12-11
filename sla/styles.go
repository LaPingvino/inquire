package sla

import (
	"maps"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/style"
	"github.com/LaPingvino/inquire/units"
)

// withOwn is the sheet with the styles a Scribus document InQuire writes
// needs beside it: list levels, table cells, a rule, links.
func withOwn(s *style.Sheet) *style.Sheet {
	c := &style.Sheet{Page: s.Page, Numbering: s.Numbering, Own: s.Own,
		Paragraph: maps.Clone(s.Paragraph), Character: maps.Clone(s.Character), Table: maps.Clone(s.Table)}
	str := func(v string) *string { return &v }
	ln := func(v float64) *units.Length { l := units.Length(v); return &l }
	add := func(fam, name string, p style.Props) {
		if !c.Has(fam, name) {
			c.Set(fam, name, &p)
		}
	}
	add(style.Paragraph, "TableContents", style.Props{BasedOn: "Normal", SpaceAfter: ln(0)})
	add(style.Paragraph, "TableHeading", style.Props{BasedOn: "TableContents", Bold: boolPtr(true)})
	add(style.Paragraph, "HorizontalRule", style.Props{BasedOn: "Normal", Align: str("center")})
	add(style.Character, "Link", style.Props{Color: str("#1a55a6"), Underline: boolPtr(true)})
	for _, base := range []string{"ListBullet", "ListNumber"} {
		if !c.Has(style.Paragraph, base) {
			add(style.Paragraph, base, style.Props{BasedOn: "Normal"})
		}
		for lvl := 2; lvl <= 9; lvl++ {
			add(style.Paragraph, base+strconv.Itoa(lvl), style.Props{BasedOn: base})
		}
		if base == "ListNumber" { // for a list right after another: Scribus would count on
			add(style.Paragraph, base+"Again", style.Props{BasedOn: base})
			for lvl := 2; lvl <= 9; lvl++ {
				add(style.Paragraph, base+strconv.Itoa(lvl)+"Again", style.Props{BasedOn: base + strconv.Itoa(lvl)})
			}
		}
	}
	return c
}

// styles are the document's CHARSTYLE and STYLE elements: InQuire's
// styles, Normal as Scribus's default paragraph style.
func (w *writer) styles() string {
	var b strings.Builder
	normal := w.sheet.Resolve(style.Paragraph, "Normal")
	dc := newEl("CHARSTYLE").a("CNAME", defaultChar).a("DefaultStyle", "1").
		a("FONT", w.font(fontOf(normal), isTrue(normal.Bold), isTrue(normal.Italic))).f("FONTSIZE", sizeOf(normal)).
		a("FEATURES", "inherit").a("FCOLOR", w.color(strOr(normal.Color, "#000000"))).a("FSHADE", "100").
		a("SCOLOR", "Black").a("SSHADE", "100").a("BGCOLOR", "None").a("BGSHADE", "100").a("TXTSHX", "5").
		a("TXTSHY", "-5").a("TXTOUT", "1").a("TXTULP", "-0.1").a("TXTULW", "-0.1").a("TXTSTP", "-0.1").
		a("TXTSTW", "-0.1").a("SCALEH", "100").a("SCALEV", "100").a("BASEO", "0").a("KERN", "0")
	if l := strings.ReplaceAll(w.b.Meta.Lang, "-", "_"); l != "" {
		dc.a("LANGUAGE", l)
	}
	b.WriteString("  " + dc.empty() + "\n")
	for _, name := range w.sheet.Names(style.Character) {
		p := w.sheet.Get(style.Character, name)
		e := newEl("CHARSTYLE").a("CNAME", name)
		parent := defaultChar
		if p.BasedOn != "" && w.sheet.Has(style.Character, p.BasedOn) {
			parent = p.BasedOn
		}
		e.a("CPARENT", parent)
		w.charAttrs(e, *p, style.Over(normal, w.sheet.Resolve(style.Character, name)))
		b.WriteString("  " + e.empty() + "\n")
	}
	dp := newEl("STYLE").a("NAME", defaultPara).a("DefaultStyle", "1")
	w.paraAttrs(dp, normal, normal, true)
	b.WriteString("  " + dp.empty() + "\n")
	for _, name := range w.sheet.Names(style.Paragraph) {
		if name == "Normal" {
			continue
		}
		p := w.sheet.Get(style.Paragraph, name)
		e := newEl("STYLE").a("NAME", name).a("PARENT", styleName(p.BasedOn))
		w.paraAttrs(e, *p, w.sheet.Resolve(style.Paragraph, name), false)
		if strings.HasPrefix(name, "ListBullet") || strings.HasPrefix(name, "ListNumber") {
			lvl := 1
			if n, err := strconv.Atoi(listLevel(name)); err == nil {
				lvl = n
			}
			ind := listIndent(lvl)
			e.f("INDENT", ind).f("FIRST", -12).a("ParagraphEffectOffset", "6").a("ParagraphEffectIndent", "1")
			if strings.HasPrefix(name, "ListBullet") {
				e.a("Bullet", "1").a("BulletStr", "•")
			} else {
				// a numbering of its own a level, so a nested item's
				// number is not prefixed with its parents' (1.1.)
				num := "inquire-" + strconv.Itoa(lvl)
				if strings.HasSuffix(name, "Again") {
					num += "-again"
				}
				e.a("Numeration", "1").a("NumerationName", num).a("NumerationLevel", "0").
					a("NumerationFormat", "0").a("NumerationStart", "1").a("NumerationRestart", "0").
					a("NumerationOther", "1").a("NumerationHigher", "0").a("NumerationPrefix", "").a("NumerationSuffix", ".")
			}
		}
		b.WriteString("  " + e.empty() + "\n")
	}
	return b.String()
}

func strOr(s *string, def string) string {
	if s != nil && *s != "" {
		return *s
	}
	return def
}

// paraAttrs writes a paragraph style's own properties (p) as Scribus's
// attributes; resolved is the style with what it inherits, for the
// font's face and the line spacing. all writes every property (the
// default style).
func (w *writer) paraAttrs(e *el, p, resolved style.Props, all bool) {
	if p.Align != nil {
		e.a("ALIGN", map[string]string{"left": "0", "center": "1", "right": "2", "justify": "3"}[*p.Align])
	} else if all {
		e.a("ALIGN", "0")
	}
	if p.Size != nil || p.Leading != nil || p.LineHeight != nil || all {
		e.a("LINESPMode", "0").f("LINESP", lineSpacing(resolved))
	}
	length := func(k string, v *units.Length) {
		if v != nil {
			e.f(k, v.Pt())
		} else if all {
			e.a(k, "0")
		}
	}
	length("INDENT", p.IndentLeft)
	length("RMARGIN", p.IndentRight)
	length("FIRST", p.IndentFirst)
	length("VOR", p.SpaceBefore)
	length("NACH", p.SpaceAfter)
	if isTrue(p.KeepWithNext) {
		e.a("KeepWithNext", "1")
	}
	if p.Background != nil {
		e.a("BCOLOR", w.color(*p.Background)).a("BSHADE", "100")
	}
	if all {
		return
	}
	w.charAttrs(e, p, resolved)
}

// charAttrs writes a style's own character properties.
func (w *writer) charAttrs(e *el, p, resolved style.Props) {
	if p.Font != nil || p.Bold != nil || p.Italic != nil || p.Mono != nil {
		e.a("FONT", w.font(fontOf(resolved), isTrue(resolved.Bold), isTrue(resolved.Italic)))
	}
	if p.Size != nil {
		e.f("FONTSIZE", p.Size.Pt())
	}
	if p.Color != nil {
		e.a("FCOLOR", w.color(*p.Color)).a("FSHADE", "100")
	}
	var feats []string
	if isTrue(p.Underline) {
		feats = append(feats, "underline")
	}
	if isTrue(p.Strike) {
		feats = append(feats, "strike")
	}
	if len(feats) > 0 {
		e.a("FEATURES", "inherit "+strings.Join(feats, " "))
	}
}
