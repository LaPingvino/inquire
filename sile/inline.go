package sile

import (
	"strings"

	"github.com/LaPingvino/inquire/internal/scripts"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/style"
)

// inlines are inlines as SIL.
//
//nolint:gocyclo // one case a kind of inline
func (w *writer) inlines(ins []model.Inline) string {
	var s strings.Builder
	for _, in := range ins {
		switch in.Kind {
		case model.Text:
			s.WriteString(w.scriptText(in.Text))
		case model.SoftBreak:
			s.WriteString("\n")
		case model.HardBreak:
			s.WriteString("\\cr\n")
		case model.Emph:
			s.WriteString(`\em{` + w.inlines(in.Children) + "}")
		case model.Strong:
			s.WriteString(`\strong{` + w.inlines(in.Children) + "}")
		case model.CodeSpan:
			s.WriteString(`\code{` + Escape(in.Text) + "}")
		case model.Sup:
			s.WriteString(`\raise[height=0.35em]{\font[size=0.7em]{` + w.inlines(in.Children) + "}}")
		case model.Sub:
			s.WriteString(`\lower[height=0.2em]{\font[size=0.7em]{` + w.inlines(in.Children) + "}}")
		case model.Strike:
			s.WriteString(`\strikethrough{` + w.inlines(in.Children) + "}")
		case model.Link:
			text := w.inlines(in.Children)
			if id, ok := strings.CutPrefix(in.URL, "#"); ok {
				s.WriteString(`\pdf:link` + params(nonEmpty("dest", id, "title", in.Title)...) + "{" + text + "}")
			} else {
				s.WriteString(`\href` + params(nonEmpty("src", in.URL, "title", in.Title)...) + "{" + text + "}")
			}
		case model.Image:
			s.WriteString(w.picture(in))
		case model.Span:
			s.WriteString(w.span(in))
		case model.NoteRef:
			if def := w.notes[in.Text]; def != nil {
				s.WriteString(`\footnote` + params("inquire-label", in.Text) + "{" +
					strings.TrimRight(w.blocks(def.Children, ctx{}), "\n") + "}")
			}
		case model.Field:
			v, _ := w.b.Field(in.Text)
			if in.Text == "page" || in.Text == "pages" {
				v = ""
			}
			s.WriteString(`\inquire:field` + params("name", in.Text) + "{" + Escape(v) + "}")
		case model.RawInline:
			if in.URL == "sile" {
				s.WriteString(in.Text)
			} else {
				s.WriteString(w.carried([]string{"format", in.URL, "inline", "true"}, in.Text))
			}
		default:
			s.WriteString(w.change(in))
		}
	}
	return s.String()
}

// span is a span in its character style (\charstyle:Name), else with
// its classes and own formatting kept (\inquire:span).
func (w *writer) span(in model.Inline) string {
	text := w.inlines(in.Children)
	kv := direct(in.Attr, true)
	if lang := in.Attr.Get("lang"); lang != "" {
		kv = append(kv, "lang", lang)
	}
	st := in.Attr.Style()
	if st != "" && w.sheet.Has(style.Character, st) && len(in.Attr.Classes) == 1 {
		if in.Attr.ID != "" {
			kv = append([]string{"id", in.Attr.ID}, kv...)
		}
		return styleCmd("charstyle", st, kv...) + "{" + text + "}"
	}
	if len(in.Attr.Classes) > 0 {
		kv = append([]string{"class", strings.Join(in.Attr.Classes, " ")}, kv...)
	}
	if in.Attr.ID != "" {
		kv = append([]string{"id", in.Attr.ID}, kv...)
	}
	if len(kv) == 0 {
		return text
	}
	return `\inquire:span` + params(kv...) + "{" + text + "}"
}

// change is a tracked change or comment, kept with its author and date:
// accepted, or shown (\inquire:insert, \inquire:delete, \inquire:mark,
// \inquire:comment).
func (w *writer) change(in model.Inline) string {
	cmd := map[model.InlineKind]string{model.Insert: "insert", model.Delete: "delete", model.Mark: "mark",
		model.Comment: "comment"}[in.Kind]
	if cmd == "" {
		return ""
	}
	var kv []string
	if in.Subst {
		kv = append(kv, "subst", "true")
	}
	for _, k := range in.Attr.KV {
		kv = append(kv, k.Key, k.Value)
	}
	text := w.inlines(in.Children)
	if in.Kind == model.Comment {
		text = Escape(in.Text)
	}
	return `\inquire:` + cmd + params(kv...) + "{" + text + "}"
}

// scriptText is text with the stretches in scripts the usual fonts lack
// set in their script's font (\inquire:script): SILE's own font fallback
// fails on some mixes of fonts.
func (w *writer) scriptText(text string) string {
	var s strings.Builder
	for _, seg := range splitASCII(scripts.Segments(text)) {
		if seg.Family == "" {
			s.WriteString(Escape(seg.Text))
			continue
		}
		if strings.Contains(seg.Family, "CJK") {
			w.cjk = true
		}
		s.WriteString(`\inquire:script` + params("family", seg.Family) + "{" + Escape(seg.Text) + "}")
	}
	return s.String()
}

// splitASCII gives digits and punctuation of ASCII in a script's stretch
// to the usual fonts: a script's own font may lack them (Hebrew's digits).
func splitASCII(segs []scripts.Segment) []scripts.Segment {
	var out []scripts.Segment
	for _, seg := range segs {
		if seg.Family == "" {
			out = append(out, seg)
			continue
		}
		start, ascii := 0, false
		for i, r := range seg.Text {
			a := r < 0x80 && r != ' '
			if i > 0 && a != ascii {
				out = append(out, piece(seg.Text[start:i], seg.Family, ascii))
				start = i
			}
			ascii = a
		}
		out = append(out, piece(seg.Text[start:], seg.Family, ascii))
	}
	return out
}

func piece(text, family string, ascii bool) scripts.Segment {
	if ascii {
		family = ""
	}
	return scripts.Segment{Text: text, Family: family}
}
