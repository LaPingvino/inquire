package beamer

import (
	"fmt"
	"os"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/internal/assets"
	"github.com/LaPingvino/inquire/latex"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/slides"
)

// WriteFile writes a bundle as a Beamer file, with its assets beside it.
func WriteFile(b *bundle.Bundle, path string) error {
	if err := os.WriteFile(path, []byte(Write(b)), 0o644); err != nil {
		return err
	}
	return assets.Write(b.Files, path)
}

type writer struct {
	b   *bundle.Bundle
	lw  *latex.Writer
	sb  strings.Builder
	inc bool // in an incremental div
}

// Write is a bundle as Beamer source: the imported preamble when there
// is one, else a stock one; a frame a slide (DESIGN.md §9.3). The blocks
// and inlines are latex's, with Beamer's pauses, incremental lists,
// columns, blocks and alerts.
func Write(b *bundle.Bundle) string {
	w := &writer{b: b, lw: latex.New(b)}
	w.lw.ImageOptions = `width=\textwidth,height=0.75\textheight,keepaspectratio`
	w.lw.Block = w.block
	w.lw.Span = func(lw *latex.Writer, in model.Inline) (string, bool) {
		if in.Attr.HasClass("alert") {
			return `\alert{` + lw.Inlines(in.Children) + "}", true
		}
		return "", false
	}
	ss := slides.Split(b)
	level := slides.Level(b)
	for n, s := range ss {
		w.slide(s, n, level)
	}
	w.uncitedNotes()
	body := w.sb.String()
	var out strings.Builder
	if pre, ok := b.Files[PreambleFile]; ok {
		out.Write(pre)
	} else {
		out.WriteString(w.preamble(ss))
	}
	out.WriteString("\\begin{document}\n\n")
	out.WriteString(body)
	out.WriteString("\\end{document}\n")
	return out.String()
}

// uncitedNotes writes the footnotes no text cites (endnotes kept as a
// list of their own) on frames of their own at the end: a footnote's
// text otherwise goes where it is cited.
func (w *writer) uncitedNotes() {
	cited := map[string]bool{}
	var walk func(ins []model.Inline)
	walk = func(ins []model.Inline) {
		for _, in := range ins {
			switch in.Kind {
			case model.NoteRef:
				cited[in.Text] = true
			case model.Delete: // written accepted: what it cites is not cited
			default:
				walk(in.Children)
			}
		}
	}
	model.Walk(w.b.Doc.Blocks, func(bl, _ *model.Block) bool {
		walk(bl.Inlines)
		for _, r := range bl.Rows {
			for _, c := range r {
				walk(c)
			}
		}
		return true
	})
	var bs []*model.Block
	for _, bl := range w.b.Doc.Blocks {
		if bl.Kind == model.Footnote && !cited[bl.Label] {
			bs = append(bs, bl.Children...)
		}
	}
	if len(bs) == 0 {
		return
	}
	w.sb.WriteString("\\begin{frame}[allowframebreaks]\n")
	w.sb.WriteString(w.blocks(bs, false))
	w.sb.WriteString("\\end{frame}\n\n")
}

func (w *writer) preamble(ss []slides.Slide) string {
	var p strings.Builder
	p.WriteString("\\documentclass{beamer}\n\\usepackage[utf8]{inputenc}\n\\usepackage[T1]{fontenc}\n\\usepackage{graphicx}\n")
	if w.lw.Uses["ulem"] {
		p.WriteString("\\usepackage[normalem]{ulem}\n")
	}
	if w.lw.Uses["listings"] {
		p.WriteString("\\usepackage{listings}\n")
	}
	m := w.b.Meta
	title, subtitle, author := m.Title, "", m.Author
	if len(ss) > 0 && w.isTitleSlide(ss[0]) {
		if title == "" {
			title = ss[0].TitleText()
		}
		for _, bl := range ss[0].Body {
			if bl.Kind == model.Para && bl.Attr.HasClass("Subtitle") && subtitle == "" {
				subtitle = model.PlainText(bl.Inlines)
			}
		}
	}
	p.WriteString("\n\\title{" + latex.Escape(title) + "}\n")
	if subtitle != "" {
		p.WriteString("\\subtitle{" + latex.Escape(subtitle) + "}\n")
	}
	p.WriteString("\\author{" + latex.Escape(author) + "}\n")
	p.WriteString("\\date{" + latex.Escape(m.Date) + "}\n\n")
	return p.String()
}

// slide writes one slide: raw LaTeX before it, a \section for a section
// slide, the title page, or a frame.
func (w *writer) slide(s slides.Slide, n, level int) {
	w.raws(s.Before)
	defer w.raws(s.After)
	switch {
	case n == 0 && w.isTitleSlide(s):
		w.titleFrame(s)
		return
	case s.Section && s.Heading != nil:
		cmd := map[int]string{1: "section", 2: "subsection"}[s.Heading.Level]
		if cmd == "" {
			cmd = "subsubsection"
		}
		if s.Heading.Attr.HasClass("unnumbered") {
			cmd += "*"
		}
		w.sb.WriteString("\\" + cmd + "{" + w.lw.Inlines(s.Title) + "}\n\n")
		if len(s.Body) == 0 && len(s.Notes) == 0 {
			return
		}
	}
	w.frame(s)
}

func (w *writer) raws(bs []*model.Block) {
	for _, bl := range bs {
		if t := rawLatex(bl); t != "" {
			w.sb.WriteString(strings.TrimRight(t, "\n") + "\n\n")
		}
	}
}

// rawLatex is a raw block's LaTeX ("" for another format).
func rawLatex(bl *model.Block) string {
	if bl.Kind == model.Code && bl.Lang == "=latex" || bl.Kind == model.Raw && bl.Lang == "latex" {
		return bl.Text
	}
	return ""
}

// isTitleSlide reports whether the first slide is written as the title
// page: a title slide whose heading is the deck's title (or the deck
// has none, or its own preamble). Else the first slide is a frame with
// its heading, and the deck's title is in \title only: a title page
// would show text the document has only in its metadata.
func (w *writer) isTitleSlide(s slides.Slide) bool {
	if s.Master != slides.TitleMaster || s.Heading == nil {
		return false
	}
	t := w.b.Meta.Title
	return t == "" || t == s.TitleText() || w.b.Files[PreambleFile] != nil
}

// titleFrame is the title page; body blocks that are not the subtitle
// or the byline (a paragraph that only repeats the metadata's author
// and date) follow it in an untitled frame of their own (a
// frame with more than \titlepage is no title page to a reader, and
// Beamer draws the title page over them).
func (w *writer) titleFrame(s slides.Slide) {
	m := w.b.Meta
	byline := strings.Join(nonEmpty(m.Author, m.Date), " · ")
	first := true
	var rest []*model.Block
	for _, bl := range s.Body {
		switch {
		case bl.Kind == model.Para && bl.Attr.HasClass("Subtitle"):
		case bl.Kind == model.Para && first && byline != "" && isByline(bl, m.Author, byline):
			first = false
		default:
			rest = append(rest, bl)
		}
	}
	w.sb.WriteString("\\begin{frame}\n\\titlepage\n")
	if len(rest) == 0 {
		w.notesOf(s)
	}
	w.sb.WriteString("\\end{frame}\n\n")
	if len(rest) > 0 {
		w.sb.WriteString("\\begin{frame}\n")
		w.sb.WriteString(w.blocks(rest, false))
		w.notesOf(s)
		w.sb.WriteString("\\end{frame}\n\n")
	}
}

// isByline reports whether a paragraph is only the title page's author
// line: the author, or author and date, as plain text.
func isByline(bl *model.Block, author, byline string) bool {
	for _, in := range bl.Inlines {
		if in.Kind != model.Text && in.Kind != model.SoftBreak {
			return false
		}
	}
	t := strings.Join(strings.Fields(model.PlainText(bl.Inlines)), " ")
	return t == byline || author != "" && t == author
}

func nonEmpty(ss ...string) []string {
	var out []string
	for _, s := range ss {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

func (w *writer) frame(s slides.Slide) {
	var opts []string
	a := model.Attr{}
	if s.Heading != nil {
		a = s.Heading.Attr
	}
	fragile := a.Get("fragile") == "true"
	model.Walk(s.Body, func(bl, _ *model.Block) bool {
		fragile = fragile || bl.Kind == model.Code && !strings.HasPrefix(bl.Lang, "=")
		return true
	})
	if fragile {
		opts = append(opts, "fragile")
	}
	if o := a.Get("frame-options"); o != "" {
		opts = append(opts, o)
	}
	w.sb.WriteString("\\begin{frame}")
	if len(opts) > 0 {
		w.sb.WriteString("[" + strings.Join(opts, ",") + "]")
	}
	if s.Heading != nil && !s.Section {
		w.sb.WriteString("{" + w.lw.Inlines(s.Title) + "}")
	}
	w.sb.WriteString("\n")
	w.sb.WriteString(w.blocks(s.Body, false))
	w.notesOf(s)
	w.sb.WriteString("\\end{frame}\n\n")
}

func (w *writer) notesOf(s slides.Slide) {
	if len(s.Notes) == 0 {
		return
	}
	w.sb.WriteString("\\note{" + strings.TrimRight(w.blocks(s.Notes, false), "\n") + "}\n")
}

// blocks are blocks as LaTeX; inc is set in an incremental div.
func (w *writer) blocks(bs []*model.Block, inc bool) string {
	saved := w.inc
	w.inc = inc
	defer func() { w.inc = saved }()
	return w.lw.Blocks(bs)
}

// block writes what Beamer writes its own way: pauses, incremental
// lists, its divs; a footnote's text goes where it is cited and a break
// is the slide break.
func (w *writer) block(lw *latex.Writer, bl *model.Block) (string, bool) {
	switch bl.Kind {
	case model.Pause:
		return "\\pause\n\n", true
	case model.List:
		opts := ""
		if slides.Incremental(bl, w.inc) {
			opts = "[<+->]"
		}
		saved := w.inc
		w.inc = false
		defer func() { w.inc = saved }()
		return lw.List(bl, opts), true
	case model.Div:
		return w.div(bl), true
	case model.Footnote, model.Break:
		return "", true
	}
	return "", false
}

func (w *writer) div(bl *model.Block) string {
	var sb strings.Builder
	switch name := bl.Attr.Style(); name {
	case "notes":
	case "columns":
		sb.WriteString("\\begin{columns}\n")
		for _, c := range bl.Children {
			width := c.Attr.Get("width")
			if width == "" {
				width = fmt.Sprintf("%.2f\\textwidth", 0.96/float64(max(len(bl.Children), 1)))
			}
			sb.WriteString("\\begin{column}{" + latex.Width(width) + "}\n")
			if c.Kind == model.Div {
				sb.WriteString(w.blocks(c.Children, w.inc))
			} else {
				sb.WriteString(w.blocks([]*model.Block{c}, w.inc))
			}
			sb.WriteString("\\end{column}\n")
		}
		sb.WriteString("\\end{columns}\n\n")
	case "block", "alertblock", "exampleblock":
		sb.WriteString("\\begin{" + name + "}{" + latex.Escape(bl.Attr.Get("title")) + "}\n")
		sb.WriteString(w.blocks(bl.Children, w.inc))
		sb.WriteString("\\end{" + name + "}\n\n")
	case "center":
		sb.WriteString("\\begin{center}\n")
		sb.WriteString(w.blocks(bl.Children, w.inc))
		sb.WriteString("\\end{center}\n\n")
	default:
		in := w.inc
		if bl.Attr.HasClass("incremental") {
			in = true
		} else if bl.Attr.HasClass("nonincremental") {
			in = false
		}
		sb.WriteString(w.blocks(bl.Children, in))
	}
	return sb.String()
}
