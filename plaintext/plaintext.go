// Package plaintext writes a document as plain text: headings,
// paragraphs and list items with a blank line between, quotes indented,
// a table's cells by tabs, links' targets after their text, footnotes
// numbered at the end. Shown is the text a web page of the document
// shows instead (a preview's, to compare with what was imported).
package plaintext

import (
	"fmt"
	"io"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/model"
)

// Options are how Write writes.
type Options struct {
	// ShowChanges keeps tracked deletions (else changes are accepted);
	// comments are left out either way
	ShowChanges bool
}

// Write writes the document as plain text.
func Write(b *bundle.Bundle, w io.Writer, opt Options) error {
	_, err := io.WriteString(w, text(b, b.Doc, false, opt))
	return err
}

// Plain is a document's blocks as plain text (Write's).
func Plain(d *model.Doc) string { return text(nil, d, false, Options{}) }

// Shown is the text a web page of the document shows, block by block
// with a blank line between (as a browser finds text, in one block):
// Plain without what the page does not show as text (a link's target,
// a list's marks, footnotes and their marks), a table's cells apart.
func Shown(d *model.Doc) string { return text(nil, d, true, Options{}) }

type writer struct {
	b     *bundle.Bundle // for fields' values (nil: as written)
	shown bool
	opt   Options
	notes map[string]*model.Block
	queue []*model.Block // the notes referred to, in order
	num   map[string]int
}

//nolint:gocyclo // one walk over the blocks and then their notes, kind by kind
func text(b *bundle.Bundle, d *model.Doc, shown bool, opt Options) string {
	tw := &writer{b: b, shown: shown, opt: opt, notes: map[string]*model.Block{}, num: map[string]int{}}
	model.Walk(d.Blocks, func(bl, _ *model.Block) bool {
		if bl.Kind == model.Footnote {
			tw.notes[bl.Label] = bl
		}
		return true
	})
	var out strings.Builder
	tw.blocks(&out, d.Blocks, "")
	for i := 0; i < len(tw.queue); i++ { // (notes in notes after them)
		var sub strings.Builder
		tw.blocks(&sub, tw.queue[i].Children, "")
		fmt.Fprintf(&out, "[%d] %s\n", i+1, strings.TrimSpace(sub.String()))
	}
	return strings.TrimRight(out.String(), "\n") + "\n"
}

//nolint:gocyclo,funlen // one case a kind of block
func (tw *writer) blocks(out *strings.Builder, bs []*model.Block, indent string) {
	line := func(s string) {
		for _, l := range strings.Split(s, "\n") {
			out.WriteString(strings.TrimRight(indent+l, " ") + "\n")
		}
		out.WriteString("\n")
	}
	for _, bl := range bs {
		switch bl.Kind {
		case model.Para, model.Heading:
			line(tw.inlines(bl.Inlines))
		case model.Quote:
			tw.blocks(out, bl.Children, indent+"    ")
		case model.Div:
			if bl.Attr.Style() != "notes" { // a slide's speaker notes are not shown
				tw.blocks(out, bl.Children, indent)
			}
		case model.List:
			for i, it := range bl.Children {
				mark := "- "
				if bl.Ordered {
					n := bl.Start
					if n == 0 && bl.Number == model.Decimal {
						n = 1
					}
					mark = model.ListMark(bl, n+i) + " "
				} else if c := bl.Attr.Get("bullet"); c != "" && bl.Attr.Get("bullet-font") == "" {
					mark = c + " "
				}
				if tw.shown {
					mark = ""
				}
				var sub strings.Builder
				tw.blocks(&sub, it.Children, "")
				item := strings.TrimSpace(sub.String())
				line(mark + strings.ReplaceAll(item, "\n", "\n"+strings.Repeat(" ", len(mark))))
			}
		case model.Code:
			if !strings.HasPrefix(bl.Lang, "=") { // raw content for another format
				line(strings.TrimRight(bl.Text, "\n"))
			}
		case model.Break:
			line("* * *")
		case model.Table:
			for _, row := range bl.Rows {
				var cells []string
				for _, c := range row {
					cells = append(cells, tw.inlines(c))
				}
				if tw.shown {
					out.WriteString(strings.Join(cells, "\n\n") + "\n\n")
					continue
				}
				out.WriteString(indent + strings.Join(cells, "\t") + "\n")
			}
			out.WriteString("\n")
		}
		// footnotes print at the end; raw blocks and pauses not at all
	}
}

// inlines is a paragraph's text: spaces collapsed, a hard break a line
// break.
func (tw *writer) inlines(ins []model.Inline) string {
	var b strings.Builder
	tw.walk(&b, ins)
	lines := strings.Split(b.String(), "\n")
	for i, l := range lines {
		lines[i] = strings.Join(strings.Fields(l), " ")
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

//nolint:gocyclo // one case a kind of inline
func (tw *writer) walk(b *strings.Builder, ins []model.Inline) {
	for _, in := range ins {
		switch in.Kind {
		case model.Text, model.CodeSpan:
			b.WriteString(in.Text)
		case model.SoftBreak:
			b.WriteString(" ")
		case model.HardBreak:
			b.WriteString("\n")
		case model.Image:
			b.WriteString(in.Text) // its alt text
		case model.Field:
			if v, ok := tw.field(in.Text); ok {
				b.WriteString(v)
			} else {
				b.WriteString("{{" + in.Text + "}}")
			}
		case model.NoteRef:
			if tw.shown {
				continue
			}
			n, ok := tw.num[in.Text]
			if !ok {
				note := tw.notes[in.Text]
				if note == nil {
					b.WriteString("[^" + in.Text + "]")
					continue
				}
				tw.queue = append(tw.queue, note)
				n = len(tw.queue)
				tw.num[in.Text] = n
			}
			fmt.Fprintf(b, "[%d]", n)
		case model.Link:
			var inner strings.Builder
			tw.walk(&inner, in.Children)
			b.WriteString(inner.String())
			if !tw.shown && in.URL != "" && in.URL != strings.TrimSpace(inner.String()) {
				b.WriteString(" (" + in.URL + ")")
			}
		case model.Delete:
			if tw.opt.ShowChanges {
				tw.walk(b, in.Children)
			}
		case model.Comment, model.RawInline:
		default:
			tw.walk(b, in.Children)
		}
	}
}

func (tw *writer) field(name string) (string, bool) {
	if tw.b == nil {
		return "", false
	}
	return tw.b.Field(name)
}
