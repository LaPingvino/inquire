package sile

import (
	"slices"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/model"
)

// inlines reads nodes as inlines.
func (rd *reader) inlines(nodes []*node) []model.Inline {
	return joinText(rd.inlinesOf(nodes))
}

// joinText joins neighbouring text.
func joinText(ins []model.Inline) []model.Inline {
	var out []model.Inline
	for _, in := range ins {
		if n := len(out); n > 0 && in.Kind == model.Text && out[n-1].Kind == model.Text && len(in.Attr.KV) == 0 &&
			len(out[n-1].Attr.KV) == 0 {
			out[n-1].Text += in.Text
			continue
		}
		out = append(out, in)
	}
	return out
}

//nolint:gocyclo,funlen // one case a command
func (rd *reader) inlinesOf(nodes []*node) []model.Inline {
	var out []model.Inline
	for _, n := range nodes {
		if n.cmd == "" {
			out = append(out, textInlines(n.text)...)
			continue
		}
		if strings.HasPrefix(n.cmd, "charstyle:") || n.cmd == "charstyle" && n.has("name") {
			sp := model.Inline{Kind: model.Span, Children: rd.inlines(n.kids)}
			sp.Attr.Classes = []string{strings.TrimPrefix(n.cmd, "charstyle:")}
			if n.cmd == "charstyle" {
				sp.Attr.Classes = []string{n.opt("name")}
			}
			for _, o := range n.opts {
				if o.k == "name" && n.cmd == "charstyle" {
					continue
				}
				if o.k == "id" {
					sp.Attr.ID = o.v
					continue
				}
				sp.Attr.Set(o.k, o.v)
			}
			out = append(out, sp)
			continue
		}
		kids := func() []model.Inline { return rd.inlines(n.kids) }
		switch n.cmd {
		case "inquire:script": // the font InQuire chose for the script
			out = append(out, kids()...)
		case "em":
			out = append(out, model.Inline{Kind: model.Emph, Children: kids()})
		case "strong":
			out = append(out, model.Inline{Kind: model.Strong, Children: kids()})
		case "code":
			out = append(out, model.Inline{Kind: model.CodeSpan, Text: model.PlainText(kids())})
		case "font":
			out = append(out, rd.font(n)...)
		case "color":
			sp := model.Inline{Kind: model.Span, Children: kids()}
			sp.Attr.Set("color", n.opt("color"))
			out = append(out, sp)
		case "underline":
			sp := model.Inline{Kind: model.Span, Children: kids()}
			sp.Attr.Set("underline", "true")
			out = append(out, sp)
		case "strikethrough":
			out = append(out, model.Inline{Kind: model.Strike, Children: kids()})
		case "raise", "lower":
			k := model.Sup
			if n.cmd == "lower" {
				k = model.Sub
			}
			ch := n.kids
			if len(ch) == 1 && ch[0].cmd == "font" && len(ch[0].opts) == 1 && ch[0].has("size") {
				ch = ch[0].kids
			}
			out = append(out, model.Inline{Kind: k, Children: rd.inlines(ch)})
		case "href":
			ch := kids()
			if len(ch) == 0 {
				ch = []model.Inline{model.T(n.opt("src"))}
			}
			out = append(out, model.Inline{Kind: model.Link, URL: n.opt("src"), Title: n.opt("title"), Children: ch})
		case "url":
			u := model.PlainText(kids())
			out = append(out, model.Inline{Kind: model.Link, URL: u, Children: []model.Inline{model.T(u)}})
		case "pdf:link":
			out = append(out, model.Inline{Kind: model.Link, URL: "#" + n.opt("dest"), Title: n.opt("title"), Children: kids()})
		case "pdf:destination":
			if n.opt("auto") != "true" { // else the id the heading's text gives it
				out = append(out, model.Inline{Kind: model.Span, Attr: model.Attr{ID: n.opt("name")}})
			}
		case "inquire:insert", "inquire:delete", "inquire:mark", "inquire:comment":
			k := map[string]model.InlineKind{"inquire:insert": model.Insert, "inquire:delete": model.Delete,
				"inquire:mark": model.Mark, "inquire:comment": model.Comment}[n.cmd]
			in := model.Inline{Kind: k}
			if k == model.Comment {
				in.Text = model.PlainText(kids())
			} else {
				in.Children = kids()
			}
			for _, o := range n.opts {
				if o.k == "subst" {
					in.Subst = o.v == "true"
					continue
				}
				in.Attr.Set(o.k, o.v)
			}
			out = append(out, in)
		case "raw":
			if n.opt("type") == "inquire" && n.opt("format") != "" {
				out = append(out, model.Inline{Kind: model.RawInline, URL: n.opt("format"), Text: strings.Trim(n.text, "\n")})
			} else {
				out = append(out, rd.rawInline(n))
			}
		case "pdf:bookmark":
		case "footnote":
			label := n.opt("inquire-label")
			if label == "" {
				label = strconv.Itoa(len(rd.notes) + 1)
			}
			if !slices.ContainsFunc(rd.notes, func(b *model.Block) bool { return b.Label == label }) {
				rd.notes = append(rd.notes, &model.Block{Kind: model.Footnote, Label: label, Children: rd.blocks(n.kids, "")})
			}
			out = append(out, model.Inline{Kind: model.NoteRef, Text: label})
		case "img", "svg":
			img := model.Inline{Kind: model.Image, URL: n.opt("src"), Text: n.opt("alt")}
			if w := n.opt("width"); w != "" && n.opt("inquire-natural") != "true" {
				img.Attr.Set("width", strings.TrimSuffix(w, "lw"))
			}
			out = append(out, img)
		case "inquire:linked-picture":
			img := model.Inline{Kind: model.Image}
			for _, o := range n.opts {
				switch o.k {
				case "src":
					img.URL = o.v
				case "alt":
					img.Text = o.v
				default:
					img.Attr.Set(o.k, o.v)
				}
			}
			out = append(out, img)
		case "inquire:field":
			out = append(out, model.Inline{Kind: model.Field, Text: n.opt("name")})
		case "show-counter":
			if n.opt("id") == "folio" {
				out = append(out, model.Inline{Kind: model.Field, Text: "page"})
			} else {
				out = append(out, rd.rawInline(n))
			}
		case "inquire:span":
			sp := model.Inline{Kind: model.Span, Children: kids()}
			for _, o := range n.opts {
				switch o.k {
				case "class":
					sp.Attr.Classes = strings.Fields(o.v)
				case "id":
					sp.Attr.ID = o.v
				default:
					sp.Attr.Set(o.k, o.v)
				}
			}
			out = append(out, sp)
		case "cr", "break", "newline":
			out = append(out, model.Inline{Kind: model.HardBreak})
		case "nbsp":
			out = append(out, model.T(" "))
		default:
			out = append(out, rd.rawInline(n))
		}
	}
	return out
}

func (rd *reader) rawInline(n *node) model.Inline {
	rd.raw++
	return model.Inline{Kind: model.RawInline, URL: "sile", Text: rd.source(n)}
}

// font is \font[…]{…}: bold and italic, a language, the rest a span's
// own formatting.
func (rd *reader) font(n *node) []model.Inline {
	ins := rd.inlines(n.kids)
	sp := model.Inline{Kind: model.Span}
	for _, o := range n.opts {
		switch o.k {
		case "weight":
			if w, err := strconv.Atoi(o.v); err == nil && w >= 600 || o.v == "bold" {
				ins = []model.Inline{{Kind: model.Strong, Children: ins}}
			}
		case "style":
			if o.v == "italic" {
				ins = []model.Inline{{Kind: model.Emph, Children: ins}}
			}
		case "language":
			sp.Attr.Set("lang", o.v)
		case "family":
			sp.Attr.Set("font", o.v)
		case "size":
			sp.Attr.Set("size", o.v)
		}
	}
	if len(sp.Attr.KV) == 0 {
		return ins
	}
	sp.Children = ins
	return []model.Inline{sp}
}

// textInlines is text with its line breaks soft breaks.
func textInlines(s string) []model.Inline {
	var out []model.Inline
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		if i > 0 {
			out = append(out, model.Inline{Kind: model.SoftBreak})
			l = strings.TrimLeft(l, " \t")
		}
		if i < len(lines)-1 {
			l = strings.TrimRight(l, " \t\r")
		}
		if l != "" {
			out = append(out, model.T(l))
		}
	}
	return out
}

// takeID is the id an empty span at a paragraph's start gives it
// (\pdf:destination), and the paragraph's inlines without it.
func takeID(ins []model.Inline) (string, []model.Inline) {
	id := ""
	out := ins[:0:0]
	for _, in := range ins {
		if in.Kind == model.Span && len(in.Children) == 0 && in.Attr.ID != "" && len(in.Attr.KV) == 0 &&
			len(in.Attr.Classes) == 0 && id == "" {
			id = in.Attr.ID
			continue
		}
		out = append(out, in)
	}
	return id, out
}
