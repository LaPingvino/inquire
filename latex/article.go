package latex

import (
	"fmt"
	"io"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/model"
)

// Options are how a document is written as LaTeX.
type Options struct {
	// Class is the document class: "article" (the default) or "report"
	// (a level-1 heading is a chapter); any other class is written as
	// given, with article's sectioning.
	Class string
	// ShowChanges shows tracked changes and comments instead of
	// accepting them.
	ShowChanges bool
}

// Write writes a document as LaTeX source for pdflatex: a stock
// preamble with the packages the text needs, the title from the
// metadata, headings as sections with their ids as labels, a paragraph
// that is only a picture as a figure (its text the caption), footnotes
// where they are cited, [@key] citations as \cite. The pictures it names
// are the bundle's assets/… paths.
func Write(b *bundle.Bundle, out io.Writer, opt Options) error {
	w := New(b)
	w.ShowChanges = opt.ShowChanges
	class := opt.Class
	if class == "" {
		class = "article"
	}
	w.Block = func(w *Writer, bl *model.Block) (string, bool) { return articleBlock(w, bl, class) }
	body := w.Blocks(b.Doc.Blocks)
	var sb strings.Builder
	sb.WriteString(Preamble(class, w.Uses))
	m := b.Meta
	if m.Title != "" {
		sb.WriteString("\n\\title{" + Escape(m.Title) + "}\n")
		sb.WriteString("\\author{" + Escape(m.Author) + "}\n")
		sb.WriteString("\\date{" + Escape(m.Date) + "}\n")
	}
	sb.WriteString("\n\\begin{document}\n\n")
	if m.Title != "" {
		sb.WriteString("\\maketitle\n\n")
	}
	sb.WriteString(body)
	sb.WriteString("\\end{document}\n")
	_, err := io.WriteString(out, sb.String())
	return err
}

// Preamble is a stock preamble for pdflatex with the packages used.
func Preamble(class string, uses map[string]bool) string {
	var p strings.Builder
	p.WriteString("\\documentclass{" + class + "}\n\\usepackage[utf8]{inputenc}\n\\usepackage[T1]{fontenc}\n")
	if uses["graphicx"] {
		p.WriteString("\\usepackage{graphicx}\n")
	}
	if uses["ulem"] {
		p.WriteString("\\usepackage[normalem]{ulem}\n")
	}
	if uses["listings"] {
		p.WriteString("\\usepackage{listings}\n")
	}
	if uses["hyperref"] && class != "beamer" { // Beamer loads it itself
		p.WriteString("\\usepackage{hyperref}\n")
	}
	return p.String()
}

// sections are the sectioning commands by heading level.
var sections = map[string][]string{
	"article": {"section", "subsection", "subsubsection", "paragraph", "subparagraph", "subparagraph"},
	"report":  {"chapter", "section", "subsection", "subsubsection", "paragraph", "subparagraph"},
}

func articleBlock(w *Writer, bl *model.Block, class string) (string, bool) {
	switch bl.Kind {
	case model.Heading:
		cmds := sections[class]
		if cmds == nil {
			cmds = sections["article"]
		}
		cmd := cmds[min(max(bl.Level, 1), 6)-1]
		if bl.Attr.HasClass("unnumbered") {
			cmd += "*"
		}
		s := `\` + cmd + "{" + strings.ReplaceAll(w.Inlines(bl.Inlines), "\n", " ") + "}"
		if id := bl.ID(); id != "" {
			s += `\label{` + Label(id) + "}"
		}
		return s + "\n\n", true
	case model.Para:
		if pic, ok := onlyPicture(bl); ok {
			return figure(w, pic, bl.ID()), true
		}
	case model.Div:
		if model.IsTOC(bl) { // LaTeX's own, made from the sections (its title the contents' name)
			t := model.TOCOf(bl)
			s := w.Blocks(bl.Children) + "\\begingroup\n"
			if t.Title != "" {
				s += "\\renewcommand{\\contentsname}{" + Escape(t.Title) + "}\n"
			}
			depth := t.To // (article: a section is depth 1, report: a chapter 0)
			if class == "report" {
				depth--
			}
			return s + fmt.Sprintf("\\setcounter{tocdepth}{%d}\n\\tableofcontents\n\\endgroup\n\n", depth), true
		}
		if bl.Attr.Style() == "center" {
			return "\\begin{center}\n" + w.Blocks(bl.Children) + "\\end{center}\n\n", true
		}
		if bl.Attr.Style() == "notes" {
			return "", true
		}
	}
	return "", false
}

// onlyPicture is a paragraph's picture when it holds nothing else.
func onlyPicture(bl *model.Block) (model.Inline, bool) {
	var pic model.Inline
	n := 0
	for _, in := range bl.Inlines {
		switch {
		case in.Kind == model.Image:
			pic = in
			n++
		case in.Kind == model.Text && strings.TrimSpace(in.Text) == "", in.Kind == model.SoftBreak:
		default:
			return pic, false
		}
	}
	return pic, n == 1
}

func figure(w *Writer, pic model.Inline, id string) string {
	w.Uses["graphicx"] = true
	var sb strings.Builder
	sb.WriteString("\\begin{figure}[htbp]\n\\centering\n" + w.Image(pic) + "\n")
	if pic.Text != "" {
		sb.WriteString("\\caption{" + Escape(pic.Text) + "}\n")
	}
	if id == "" {
		id = pic.Attr.ID
	}
	if id != "" {
		sb.WriteString(`\label{` + Label(id) + "}\n")
	}
	sb.WriteString("\\end{figure}\n\n")
	return sb.String()
}
