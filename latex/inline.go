package latex

import (
	"strings"

	"github.com/LaPingvino/inquire/model"
)

// Inlines are inlines as LaTeX.
//
//nolint:gocyclo // one case a kind of inline
func (w *Writer) Inlines(ins []model.Inline) string {
	var sb strings.Builder
	for _, in := range ins {
		switch in.Kind {
		case model.Text:
			sb.WriteString(w.text(in.Text))
		case model.SoftBreak:
			sb.WriteString("\n")
		case model.HardBreak:
			sb.WriteString("\\\\\n")
		case model.Emph:
			sb.WriteString(`\emph{` + w.Inlines(in.Children) + "}")
		case model.Strong:
			sb.WriteString(`\textbf{` + w.Inlines(in.Children) + "}")
		case model.CodeSpan:
			sb.WriteString(`\texttt{` + Escape(in.Text) + "}")
		case model.Sub:
			sb.WriteString(`\textsubscript{` + w.Inlines(in.Children) + "}")
		case model.Sup:
			sb.WriteString(`\textsuperscript{` + w.Inlines(in.Children) + "}")
		case model.Strike:
			w.Uses["ulem"] = true
			sb.WriteString(`\sout{` + w.Inlines(in.Children) + "}")
		case model.Link:
			sb.WriteString(w.link(in))
		case model.Image:
			w.Uses["graphicx"] = true
			sb.WriteString(w.Image(in))
		case model.Span:
			if w.Span != nil {
				if s, ok := w.Span(w, in); ok {
					sb.WriteString(s)
					continue
				}
			}
			sb.WriteString(w.Inlines(in.Children))
		case model.NoteRef:
			if def := w.Notes[in.Text]; def != nil {
				sb.WriteString(`\footnote{` + strings.TrimRight(w.Blocks(def.Children), "\n") + "}")
			}
		case model.Field:
			if v, ok := w.Bundle.Field(in.Text); ok {
				sb.WriteString(Escape(v))
			} else {
				sb.WriteString(Escape("{{" + in.Text + "}}"))
			}
		case model.RawInline:
			if in.URL == "latex" || in.URL == "tex" {
				sb.WriteString(in.Text)
			}
		default:
			sb.WriteString(w.change(in))
		}
	}
	return sb.String()
}

// change is a tracked change or comment: accepted, or shown.
func (w *Writer) change(in model.Inline) string {
	switch in.Kind {
	case model.Insert:
		if w.ShowChanges {
			w.Uses["ulem"] = true
			return `\uline{` + w.Inlines(in.Children) + "}"
		}
		return w.Inlines(in.Children)
	case model.Mark:
		return w.Inlines(in.Children)
	case model.Delete:
		if w.ShowChanges {
			w.Uses["ulem"] = true
			return `\sout{` + w.Inlines(in.Children) + "}"
		}
	case model.Comment:
		if w.ShowChanges {
			return `\marginpar{\footnotesize ` + Escape(in.Text) + w.Inlines(in.Children) + "}"
		}
	}
	return ""
}

// link is \url, \href, or \hyperref to a place in the document.
func (w *Writer) link(in model.Inline) string {
	text := w.Inlines(in.Children)
	if id, ok := strings.CutPrefix(in.URL, "#"); ok && id != "" {
		w.Uses["hyperref"] = true
		return `\hyperref[` + Label(id) + "]{" + text + "}"
	}
	w.Uses["hyperref"] = true
	if model.PlainText(in.Children) == in.URL {
		return `\url{` + URL(in.URL) + "}"
	}
	return `\href{` + URL(in.URL) + "}{" + text + "}"
}

// Image is a picture as \includegraphics, its width from its width
// attribute, else the writer's ImageOptions.
func (w *Writer) Image(in model.Inline) string {
	var opts []string
	if wd := in.Attr.Get("width"); wd != "" {
		opts = append(opts, "width="+Width(wd))
	}
	if o := in.Attr.Get("options"); o != "" {
		opts = append(opts, o)
	}
	if len(opts) == 0 && w.ImageOptions != "" {
		opts = []string{w.ImageOptions}
	}
	o := ""
	if len(opts) > 0 {
		o = "[" + strings.Join(opts, ",") + "]"
	}
	return `\includegraphics` + o + "{" + in.URL + "}"
}

// Label is an id as a \label key: characters LaTeX reads specially
// left out.
func Label(id string) string {
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune(`\{}%#$&^~,`, r) {
			return -1
		}
		return r
	}, id)
}
