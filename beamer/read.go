package beamer

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/internal/assets"
	"github.com/LaPingvino/inquire/model"
)

// PreambleFile is where an import keeps the preamble (the text before
// \begin{document}); Beamer output writes it back as it was.
const PreambleFile = "passthrough/beamer-preamble.tex"

// ImportFile reads a Beamer file; pictures beside it go into assets/.
func ImportFile(path string) (*bundle.Bundle, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return importText(string(data), assets.Beside(filepath.Dir(path)))
}

// Import reads Beamer source into a slides bundle.
func Import(src string) (*bundle.Bundle, error) { return importText(src, nil) }

// ImportWith is Import, the pictures the text names read through asset
// (by their relative path) into the bundle's assets/.
func ImportWith(src string, asset func(name string) ([]byte, bool)) (*bundle.Bundle, error) {
	return importText(src, asset)
}

func importText(src string, asset assets.ReadFunc) (*bundle.Bundle, error) {
	src = strings.ReplaceAll(src, "\r\n", "\n")
	preamble, body := "", src
	if i := strings.Index(src, `\begin{document}`); i >= 0 {
		preamble, body = src[:i], src[i+len(`\begin{document}`):]
		if j := strings.Index(body, `\end{document}`); j >= 0 {
			body = body[:j]
		}
	}
	b := bundle.New("slides")
	r := &reader{meta: map[string]string{}}
	r.readMeta(preamble)
	b.Meta.Title = plain(r.meta["title"])
	b.Meta.Author = plain(r.meta["author"])
	b.Meta.Date = plain(r.meta["date"])
	r.frameLevel = 2
	if strings.Contains(body, `\subsection`) {
		r.frameLevel = 3
	}
	b.Meta.SlideLevel = r.frameLevel
	bs := r.document(body)
	bs = append(bs, r.footnotes...)
	assets.Gather(bs, asset, b.Files)
	if strings.TrimSpace(preamble) != "" {
		b.Files[PreambleFile] = []byte(preamble)
	}
	b.Content = djot.Write(bs)
	b.Reparse()
	return b, nil
}

type reader struct {
	meta       map[string]string
	frameLevel int
	footnotes  []*model.Block
	titled     bool // a title page was read
	frames     int
}

func plain(latex string) string { return strings.TrimSpace(model.PlainText(inlines(latex, nil))) }

// readMeta finds \title, \subtitle, \author, \date, \institute in the
// preamble (or the body).
func (r *reader) readMeta(s string) {
	for _, name := range []string{"title", "subtitle", "author", "date", "institute"} {
		k := strings.Index(s, `\`+name)
		for k >= 0 {
			after := k + 1 + len(name)
			if after < len(s) && isLetter(s[after]) {
				nk := strings.Index(s[after:], `\`+name)
				if nk < 0 {
					break
				}
				k = after + nk
				continue
			}
			_, n, _ := bracket(s, after, '[')
			if v, _, ok := group(s, n); ok {
				r.meta[name] = v
			}
			break
		}
	}
}

// document reads the body between \begin{document} and \end{document}:
// frames, sections, a title page; anything else is raw LaTeX between
// slides.
//
//nolint:gocyclo,funlen // one case a top-level construct
func (r *reader) document(s string) []*model.Block {
	var out []*model.Block
	var raw strings.Builder
	flushRaw := func() {
		if t := strings.TrimSpace(raw.String()); t != "" {
			b := &model.Block{Kind: model.Code, Lang: "=latex", Text: t + "\n"}
			b.Attr.Set("outside", "slide")
			out = append(out, b)
		}
		raw.Reset()
	}
	i := 0
	for i < len(s) {
		c := s[i]
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' {
			raw.WriteByte(c) // indentation: what follows decides
			i++
			continue
		}
		if c != '\\' {
			end := lineEnd(s, i)
			if c == '%' || strings.TrimSpace(s[i:end]) != "" {
				raw.WriteString(s[i:end] + "\n")
			}
			i = end + 1
			continue
		}
		if env, n, ok := beginAt(s, i); ok && env == "frame" {
			end, next, ok := envEnd(s, n, "frame")
			if !ok {
				end, next = len(s), len(s)
			}
			flushRaw()
			out = append(out, r.frame(s[n:end])...)
			i = next
			continue
		}
		name, n := command(s, i)
		switch name {
		case "frame":
			if inner, next, ok := group(s, n); ok {
				flushRaw()
				out = append(out, r.frame(inner)...)
				i = next
				continue
			}
		case "section", "section*", "subsection", "subsection*", "subsubsection", "subsubsection*":
			_, m, _ := bracket(s, n, '[')
			if title, next, ok := group(s, m); ok {
				flushRaw()
				level := map[string]int{"section": 1, "subsection": 2, "subsubsection": 3}[strings.TrimSuffix(name, "*")]
				h := &model.Block{Kind: model.Heading, Level: level, Inlines: inlines(title, r)}
				if strings.HasSuffix(name, "*") {
					h.Attr.Classes = append(h.Attr.Classes, "unnumbered")
				}
				out = append(out, h)
				i = next
				continue
			}
		case "titlepage", "maketitle":
			flushRaw()
			out = append(out, r.titleSlide()...)
			i = n
			continue
		case "title", "subtitle", "author", "date", "institute":
			r.readMeta(s[i:])
		}
		next := args(s, n)
		raw.WriteString(s[i:next])
		if next < len(s) && s[next] == '\n' {
			raw.WriteByte('\n')
			next++
		}
		i = next
	}
	flushRaw()
	return out
}

// titleSlide is the title page: a heading with master=Title, the
// subtitle, and author and date.
func (r *reader) titleSlide() []*model.Block {
	r.titled = true
	h := &model.Block{Kind: model.Heading, Level: 1, Inlines: inlines(r.meta["title"], r)}
	if len(h.Inlines) == 0 {
		h.Inlines = []model.Inline{model.T("Title")}
	}
	h.Attr.Set("master", "Title")
	out := []*model.Block{h}
	if st := r.meta["subtitle"]; st != "" {
		out = append(out, &model.Block{Kind: model.Para, Attr: model.Attr{Classes: []string{"Subtitle"}}, Inlines: inlines(st, r)})
	}
	var by []string
	for _, k := range []string{"author", "date"} {
		if v := plain(r.meta[k]); v != "" {
			by = append(by, v)
		}
	}
	if len(by) > 0 {
		out = append(out, &model.Block{Kind: model.Para, Inlines: []model.Inline{model.T(strings.Join(by, " · "))}})
	}
	return out
}

// titlePage reads a frame that is the title page: \titlepage (or
// \maketitle) and what the frame holds besides it (its notes).
func (r *reader) titlePage(body string) ([]*model.Block, bool) {
	for _, cmd := range []string{`\titlepage`, `\maketitle`} {
		rest, ok := strings.CutPrefix(strings.TrimSpace(body), cmd)
		if ok && (rest == "" || !isLetter(rest[0])) {
			return append(r.titleSlide(), r.blocks(rest)...), true
		}
	}
	return nil, false
}

// frame reads a frame's \begin{frame} arguments and body: a heading
// (or a break for an untitled frame) and the body's blocks.
func (r *reader) frame(s string) []*model.Block {
	i := 0
	_, i, _ = bracket(s, i, '<')
	opts, i, _ := bracket(s, i, '[')
	title, i2, hasTitle := group(s, i)
	if hasTitle && !strings.Contains(s[i:i2], "\n\n") {
		i = i2
	} else {
		hasTitle = false
	}
	body := s[i:]
	if bs, ok := r.titlePage(body); ok {
		return bs
	}
	var attr model.Attr
	incremental := false
	var keep []string
	for _, o := range strings.Split(opts, ",") {
		switch o = strings.TrimSpace(o); o {
		case "":
		case "fragile":
			attr.Set("fragile", "true")
		case "<+->", "<+-| alert@+>":
			incremental = true
		default:
			if l, ok := strings.CutPrefix(o, "label="); ok && strings.TrimSpace(l) != "" {
				attr.ID = strings.TrimSpace(l) // \hyperlink's target; the option stays for the writer
			}
			keep = append(keep, o)
		}
	}
	if len(keep) > 0 {
		attr.Set("frame-options", strings.Join(keep, ","))
	}
	bs := r.blocks(body)
	if hasCode(bs) {
		attr.Delete("fragile") // the writer makes a frame with code fragile
	}
	var head *model.Block
	if k := indexTitle(bs); k >= 0 {
		head, bs = bs[k], append(bs[:k:k], bs[k+1:]...)
	}
	if head == nil && hasTitle {
		head = &model.Block{Kind: model.Heading, Inlines: inlines(title, r)}
	}
	if incremental {
		markIncremental(bs)
	}
	r.frames++
	first := r.frames == 1 && !r.titled
	if head == nil {
		if first {
			attr.Set("master", "Content")
		}
		return append([]*model.Block{{Kind: model.Break, Attr: attr}}, bs...)
	}
	head.Level, head.Attr = r.frameLevel, attr
	if first {
		head.Attr.Set("master", "Content")
	}
	return append([]*model.Block{head}, bs...)
}

// indexTitle is where \frametitle's heading is among a frame's blocks.
func indexTitle(bs []*model.Block) int {
	for k, b := range bs {
		if b.Kind == model.Heading && b.Attr.Get("frametitle") == "true" {
			b.Attr = model.Attr{}
			return k
		}
	}
	return -1
}

func markIncremental(bs []*model.Block) {
	model.Walk(bs, func(b, _ *model.Block) bool {
		if b.Kind == model.List && !b.Attr.HasClass("incremental") {
			b.Attr.Classes = append(b.Attr.Classes, "incremental")
		}
		return b.Kind != model.List
	})
}

func (r *reader) footnote(text string) string {
	label := "fn" + strconv.Itoa(len(r.footnotes)+1)
	r.footnotes = append(r.footnotes, &model.Block{Kind: model.Footnote, Label: label, Children: r.blocks(text)})
	return label
}

func hasCode(bs []*model.Block) bool {
	found := false
	model.Walk(bs, func(b, _ *model.Block) bool {
		found = found || b.Kind == model.Code && !strings.HasPrefix(b.Lang, "=")
		return true
	})
	return found
}
