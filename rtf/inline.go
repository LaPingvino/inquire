package rtf

import (
	"slices"
	"strings"

	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/style"
)

// base is what a paragraph's style already says of its characters:
// direct formatting that only repeats it is no emphasis. A heading is
// bold by its nature.
func (em *emitter) base(st *state, heading bool) chars {
	var c chars
	seen := map[int]bool{}
	for k := st.p.style; !seen[k]; {
		seen[k] = true
		sd := em.rd.styles[k]
		if sd == nil {
			break
		}
		c.bold = c.bold || sd.c.bold
		c.italic = c.italic || sd.c.italic
		c.ul = c.ul || sd.c.ul
		c.strike = c.strike || sd.c.strike
		c.mono = c.mono || sd.c.mono
		if sd.basedOn < 0 {
			break
		}
		k = sd.basedOn
	}
	if heading {
		c.bold = true
	}
	return c
}

func (em *emitter) inlines(runs []run, st *state, heading bool) []model.Inline {
	return em.build(runs, em.base(st, heading))
}

// charStyles that are emphasis or nothing rather than a style of their
// own.
var charStyles = map[string]string{
	"emphasis": "i", "strong": "b", "hyperlink": "", "followedhyperlink": "", "footnotereference": "",
	"endnotereference": "", "defaultparagraphfont": "", "internetlink": "", "footnotecharacters": "",
	"strongemphasis": "bi", "verbatimchar": "code", "sourcetext": "code",
}

// build makes inlines of runs over a base look.
//
//nolint:gocyclo // one wrap a property
func (em *emitter) build(runs []run, look chars) []model.Inline {
	var out []model.Inline
	for _, r := range runs {
		base := look
		if r.special != nil {
			out = append(out, *r.special)
			continue
		}
		c := r.c
		class := ""
		if cs := em.rd.styles[c.cs]; cs != nil && c.cs != 0 {
			key := strings.ToLower(strings.ReplaceAll(cs.name, " ", ""))
			kind, known := charStyles[key]
			switch {
			case known:
				c.bold = c.bold || strings.Contains(kind, "b")
				c.italic = c.italic || strings.Contains(kind, "i") && kind != "code"
				c.mono = c.mono || kind == "code"
				if key == "hyperlink" || key == "internetlink" || key == "followedhyperlink" {
					c.ul = false
				}
			default:
				class = className(cs.name)
				base.bold, base.italic, base.ul = base.bold || cs.c.bold, base.italic || cs.c.italic, base.ul || cs.c.ul
				if class != "" {
					em.rd.used[style.Character+"/"+class] = cs
				}
			}
		}
		in := model.T(r.text)
		if (c.mono || em.mono(c)) && !base.mono {
			in = model.Inline{Kind: model.CodeSpan, Text: r.text}
		}
		wrap := func(k model.InlineKind, cls ...string) {
			w := model.Inline{Kind: k, Children: []model.Inline{in}}
			if len(cls) > 0 {
				w.Attr.Classes = cls
			}
			in = w
		}
		if c.sub {
			wrap(model.Sub)
		}
		if c.sup {
			wrap(model.Sup)
		}
		if c.strike && !base.strike {
			wrap(model.Strike)
		}
		if c.ul && !base.ul {
			wrap(model.Span, "underline")
		}
		if c.italic && !base.italic {
			wrap(model.Emph)
		}
		if c.bold && !base.bold {
			wrap(model.Strong)
		}
		if class != "" {
			wrap(model.Span, class)
		}
		if c.revised {
			wrap(model.Insert)
		}
		if c.deleted {
			wrap(model.Delete)
		}
		out = append(out, in)
	}
	return tidy(merge(out))
}

// container reports whether an inline holds others.
func container(k model.InlineKind) bool {
	switch k {
	case model.Text, model.CodeSpan, model.Image, model.NoteRef, model.HardBreak, model.SoftBreak, model.Field,
		model.Comment, model.RawInline:
		return false
	}
	return true
}

func sameAttr(a, b model.Attr) bool {
	return slices.Equal(a.Classes, b.Classes) && a.ID == b.ID && slices.Equal(a.KV, b.KV)
}

// merge joins neighbours of the same kind: two texts, two code spans,
// or two containers of the same look (whose children are merged too).
func merge(ins []model.Inline) []model.Inline {
	var out []model.Inline
	for _, in := range ins {
		if n := len(out); n > 0 {
			last := &out[n-1]
			switch {
			case in.Kind == model.Text && last.Kind == model.Text,
				in.Kind == model.CodeSpan && last.Kind == model.CodeSpan:
				last.Text += in.Text
				continue
			case container(in.Kind) && in.Kind == last.Kind && in.URL == last.URL && sameAttr(in.Attr, last.Attr):
				last.Children = append(last.Children, in.Children...)
				continue
			}
		}
		out = append(out, in)
	}
	for i := range out {
		if container(out[i].Kind) {
			out[i].Children = merge(out[i].Children)
		}
	}
	return out
}

// tidy moves spaces at the edges of emphasis out of it, drops empty
// emphasis and empty text, and trims the paragraph's ends.
func tidy(ins []model.Inline) []model.Inline {
	ins = hoist(ins)
	for len(ins) > 0 && ins[0].Kind == model.Text && strings.Trim(ins[0].Text, " \t\u00a0") == "" {
		ins = ins[1:]
	}
	if len(ins) > 0 && ins[0].Kind == model.Text {
		ins[0].Text = strings.TrimLeft(ins[0].Text, " \u00a0")
	}
	for len(ins) > 0 && (ins[len(ins)-1].Kind == model.Text && strings.TrimSpace(ins[len(ins)-1].Text) == "" ||
		ins[len(ins)-1].Kind == model.HardBreak) {
		ins = ins[:len(ins)-1]
	}
	if n := len(ins); n > 0 && ins[n-1].Kind == model.Text {
		ins[n-1].Text = strings.TrimRight(ins[n-1].Text, " ")
	}
	return ins
}

func hoist(ins []model.Inline) []model.Inline {
	var out []model.Inline
	for _, in := range ins {
		if !container(in.Kind) || in.Kind == model.Link || in.Kind == model.Insert || in.Kind == model.Delete {
			if in.Kind == model.Text && in.Text == "" {
				continue
			}
			if container(in.Kind) {
				in.Children = hoist(in.Children)
			}
			out = append(out, in)
			continue
		}
		in.Children = hoist(in.Children)
		var lead, trail string
		if k := in.Children; len(k) > 0 && k[0].Kind == model.Text {
			t := strings.TrimLeft(k[0].Text, " \t")
			lead = k[0].Text[:len(k[0].Text)-len(t)]
			k[0].Text = t
		}
		if k := in.Children; len(k) > 0 && k[len(k)-1].Kind == model.Text {
			t := strings.TrimRight(k[len(k)-1].Text, " \t")
			trail = k[len(k)-1].Text[len(t):]
			k[len(k)-1].Text = t
		}
		in.Children = slices.DeleteFunc(in.Children, func(c model.Inline) bool { return c.Kind == model.Text && c.Text == "" })
		if lead != "" {
			out = append(out, model.T(lead))
		}
		if len(in.Children) > 0 {
			out = append(out, in)
		}
		if trail != "" {
			out = append(out, model.T(trail))
		}
	}
	return merge(out)
}
