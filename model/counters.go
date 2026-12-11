package model

import (
	"strconv"
	"strings"
)

// Named lists and counters (docs/DESIGN.md §3.9). A list's name
// ({list=steps}) is its identity: a later list of that name goes on
// with its numbering wherever it stands. A counter's name
// ({numbering=chapters} on a heading or a paragraph) numbers the blocks
// that draw from it, by level, in the counter's formats: headings
// (outline numbering), captions (Figure N, Table N), appendices (A, B).
// Lists and counters are one model: each name is one sequence of
// numbers through the document, and Numbers is where every writer and
// the typesetter read them from; none counts on its own.

// ListName is a list's name ("" when it has none).
func ListName(l *Block) string { return l.Attr.Get("list") }

// CounterName is the counter a heading or paragraph draws its number
// from ("" when it has none).
func CounterName(b *Block) string { return b.Attr.Get("numbering") }

// A Counter is a named counter's definition (styles.toml
// [numbering.NAME]): per level, from 1, the label's format and the
// numbering its number is written in.
type Counter struct {
	// Format is each level's label: %1 … %9 stand for the numbers of
	// level 1 … 9 so far, each in its level's style ("%1.%2" is 2.3,
	// "Figure %1" Figure 4, "Appendix %1" Appendix B)
	Format []string `toml:"format,omitempty"`
	// Style is each level's numbering: "1" (or "") decimal, "a" "A"
	// letters, "i" "I" roman numerals
	Style []string `toml:"style,omitempty"`
	// Start is the first number (1 when 0)
	Start int `toml:"start,omitzero"`
	// Headings: the counter numbers every heading that names no
	// counter of its own (Word's outline numbering on the heading
	// styles, ODF's chapter numbering)
	Headings bool `toml:"headings,omitzero"`
}

// DefaultCounter is a counter's definition when styles.toml has none:
// "1", "1.1", "1.1.1" … in decimal; for the usual caption and appendix
// names, "Figure 1", "Table 1", "Appendix A".
func DefaultCounter(name string) Counter {
	switch strings.ToLower(name) {
	case "figure", "figures":
		return Counter{Format: []string{"Figure %1"}}
	case "table", "tables":
		return Counter{Format: []string{"Table %1"}}
	case "appendix", "appendices":
		return Counter{Format: []string{"Appendix %1"}, Style: []string{"A"}}
	}
	return Counter{}
}

// LevelFormat is level l's (from 1) label format.
func (c Counter) LevelFormat(l int) string {
	if l >= 1 && l <= len(c.Format) && c.Format[l-1] != "" {
		return c.Format[l-1]
	}
	parts := make([]string, l)
	for i := range parts {
		parts[i] = "%" + strconv.Itoa(i+1)
	}
	return strings.Join(parts, ".")
}

// LevelStyle is level l's (from 1) numbering, as Block.Number has it.
func (c Counter) LevelStyle(l int) string {
	if l >= 1 && l <= len(c.Style) && c.Style[l-1] != "1" {
		return c.Style[l-1]
	}
	return Decimal
}

// StartAt is the counter's first number.
func (c Counter) StartAt() int { return max(c.Start, 1) }

// Label is the label of the numbers ns (level 1 first) at their level.
func (c Counter) Label(ns []int) string {
	f := c.LevelFormat(len(ns))
	for l := min(len(ns), 9); l >= 1; l-- { // %10 is not a level: 9 at most, from the top so %1 does not eat %12
		f = strings.ReplaceAll(f, "%"+strconv.Itoa(l), NumberLabel(c.LevelStyle(l), ns[l-1]))
	}
	return f
}

// Numbers are what the names in a document give its blocks.
type Numbers struct {
	// Continues is, for each list that goes on from an earlier one of
	// its name, that list
	Continues map[*Block]*Block
	// Expected is, for such a list, the number its first item goes on
	// with (the earlier list's last, plus one)
	Expected map[*Block]int
	// Labels are the numbered headings' and paragraphs' labels
	// ("2.1", "Figure 3")
	Labels map[*Block]string
	// Counter is the counter each labelled block drew from, and Level
	// its level in it
	Counter map[*Block]string
	Level   map[*Block]int
	// Uses counts the lists and blocks of each list name and counter
	// name
	ListUses, CounterUses map[string]int
}

// Number goes through the document in order and gives each named list
// its continuation and each numbered block its label. defs are the
// counters styles.toml defines; a name it does not define counts as
// DefaultCounter says.
func Number(bs []*Block, defs map[string]Counter) *Numbers {
	n := &Numbers{Continues: map[*Block]*Block{}, Expected: map[*Block]int{}, Labels: map[*Block]string{},
		Counter: map[*Block]string{}, Level: map[*Block]int{}, ListUses: map[string]int{}, CounterUses: map[string]int{}}
	def := func(name string) Counter {
		if c, ok := defs[name]; ok {
			return c
		}
		return DefaultCounter(name)
	}
	headings := "" // the counter that numbers headings without one of their own
	for name, c := range defs {
		if c.Headings && (headings == "" || name < headings) {
			headings = name
		}
	}
	lastList := map[string]*Block{}
	counts := map[string][]int{}
	Walk(bs, func(b, _ *Block) bool {
		switch {
		case b.Kind == List && ListName(b) != "":
			name := ListName(b)
			n.ListUses[name]++
			if prev := lastList[name]; prev != nil {
				n.Continues[b] = prev
				n.Expected[b] = ListEnd(prev, n.Expected) + 1
			}
			lastList[name] = b
		case b.Kind == Heading || b.Kind == Para:
			name := CounterName(b)
			if name == "none" {
				return true
			}
			if name == "" && b.Kind == Heading {
				name = headings
			}
			if name == "" {
				return true
			}
			c := def(name)
			level := 1
			if b.Kind == Heading {
				level = min(max(b.Level, 1), 9)
			}
			ns := counts[name]
			for len(ns) < level { // a level not reached yet: before its first number (the counter's start on the first level, 1 below)
				if len(ns) == 0 {
					ns = append(ns, c.StartAt()-1)
				} else {
					ns = append(ns, 0)
				}
			}
			ns = ns[:level]
			ns[level-1]++
			counts[name] = ns
			n.CounterUses[name]++
			n.Labels[b], n.Counter[b], n.Level[b] = c.Label(ns), name, level
		}
		return true
	})
	return n
}

// ListEnd is a list's last number: its start (or the number it is
// expected to go on with) plus its items.
func ListEnd(l *Block, expected map[*Block]int) int {
	start := l.Start
	if e, ok := expected[l]; ok && start == 0 {
		start = e
	}
	if start == 0 && l.Number == Decimal {
		start = 1
	}
	return start + len(l.Children) - 1
}

// SeqField is a field inline's text for a counter's number
// (seq:figure): how a reader gives a number field it found (Word's SEQ,
// ODF's text:sequence) to ReadCaption, and how a writer that has one
// asks for it.
const SeqField = "seq:"

// ReadCaption reads a caption: text before a SEQ field, the field, and
// the marks right after it are its counter's label ("Figure ", the
// number, ":"); the paragraph (or heading) draws from the counter
// (numbering=), its text the rest, and the label's format, returned, is
// the counter's. How a reader takes a label written as text around a
// number field (Word's SEQ, ODF's text:sequence) back.
func ReadCaption(b *Block) (string, string, bool) {
	ins := b.Inlines
	i := 0
	pre := ""
	for i < len(ins) && ins[i].Kind == Text && ins[i].Attr.Empty() {
		pre += ins[i].Text
		i++
	}
	if i >= len(ins) || ins[i].Kind != Field || !strings.HasPrefix(ins[i].Text, SeqField) {
		return "", "", false
	}
	name := strings.TrimPrefix(ins[i].Text, SeqField)
	rest := ins[i+1:]
	if strings.TrimSpace(PlainText(rest)) == "" {
		return "", "", false // a label alone: no text to put it before (SeqAsText keeps its number)
	}
	post := ""
	if len(rest) > 0 && rest[0].Kind == Text && rest[0].Attr.Empty() {
		t := rest[0].Text
		k := strings.IndexByte(t, ' ')
		if k < 0 {
			k = len(t)
		}
		post = t[:k]
		t = strings.TrimLeft(t[k:], " ")
		rest = append([]Inline{}, rest...)
		if t == "" {
			rest = rest[1:]
		} else {
			rest[0].Text = t
		}
	}
	b.Inlines = rest
	b.Attr.Set("numbering", name)
	return name, pre + "%1" + post, true
}

// SeqAsText gives each counter number field a reader left in the
// blocks (one ReadCaption did not take) the number it shows: its
// counter's count so far, in order, the captions that draw from it
// counted too.
func SeqAsText(bs []*Block) {
	counts := map[string]int{}
	var fix func(ins []Inline)
	fix = func(ins []Inline) {
		for i := range ins {
			if name, ok := strings.CutPrefix(ins[i].Text, SeqField); ok && ins[i].Kind == Field {
				counts[name]++
				ins[i] = T(strconv.Itoa(counts[name]))
			}
			fix(ins[i].Children)
		}
	}
	Walk(bs, func(b, _ *Block) bool {
		if name := CounterName(b); name != "" && b.Kind == Para {
			counts[name]++
		}
		fix(b.Inlines)
		for _, r := range b.Rows {
			for _, c := range r {
				fix(c)
			}
		}
		return true
	})
}
