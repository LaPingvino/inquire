package check

import (
	"cmp"
	"fmt"
	"math"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/style"
	"github.com/LaPingvino/inquire/units"
)

// CodeLowContrast is text whose colour is too close to what is behind
// it (WCAG 2's 4.5:1 for body text).
const CodeLowContrast = "low_contrast"

// minContrast is WCAG 2's least contrast for text (AA, normal size).
const minContrast = 4.5

// tinyText is the size (in points) at or under which text is not meant
// to be read, whatever its colour (an anchor of 1pt text): its contrast
// is not said. Print's smallest fine print is about 4pt.
const tinyText = 2.0

// contrast finds text too close in colour to what it is drawn on: a
// paragraph or character style's colour on its own background (white
// text on a pill), a span's own colours, and a colour on the white page
// when a style has no background (white text that prints on white).
// What a page's own background (a master's) does to it is not known
// here, so with one the plain-paper case is not said. A style [check]
// invisible-styles names, or one whose text is tinyText or smaller, is
// meant not to be seen: neither it nor the spans in it are said.
func contrast(b *bundle.Bundle, addrs []string) []Problem {
	var ps []Problem
	paper := !masterBackgrounds(b)
	invisible := map[string]bool{}
	for _, n := range SettingsOf(b).InvisibleStyles {
		invisible[n] = true
		if !b.Styles.Has(style.Paragraph, n) && !b.Styles.Has(style.Character, n) {
			ps = append(ps, Problem{Severity: Warning, Code: CodeCheckSetting,
				Message: fmt.Sprintf("[check] invisible-styles: no paragraph or character style %q", n)})
		}
	}
	unseen := func(fam, n string) bool {
		if invisible[n] {
			return true
		}
		p := b.Styles.Resolve(fam, n)
		return p.Size != nil && p.Size.Pt() > 0 && p.Size.Pt() <= tinyText
	}
	body := b.Styles.Resolve(style.Paragraph, "Body")
	ink := func(p style.Props, under style.Props) string {
		switch {
		case p.Color != nil:
			return *p.Color
		case under.Color != nil:
			return *under.Color
		}
		return "#000000"
	}
	sayN := func(where, fg, bg, on string, n int, hint string) {
		r, ok := ContrastRatio(fg, bg)
		if !ok || r >= minContrast {
			return
		}
		places := ""
		if n > 1 {
			places = fmt.Sprintf(" (in %d places, the first here)", n)
		}
		ps = append(ps, Problem{Severity: Warning, Code: CodeLowContrast, Address: where,
			Message: fmt.Sprintf("text %s on %s%s has a contrast of %.1f:1, under WCAG's %.1f:1: hard to read, or not seen at all%s%s",
				fg, bg, on, r, minContrast, places, hint)})
	}
	for _, fam := range []string{style.Paragraph, style.Character} {
		for _, n := range b.Styles.Names(fam) {
			if !b.Styles.Own[fam][n] {
				continue
			}
			p := b.Styles.Resolve(fam, n)
			under := body
			if fam == style.Paragraph {
				under = style.Props{}
			}
			if unseen(fam, n) {
				continue
			}
			where := "styles " + fam + "." + n
			hint := fmt.Sprintf("; if it is meant not to be seen: [check] invisible-styles = [%q]", n)
			switch {
			case p.Background != nil:
				sayN(where, ink(p, under), *p.Background, " (its background)", 1, hint)
			case p.Color != nil && paper:
				sayN(where, *p.Color, "#ffffff", " (the white page: the style has no background)", 1, hint)
			}
		}
	}
	for _, n := range b.Styles.Names(style.Table) {
		if !b.Styles.Own[style.Table][n] {
			continue
		}
		p := b.Styles.Resolve(style.Table, n)
		where := "styles table." + n
		cellInk := ink(p, body)
		if p.Background != nil {
			sayN(where, cellInk, *p.Background, " (its cells' background)", 1, "")
		}
		if p.HeaderBackground != nil {
			headInk := p.HeaderInk()
			if headInk == "" {
				headInk = cellInk
			}
			sayN(where, headInk, *p.HeaderBackground, " (its header-background)", 1,
				"; header-color sets the header row's text colour")
		}
	}
	type pair struct{ fg, bg string }
	type seen struct {
		first, on string
		n         int
	}
	var order []pair
	spans := map[pair]*seen{} // a pair of colours once, with how often
	for i, top := range b.Doc.Blocks {
		model.Walk([]*model.Block{top}, func(bl, _ *model.Block) bool {
			if s := bl.Attr.Style(); s != "" && b.Styles.Has(style.Paragraph, s) && unseen(style.Paragraph, s) {
				return false
			}
			spanContrast(b, bl.Inlines, unseen, ink(body, style.Props{}), "#ffffff", func(fg, bg, on string) {
				if !strings.EqualFold(bg, "#ffffff") || paper {
					k := pair{strings.ToLower(fg), strings.ToLower(bg)}
					if spans[k] == nil {
						order = append(order, k)
						spans[k] = &seen{first: addrs[i], on: on}
					}
					spans[k].n++
				}
			})
			return true
		})
	}
	for _, k := range order {
		sn := spans[k]
		sayN(sn.first, k.fg, k.bg, sn.on, sn.n, "")
	}
	return ps
}

// spanContrast tells say the colours of each span with colours of its
// own (a style's are said with the style), fg and bg those around it;
// a span in a style meant not to be seen (unseen) is not said, nor what
// it holds.
func spanContrast(b *bundle.Bundle, ins []model.Inline, unseen func(fam, n string) bool, fg, bg string, say func(fg, bg, on string)) {
	for _, in := range ins {
		f, g := fg, bg
		if in.Kind == model.Span {
			if s := in.Attr.Style(); s != "" && b.Styles.Has(style.Character, s) {
				if unseen(style.Character, s) {
					continue
				}
				cs := b.Styles.Resolve(style.Character, s)
				if cs.Color != nil {
					f = *cs.Color
				}
				if cs.Background != nil {
					g = *cs.Background
				}
			}
			own, oc := in.Attr.Get("color"), in.Attr.Get("background")
			f, g = cmp.Or(own, f), cmp.Or(oc, g)
			if own != "" || oc != "" {
				on := ""
				if oc == "" && strings.EqualFold(g, "#ffffff") {
					on = " (the white page)"
				}
				say(f, g, on)
			}
		}
		spanContrast(b, in.Children, unseen, f, g, say)
	}
}

// masterBackgrounds reports whether a page master has a background of
// its own (the page is not white there).
func masterBackgrounds(b *bundle.Bundle) bool {
	if b.Layout == nil {
		return false
	}
	for _, m := range b.Layout.Masters {
		if m != nil && (m.Background != "" || m.Image != "") {
			return true
		}
	}
	return false
}

// ContrastRatio is WCAG 2's contrast ratio of two #rrggbb colours (1 to
// 21), and whether both read.
func ContrastRatio(a, b string) (float64, bool) {
	la, ok1 := luminance(a)
	lb, ok2 := luminance(b)
	if !ok1 || !ok2 {
		return 0, false
	}
	hi, lo := math.Max(la, lb), math.Min(la, lb)
	return (hi + 0.05) / (lo + 0.05), true
}

// luminance is a colour's relative luminance (WCAG 2).
func luminance(c string) (float64, bool) {
	r, g, b, ok := units.Color(c)
	if !ok {
		return 0, false
	}
	lin := func(v uint8) float64 {
		s := float64(v) / 255
		if s <= 0.04045 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(r) + 0.7152*lin(g) + 0.0722*lin(b), true
}
