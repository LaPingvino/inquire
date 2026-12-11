package sile

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/style"
)

// ctx is where a block is: the paragraph style it takes when it has
// none of its own.
type ctx struct {
	style string
	level int // of lists
}

func (w *writer) blocks(bs []*model.Block, c ctx) string {
	var s strings.Builder
	for _, b := range bs {
		s.WriteString(w.block(b, c))
	}
	return s.String()
}

// paraStyle is a block's paragraph style: its own, else the one it is
// in, else def.
func (w *writer) paraStyle(b *model.Block, in, def string) string {
	if st := b.Attr.Style(); st != "" && w.sheet.Has(style.Paragraph, st) {
		return st
	}
	if in != "" {
		return in
	}
	return def
}

// direct are a block's own properties as options.
func direct(a model.Attr, span bool) []string {
	p, ok := style.Direct(a, span)
	if !ok {
		return nil
	}
	var d model.Attr
	style.SetDirect(&d, p, span)
	var kv []string
	for _, k := range d.KV {
		kv = append(kv, k.Key, k.Value)
	}
	return kv
}

//nolint:gocyclo // one case a kind of block
func (w *writer) block(b *model.Block, c ctx) string {
	switch b.Kind {
	case model.Para:
		if pic, ok := onlyPicture(b); ok && b.Attr.Style() == "" {
			return w.picture(pic) + "\n\n"
		}
		mark := ""
		if b.Attr.ID != "" {
			mark = `\pdf:destination` + params("name", b.Attr.ID) + "%\n"
		}
		return w.para(b, w.paraStyle(b, c.style, "Normal"), mark)
	case model.Heading:
		name := w.paraStyle(b, "", "Heading"+strconv.Itoa(min(max(b.Level, 1), 6)))
		mark := ""
		if id := b.ID(); id != "" {
			mark = `\pdf:destination` + params("name", id) + `\pdf:bookmark` +
				params("title", model.PlainText(b.Inlines), "dest", id, "level", strconv.Itoa(max(b.Level, 1))) + "%\n"
		}
		if b.Attr.ID == "" && mark != "" { // the id its text gives it: not kept as its own
			mark = strings.Replace(mark, `\pdf:destination[`, `\pdf:destination[auto=true,`, 1)
		}
		return w.para(b, name, mark)
	case model.List:
		return w.list(b, c)
	case model.Quote:
		return "\\begin{blockquote}\n" + w.blocks(b.Children, ctx{}) + "\\end{blockquote}\n\n"
	case model.Code:
		switch {
		case b.Lang == "=sile":
			return strings.TrimRight(b.Text, "\n") + "\n\n"
		case strings.HasPrefix(b.Lang, "="):
			return w.carried([]string{"format", strings.TrimPrefix(b.Lang, "=")}, b.Text) + "\n\n"
		}
		var kv []string
		if b.Lang != "" {
			kv = []string{"lang", b.Lang}
		}
		text := strings.TrimRight(b.Text, "\n")
		if !strings.Contains(text, `\end{raw}`) { // as it is
			return `\begin` + params(append([]string{"type", "verbatim"}, kv...)...) + "{raw}\n" + text + "\n\\end{raw}\n\n"
		}
		return `\begin` + params(kv...) + "{verbatim}\n" + Escape(text) + "\n\\end{verbatim}\n\n"
	case model.Table:
		return w.table(b)
	case model.Break:
		return "\\center{* * *}\n\n"
	case model.Div:
		return w.div(b, c)
	case model.Raw:
		switch {
		case b.Lang == "sile":
			return strings.TrimRight(b.Text, "\n") + "\n\n"
		case b.Attr.Get("kind") == "para": // an empty paragraph
			return styleCmd("style", w.paraStyle(b, c.style, "Normal"), direct(b.Attr, false)...) + "{}\n\n"
		}
		kv := []string{"block", "raw", "format", b.Lang}
		if b.Attr.ID != "" {
			kv = append(kv, "id", b.Attr.ID)
		}
		for _, k := range b.Attr.KV {
			kv = append(kv, "attr-"+k.Key, k.Value)
		}
		return w.carried(kv, b.Text) + "\n\n"
	case model.Footnote, model.Pause, model.Item:
	}
	return ""
}

// para is a paragraph in a style: bare in Normal with nothing of its own.
func (w *writer) para(b *model.Block, name, mark string) string {
	kv := direct(b.Attr, false)
	if lang := b.Attr.Get("lang"); lang != "" {
		kv = append(kv, "lang", lang)
	}
	var other []string // classes that are not its style: kept (PageBreak breaks the page)
	for _, c := range b.Attr.Classes {
		if c != name {
			other = append(other, c)
		}
	}
	if len(other) > 0 {
		kv = append(kv, "class", strings.Join(other, " "))
	}
	text := w.inlines(b.Inlines)
	if name == "Normal" && len(kv) == 0 && mark == "" && text != "" && !strings.HasPrefix(text, `\`) {
		return text + "\n\n"
	}
	return styleCmd("style", name, kv...) + "{" + mark + text + "}\n\n"
}

func (w *writer) list(b *model.Block, c ctx) string {
	env := "itemize"
	var kv []string
	if b.Ordered {
		env = "enumerate"
		if b.Start > 1 {
			kv = append(kv, "start", strconv.Itoa(b.Start))
		}
		// SILE numbers a nested list i., a., 1), … by its level: said
		// when the list is not numbered so
		d := map[string]string{model.LowerAlpha: "alpha", model.UpperAlpha: "Alpha", model.LowerRoman: "roman",
			model.UpperRoman: "Roman"}[b.Number]
		if d == "" {
			d = "arabic"
		}
		after := "."
		switch b.Marker {
		case ")":
			after = ")"
		case "()":
			kv = append(kv, "before", "(")
			after = ")"
		}
		lv := c.level % 6
		if d != []string{"arabic", "roman", "alpha"}[lv%3] {
			kv = append(kv, "display", d)
		}
		if after != map[bool]string{true: ".", false: ")"}[lv < 3] || len(kv) > 0 && kv[0] == "before" {
			kv = append(kv, "after", after)
		}
	} else if c.level%3 == 1 { // SILE's ◦, which few fonts have
		kv = append(kv, "bullet", "•")
	}
	c.level++
	var s strings.Builder
	s.WriteString(`\begin` + params(kv...) + "{" + env + "}\n")
	for _, it := range b.Children {
		s.WriteString(`\item{` + strings.TrimRight(w.blocks(it.Children, c), "\n") + "}\n")
	}
	s.WriteString(`\end{` + env + "}\n\n")
	return s.String()
}

func (w *writer) div(b *model.Block, c ctx) string {
	if b.Attr.Get("frame") != "" {
		w.warn("frames anchored to the text are set in it (SILE has no floats)")
	}
	if b.Attr.Get("table") == "grid" {
		w.warn("grid tables set as their cells' text, one cell after another (kept for InQuire)")
	}
	st := b.Attr.Style()
	plain := b.Attr.ID == "" && len(b.Attr.KV) == 0
	switch {
	case st == "center" && plain:
		return `\center{` + strings.TrimRight(w.blocks(b.Children, c), "\n") + "}\n\n"
	case st != "" && w.sheet.Has(style.Paragraph, st) && plain:
		return w.blocks(b.Children, ctx{style: st})
	case st == "" && plain:
		return w.blocks(b.Children, c)
	}
	var kv []string
	if st != "" {
		kv = append(kv, "class", strings.Join(b.Attr.Classes, " "))
	}
	if b.Attr.ID != "" {
		kv = append(kv, "id", b.Attr.ID)
	}
	for _, k := range b.Attr.KV { // a frame's name, a grid table's columns and spans …
		kv = append(kv, k.Key, k.Value)
	}
	return `\inquire:div` + params(kv...) + "{\n" + w.blocks(b.Children, c) + "}\n\n"
}

// table is a table whose columns' widths follow their text's length.
func (w *writer) table(b *model.Block) string {
	cols := 0
	for _, r := range b.Rows {
		cols = max(cols, len(r))
	}
	if cols == 0 {
		return ""
	}
	longest := make([]int, cols)
	for _, r := range b.Rows {
		for i, c := range r {
			longest[i] = max(longest[i], min(utf8.RuneCountInString(model.PlainText(c)), 40))
		}
	}
	var shares, aligns []string
	total := 0
	for _, n := range longest {
		total += max(n, 4)
	}
	anyAlign := false
	for i, n := range longest {
		shares = append(shares, strconv.Itoa(max(n, 4)*100/max(total, 1)))
		a := "default"
		if i < len(b.Align) && b.Align[i] != "" {
			a, anyAlign = b.Align[i], true
		}
		aligns = append(aligns, a)
	}
	kv := []string{"cols", strings.Join(shares, " ")}
	if anyAlign {
		kv = append(kv, "align", strings.Join(aligns, " "))
	}
	if b.Attr.ID != "" {
		kv = append(kv, "id", b.Attr.ID)
	}
	if len(b.Attr.Classes) > 0 {
		kv = append(kv, "class", strings.Join(b.Attr.Classes, " "))
	}
	var s strings.Builder
	s.WriteString(`\inquire:table` + params(kv...) + "{\n")
	for n, r := range b.Rows {
		opt := ""
		if n == 0 && b.Header {
			opt = params("header", "true")
		}
		s.WriteString(`\inquire:row` + opt + "{")
		for _, c := range r {
			s.WriteString(`\inquire:cell{` + w.inlines(c) + "}")
		}
		s.WriteString("}\n")
	}
	s.WriteString("}\n\n")
	return s.String()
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

// picture is \img (\svg) at the picture's width: its own (a share of the
// line, or a length), else its natural one up to the column's.
func (w *writer) picture(in model.Inline) string {
	_, have := w.b.Files[in.URL]
	if in.Linked() || strings.Contains(in.URL, "://") || !have || !shows(in.URL) { // kept, not shown
		switch {
		case in.Linked() || strings.Contains(in.URL, "://"):
			w.warn("pictures linked by URL left out of the PDF (SILE reads pictures from files)")
		case !have:
			w.warn("pictures not found left out of the PDF")
		default:
			w.warn("pictures SILE cannot show left out of the PDF")
		}
		kv := []string{"src", in.URL}
		if in.Text != "" {
			kv = append(kv, "alt", in.Text)
		}
		for _, k := range in.Attr.KV {
			kv = append(kv, k.Key, k.Value)
		}
		return `\inquire:linked-picture` + params(kv...)
	}
	width := in.Attr.Get("width")
	switch {
	case strings.HasSuffix(width, "%"):
		width += "lw"
	case width != "":
	default:
		if nat := w.pictureSize(in.URL); nat > 0 {
			width = ptStr(min(nat, w.width))
		} else {
			width = "100%lw"
		}
	}
	cmd := `\img`
	if isSVG(in.URL) {
		cmd = `\svg`
	}
	kv := []string{"src", in.URL, "width", width}
	if in.Attr.Get("width") == "" {
		kv = append(kv, "inquire-natural", "true") // the width is the picture's own
	}
	if in.Text != "" {
		kv = append(kv, "alt", in.Text)
	}
	return cmd + params(kv...)
}

// carried is what SILE has no use for, kept in the file for InQuire
// (a raw environment SILE leaves out): raw content for other formats.
func (w *writer) carried(kv []string, text string) string {
	text = strings.TrimRight(text, "\n")
	if strings.Contains(text, `\end{raw}`) {
		w.warn("raw content holding \\end{raw} left out")
		return ""
	}
	return `\begin` + params(append([]string{"type", "inquire"}, kv...)...) + "{raw}\n" + text + "\n\\end{raw}"
}
