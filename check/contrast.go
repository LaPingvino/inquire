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

// contrast finds text too close in colour to what it is drawn on: a
// paragraph or character style's colour on its own background (white
// text on a pill), a span's own colours, and a colour on the white page
// when a style has no background (white text that prints on white).
// What a page's own background (a master's) does to it is not known
// here, so with one the plain-paper case is not said.
func contrast(b *bundle.Bundle, addrs []string) []Problem {
	var ps []Problem
	paper := !masterBackgrounds(b)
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
	sayN := func(where, fg, bg, on string, n int) {
		r, ok := ContrastRatio(fg, bg)
		if !ok || r >= minContrast {
			return
		}
		places := ""
		if n > 1 {
			places = fmt.Sprintf(" (in %d places, the first here)", n)
		}
		ps = append(ps, Problem{Severity: Warning, Code: CodeLowContrast, Address: where,
			Message: fmt.Sprintf("text %s on %s%s has a contrast of %.1f:1, under WCAG's %.1f:1: hard to read, or not seen at all%s",
				fg, bg, on, r, minContrast, places)})
	}
	say := func(where, fg, bg, on string) { sayN(where, fg, bg, on, 1) }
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
			where := "styles " + fam + "." + n
			switch {
			case p.Background != nil:
				say(where, ink(p, under), *p.Background, " (its background)")
			case p.Color != nil && paper:
				say(where, *p.Color, "#ffffff", " (the white page: the style has no background)")
			}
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
			spanContrast(b, bl.Inlines, ink(body, style.Props{}), "#ffffff", func(fg, bg, on string) {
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
		sayN(sn.first, k.fg, k.bg, sn.on, sn.n)
	}
	return ps
}

// spanContrast tells say the colours of each span with colours of its
// own (a style's are said with the style), fg and bg those around it.
func spanContrast(b *bundle.Bundle, ins []model.Inline, fg, bg string, say func(fg, bg, on string)) {
	for _, in := range ins {
		f, g := fg, bg
		if in.Kind == model.Span {
			if s := in.Attr.Style(); s != "" && b.Styles.Has(style.Character, s) {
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
		spanContrast(b, in.Children, f, g, say)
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
