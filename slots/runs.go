package slots

import (
	"sort"
	"strings"

	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/model"
)

// rPrOrder is the order CT_RPr wants a run's properties in.
var rPrOrder = func() map[string]int {
	m := map[string]int{}
	for i, n := range strings.Fields(`rStyle rFonts b bCs i iCs caps smallCaps strike dstrike outline shadow emboss imprint
		noProof snapToGrid vanish webHidden color spacing w kern position sz szCs highlight u effect bdr shd fitText vertAlign
		rtl cs em lang eastAsianLayout specVanish oMath`) {
		m[n] = i
	}
	return m
}()

// rprTemplate is a run's properties as elements by name, the
// placeholder look (rStyle PlaceholderText) left out: what new text in
// its place is written with.
type rprTemplate map[string]string

func templateOf(src []byte, r *office.Node) rprTemplate {
	t := rprTemplate{}
	if r == nil {
		return t
	}
	rPr := r.Child(w, "rPr")
	if rPr == nil {
		return t
	}
	for _, k := range rPr.Elements() {
		if k.Is(w, "rStyle") && strings.HasPrefix(k.Get(w, "val"), "Placeholder") {
			continue
		}
		t[k.Name.Local] = string(src[k.Start:k.End])
	}
	return t
}

// rPr is the template with more properties, in order.
func (t rprTemplate) rPr(more map[string]string) string {
	all := map[string]string{}
	for k, v := range t {
		all[k] = v
	}
	for k, v := range more {
		all[k] = v
	}
	if len(all) == 0 {
		return ""
	}
	names := make([]string, 0, len(all))
	for k := range all {
		names = append(names, k)
	}
	sort.Slice(names, func(i, j int) bool { return rPrOrder[names[i]] < rPrOrder[names[j]] })
	var b strings.Builder
	b.WriteString("<w:rPr>")
	for _, n := range names {
		b.WriteString(all[n])
	}
	b.WriteString("</w:rPr>")
	return b.String()
}

// runsXML writes inlines as Word runs over a template look: emphasis,
// strong, strike, sub- and superscript and line breaks kept; links as
// their text, fields as their values; notes and pictures cannot stand
// in these places (lost, said through lost).
func runsXML(ins []model.Inline, t rprTemplate, values map[string]string, lost func(string)) string {
	var b strings.Builder
	var walk func(ins []model.Inline, more map[string]string)
	text := func(s string, more map[string]string) {
		if s == "" {
			return
		}
		b.WriteString("<w:r>" + t.rPr(more) + `<w:t xml:space="preserve">` + office.Esc(s) + "</w:t></w:r>")
	}
	with := func(more map[string]string, k, v string) map[string]string {
		m := map[string]string{}
		for a, x := range more {
			m[a] = x
		}
		m[k] = v
		return m
	}
	walk = func(ins []model.Inline, more map[string]string) {
		for _, in := range ins {
			switch in.Kind {
			case model.Text, model.CodeSpan:
				text(in.Text, more)
			case model.SoftBreak:
				text(" ", more)
			case model.HardBreak:
				b.WriteString("<w:r>" + t.rPr(more) + "<w:br/></w:r>")
			case model.Strong:
				walk(in.Children, with(more, "b", "<w:b/>"))
			case model.Emph:
				walk(in.Children, with(more, "i", "<w:i/>"))
			case model.Strike:
				walk(in.Children, with(more, "strike", "<w:strike/>"))
			case model.Sub:
				walk(in.Children, with(more, "vertAlign", `<w:vertAlign w:val="subscript"/>`))
			case model.Sup:
				walk(in.Children, with(more, "vertAlign", `<w:vertAlign w:val="superscript"/>`))
			case model.Field:
				if v, ok := values[FieldName(in.Text)]; ok {
					text(v, more)
				} else {
					text("{{"+in.Text+"}}", more)
				}
			case model.Delete, model.Comment, model.RawInline:
			case model.NoteRef:
				lost("a footnote")
			case model.Image:
				lost("a picture in the text")
			case model.Link:
				if in.URL != "" {
					lost("a link (its text kept)")
				}
				walk(in.Children, more)
			default:
				walk(in.Children, more)
			}
		}
	}
	walk(ins, map[string]string{})
	return b.String()
}

// unitParas are a unit's paragraphs as inlines: a list's items, a
// quote's paragraphs; a text unit's text.
func unitParas(u Unit) [][]model.Inline {
	if len(u.Blocks) == 0 {
		var out [][]model.Inline
		for _, line := range strings.Split(u.Text, "\n") {
			out = append(out, []model.Inline{model.T(line)})
		}
		return out
	}
	var out [][]model.Inline
	model.Walk(u.Blocks, func(b, _ *model.Block) bool {
		switch b.Kind {
		case model.Para, model.Heading:
			out = append(out, b.Inlines)
		case model.Table:
			for _, r := range b.Rows {
				var cells []string
				for _, c := range r {
					cells = append(cells, model.PlainText(c))
				}
				out = append(out, []model.Inline{model.T(strings.Join(cells, "\t"))})
			}
		case model.Code:
			out = append(out, []model.Inline{model.T(b.Text)})
		}
		return true
	})
	return out
}

// allParas are the paragraphs of several units.
func allParas(us []Unit) [][]model.Inline {
	var out [][]model.Inline
	for _, u := range us {
		out = append(out, unitParas(u)...)
	}
	return out
}

// joined is paragraphs as one run of inlines, line breaks between.
func joined(ps [][]model.Inline) []model.Inline {
	var out []model.Inline
	for i, p := range ps {
		if i > 0 {
			out = append(out, model.Inline{Kind: model.HardBreak})
		}
		out = append(out, p...)
	}
	return out
}
