// Package roff writes a document as a Unix manual page: groff source
// for the -man macros, and reads one back (read.go). A heading is a
// section (.SH, .SS), a paragraph .PP, a list .IP or .TP, a code block
// .nf/.fi, a quote .RS/.RE, a link .UR/.UE where it stands alone and
// its target after its text in a line; a table is set with tbl (the
// page says so in its first line, for man and groff -t). Bold and
// italic are .B/.I/.BR/.IR where a paragraph is one run or two, and
// font escapes (\fB, \fI, \f(CR) within a line, where the -man macros
// cannot reach. What a man page cannot carry is in the format's Lossy
// list in formats: styles, pictures (their alt text is kept), table
// cell styling and spans, footnote places (the notes are gathered at
// the end).
package roff

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/model"
)

// Options are how Write writes.
type Options struct {
	// ShowChanges keeps tracked deletions (else changes are
	// accepted); comments are left out either way.
	ShowChanges bool
	// Section is the manual section of .TH (1 by default).
	Section string
	// Date is .TH's date ("" is the current month and year).
	Date string
}

// Write writes the bundle as a man page.
func Write(b *bundle.Bundle, w io.Writer, opt Options) error {
	_, err := io.WriteString(w, page(b, opt))
	return err
}

type writer struct {
	b     *bundle.Bundle
	opt   Options
	notes map[string]*model.Block
	queue []*model.Block
	num   map[string]int
}

// page is the whole man page as text.
func page(b *bundle.Bundle, opt Options) string {
	tw := &writer{b: b, opt: opt, notes: map[string]*model.Block{}, num: map[string]int{}}
	if b == nil || b.Doc == nil {
		return tw.head(opt) + "\n"
	}
	model.Walk(b.Doc.Blocks, func(bl, _ *model.Block) bool {
		if bl.Kind == model.Footnote {
			tw.notes[bl.Label] = bl
		}
		return true
	})
	var body strings.Builder
	st := &state{}
	tw.blocks(&body, b.Doc.Blocks, st)
	for i := 0; i < len(tw.queue); i++ { // (notes in notes after them)
		if i == 0 {
			body.WriteString(".SH FOOTNOTES\n")
		}
		fmt.Fprintf(&body, ".IP \"[%d]\" 4\n", i+1)
		var sub strings.Builder
		tw.blocks(&sub, tw.queue[i].Children, &state{afterHead: true})
		body.WriteString(indentText(strings.TrimRight(sub.String(), "\n")) + "\n")
	}
	var out strings.Builder
	if hasTable(b.Doc.Blocks) {
		out.WriteString("'\\\" t\n") // tbl: man and groff -t read this line
	}
	out.WriteString(tw.head(opt))
	out.WriteString(body.String())
	return out.String()
}

// head is the .TH line: title and section from the document, the date,
// InQuire as the source, the section's usual name as the manual.
func (tw *writer) head(opt Options) string {
	title := "UNTITLED"
	if tw.b != nil && tw.b.Meta.Title != "" {
		title = tw.b.Meta.Title
	}
	section := opt.Section
	if section == "" {
		section = "1"
	}
	date := opt.Date
	if date == "" {
		date = time.Now().Format("January 2006")
	}
	manual := map[string]string{"1": "User Commands", "2": "System Calls", "3": "Library Functions",
		"4": "Special Files", "5": "File Formats", "6": "Games", "7": "Miscellaneous", "8": "System Administration"}[section]
	if manual == "" {
		manual = "InQuire Manual"
	}
	return fmt.Sprintf(".TH %s %s %q %q %q\n", Escape(strings.ToUpper(title)), section, date, "InQuire", manual)
}

func hasTable(bs []*model.Block) bool {
	found := false
	model.Walk(bs, func(bl, _ *model.Block) bool {
		if bl.Kind == model.Table {
			found = true
		}
		return !found
	})
	return found
}

// state is where a run of blocks stands: after a heading a paragraph
// needs no .PP; a list item's first block needs none either.
type state struct {
	afterHead bool
}

// blocks writes blocks, one after another.
//
//nolint:gocyclo // one case a kind of block
func (tw *writer) blocks(out *strings.Builder, bs []*model.Block, st *state) {
	for _, bl := range bs {
		switch bl.Kind {
		case model.Heading:
			macro := ".SS"
			if bl.Level <= 1 {
				macro = ".SH"
			}
			text := tw.inlines(bl.Inlines, true)
			out.WriteString(macro + " " + text + "\n")
			st.afterHead = true
		case model.Para:
			if !st.afterHead {
				out.WriteString(".PP\n")
			}
			out.WriteString(tw.paragraph(bl.Inlines) + "\n")
			st.afterHead = false
		case model.Quote:
			out.WriteString(".RS\n")
			tw.blocks(out, bl.Children, &state{afterHead: true})
			out.WriteString(".RE\n")
			st.afterHead = false
		case model.Div:
			// every div's text prints, notes divs too: a man page is
			// a text rendering, and leaving a notes div out would
			// drop an ordinary document's asides with a deck's
			// speaker notes
			tw.blocks(out, bl.Children, st)
		case model.List:
			tw.list(out, bl)
			st.afterHead = false
		case model.Code:
			if s, ok := tw.code(bl); ok {
				out.WriteString(s)
			}
			st.afterHead = false
		case model.Raw:
			if bl.Lang == "man" || bl.Lang == "roff" {
				out.WriteString(strings.TrimRight(bl.Text, "\n") + "\n")
			}
			st.afterHead = false
		case model.Table:
			out.WriteString(tw.table(bl))
			st.afterHead = false
		case model.Break:
			out.WriteString(".sp\n.ce\n* * *\n.ce 0\n.sp\n")
			st.afterHead = false
		case model.Pause:
			out.WriteString(".sp\n")
			st.afterHead = false
		}
		// footnotes print at the end; diagrams come as pictures (the
		// registry hands them over so), whose alt text a Para carries
	}
}

// code is a code block as .nf/.fi ("" and false for raw content of
// another format; raw man is the block itself).
func (tw *writer) code(bl *model.Block) (string, bool) {
	switch {
	case bl.Lang == "=man" || bl.Lang == "=roff":
		return strings.TrimRight(bl.Text, "\n") + "\n", true
	case strings.HasPrefix(bl.Lang, "="):
		return "", false
	}
	var sb strings.Builder
	sb.WriteString(".nf\n")
	for _, line := range strings.Split(strings.TrimRight(bl.Text, "\n"), "\n") {
		sb.WriteString(EscapeLine(line) + "\n")
	}
	sb.WriteString(".fi\n")
	return sb.String(), true
}

// list writes a list: .TP for an item that opens with a bold term (the
// option lists of man pages), else .IP with the item's mark; a nested
// list is set in with .RS/.RE.
//
//nolint:gocyclo // marks, terms and nesting
func (tw *writer) list(out *strings.Builder, bl *model.Block) {
	for i, it := range bl.Children {
		if len(it.Children) == 0 {
			continue
		}
		first, rest := it.Children[0], it.Children[1:]
		if term, body, ok := termItem(first); ok && len(rest) == 0 {
			out.WriteString(".TP\n.B " + tw.inlines(term, true) + "\n" + tw.paragraph(body) + "\n")
			continue
		}
		mark := `\(bu`
		if bl.Ordered {
			n := bl.Start
			if n == 0 {
				n = 1
			}
			mark = model.ListMark(bl, n+i)
		} else if c := bl.Attr.Get("bullet"); c != "" && bl.Attr.Get("bullet-font") == "" {
			mark = Escape(c)
		}
		fmt.Fprintf(out, ".IP %s 4\n", quoteArg(mark))
		for _, child := range it.Children {
			if child.Kind == model.List {
				out.WriteString(".RS\n")
				tw.list(out, child)
				out.WriteString(".RE\n")
				continue
			}
			tw.blocks(out, []*model.Block{child}, &state{afterHead: true})
		}
	}
}

// termItem splits a paragraph that opens with a strong run into the
// term and the rest, for .TP.
func termItem(bl *model.Block) ([]model.Inline, []model.Inline, bool) {
	if bl.Kind != model.Para || len(bl.Inlines) < 2 || bl.Inlines[0].Kind != model.Strong {
		return nil, nil, false
	}
	rest := bl.Inlines[1:]
	if len(rest) == 1 && rest[0].Kind == model.Text && strings.TrimSpace(rest[0].Text) == "" {
		return nil, nil, false
	}
	if rest[0].Kind == model.Text {
		rest = append([]model.Inline(nil), rest...)
		rest[0].Text = strings.TrimLeft(rest[0].Text, " ")
	}
	return bl.Inlines[:1], rest, true
}

// indentText is a footnote's text, its blocks already written.
func indentText(s string) string { return s }

// table is a table as tbl: the format line from the columns'
// alignment, the header row over a rule when there is one, cells with
// spaces in T{ … T}.
func (tw *writer) table(bl *model.Block) string {
	var sb strings.Builder
	sb.WriteString(".TS\nallbox;\n")
	var fmts []string
	for _, a := range bl.Align {
		switch a {
		case "center":
			fmts = append(fmts, "c")
		case "right":
			fmts = append(fmts, "r")
		default:
			fmts = append(fmts, "l")
		}
	}
	if len(fmts) == 0 && len(bl.Rows) > 0 {
		for range bl.Rows[0] {
			fmts = append(fmts, "l")
		}
	}
	sb.WriteString(strings.Join(fmts, " ") + " .\n")
	wrap := tblWraps(bl)
	prev := strings.Join(fmts, " ")
	for i, row := range bl.Rows {
		if bl.HasSpans() {
			// the row's own format line (a .T& change): a column a span
			// covers from the left is s, from above ^
			var rf []string
			for j := range row {
				switch {
				case bl.Covered(i, j):
					if or, _ := bl.Origin(i, j); or == i {
						rf = append(rf, "s")
					} else {
						rf = append(rf, "^")
					}
				case j < len(fmts):
					rf = append(rf, fmts[j])
				default:
					rf = append(rf, "l")
				}
			}
			if line := strings.Join(rf, " "); line != prev {
				prev = line
				sb.WriteString(".T&\n" + line + " .\n")
			}
		}
		var cells []string
		for j, c := range row {
			if bl.Covered(i, j) {
				cells = append(cells, "") // a span covers it: nothing of its own
				continue
			}
			cells = append(cells, tblCell(tw.inlines(c, true), len([]rune(model.PlainText(c))), wrap[i][j]))
		}
		sb.WriteString(strings.Join(cells, "\t") + "\n")
		if i == 0 && bl.Header {
			sb.WriteString("_\n")
		}
	}
	sb.WriteString(".TE\n")
	return sb.String()
}

// tblWraps says which cells are written as text blocks for the
// table's width: a bare cell sets its column's width to its own
// length, so when the columns together would run past a man page's
// line (groff warns, and the table is set too wide), the longest
// cells fold instead. A folded column is counted at the width tbl
// gives a text block, not at its longest cell.
func tblWraps(bl *model.Block) [][]bool {
	rows, cols := len(bl.Rows), 0
	for _, r := range bl.Rows {
		cols = max(cols, len(r))
	}
	wrap := make([][]bool, rows)
	plain := make([][]int, rows)
	for i, r := range bl.Rows {
		wrap[i] = make([]bool, len(r))
		plain[i] = make([]int, len(r))
		for j, c := range r {
			plain[i][j] = len([]rune(model.PlainText(c)))
		}
	}
	width := func() int {
		total := 2 * cols // the box and the columns' spacing
		for j := 0; j < cols; j++ {
			w, folded := 0, false
			for i := 0; i < rows && j < len(bl.Rows[i]); i++ {
				if wrap[i][j] {
					folded = true
				} else {
					w = max(w, plain[i][j])
				}
			}
			if folded {
				w = min(w, 28)
				if w == 0 {
					w = 28
				}
			}
			total += w
		}
		return total
	}
	for width() > 62 {
		bi, bj, best := -1, -1, 16
		for i := 0; i < rows; i++ {
			for j := 0; j < len(bl.Rows[i]); j++ {
				if !wrap[i][j] && plain[i][j] > best {
					bi, bj, best = i, j, plain[i][j]
				}
			}
		}
		if bi < 0 {
			break
		}
		wrap[bi][bj] = true
	}
	return wrap
}

// tblCell wraps a cell in T{ … T} when tbl must be able to fold it:
// a cell that holds a line of its own, begins with a dot, is long
// (over forty characters of text), or is folded for the table's
// width (tblWraps).
func tblCell(s string, plainLen int, fold bool) string {
	if strings.ContainsAny(s, "\n") || strings.HasPrefix(s, ".") || plainLen > 40 || fold {
		return "T{\n" + s + "\nT}"
	}
	return s
}

// paragraph is a paragraph's inlines as one line of man text: a
// paragraph of one bold or italic run is a .B or .I line, of a bold
// run and plain text after it .BR (italic: .IR); anything else is
// plain text with font escapes.
func (tw *writer) paragraph(ins []model.Inline) string {
	ins = tw.plainRuns(ins)
	if len(ins) == 1 {
		switch ins[0].Kind {
		case model.Strong:
			return ".B " + words(tw.inlines(ins[0].Children, true))
		case model.Emph:
			return ".I " + words(tw.inlines(ins[0].Children, true))
		case model.Link:
			if s, ok := tw.linkBlock(ins[0]); ok {
				return s
			}
		}
	}
	if len(ins) == 2 && ins[1].Kind == model.Text {
		switch ins[0].Kind {
		case model.Strong:
			return ".BR " + quoteArg(tw.inlines(ins[0].Children, true)) + " " + quoteArg(strings.TrimLeft(tw.inlines(ins[1:], true), " "))
		case model.Emph:
			return ".IR " + quoteArg(tw.inlines(ins[0].Children, true)) + " " + quoteArg(strings.TrimLeft(tw.inlines(ins[1:], true), " "))
		}
	}
	return tw.inlines(ins, false)
}

// linkBlock is a paragraph of one link as .UR/.UE.
func (tw *writer) linkBlock(in model.Inline) (string, bool) {
	if in.URL == "" {
		return "", false
	}
	text := tw.inlines(in.Children, true)
	return text + "\n.UR " + in.URL + "\n.UE", true
}

// plainRuns drops what a man page does not show (comments) and accepts
// tracked changes, unless they are to be shown.
func (tw *writer) plainRuns(ins []model.Inline) []model.Inline {
	var out []model.Inline
	for _, in := range ins {
		switch in.Kind {
		case model.Comment:
		case model.Delete:
			if tw.opt.ShowChanges {
				out = append(out, in)
			}
		default:
			out = append(out, in)
		}
	}
	return out
}

// inlines is a run of inlines as man text. plain is for a place a font
// escape cannot go (a heading, a table cell, a macro's argument):
// emphasis and code are then set in the roman font, as they are.
//
//nolint:gocyclo // one case a kind of inline
func (tw *writer) inlines(ins []model.Inline, plain bool) string {
	var sb strings.Builder
	for _, in := range ins {
		switch in.Kind {
		case model.Text:
			sb.WriteString(Escape(in.Text))
		case model.SoftBreak:
			sb.WriteString(" ")
		case model.HardBreak:
			sb.WriteString("\n.br\n")
		case model.Emph:
			sb.WriteString(fontEsc(plain, `\fI`, tw.inlines(in.Children, plain)))
		case model.Strong:
			sb.WriteString(fontEsc(plain, `\fB`, tw.inlines(in.Children, plain)))
		case model.CodeSpan:
			sb.WriteString(fontEsc(plain, `\f(CR`, Escape(in.Text)))
		case model.Strike:
			sb.WriteString(tw.inlines(in.Children, plain))
		case model.Sub:
			sb.WriteString(`\d` + tw.inlines(in.Children, plain) + `\u`)
		case model.Sup:
			sb.WriteString(`\u` + tw.inlines(in.Children, plain) + `\d`)
		case model.Link:
			sb.WriteString(tw.inlines(in.Children, plain))
			if in.URL != "" && (strings.Contains(in.URL, "://") || strings.HasPrefix(in.URL, "mailto:")) {
				// a man page prints a link's address only when it is
				// one a reader can use (a web or mail address); a
				// target inside a document means nothing there
				if text := model.PlainText(in.Children); in.URL != text && in.URL != "mailto:"+text {
					sb.WriteString(fontEsc(plain, `\f(CR`, " <"+Escape(in.URL)+">"))
				}
			}
		case model.Image:
			sb.WriteString(Escape(in.Text)) // its alt text
		case model.Span, model.Mark:
			sb.WriteString(tw.inlines(in.Children, plain))
		case model.NoteRef:
			fmt.Fprintf(&sb, "[%d]", tw.noteNum(in.Text))
		case model.Field:
			if v, ok := tw.field(in.Text); ok {
				sb.WriteString(Escape(v))
			} else {
				sb.WriteString(Escape("{{" + in.Text + "}}"))
			}
		case model.RawInline:
			if in.URL == "man" || in.URL == "roff" {
				sb.WriteString(in.Text)
			}
		case model.Insert:
			sb.WriteString(tw.inlines(in.Children, plain))
		case model.Delete:
			if tw.opt.ShowChanges {
				sb.WriteString(tw.inlines(in.Children, plain))
			}
		case model.Comment:
		}
	}
	return sb.String()
}

// font wraps s in a font escape and back to roman (in a plain place,
// s as it is).
func fontEsc(plain bool, esc, s string) string {
	if plain {
		return s
	}
	return esc + s + `\fR`
}

// noteNum is a footnote's number, in order of reference.
func (tw *writer) noteNum(label string) int {
	if n, ok := tw.num[label]; ok {
		return n
	}
	note := tw.notes[label]
	if note == nil {
		return 0
	}
	tw.queue = append(tw.queue, note)
	n := len(tw.queue)
	tw.num[label] = n
	return n
}

func (tw *writer) field(name string) (string, bool) {
	if tw.b == nil {
		return "", false
	}
	return tw.b.Field(name)
}

// words is a macro line's text as its arguments: the words as they
// stand (a .B or .I line joins its arguments with spaces, in its font).
func words(s string) string { return s }

// quoteArg is s as one quoted macro argument.
func quoteArg(s string) string {
	return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
}

// groffChars are the characters a man page sets by an escape rather
// than as themselves: the punctuation groff has names for, and the
// accented letters of the Latin scripts, so a page in any of
// InQuire's languages reads under a plain groff -man, without a
// pre-processor for the encoding. A character not here goes as it is
// (a UTF-8 groff or man's preconv reads it).
var groffChars = map[rune]string{
	'—': `\(em`, '–': `\(en`, '…': `\...`, '©': `\(co`, '®': `\(rg`, '™': `\(tm`,
	'•': `\(bu`, '§': `\(sc`, '°': `\(de`, '×': `\(mu`, '÷': `\(di`, '±': `\(+-`,
	'→': `\(->`, '←': `\(<-`, '↔': `\(<>`, '≥': `\(>=`, '≤': `\(<=`, '≠': `\(!=`, '≈': `\(~~`,
	'‘': `\(oq`, '’': `\(cq`, '“': `\(lq`, '”': `\(rq`, '«': `\(Fo`, '»': `\(Fc`,
	'ä': `\[a:]`, 'ë': `\[e:]`, 'ï': `\[i:]`, 'ö': `\[o:]`, 'ü': `\[u:]`, 'ÿ': `\[y:]`,
	'Ä': `\[A:]`, 'Ë': `\[E:]`, 'Ï': `\[I:]`, 'Ö': `\[O:]`, 'Ü': `\[U:]`,
	'á': `\[a']`, 'é': `\[e']`, 'í': `\[i']`, 'ó': `\[o']`, 'ú': `\[u']`, 'ý': `\[y']`,
	'Á': `\[A']`, 'É': `\[E']`, 'Í': `\[I']`, 'Ó': `\[O']`, 'Ú': `\[U']`, 'Ý': `\[Y']`,
	'à': "\\[a`]", 'è': "\\[e`]", 'ì': "\\[i`]", 'ò': "\\[o`]", 'ù': "\\[u`]",
	'À': "\\[A`]", 'È': "\\[E`]", 'Ì': "\\[I`]", 'Ò': "\\[O`]", 'Ù': "\\[U`]",
	'â': `\[a^]`, 'ê': `\[e^]`, 'î': `\[i^]`, 'ô': `\[o^]`, 'û': `\[u^]`,
	'Â': `\[A^]`, 'Ê': `\[E^]`, 'Î': `\[I^]`, 'Ô': `\[O^]`, 'Û': `\[U^]`,
	'ã': `\[a~]`, 'ñ': `\[n~]`, 'õ': `\[o~]`, 'Ã': `\[A~]`, 'Ñ': `\[N~]`, 'Õ': `\[O~]`,
	'ç': `\[c,]`, 'Ç': `\[C,]`, 'ß': `\[ss]`, 'æ': `\[ae]`, 'Æ': `\[AE]`,
	'œ': `\[oe]`, 'Œ': `\[OE]`, 'ø': `\[o/]`, 'Ø': `\[O/]`, 'å': `\[ao]`, 'Å': `\[Ao]`,
	'€': `\[Eu]`, '£': `\(Po`, '¢': `\(ct`, '¥': `\(Ye`,
}

// Escape escapes a run of text for roff: a backslash is \e, a hyphen
// \- (a true minus, and no break of a word at it), the characters of
// groffChars are their escapes, and a line that would begin with a
// dot or a quote is held off with \&.
func Escape(s string) string {
	var sb strings.Builder
	for _, line := range strings.Split(s, "\n") {
		if sb.Len() > 0 {
			sb.WriteString("\n")
		}
		sb.WriteString(EscapeLine(line))
	}
	return sb.String()
}

// EscapeLine escapes one line of text.
func EscapeLine(s string) string {
	var sb strings.Builder
	for _, r := range s {
		switch {
		case r == '\\':
			sb.WriteString(`\e`)
		case r == '-':
			sb.WriteString(`\-`)
		default:
			if esc, ok := groffChars[r]; ok {
				sb.WriteString(esc)
			} else {
				sb.WriteRune(r)
			}
		}
	}
	out := sb.String()
	if strings.HasPrefix(out, ".") || strings.HasPrefix(out, "'") {
		out = `\&` + out
	}
	return out
}
