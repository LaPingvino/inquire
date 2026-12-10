// Package latex writes InQuire's content model as LaTeX: a document as
// an article or report (Write), and the blocks and inlines that the
// Beamer writer shares (Writer).
package latex

import (
	"slices"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/syntax"
)

// Writer writes blocks and inlines as LaTeX. Its hooks let a document
// class change what it writes for some blocks and spans; the packages
// the text needs are gathered in Uses.
type Writer struct {
	Bundle *bundle.Bundle
	// Notes are the footnotes by label, written where they are cited.
	Notes map[string]*model.Block
	// Uses are the packages the text needs: "ulem", "listings",
	// "hyperref", "graphicx".
	Uses map[string]bool
	// Block writes a block it knows and reports true; else the common
	// way is taken.
	Block func(w *Writer, bl *model.Block) (string, bool)
	// Span writes a span it knows ("", false: its text as is).
	Span func(w *Writer, in model.Inline) (string, bool)
	// ImageOptions are \includegraphics' options for a picture with no
	// width of its own.
	ImageOptions string
	// ShowChanges shows tracked changes (insertions underlined,
	// deletions struck through) and comments in the margin, instead of
	// accepting them.
	ShowChanges bool

	depth int // of lists, for enumerate's counter
}

// New is a writer of the bundle's blocks.
func New(b *bundle.Bundle) *Writer {
	w := &Writer{Bundle: b, Notes: map[string]*model.Block{}, Uses: map[string]bool{}, ImageOptions: `width=\linewidth`}
	if b != nil && b.Doc != nil {
		for _, bl := range b.Doc.Blocks {
			if bl.Kind == model.Footnote {
				w.Notes[bl.Label] = bl
			}
		}
	}
	return w
}

// Blocks are blocks as LaTeX, a blank line after each.
func (w *Writer) Blocks(bs []*model.Block) string {
	var sb strings.Builder
	for _, bl := range bs {
		sb.WriteString(w.WriteBlock(bl))
	}
	return sb.String()
}

// WriteBlock is one block as LaTeX, ending in a blank line ("" for what
// LaTeX does not show: footnotes, which go where they are cited, and
// raw blocks of other formats).
//
//nolint:gocyclo // one case a kind of block
func (w *Writer) WriteBlock(bl *model.Block) string {
	if w.Block != nil {
		if s, ok := w.Block(w, bl); ok {
			return s
		}
	}
	switch bl.Kind {
	case model.Para:
		return w.Inlines(bl.Inlines) + "\n\n"
	case model.Heading:
		return `\textbf{` + w.Inlines(bl.Inlines) + "}\n\n"
	case model.List:
		return w.List(bl, "")
	case model.Quote:
		return "\\begin{quote}\n" + w.Blocks(bl.Children) + "\\end{quote}\n\n"
	case model.Code:
		return w.code(bl)
	case model.Raw:
		if bl.Lang == "latex" {
			return bl.Text + "\n\n"
		}
	case model.Table:
		return w.Table(bl)
	case model.Div:
		return w.Blocks(bl.Children)
	case model.Break:
		return "\\begin{center}\n*\\quad*\\quad*\n\\end{center}\n\n"
	case model.Footnote, model.Pause, model.Item:
	}
	return ""
}

func (w *Writer) code(bl *model.Block) string {
	switch {
	case bl.Lang == "=latex":
		return strings.TrimRight(bl.Text, "\n") + "\n\n"
	case strings.HasPrefix(bl.Lang, "="):
		return ""
	case bl.Lang != "":
		w.Uses["listings"] = true
		return "\\begin{lstlisting}[language=" + bl.Lang + "]\n" + bl.Text + "\\end{lstlisting}\n\n"
	}
	return "\\begin{verbatim}\n" + bl.Text + "\\end{verbatim}\n\n"
}

// List is a list as itemize or enumerate; opts go after \begin (Beamer's
// [<+->]).
func (w *Writer) List(bl *model.Block, opts string) string {
	env := "itemize"
	if bl.Ordered {
		env = "enumerate"
	}
	var sb strings.Builder
	sb.WriteString("\\begin{" + env + "}" + opts + "\n")
	if bl.Ordered {
		if l := enumLabel(bl, enumCounter(w.depth)); l != "" {
			sb.WriteString("\\renewcommand{\\label" + enumCounter(w.depth) + "}{" + l + "}\n")
		}
	}
	if bl.Ordered && bl.Start > 1 {
		sb.WriteString("\\setcounter{" + enumCounter(w.depth) + "}{" + strconv.Itoa(bl.Start-1) + "}\n")
	}
	w.depth++
	for _, it := range bl.Children {
		sb.WriteString("\\item " + strings.TrimRight(w.Blocks(it.Children), "\n") + "\n")
	}
	w.depth--
	sb.WriteString("\\end{" + env + "}\n\n")
	return sb.String()
}

// enumLabel is an ordered list's label when it is not LaTeX's for its
// depth (1., (a), i., A.): its numbering and marker ("" for 1. on the
// first level, which needs nothing).
func enumLabel(bl *model.Block, counter string) string {
	num := map[string]string{model.Decimal: "arabic", model.LowerAlpha: "alph", model.UpperAlpha: "Alph",
		model.LowerRoman: "roman", model.UpperRoman: "Roman"}[bl.Number]
	if counter == "enumi" && bl.Number == model.Decimal && bl.Marker != ")" && bl.Marker != "()" {
		return ""
	}
	n := "\\" + num + "{" + counter + "}"
	switch bl.Marker {
	case ")":
		return n + ")"
	case "()":
		return "(" + n + ")"
	}
	return n + "."
}

// enumCounter is the enumerate counter of a nesting depth.
func enumCounter(depth int) string {
	return "enum" + []string{"i", "ii", "iii", "iv"}[min(depth, 3)]
}

// Table is a table as a tabular, a rule under the header.
func (w *Writer) Table(bl *model.Block) string {
	cols := 0
	for _, r := range bl.Rows {
		cols = max(cols, len(r))
	}
	if cols == 0 {
		return ""
	}
	var spec strings.Builder
	for c := 0; c < cols; c++ {
		a := ""
		if c < len(bl.Align) {
			a = bl.Align[c]
		}
		spec.WriteString(map[string]string{"": "l", "left": "l", "center": "c", "right": "r"}[a])
	}
	var sb strings.Builder
	sb.WriteString("\\begin{tabular}{" + spec.String() + "}\n")
	for n, r := range bl.Rows {
		cells := make([]string, cols)
		for i, c := range r {
			cells[i] = strings.ReplaceAll(w.Inlines(c), "\\\\\n", `\newline `)
		}
		sb.WriteString(strings.Join(cells, " & ") + " \\\\\n")
		if n == 0 && bl.Header {
			sb.WriteString("\\hline\n")
		}
	}
	sb.WriteString("\\end{tabular}\n\n")
	return sb.String()
}

// Width is a width attribute in LaTeX: 50% is 0.5\textwidth.
func Width(v string) string {
	if p, ok := strings.CutSuffix(strings.TrimSpace(v), "%"); ok {
		if f, err := strconv.ParseFloat(p, 64); err == nil {
			return strconv.FormatFloat(f/100, 'f', -1, 64) + `\textwidth`
		}
	}
	return v
}

// MathSymbols are characters a stock pdflatex (utf8 inputenc) does not
// know in text, and their math commands; a reader maps them back.
var MathSymbols = map[string]string{"→": `\rightarrow`, "←": `\leftarrow`, "↔": `\leftrightarrow`, "⇒": `\Rightarrow`,
	"≤": `\leq`, "≥": `\geq`, "≠": `\neq`, "≈": `\approx`, "∞": `\infty`}

var escaper = func() *strings.Replacer {
	pairs := []string{`\`, `\textbackslash{}`, `{`, `\{`, `}`, `\}`, `$`, `\$`, `&`, `\&`, `#`, `\#`,
		`%`, `\%`, `_`, `\_`, `~`, `\textasciitilde{}`, `^`, `\textasciicircum{}`, "\u00a0", "~", "…", `\ldots{}`}
	keys := make([]string, 0, len(MathSymbols))
	for c := range MathSymbols {
		keys = append(keys, c)
	}
	slices.Sort(keys)
	for _, c := range keys {
		pairs = append(pairs, c, `\ensuremath{`+MathSymbols[c]+`}`)
	}
	return strings.NewReplacer(pairs...)
}()

// Escape is text as LaTeX: its special characters as commands.
func Escape(s string) string { return escaper.Replace(s) }

var urlEscaper = strings.NewReplacer(`%`, `\%`, `#`, `\#`, `&`, `\&`, `_`, `\_`, `~`, `\~`)

// URL is an address for \url and \href.
func URL(s string) string { return urlEscaper.Replace(s) }

// text is a text inline: escaped, its [@key] citations as \cite.
func (w *Writer) text(s string) string {
	cs := syntax.Citations(s)
	if len(cs) == 0 {
		return Escape(s)
	}
	var sb strings.Builder
	r := []rune(s)
	at := 0
	for _, c := range cs {
		if c.InText {
			continue
		}
		sb.WriteString(Escape(string(r[at:c.Start])))
		sb.WriteString(cite(r, c))
		at = c.End
	}
	sb.WriteString(Escape(string(r[at:])))
	return sb.String()
}

// cite is a bracketed citation as \cite[post]{keys}, the words before
// the first key kept before it: [see @a, p. 3] is see~\cite[p.~3]{a}.
func cite(r []rune, c syntax.Citation) string {
	var keys []string
	for _, k := range c.Keys {
		keys = append(keys, k.Key)
	}
	pre := ""
	if len(c.Keys) > 0 {
		pre = strings.TrimSpace(string(r[c.Start+1 : c.Keys[0].Start]))
		pre = strings.TrimSuffix(pre, "-")
	}
	post := ""
	if n := len(c.Keys); n > 0 {
		post = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(string(r[c.Keys[n-1].End:c.End-1])), ","))
	}
	out := ""
	if pre != "" {
		out = Escape(pre) + "~"
	}
	out += `\cite`
	if post != "" {
		out += "[" + strings.ReplaceAll(Escape(post), " ", "~") + "]"
	}
	return out + "{" + strings.Join(keys, ",") + "}"
}
