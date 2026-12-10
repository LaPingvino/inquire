package typeset

import (
	"regexp"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/images"
	"github.com/LaPingvino/inquire/markdown"
	"github.com/LaPingvino/inquire/model"
)

// FromMarkdown is a test's document: Markdown read by InQuire's reader
// and put into boxes without looks (the typesetter's defaults), its
// pictures' files read through pics (none: none read), its first heading
// of level 1 its title. A paragraph starting with entryMark is a
// bibliography's entry, with a hanging indent. (render does this for
// InQuire: a test of the typesetter wants its own defaults.)
func FromMarkdown(md string, pics ...*images.Loader) *Doc {
	l := &testLowering{notes: map[string]*model.Block{}, lowered: map[string][]*Block{}}
	if len(pics) > 0 {
		l.pics = pics[0]
	}
	bs := markdown.Blocks(md, false)
	model.Walk(bs, func(b, _ *model.Block) bool {
		if b.Kind == model.Footnote {
			l.notes[b.Label] = b
		}
		return true
	})
	d := &Doc{Blocks: l.blocks(bs)}
	for _, b := range d.Blocks {
		if b.Kind == Heading && b.Level == 1 {
			d.Title = spansText(b.Spans)
			break
		}
	}
	return d
}

// entryMark starts a bibliography's entry (cite.EntryMark).
const entryMark = "\u2063"

type testLowering struct {
	notes   map[string]*model.Block
	lowered map[string][]*Block // the notes, lowered once
	pics    *images.Loader
}

func (l *testLowering) blocks(bs []*model.Block) []*Block {
	var out []*Block
	for _, b := range bs {
		out = append(out, l.block(b)...)
	}
	return out
}

func (l *testLowering) block(b *model.Block) []*Block {
	switch b.Kind {
	case model.Para:
		pb := &Block{Kind: Para, Spans: l.spans(b.Inlines, Span{})}
		if len(pb.Spans) > 0 && strings.HasPrefix(pb.Spans[0].Text, entryMark) {
			pb.Spans[0].Text = strings.TrimPrefix(pb.Spans[0].Text, entryMark)
			if pb.Spans[0].Text == "" {
				pb.Spans = pb.Spans[1:]
			}
			pb.Look = &Look{IndentLeft: 2 * indentStp, IndentFirst: -2 * indentStp}
		}
		return []*Block{pb}
	case model.Heading:
		return []*Block{{Kind: Heading, Level: b.Level, ID: b.ID(), Spans: l.spans(b.Inlines, Span{})}}
	case model.List:
		lb := &Block{Kind: List, Ordered: b.Ordered, Start: b.Start}
		for _, it := range b.Children {
			lb.Children = append(lb.Children, &Block{Kind: Item, Children: l.blocks(it.Children)})
		}
		return []*Block{lb}
	case model.Quote:
		return []*Block{{Kind: Quote, Children: l.blocks(b.Children)}}
	case model.Div:
		return l.blocks(b.Children)
	case model.Code:
		if strings.HasPrefix(b.Lang, "=") {
			return nil
		}
		return []*Block{{Kind: Code, Text: b.Text}}
	case model.Table:
		t := &Block{Kind: Table, Headless: !b.Header}
		for _, row := range b.Rows {
			var cells [][]Span
			for _, c := range row {
				cells = append(cells, l.spans(c, Span{}))
			}
			t.Rows = append(t.Rows, cells)
		}
		return []*Block{t}
	case model.Break:
		return []*Block{{Kind: Rule}}
	}
	return nil
}

//nolint:gocyclo // one case a kind of inline
func (l *testLowering) spans(ins []model.Inline, f Span) []Span {
	var out []Span
	text := func(s string) {
		g := f
		g.Text = s
		out = append(out, g)
	}
	for _, in := range ins {
		g := f
		switch in.Kind {
		case model.Text:
			text(in.Text)
		case model.SoftBreak:
			text(" ")
		case model.HardBreak:
			out = append(out, Span{Break: true})
		case model.CodeSpan:
			g.Code, g.Text = true, in.Text
			out = append(out, g)
		case model.Emph:
			g.Italic = true
			out = append(out, l.spans(in.Children, g)...)
		case model.Strong:
			g.Bold = true
			out = append(out, l.spans(in.Children, g)...)
		case model.Strike:
			g.Strike = true
			out = append(out, l.spans(in.Children, g)...)
		case model.Link:
			g.Link = in.URL
			out = append(out, l.spans(in.Children, g)...)
		case model.Image:
			img := &Image{Src: in.URL, Alt: in.Text, Title: in.Title}
			if l.pics != nil {
				if p := l.pics.Load(in.URL); p != nil && p.Err == nil {
					img.Data = p.Data
				}
			}
			out = append(out, Span{Text: in.Text, Link: f.Link, Image: img})
		case model.NoteRef:
			if n := l.notes[in.Text]; n != nil {
				if l.lowered[in.Text] == nil {
					l.lowered[in.Text] = l.blocks(n.Children)
				}
				out = append(out, Span{Note: l.lowered[in.Text]})
			}
		case model.Comment, model.RawInline, model.Delete:
		default:
			out = append(out, l.spans(in.Children, f)...)
		}
	}
	return out
}

// pdfMissing is Missing of the document's text, in its language.
func (d *Doc) pdfMissing(f PDFFonts) string { return Missing(d.text(), d.Lang, f) }

// story is a short text of our own with what a story draft has.
const story = `# The Lighthouse Keeper

## One

The wind came in from the *west*, and the rain followed it **hard and grey**.
Nobody went out that night.[^1]

He kept three things:

- a brass compass
- a letter from his *sister*
  1. read once
  2. read twice
- a key

> The sea gives back what it takes,
> said his mother, *always*.

## Two

1. Climb the stairs.
2. Light the lamp.

See [the harbour](https://example.org/harbour) at ***dawn***.

[^1]: Not even the fishermen.
`

// collapse is a loop now; it does what the regexp `[ \t\r\n]+` → " " did.
func TestCollapseAsBefore(t *testing.T) {
	re := regexp.MustCompile(`[ \t\r\n]+`)
	for _, s := range []string{"", " ", "a", "a b", "a  b", " a\t\tb\r\nc ", "\n\n", "é  ü\t中", "x \t \n y",
		"a\fb", "ab  "} {
		if got, want := collapse(s), re.ReplaceAllString(s, " "); got != want {
			t.Errorf("collapse(%q) = %q, want %q", s, got, want)
		}
	}
}
