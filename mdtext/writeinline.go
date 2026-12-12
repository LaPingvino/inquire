package mdtext

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/syntax"
)

// inlines is inlines as Markdown text.
//
//nolint:gocyclo,funlen // one case a kind of inline
func (mw *mdWriter) inlines(ins []model.Inline) string {
	var sb strings.Builder
	twin := mw.opt.Twin
	for i := 0; i < len(ins); i++ {
		in := ins[i]
		attr := ""
		if twin {
			attr = in.Attr.String()
		}
		switch in.Kind {
		case model.Text, model.SoftBreak:
			// text over line ends at once: a pair of brackets in it is one
			// text's (syntax.MarkBrackets)
			var t strings.Builder
			for ; i < len(ins) && (ins[i].Kind == model.Text || ins[i].Kind == model.SoftBreak); i++ {
				if ins[i].Kind == model.SoftBreak {
					t.WriteString("\n")
				} else {
					t.WriteString(ins[i].Text)
				}
			}
			i--
			sb.WriteString(escapeText(t.String()))
			continue
		case model.HardBreak:
			sb.WriteString("\\\n")
			continue
		case model.Emph:
			sb.WriteString(mw.marked("*", "{_", "_}", mw.emphInlines(in.Children), lastRune(&sb), nextRune(ins, i)))
		case model.Strong:
			sb.WriteString(mw.marked("**", "{*", "*}", mw.emphInlines(in.Children), lastRune(&sb), nextRune(ins, i)))
		case model.Strike:
			sb.WriteString(mw.marked("~~", "{-", "-}", mw.inlines(in.Children), lastRune(&sb), nextRune(ins, i)))
		case model.Sub, model.Sup:
			sb.WriteString(mw.subSup(in))
		case model.CodeSpan:
			sb.WriteString(codeSpan(in.Text))
			if !twin {
				attr = mw.inlineAttr(in.Attr)
			}
		case model.RawInline:
			next := ""
			if i+1 < len(ins) && ins[i+1].Kind == model.Text {
				next = ins[i+1].Text
			}
			sb.WriteString(mw.raw(in, next))
		case model.Link:
			sb.WriteString(mw.link(in))
		case model.Image:
			sb.WriteString("!" + mw.target("["+escapeText(in.Text)+"]", in))
			attr = imageAttr(in.Attr)
		case model.Span:
			sb.WriteString(mw.span(in))
			attr = ""
		case model.NoteRef:
			sb.WriteString("[^" + in.Text + "]")
		case model.Field:
			if mw.opt.Field != nil {
				if v, ok := mw.opt.Field(in.Text); ok {
					sb.WriteString(escapeText(v))
					continue
				}
			}
			if twin {
				sb.WriteString("{{" + in.Text + "}}")
			} else {
				sb.WriteString(escapeText("{{" + in.Text + "}}"))
			}
		case model.Delete:
			if twin && in.Subst && i+1 < len(ins) && ins[i+1].Kind == model.Insert {
				sb.WriteString("{~~" + mw.inlines(in.Children) + "~>" + mw.inlines(ins[i+1].Children) + "~~}")
				attr = ins[i+1].Attr.String()
				i++
				break
			}
			sb.WriteString(mw.change(in))
		default:
			sb.WriteString(mw.change(in))
		}
		sb.WriteString(attr)
	}
	return sb.String()
}

// emphInlines are emphasis's or strong's inlines; emphasis at their
// start or end is written _x_, so that ***x* y** does not read as
// strong in emphasis.
func (mw *mdWriter) emphInlines(ins []model.Inline) string {
	n := len(ins)
	if n == 0 || ins[0].Kind != model.Emph && ins[n-1].Kind != model.Emph {
		return mw.inlines(ins)
	}
	var sb strings.Builder
	for i, in := range ins {
		if in.Kind == model.Emph && (i == 0 || i == n-1) && in.Attr.Empty() {
			sb.WriteString(delimit("_", mw.emphInlines(in.Children)))
			continue
		}
		sb.WriteString(mw.inlines(ins[i : i+1]))
	}
	return sb.String()
}

var (
	rawTag   = regexp.MustCompile(`^(?:<[A-Za-z][A-Za-z0-9-]*(?:\s[^<>]*)?/?>|</[A-Za-z][A-Za-z0-9-]*\s*>|<!--[^>][\s\S]*?-->)$`)
	mathText = regexp.MustCompile(`^\$[^$\s](?:[^$]*[^$\s\\])?\$$`)
)

// raw is a raw inline: HTML as it is; in the twin, LaTeX math in
// dollars as it is (unless a digit follows), else `x`{=fmt}.
func (mw *mdWriter) raw(in model.Inline, next string) string {
	if !mw.opt.Twin {
		if in.URL == "html" || in.URL == "markdown" {
			return in.Text
		}
		return codeSpan(in.Text) + "{=" + in.URL + "}"
	}
	switch {
	case in.URL == "html" && rawTag.MatchString(in.Text):
		return in.Text
	case in.URL == "latex" && mathText.MatchString(in.Text) && (next == "" || next[0] < '0' || next[0] > '9'):
		return in.Text
	case in.URL == "latex" && strings.HasPrefix(in.Text, "$$") && strings.HasSuffix(in.Text, "$$") && len(in.Text) > 4 &&
		!strings.Contains(in.Text[2:len(in.Text)-2], "$$") && strings.TrimSpace(in.Text[2:len(in.Text)-2]) != "":
		return in.Text
	}
	return codeSpan(in.Text) + "{=" + in.URL + "}"
}

// change is a tracked change or comment: accepted, or as CriticMarkup.
func (mw *mdWriter) change(in model.Inline) string {
	show := mw.opt.ShowChanges
	switch in.Kind {
	case model.Insert:
		if show {
			return "{++" + mw.inlines(in.Children) + "++}"
		}
		return mw.inlines(in.Children)
	case model.Mark:
		if show {
			return "{==" + mw.inlines(in.Children) + "==}"
		}
		return mw.inlines(in.Children)
	case model.Delete:
		if show {
			return "{--" + mw.inlines(in.Children) + "--}"
		}
	case model.Comment:
		if mw.opt.Twin {
			return "{>>" + in.Text + "<<}"
		}
		if show {
			return "{>>" + escapeText(in.Text) + mw.inlines(in.Children) + "<<}"
		}
	}
	return ""
}

func (mw *mdWriter) span(in model.Inline) string {
	inner := mw.inlines(in.Children)
	if mw.opt.Twin {
		a := in.Attr.String()
		if a == "" {
			a = "{}"
		}
		return "[" + inner + "]" + a
	}
	if !mw.opt.Attributes || in.Attr.Empty() {
		return inner
	}
	return "[" + inner + "]" + in.Attr.String()
}

func (mw *mdWriter) link(in model.Inline) string {
	text := mw.inlines(in.Children)
	if !mw.opt.Twin && model.PlainText(in.Children) == in.URL && in.Title == "" && in.Attr.Empty() && autoLinkable.MatchString(in.URL) {
		return "<" + in.URL + ">"
	}
	if mw.opt.Twin {
		return mw.target("["+text+"]", in)
	}
	return mw.target("["+text+"]", in) + mw.inlineAttr(in.Attr)
}

var autoLinkable = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.-]{1,31}:[^\s<>]*$`)

// target is [text](url "title").
func (mw *mdWriter) target(text string, in model.Inline) string {
	url := in.URL
	if url == "" || strings.ContainsAny(url, " <>()") {
		url = "<" + strings.NewReplacer("<", "%3C", ">", "%3E").Replace(url) + ">"
	}
	if in.Title != "" {
		url += ` "` + strings.ReplaceAll(in.Title, `"`, `\"`) + `"`
	}
	return text + "(" + url + ")"
}

// inlineAttr is a link's or code span's attributes, with the Attributes
// option only.
func (mw *mdWriter) inlineAttr(a model.Attr) string {
	if !mw.opt.Attributes {
		return ""
	}
	return a.String()
}

// imageAttr is a picture's attributes (its size: pandoc's
// link_attributes), always kept.
func imageAttr(a model.Attr) string { return a.String() }

// delimit puts marks around s, the spaces at its ends outside them
// (CommonMark's flanking rule).
func delimit(mark, s string) string {
	if strings.TrimSpace(s) == "" {
		return s
	}
	core := strings.TrimLeft(s, " \n")
	lead := s[:len(s)-len(core)]
	trimmed := strings.TrimRight(core, " \n")
	trail := core[len(trimmed):]
	return lead + mark + trimmed + mark + trail
}

// marked is s between Markdown's marks, or in the twin Djot's explicit
// ones ({_x_}, {*x*}, {-x-}, which the twin reads too) where
// CommonMark's flanking rules would not let the marks open or close:
// ~~l[i]{.U}~~c cannot close before the c.
func (mw *mdWriter) marked(mark, open, closing, s string, prev, next rune) string {
	core := strings.TrimLeft(s, " \n")
	trimmed := strings.TrimRight(core, " \n")
	if trimmed == "" || !mw.opt.Twin {
		return delimit(mark, s)
	}
	if len(core) < len(s) {
		prev = ' '
	}
	if len(trimmed) < len(core) {
		next = ' '
	}
	first, _ := utf8.DecodeRuneInString(trimmed)
	last, _ := utf8.DecodeLastRuneInString(trimmed)
	if Flanks(syntax.BracketRune(prev), syntax.BracketRune(first), syntax.BracketRune(last), syntax.BracketRune(next)) {
		return delimit(mark, s)
	}
	return s[:len(s)-len(core)] + open + trimmed + closing + core[len(trimmed):]
}

// Flanks tells whether a pair of Markdown marks (*, **, ~~) can open
// between prev and first and close between last and next, by
// CommonMark's flanking rules (0: the start or end of the text).
func Flanks(prev, first, last, next rune) bool {
	space := func(r rune) bool { return r == 0 || unicode.IsSpace(r) }
	punct := func(r rune) bool { return unicode.IsPunct(r) || unicode.IsSymbol(r) }
	opens := !space(first) && (!punct(first) || space(prev) || punct(prev))
	closes := !space(last) && (!punct(last) || space(next) || punct(next))
	return opens && closes
}

func lastRune(sb *strings.Builder) rune {
	r, _ := utf8.DecodeLastRuneInString(sb.String())
	if r == utf8.RuneError {
		return 0
	}
	return syntax.BracketRune(r)
}

// nextRune is the first character written after ins[i], near enough:
// most inlines other than text start with a mark.
func nextRune(ins []model.Inline, i int) rune {
	if ins[i].Attr.String() != "" {
		return '{'
	}
	if i+1 >= len(ins) {
		return 0
	}
	switch n := ins[i+1]; n.Kind {
	case model.Text:
		r, _ := utf8.DecodeRuneInString(n.Text)
		if r == '\\' || r == utf8.RuneError {
			return 0
		}
		return r
	case model.SoftBreak, model.HardBreak:
		return ' '
	}
	return '['
}

func codeSpan(s string) string {
	f := "`"
	for strings.Contains(s, f) {
		f += "`"
	}
	spaced := strings.HasPrefix(s, " ") && strings.HasSuffix(s, " ") && strings.TrimSpace(s) != ""
	if strings.HasPrefix(s, "`") || strings.HasSuffix(s, "`") || spaced {
		return f + " " + s + " " + f
	}
	return f + s + f
}

// escapeText escapes what Markdown (and pandoc's extensions) would read
// as markup.
// Brackets are marked for syntax.ResolveBrackets: escaped where they
// would read as a link, a span, a note, a citation, a reference.
var textEscaper = strings.NewReplacer(`\`, `\\`, "*", `\*`, "_", `\_`, "`", "\\`",
	"<", `\<`, "~", `\~`, "^", `\^`, "$", `\$`, "{", `\{`)

func escapeText(s string) string {
	var out strings.Builder
	r := []rune(s)
	at := 0
	for _, c := range syntax.Citations(s) {
		if c.InText {
			continue
		}
		out.WriteString(escapePlain(string(r[at:c.Start])))
		out.WriteString(string(r[c.Start:c.End])) // [@key, p. 3]: kept for pandoc
		at = c.End
	}
	out.WriteString(escapePlain(string(r[at:])))
	return out.String()
}

func escapePlain(s string) string {
	s = textEscaper.Replace(s)
	s = citeAt.ReplaceAllString(s, `$1\@`)
	return syntax.MarkBrackets(entity.ReplaceAllString(s, `\&$1`))
}

var (
	entity = regexp.MustCompile(`&(#?[a-zA-Z0-9]+;)`)
	citeAt = regexp.MustCompile(`(^|[^\p{L}\p{N}])@`) // pandoc's @key citation
)

// lineStart matches what would start a block at a line's start.
var lineStart = regexp.MustCompile(`^( *)(#|>|[-+] |\+$|=+ *$|-+ *$|\d+[.)]( |$)|:::|\. \. \.)`)

// escapeLines keeps a paragraph's lines from starting a block, and drops
// the spaces they start with.
func escapeLines(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		l = strings.TrimLeft(l, " \t")
		if m := lineStart.FindStringSubmatchIndex(l); m != nil {
			start := m[4]
			if l[start] >= '0' && l[start] <= '9' {
				for start < len(l) && l[start] >= '0' && l[start] <= '9' {
					start++
				}
			}
			l = l[:start] + `\` + l[start:]
		}
		lines[i] = l
	}
	return strings.Join(lines, "\n")
}

// subSup is ~sub~ or ^super^ when it holds plain text on one line;
// else (a link, emphasis: ^[x](u)^ would read as pandoc's inline note
// ^[…], and ^…^ holds text only) <sub>…</sub> or <sup>…</sup> around
// the Markdown, which pandoc and GitHub read.
func (mw *mdWriter) subSup(in model.Inline) string {
	mark, tag := "^", "sup"
	if in.Kind == model.Sub {
		mark, tag = "~", "sub"
	}
	plain := len(in.Children) > 0
	for _, c := range in.Children {
		plain = plain && c.Kind == model.Text && !strings.ContainsAny(c.Text, "\n\t")
	}
	if plain {
		return delimit(mark, strings.ReplaceAll(mw.inlines(in.Children), " ", `\ `))
	}
	return "<" + tag + ">" + mw.inlines(in.Children) + "</" + tag + ">"
}
