package office

import (
	"strconv"

	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/style"
)

// Piece is one step of a paragraph's inlines laid flat for a writer:
// a leaf with the marks over it, or the start or end of a mark.
type Piece struct {
	Leaf  *model.Inline // a run: text, code, picture, note, field, comment, break
	Marks []Mark        // the marks over the leaf, outermost first
	Begin *Mark         // a mark starts here
	End   *Mark         // a mark ends here
	// Pair ties a comment's range (a Mark's Begin and End) to the comment
	// right after it: both carry the same number (0: no pair).
	Pair int
	// Comment is the comment a paired range is for (on its Begin and End).
	Comment *model.Inline
	// Inline is the container a Begin or End belongs to.
	Inline *model.Inline
}

// Flatten lays inlines flat: leaves with their marks, and each
// container's start and end. Mark keys are unique per container.
func Flatten(ins []model.Inline) []Piece {
	f := &flattener{}
	f.walk(ins, nil)
	return f.out
}

type flattener struct {
	out   []Piece
	n     int
	pairs int
}

func (f *flattener) walk(ins []model.Inline, marks []Mark) {
	pending := 0
	for i := range ins {
		in := &ins[i]
		switch in.Kind {
		case model.Emph, model.Strong, model.Strike, model.Sub, model.Sup, model.Link, model.Span,
			model.Insert, model.Delete, model.Mark:
			f.n++
			m := Mark{Kind: in.Kind, Key: strconv.Itoa(f.n), Attr: in.Attr, URL: in.URL}
			pair := 0
			var com *model.Inline
			if in.Kind == model.Mark && i+1 < len(ins) && ins[i+1].Kind == model.Comment {
				f.pairs++
				pair, pending, com = f.pairs, f.pairs, &ins[i+1]
			}
			f.out = append(f.out, Piece{Begin: &m, Marks: marks, Pair: pair, Comment: com, Inline: in})
			inner := append(append([]Mark{}, marks...), m)
			f.walk(in.Children, inner)
			f.out = append(f.out, Piece{End: &m, Marks: marks, Pair: pair, Comment: com, Inline: in})
			continue
		}
		p := Piece{Leaf: in, Marks: marks}
		if in.Kind == model.Comment && pending > 0 {
			p.Pair, pending = pending, 0
		}
		f.out = append(f.out, p)
	}
}

// Formats are the plain formatting marks over a leaf.
type Formats struct {
	Strong, Emph, Strike, Sub, Sup bool
	Style                          string // the innermost span's style
	SpanIDs                        []string
	// Direct is the direct formatting (font, size, colour…) the spans
	// set, the innermost's over the others'
	Direct model.Attr
}

// FormatsOf reads the formatting marks.
func FormatsOf(marks []Mark) Formats {
	var f Formats
	for _, m := range marks {
		switch m.Kind {
		case model.Strong:
			f.Strong = true
		case model.Emph:
			f.Emph = true
		case model.Strike:
			f.Strike = true
		case model.Sub:
			f.Sub = true
		case model.Sup:
			f.Sup = true
		case model.Span:
			if s := m.Attr.Style(); s != "" {
				f.Style = s
			}
			for _, kv := range m.Attr.KV {
				if DirectSpanKey[kv.Key] {
					f.Direct.Set(kv.Key, kv.Value)
				}
			}
		}
	}
	return f
}

// DirectSpanKey are the attributes of a span that are its direct
// formatting (style.DirectKeys(true)).
var DirectSpanKey = func() map[string]bool {
	m := map[string]bool{}
	for _, k := range style.DirectKeys(true) {
		m[k] = true
	}
	return m
}()

// Innermost is the innermost mark of a kind (nil if none).
func Innermost(marks []Mark, kinds ...model.InlineKind) *Mark {
	for i := len(marks) - 1; i >= 0; i-- {
		for _, k := range kinds {
			if marks[i].Kind == k {
				return &marks[i]
			}
		}
	}
	return nil
}
