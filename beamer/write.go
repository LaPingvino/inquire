package beamer

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/internal/assets"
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
	b        *bundle.Bundle
	sb       strings.Builder
	notes    map[string]*model.Block
	usesSout bool
	usesLst  bool
}

// Write is a bundle as Beamer source: the imported preamble when there
// is one, else a stock one; a frame a slide (DESIGN.md §9.3).
func Write(b *bundle.Bundle) string {
	w := &writer{b: b, notes: map[string]*model.Block{}}
	for _, bl := range b.Doc.Blocks {
		if bl.Kind == model.Footnote {
			w.notes[bl.Label] = bl
		}
	}
	ss := slides.Split(b)
	level := slides.Level(b)
	for n, s := range ss {
		w.slide(s, n, level)
	}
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

func (w *writer) preamble(ss []slides.Slide) string {
	var p strings.Builder
	p.WriteString("\\documentclass{beamer}\n\\usepackage[utf8]{inputenc}\n\\usepackage[T1]{fontenc}\n\\usepackage{graphicx}\n")
	if w.usesSout {
		p.WriteString("\\usepackage[normalem]{ulem}\n")
	}
	if w.usesLst {
		p.WriteString("\\usepackage{listings}\n")
	}
	m := w.b.Meta
	title, subtitle, author := m.Title, "", m.Author
	if len(ss) > 0 && ss[0].Master == slides.TitleMaster {
		if title == "" {
			title = ss[0].TitleText()
		}
		for _, bl := range ss[0].Body {
			if bl.Kind == model.Para && bl.Attr.HasClass("Subtitle") && subtitle == "" {
				subtitle = model.PlainText(bl.Inlines)
			} else if bl.Kind == model.Para && author == "" {
				author = model.PlainText(bl.Inlines)
			}
		}
	}
	p.WriteString("\n\\title{" + escape(title) + "}\n")
	if subtitle != "" {
		p.WriteString("\\subtitle{" + escape(subtitle) + "}\n")
	}
	p.WriteString("\\author{" + escape(author) + "}\n")
	p.WriteString("\\date{" + escape(m.Date) + "}\n\n")
	return p.String()
}

// slide writes one slide: raw LaTeX before it, a \section for a section
// slide, the title page, or a frame.
func (w *writer) slide(s slides.Slide, n, level int) {
	w.raws(s.Before)
	defer w.raws(s.After)
	switch {
	case n == 0 && s.Master == slides.TitleMaster && s.Heading != nil:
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
		w.sb.WriteString("\\" + cmd + "{" + w.inlines(s.Title) + "}\n\n")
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

// titleFrame is the title page; body blocks that are not the subtitle
// or the author line follow it.
func (w *writer) titleFrame(s slides.Slide) {
	w.sb.WriteString("\\begin{frame}\n\\titlepage\n")
	m := w.b.Meta
	byline := strings.Join(nonEmpty(m.Author, m.Date), " · ")
	first := true
	var rest []*model.Block
	for _, bl := range s.Body {
		switch {
		case bl.Kind == model.Para && bl.Attr.HasClass("Subtitle"):
		case bl.Kind == model.Para && first && (m.Author == "" || model.PlainText(bl.Inlines) == byline):
			first = false
		default:
			rest = append(rest, bl)
		}
	}
	w.blocks(rest, false)
	w.notesOf(s)
	w.sb.WriteString("\\end{frame}\n\n")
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
		w.sb.WriteString("{" + w.inlines(s.Title) + "}")
	}
	w.sb.WriteString("\n")
	w.blocks(s.Body, false)
	w.notesOf(s)
	w.sb.WriteString("\\end{frame}\n\n")
}

func (w *writer) notesOf(s slides.Slide) {
	if len(s.Notes) == 0 {
		return
	}
	w.sb.WriteString("\\note{")
	inner := &writer{b: w.b, notes: w.notes}
	inner.blocks(s.Notes, false)
	w.usesSout, w.usesLst = w.usesSout || inner.usesSout, w.usesLst || inner.usesLst
	w.sb.WriteString(strings.TrimRight(inner.sb.String(), "\n"))
	w.sb.WriteString("}\n")
}

// blocks writes blocks, a blank line between them; inc is set in an
// incremental div.
func (w *writer) blocks(bs []*model.Block, inc bool) {
	for _, bl := range bs {
		w.block(bl, inc)
	}
}

//nolint:gocyclo,funlen // one case a kind of block
func (w *writer) block(bl *model.Block, inc bool) {
	sb := &w.sb
	switch bl.Kind {
	case model.Para:
		sb.WriteString(w.inlines(bl.Inlines) + "\n\n")
	case model.Heading:
		sb.WriteString("\\textbf{" + w.inlines(bl.Inlines) + "}\n\n")
	case model.Pause:
		sb.WriteString("\\pause\n\n")
	case model.List:
		w.list(bl, inc)
	case model.Quote:
		sb.WriteString("\\begin{quote}\n")
		w.blocks(bl.Children, inc)
		sb.WriteString("\\end{quote}\n\n")
	case model.Code:
		switch {
		case bl.Lang == "=latex":
			sb.WriteString(strings.TrimRight(bl.Text, "\n") + "\n\n")
		case strings.HasPrefix(bl.Lang, "="):
		case bl.Lang != "":
			w.usesLst = true
			sb.WriteString("\\begin{lstlisting}[language=" + bl.Lang + "]\n" + bl.Text + "\\end{lstlisting}\n\n")
		default:
			sb.WriteString("\\begin{verbatim}\n" + bl.Text + "\\end{verbatim}\n\n")
		}
	case model.Raw:
		if bl.Lang == "latex" {
			sb.WriteString(bl.Text + "\n\n")
		}
	case model.Table:
		w.table(bl)
	case model.Div:
		w.div(bl, inc)
	case model.Footnote, model.Break:
	}
}

func (w *writer) list(bl *model.Block, inc bool) {
	env := "itemize"
	if bl.Ordered {
		env = "enumerate"
	}
	w.sb.WriteString("\\begin{" + env + "}")
	if slides.Incremental(bl, inc) {
		w.sb.WriteString("[<+->]")
	}
	w.sb.WriteString("\n")
	if bl.Ordered && bl.Start > 1 {
		w.sb.WriteString("\\setcounter{enumi}{" + strconv.Itoa(bl.Start-1) + "}\n")
	}
	for _, it := range bl.Children {
		inner := &writer{b: w.b, notes: w.notes}
		inner.blocks(it.Children, false)
		w.usesSout, w.usesLst = w.usesSout || inner.usesSout, w.usesLst || inner.usesLst
		w.sb.WriteString("\\item " + strings.TrimRight(inner.sb.String(), "\n") + "\n")
	}
	w.sb.WriteString("\\end{" + env + "}\n\n")
}

func (w *writer) div(bl *model.Block, inc bool) {
	sb := &w.sb
	switch name := bl.Attr.Style(); name {
	case "notes":
	case "columns":
		sb.WriteString("\\begin{columns}\n")
		for _, c := range bl.Children {
			width := c.Attr.Get("width")
			if width == "" {
				width = fmt.Sprintf("%.2f\\textwidth", 0.96/float64(max(len(bl.Children), 1)))
			}
			sb.WriteString("\\begin{column}{" + latexWidth(width) + "}\n")
			if c.Kind == model.Div {
				w.blocks(c.Children, inc)
			} else {
				w.block(c, inc)
			}
			sb.WriteString("\\end{column}\n")
		}
		sb.WriteString("\\end{columns}\n\n")
	case "block", "alertblock", "exampleblock":
		sb.WriteString("\\begin{" + name + "}{" + escape(bl.Attr.Get("title")) + "}\n")
		w.blocks(bl.Children, inc)
		sb.WriteString("\\end{" + name + "}\n\n")
	case "center":
		sb.WriteString("\\begin{center}\n")
		w.blocks(bl.Children, inc)
		sb.WriteString("\\end{center}\n\n")
	default:
		in := inc
		if bl.Attr.HasClass("incremental") {
			in = true
		} else if bl.Attr.HasClass("nonincremental") {
			in = false
		}
		w.blocks(bl.Children, in)
	}
}

func (w *writer) table(bl *model.Block) {
	cols := 0
	for _, r := range bl.Rows {
		cols = max(cols, len(r))
	}
	var spec strings.Builder
	for c := 0; c < cols; c++ {
		a := ""
		if c < len(bl.Align) {
			a = bl.Align[c]
		}
		spec.WriteString(map[string]string{"": "l", "left": "l", "center": "c", "right": "r"}[a])
	}
	w.sb.WriteString("\\begin{tabular}{" + spec.String() + "}\n")
	for n, r := range bl.Rows {
		var cells []string
		for _, c := range r {
			cells = append(cells, w.inlines(c))
		}
		for len(cells) < cols {
			cells = append(cells, "")
		}
		w.sb.WriteString(strings.Join(cells, " & ") + " \\\\\n")
		if n == 0 && bl.Header {
			w.sb.WriteString("\\hline\n")
		}
	}
	w.sb.WriteString("\\end{tabular}\n\n")
}

// latexWidth is a width attribute in LaTeX: 50% is 0.5\textwidth.
func latexWidth(v string) string {
	if p, ok := strings.CutSuffix(strings.TrimSpace(v), "%"); ok {
		if f, err := strconv.ParseFloat(p, 64); err == nil {
			return strconv.FormatFloat(f/100, 'f', -1, 64) + "\\textwidth"
		}
	}
	return v
}

var escaper = strings.NewReplacer(append([]string{`\`, `\textbackslash{}`, `{`, `\{`, `}`, `\}`, `$`, `\$`, `&`, `\&`, `#`, `\#`,
	`%`, `\%`, `_`, `\_`, `~`, `\textasciitilde{}`, `^`, `\textasciicircum{}`, "\u00a0", "~", "…", `\ldots{}`}, mathChars()...)...)

// mathSymbols are characters a stock pdflatex (utf8 inputenc) does not
// know in text, and their math commands; the reader maps them back.
var mathSymbols = map[string]string{"→": `\rightarrow`, "←": `\leftarrow`, "↔": `\leftrightarrow`, "⇒": `\Rightarrow`,
	"≤": `\leq`, "≥": `\geq`, "≠": `\neq`, "≈": `\approx`, "∞": `\infty`}

func mathChars() []string {
	var out []string
	for c, cmd := range mathSymbols {
		out = append(out, c, `\ensuremath{`+cmd+`}`)
	}
	return out
}

func escape(s string) string { return escaper.Replace(s) }

var urlEscaper = strings.NewReplacer(`%`, `\%`, `#`, `\#`, `&`, `\&`, `_`, `\_`, `~`, `\~`)

// inlines is inlines as LaTeX.
//
//nolint:gocyclo,funlen // one case a kind of inline
func (w *writer) inlines(ins []model.Inline) string {
	var sb strings.Builder
	for _, in := range ins {
		switch in.Kind {
		case model.Text:
			sb.WriteString(escape(in.Text))
		case model.SoftBreak:
			sb.WriteString("\n")
		case model.HardBreak:
			sb.WriteString("\\\\\n")
		case model.Emph:
			sb.WriteString("\\emph{" + w.inlines(in.Children) + "}")
		case model.Strong:
			sb.WriteString("\\textbf{" + w.inlines(in.Children) + "}")
		case model.CodeSpan:
			sb.WriteString("\\texttt{" + escape(in.Text) + "}")
		case model.Sub:
			sb.WriteString("\\textsubscript{" + w.inlines(in.Children) + "}")
		case model.Sup:
			sb.WriteString("\\textsuperscript{" + w.inlines(in.Children) + "}")
		case model.Strike:
			w.usesSout = true
			sb.WriteString("\\sout{" + w.inlines(in.Children) + "}")
		case model.Link:
			text := w.inlines(in.Children)
			if model.PlainText(in.Children) == in.URL {
				sb.WriteString("\\url{" + urlEscaper.Replace(in.URL) + "}")
			} else {
				sb.WriteString("\\href{" + urlEscaper.Replace(in.URL) + "}{" + text + "}")
			}
		case model.Image:
			sb.WriteString(image(in))
		case model.Span:
			if in.Attr.HasClass("alert") {
				sb.WriteString("\\alert{" + w.inlines(in.Children) + "}")
			} else {
				sb.WriteString(w.inlines(in.Children))
			}
		case model.NoteRef:
			if def := w.notes[in.Text]; def != nil {
				inner := &writer{b: w.b, notes: w.notes}
				inner.blocks(def.Children, false)
				sb.WriteString("\\footnote{" + strings.TrimRight(inner.sb.String(), "\n") + "}")
			}
		case model.Field:
			if v, ok := w.b.Field(in.Text); ok {
				sb.WriteString(escape(v))
			} else {
				sb.WriteString(escape("{{" + in.Text + "}}"))
			}
		case model.Insert, model.Mark:
			sb.WriteString(w.inlines(in.Children))
		case model.RawInline:
			if in.URL == "latex" {
				sb.WriteString(in.Text)
			}
		case model.Delete, model.Comment:
		}
	}
	return sb.String()
}

func image(in model.Inline) string {
	var opts []string
	if wd := in.Attr.Get("width"); wd != "" {
		opts = append(opts, "width="+latexWidth(wd))
	}
	if o := in.Attr.Get("options"); o != "" {
		opts = append(opts, o)
	}
	if len(opts) == 0 {
		opts = []string{"width=\\textwidth", "height=0.75\\textheight", "keepaspectratio"}
	}
	return "\\includegraphics[" + strings.Join(opts, ",") + "]{" + in.URL + "}"
}
