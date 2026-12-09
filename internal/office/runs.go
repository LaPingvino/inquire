package office

import (
	"github.com/LaPingvino/inquire/model"
)

// Mark is a formatting a run has: emphasis, a link, a tracked change, a
// comment's range, …; Key tells two marks of a kind apart (a link's URL,
// a change's id), so neighbouring runs share a mark only when it is the
// same one.
type Mark struct {
	Kind model.InlineKind
	Key  string
	Attr model.Attr
	URL  string
}

func (m Mark) same(o Mark) bool { return m.Kind == o.Kind && m.Key == o.Key }

// Run is a piece of a paragraph: a leaf inline (text, code, picture,
// note reference, field, comment, break) with the marks over it.
type Run struct {
	Marks []Mark
	Leaf  model.Inline
}

// nesting order when two marks cover the same runs: outermost first
var markRank = map[model.InlineKind]int{
	model.Insert: 0, model.Delete: 1, model.Mark: 2, model.Link: 3, model.Span: 4,
	model.Strong: 5, model.Emph: 6, model.Strike: 7, model.Sub: 8, model.Sup: 9,
}

// Inlines nests runs into inlines: a mark covering consecutive runs
// becomes one inline holding them, the mark spanning the most runs
// outermost; neighbouring text is joined.
func Inlines(runs []Run) []model.Inline {
	return build(runs, nil)
}

func has(ms []Mark, m Mark) bool {
	for _, x := range ms {
		if x.same(m) {
			return true
		}
	}
	return false
}

func build(runs []Run, open []Mark) []model.Inline {
	var out []model.Inline
	for i := 0; i < len(runs); {
		m, end, ok := outer(runs, i, open)
		if !ok {
			out = appendLeaf(out, runs[i].Leaf)
			i++
			continue
		}
		in := model.Inline{Kind: m.Kind, Attr: m.Attr, URL: m.URL}
		in.Children = build(runs[i:end], append(append([]Mark{}, open...), m))
		out = append(out, in)
		i = end
	}
	return out
}

// outer is the mark to open at run i: of the marks not yet open, the one
// covering the most runs from i (ties: markRank).
func outer(runs []Run, i int, open []Mark) (Mark, int, bool) {
	var best Mark
	bestEnd, found := 0, false
	for _, m := range runs[i].Marks {
		if has(open, m) {
			continue
		}
		end := i + 1
		for end < len(runs) && has(runs[end].Marks, m) {
			end++
		}
		if !found || end > bestEnd || end == bestEnd && markRank[m.Kind] < markRank[best.Kind] {
			best, bestEnd, found = m, end, true
		}
	}
	return best, bestEnd, found
}

func appendLeaf(out []model.Inline, in model.Inline) []model.Inline {
	if in.Kind == model.Text || in.Kind == model.CodeSpan {
		if in.Text == "" {
			return out
		}
		if n := len(out); n > 0 && out[n-1].Kind == in.Kind {
			out[n-1].Text += in.Text
			return out
		}
	}
	return append(out, in)
}

// Tidy finishes imported inlines: a deletion right before an insertion of
// the same author is a substitution, and a span holding only a span
// becomes one span.
func Tidy(ins []model.Inline) []model.Inline {
	for i := range ins {
		ins[i].Children = Tidy(ins[i].Children)
		if ins[i].Kind == model.Span && len(ins[i].Children) == 1 && ins[i].Children[0].Kind == model.Span {
			c := ins[i].Children[0]
			a := c.Attr
			if a.ID == "" {
				a.ID = ins[i].Attr.ID
			}
			a.Classes = append(append([]string{}, a.Classes...), ins[i].Attr.Classes...)
			a.KV = append(append([]model.KV{}, a.KV...), ins[i].Attr.KV...)
			ins[i] = model.Inline{Kind: model.Span, Attr: a, Children: c.Children}
		}
	}
	for i := 0; i+1 < len(ins); i++ {
		d, n := &ins[i], &ins[i+1]
		if d.Kind == model.Delete && n.Kind == model.Insert && d.Attr.Get("author") == n.Attr.Get("author") {
			d.Subst = true
			d.Attr = n.Attr
		}
	}
	return ins
}
