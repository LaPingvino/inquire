package markdown

import (
	"regexp"
	"strings"

	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/syntax"
)

// inlines is inlines as Markdown text.
//
//nolint:gocyclo // one case a kind of inline
func (mw *mdWriter) inlines(ins []model.Inline) string {
	var sb strings.Builder
	for _, in := range ins {
		switch in.Kind {
		case model.Text:
			sb.WriteString(escapeText(in.Text))
		case model.SoftBreak:
			sb.WriteString("\n")
		case model.HardBreak:
			sb.WriteString("\\\n")
		case model.Emph:
			sb.WriteString(delimit("*", mw.inlines(in.Children)))
		case model.Strong:
			sb.WriteString(delimit("**", mw.inlines(in.Children)))
		case model.Strike:
			sb.WriteString(delimit("~~", mw.inlines(in.Children)))
		case model.Sub, model.Sup:
			sb.WriteString(mw.subSup(in))
		case model.CodeSpan:
			sb.WriteString(codeSpan(in.Text) + mw.inlineAttr(in.Attr))
		case model.RawInline:
			if in.URL == "html" || in.URL == "markdown" {
				sb.WriteString(in.Text)
			} else {
				sb.WriteString(codeSpan(in.Text) + "{=" + in.URL + "}")
			}
		case model.Link:
			sb.WriteString(mw.link(in))
		case model.Image:
			sb.WriteString("!" + mw.target("["+escapeText(in.Text)+"]", in) + imageAttr(in.Attr))
		case model.Span:
			sb.WriteString(mw.span(in))
		case model.NoteRef:
			sb.WriteString("[^" + in.Text + "]")
		case model.Field:
			if v, ok := mw.b.Field(in.Text); ok {
				sb.WriteString(escapeText(v))
			} else {
				sb.WriteString(escapeText("{{" + in.Text + "}}"))
			}
		default:
			sb.WriteString(mw.change(in))
		}
	}
	return sb.String()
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
		if show {
			return "{>>" + escapeText(in.Text) + mw.inlines(in.Children) + "<<}"
		}
	}
	return ""
}

func (mw *mdWriter) span(in model.Inline) string {
	inner := mw.inlines(in.Children)
	if !mw.opt.Attributes || in.Attr.Empty() {
		return inner
	}
	return "[" + inner + "]" + in.Attr.String()
}

func (mw *mdWriter) link(in model.Inline) string {
	text := mw.inlines(in.Children)
	if model.PlainText(in.Children) == in.URL && in.Title == "" && in.Attr.Empty() && autoLinkable.MatchString(in.URL) {
		return "<" + in.URL + ">"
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
var textEscaper = strings.NewReplacer(`\`, `\\`, "*", `\*`, "_", `\_`, "`", "\\`", "[", `\[`, "]", `\]`,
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
	return entity.ReplaceAllString(s, `\&$1`)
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
