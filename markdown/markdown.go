// Package markdown reads Markdown into InQuire's content model
// (docs/DESIGN.md §9.2): CommonMark with tables, strikethrough and
// footnotes (through goldmark), YAML-style front matter, and the slide
// conventions of pandoc and Marp: `---` slide breaks, `::: notes`,
// `. . .` pauses, `::: incremental`, `::: columns`, `<!-- … -->` comments
// as speaker notes (Marp directive comments excepted), attribute lines
// `{.incremental}`. Markdown with none of these imports as a document.
package markdown

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/internal/assets"
	"github.com/LaPingvino/inquire/model"
)

// ImportFile reads a Markdown file; the pictures it names beside it go
// into the bundle's assets/.
func ImportFile(path string) (*bundle.Bundle, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return importText(string(data), assets.Beside(filepath.Dir(path)))
}

// Import reads Markdown text into a bundle (kind "slides" when it uses
// slide conventions or its front matter says so, else "document").
func Import(src string) (*bundle.Bundle, error) { return importText(src, nil) }

// ImportWith is Import, the pictures the text names read through asset
// (by their relative path) into the bundle's assets/.
func ImportWith(src string, asset func(name string) ([]byte, bool)) (*bundle.Bundle, error) {
	return importText(src, asset)
}

func importText(src string, asset assets.ReadFunc) (*bundle.Bundle, error) {
	fm, body := frontMatter(src)
	pre := prepass(body)
	marp := fm["marp"] == "true"
	slides := marp || pre.slides || fm["kind"] == "slides" || fm["slide-level"] != "" || fm["headingdivider"] != ""
	kind := "document"
	if slides {
		kind = "slides"
	}
	b := bundle.New(kind)
	b.Meta.Title, b.Meta.Author, b.Meta.Date, b.Meta.Lang = fm["title"], fm["author"], fm["date"], fm["lang"]
	b.Meta.Bibliography, b.Meta.CSL = fm["bibliography"], fm["csl"]
	for _, k := range []string{"slide-level", "headingdivider"} {
		if n, err := strconv.Atoi(fm[k]); err == nil && n > 0 {
			b.Meta.SlideLevel = n
		}
	}
	if marp && b.Meta.SlideLevel == 0 {
		b.Meta.SlideLevel = -1 // Marp breaks at --- only
	}
	bs := pre.convert(slides)
	if slides && !marp && b.Meta.Title != "" && !hasTitleSlide(bs) {
		bs = append(titleSlide(b.Meta), bs...)
	}
	assets.Gather(bs, asset, b.Files)
	b.Content = djot.Write(bs)
	b.Reparse()
	return b, nil
}

// hasTitleSlide reports whether a deck has its title slide already (a
// heading on the Title master, as InQuire writes it).
func hasTitleSlide(bs []*model.Block) bool {
	for _, bl := range bs {
		if bl.Kind == model.Heading && bl.Attr.Get("master") == "Title" {
			return true
		}
	}
	return false
}

// titleSlide is pandoc's title slide from the metadata.
func titleSlide(m bundle.Meta) []*model.Block {
	h := &model.Block{Kind: model.Heading, Level: 1, Inlines: []model.Inline{model.T(m.Title)}}
	h.Attr.Set("master", "Title")
	out := []*model.Block{h}
	var by []string
	for _, s := range []string{m.Author, m.Date} {
		if s != "" {
			by = append(by, s)
		}
	}
	if len(by) > 0 {
		out = append(out, &model.Block{Kind: model.Para, Inlines: []model.Inline{model.T(strings.Join(by, " · "))}})
	}
	return out
}

// frontMatter reads a leading YAML-style block between --- lines: flat
// key: value pairs, and lists of values joined by ", ". Keys are lower
// case.
func frontMatter(src string) (map[string]string, string) {
	fm := map[string]string{}
	src = strings.TrimPrefix(src, "\ufeff")
	if !strings.HasPrefix(src, "---\n") && !strings.HasPrefix(src, "---\r\n") {
		return fm, src
	}
	lines := strings.SplitAfter(src, "\n")
	end := -1
	for i := 1; i < len(lines); i++ {
		if t := strings.TrimSpace(lines[i]); t == "---" || t == "..." {
			end = i
			break
		}
	}
	if end < 0 {
		return fm, src
	}
	key := ""
	for _, l := range lines[1:end] {
		t := strings.TrimRight(l, "\r\n")
		if item, ok := strings.CutPrefix(strings.TrimSpace(t), "- "); ok && key != "" {
			v := unquote(item)
			if fm[key] != "" {
				v = fm[key] + ", " + v
			}
			fm[key] = v
			continue
		}
		k, v, ok := strings.Cut(t, ":")
		if !ok || strings.HasPrefix(t, " ") || strings.HasPrefix(t, "#") {
			continue
		}
		key = strings.ToLower(strings.TrimSpace(k))
		fm[key] = unquote(strings.TrimSpace(v))
	}
	return fm, strings.Join(lines[end+1:], "")
}

func unquote(s string) string {
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		if u, err := strconv.Unquote(s); err == nil {
			return u
		}
		return s[1 : len(s)-1]
	}
	if len(s) >= 2 && s[0] == '\'' && s[len(s)-1] == '\'' {
		return strings.ReplaceAll(s[1:len(s)-1], "''", "'")
	}
	return s
}

// A marker is a line the prepass took out of the Markdown and replaced
// by a placeholder paragraph.
type marker struct {
	kind string // "open", "close", "pause", "attr"
	attr model.Attr
}

type prepared struct {
	text    string
	markers []marker
	slides  bool // slide conventions seen
}

var (
	divLine   = regexp.MustCompile(`^(:{3,})[ \t]*(?:([\p{L}\p{N}_-]+)[ \t]*)?(\{.*\})?[ \t]*$`)
	pauseLine = regexp.MustCompile(`^\. \. \.[ \t]*$`)
	fenceLine = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})")
	markRE    = regexp.MustCompile(`^QUIREMARK(\d+)Q$`)
)

var slideDivs = map[string]bool{"notes": true, "incremental": true, "nonincremental": true, "columns": true, "column": true}

// prepass replaces the lines goldmark does not know (fenced divs,
// pauses, attribute lines) by placeholder paragraphs, outside code.
func prepass(src string) *prepared {
	p := &prepared{}
	var out strings.Builder
	fence := ""
	depth := 0
	mark := func(m marker) {
		fmt.Fprintf(&out, "\nQUIREMARK%dQ\n\n", len(p.markers))
		p.markers = append(p.markers, m)
	}
	for _, l := range strings.SplitAfter(src, "\n") {
		t := strings.TrimRight(l, "\r\n")
		if fence != "" {
			if strings.HasPrefix(strings.TrimSpace(t), fence) && strings.Trim(strings.TrimSpace(t), fence[:1]) == "" {
				fence = ""
			}
			out.WriteString(l)
			continue
		}
		if m := fenceLine.FindStringSubmatch(t); m != nil {
			fence = m[1]
			out.WriteString(l)
			continue
		}
		if m := divLine.FindStringSubmatch(t); m != nil {
			if m[2] == "" && m[3] == "" {
				if depth > 0 {
					depth--
					mark(marker{kind: "close"})
					continue
				}
			} else if a, ok := divAttr(m[2], m[3]); ok {
				depth++
				p.slides = p.slides || slideDivs[a.Style()]
				mark(marker{kind: "open", attr: a})
				continue
			}
		}
		if pauseLine.MatchString(t) {
			p.slides = true
			mark(marker{kind: "pause"})
			continue
		}
		if tt := strings.TrimSpace(t); strings.HasPrefix(tt, "{") && strings.HasSuffix(tt, "}") {
			if a, format, n, ok := djot.ParseAttr(tt); ok && format == "" && n == len(tt) {
				p.slides = p.slides || a.HasClass("incremental")
				mark(marker{kind: "attr", attr: a})
				continue
			}
		}
		out.WriteString(l)
	}
	for ; depth > 0; depth-- {
		mark(marker{kind: "close"})
	}
	p.text = out.String()
	return p
}

// divAttr is a fenced div's opening: `::: name {attrs}` or `::: {attrs}`.
func divAttr(name, attrs string) (model.Attr, bool) {
	var a model.Attr
	if attrs != "" {
		x, format, n, ok := djot.ParseAttr(attrs)
		if !ok || format != "" || n != len(attrs) {
			return a, false
		}
		a = x
	}
	if name != "" {
		a.Classes = append([]string{name}, a.Classes...)
	}
	return a, true
}

func newParser() goldmark.Markdown {
	return goldmark.New(
		goldmark.WithExtensions(extension.Table, extension.Strikethrough, extension.Footnote),
		goldmark.WithParserOptions(parser.WithAttribute(), parser.WithInlineParsers(util.Prioritized(subSupParser{}, 450))),
	)
}

// Blocks reads Markdown (without front matter) into blocks; slides makes
// HTML comments speaker notes.
func Blocks(src string, slides bool) []*model.Block { return prepass(src).convert(slides) }

// convert parses the prepared text and builds the blocks, nesting divs
// at the markers.
func (p *prepared) convert(slides bool) []*model.Block {
	src := []byte(p.text)
	doc := newParser().Parser().Parse(text.NewReader(src))
	c := &conv{src: src, slides: slides, notes: map[int]string{}}
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if fn, ok := n.(*east.Footnote); ok && entering {
			c.notes[fn.Index] = string(fn.Ref)
		}
		return ast.WalkContinue, nil
	})
	type frame struct {
		div *model.Block
		out []*model.Block
	}
	stack := []*frame{{}}
	var pending *model.Attr
	add := func(bs ...*model.Block) {
		top := stack[len(stack)-1]
		for _, b := range bs {
			if pending != nil {
				b.Attr = mergeAttr(*pending, b.Attr)
				pending = nil
			}
			top.out = append(top.out, b)
		}
	}
	for n := doc.FirstChild(); n != nil; n = n.NextSibling() {
		if m, ok := p.markerOf(n, src); ok {
			switch m.kind {
			case "open":
				d := &model.Block{Kind: model.Div, Attr: m.attr}
				if pending != nil {
					d.Attr = mergeAttr(*pending, d.Attr)
					pending = nil
				}
				stack = append(stack, &frame{div: d})
			case "close":
				if len(stack) > 1 {
					top := stack[len(stack)-1]
					stack = stack[:len(stack)-1]
					top.div.Children = top.out
					add(top.div)
				}
			case "pause":
				add(&model.Block{Kind: model.Pause})
			case "attr":
				a := m.attr
				if pending != nil {
					a = mergeAttr(*pending, a)
				}
				pending = &a
			}
			continue
		}
		add(c.block(n)...)
	}
	for len(stack) > 1 {
		top := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		top.div.Children = top.out
		stack[len(stack)-1].out = append(stack[len(stack)-1].out, top.div)
	}
	finish(stack[0].out)
	return stack[0].out
}

func (p *prepared) markerOf(n ast.Node, src []byte) (marker, bool) {
	para, ok := n.(*ast.Paragraph)
	if !ok || para.Lines().Len() != 1 {
		return marker{}, false
	}
	seg := para.Lines().At(0)
	m := markRE.FindStringSubmatch(strings.TrimSpace(string(seg.Value(src))))
	if m == nil {
		return marker{}, false
	}
	i, _ := strconv.Atoi(m[1])
	if i >= len(p.markers) {
		return marker{}, false
	}
	return p.markers[i], true
}

// mergeAttr adds b's attributes to a's (b's id and values win).
func mergeAttr(a, b model.Attr) model.Attr {
	out := model.Attr{Classes: append(append([]string{}, a.Classes...), b.Classes...), ID: a.ID, KV: append([]model.KV{}, a.KV...)}
	if b.ID != "" {
		out.ID = b.ID
	}
	for _, kv := range b.KV {
		out.Set(kv.Key, kv.Value)
	}
	return out
}
