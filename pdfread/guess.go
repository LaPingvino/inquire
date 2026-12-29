package pdfread

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/LaPingvino/inquire/model"
)

// guessed is an untagged PDF's document, its structure guessed from how
// its lines look (proseOf: headings by size or weight, paragraphs by
// spacing and indents, lists by marks; page numbers and running headers
// and footers left out), its pages' lines in reading order (columns
// rebuilt: readingOrder), each picture before the text under it.
func guessed(lay *Layout, files map[string][]byte) []*model.Block {
	pages := make([][]Line, 0, len(lay.Pages))
	var pics []Picture
	for _, p := range lay.Pages {
		pages = append(pages, p.Lines)
		for _, pic := range p.Pictures {
			if !pic.Artifact && pic.Data != nil {
				pics = append(pics, pic)
			}
		}
	}
	byPlace(pics)
	var out []*model.Block
	var list *model.Block
	// a caption block held for the picture it belongs to (above or
	// below it, within half an inch on its page); one no picture
	// claims is a caption paragraph of its own
	var caption *Block
	flushCaption := func() {
		if caption != nil {
			list = nil
			out = append(out, &model.Block{Kind: model.Para,
				Attr:    model.Attr{Classes: []string{"caption"}},
				Inlines: []model.Inline{model.T(unpresent(caption.Text))}})
			caption = nil
		}
	}
	nearCaption := func(p Picture, b *Block) bool {
		return b != nil && b.Page == p.Page &&
			b.Y > p.Box.Top-0.6 && b.Y < p.Box.Bottom+0.6
	}
	picture := func(p Picture, next *Block) bool { // next consumed as its caption
		name := addPicture(files, p)
		if name == "" {
			return false
		}
		list = nil
		img := model.Inline{Kind: model.Image, URL: name}
		consumed := false
		switch {
		case nearCaption(p, caption):
			img.Title = unpresent(caption.Text)
			caption = nil
		case next != nil && next.Role == "caption" && nearCaption(p, next):
			img.Title = unpresent(next.Text)
			consumed = true
		default:
			flushCaption()
		}
		out = append(out, &model.Block{Kind: model.Para, Inlines: []model.Inline{img}})
		return consumed
	}
	blocks := proseOf(pages)
	for i := range blocks {
		b := blocks[i]
		consumed := false
		for len(pics) > 0 && (pics[0].Page < b.Page || pics[0].Page == b.Page && pics[0].Box.Top < b.Y) {
			if picture(pics[0], &b) {
				consumed = true
			}
			pics = pics[1:]
		}
		if consumed {
			continue
		}
		if b.Role == "caption" {
			flushCaption()
			held := b
			caption = &held
			continue
		}
		flushCaption()
		ins := []model.Inline{model.T(unpresent(b.Text))}
		switch {
		case len(b.Rows) > 0:
			list = nil
			out = append(out, tableBlock(b.Rows))
		case b.Heading > 0:
			list = nil
			out = append(out, &model.Block{Kind: model.Heading, Level: min(b.Heading, 6), Inlines: ins})
		case b.List != "":
			n, sep, numbered := number(b.List)
			if list == nil || list.Ordered != numbered {
				list = &model.Block{Kind: model.List, Marker: "-"}
				if numbered {
					list.Ordered, list.Marker = true, sep
					if n != 1 {
						list.Start = n
					}
				}
				out = append(out, list)
			}
			list.Children = append(list.Children, &model.Block{Kind: model.Item,
				Children: []*model.Block{{Kind: model.Para, Inlines: ins}}})
		default:
			list = nil
			if strings.TrimSpace(b.Text) != "" {
				out = append(out, &model.Block{Kind: model.Para, Inlines: ins})
			}
		}
	}
	for _, p := range pics {
		picture(p, nil)
	}
	flushCaption()
	return out
}

// tableBlock is a guessed table's rows as a model table: no header
// is evidenced, so the model's first row is an empty header (as a
// tagged table with no TH cells is read), the rows under it.
func tableBlock(rows [][]string) *model.Block {
	width := 0
	for _, r := range rows {
		width = max(width, len(r))
	}
	tb := &model.Block{Kind: model.Table, Header: true, Align: make([]string, width)}
	tb.Rows = append(tb.Rows, make([][]model.Inline, width))
	for _, r := range rows {
		row := make([][]model.Inline, width)
		for j, c := range r {
			if c != "" {
				row[j] = []model.Inline{model.T(unpresent(c))}
			}
		}
		tb.Rows = append(tb.Rows, row)
	}
	return tb
}

// looks tells a heading by how it is set: larger than the text (its
// level by its size: the sizes larger than the text's, the largest
// first), or, short, in bold (a level under the sized ones).
type looks struct {
	text   float64   // the text's size: most of its letters'
	levels []float64 // the headings' sizes, largest first
}

// looksOf are the looks of a document's lines.
func looksOf(ls []Line) *looks {
	text := bodySize(ls)
	return &looks{text: text, levels: headingSizes(ls, text)}
}

// level is the heading level of a block of lines by their looks (0: not
// a heading): a block of three lines at most and 150 letters, set
// larger than the text, or all bold, not smaller than the text, not
// ending as a sentence or a clause does.
func (k *looks) level(ls []Line) int {
	if len(ls) == 0 || len(ls) > 3 || k.text <= 0 {
		return 0
	}
	n := 0
	var text []string
	for _, l := range ls {
		t := l.Text()
		text = append(text, t)
		n += utf8.RuneCountInString(t)
	}
	size := letterSize(ls)
	if n > 150 {
		return 0
	}
	if size >= k.text*1.15 {
		for i, h := range k.levels {
			if size >= h*0.9 {
				return i + 1
			}
		}
	}
	bold, _ := uniform(ls)
	last := strings.TrimSpace(text[len(text)-1])
	if bold && n < 80 && size > k.text-0.6 && last != "" && !strings.ContainsAny(last[len(last)-1:], ".,;") {
		return min(len(k.levels)+1, 6)
	}
	return 0
}

// letterSize is the size most of lines' letters are in (not a large
// star's after them).
func letterSize(ls []Line) float64 {
	letters := map[float64]int{}
	for _, l := range ls {
		for _, r := range l.Runs {
			for _, sp := range spansOf(r) {
				for _, c := range sp.Text {
					if unicode.IsLetter(c) {
						letters[sp.Size]++
					}
				}
			}
		}
	}
	size, most := 0.0, 0
	for s, c := range letters {
		if c > most || c == most && s > size {
			size, most = s, c
		}
	}
	return size
}

// tagsHeadings: the structure tree under e tags a heading (H, H1–H6,
// Title).
func tagsHeadings(e *Elem, depth int) bool {
	if e == nil || depth > maxStructDepth {
		return false
	}
	if heading(e.Type) > 0 {
		return true
	}
	for _, k := range e.Kids {
		if k.Elem != nil && tagsHeadings(k.Elem, depth+1) {
			return true
		}
	}
	return false
}
