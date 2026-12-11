package odf

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/model"
)

// Counters in ODF (docs/DESIGN.md §3.9): the counter that numbers the
// headings is the chapter numbering (text:outline-style), when its
// formats are ODF's (a prefix, the last levels' numbers joined by ".",
// a suffix); a heading of another counter is not numbered by it
// (text:is-list-header) and, like a caption, has its label as text
// around a text:sequence.

// odfStyles are the numberings as style:num-format.
var odfStyles = map[string]string{model.Decimal: "1", model.LowerAlpha: "a", model.UpperAlpha: "A",
	model.LowerRoman: "i", model.UpperRoman: "I"}

// outlineFormatRE is a level's format as ODF's outline numbering says it:
// prefix, %k.%k+1….%L, suffix.
var outlineFormatRE = regexp.MustCompile(`^([^%]*)((?:%[1-9]\.)*%[1-9])([^%]*)$`)

// outlineLevel is level l's (from 1) format as ODF's: its prefix, how
// many levels it shows and its suffix; ok false when ODF cannot say it.
func outlineLevel(f string, l int) (prefix string, shown int, suffix string, ok bool) {
	m := outlineFormatRE.FindStringSubmatch(f)
	if m == nil {
		return "", 0, "", false
	}
	nums := strings.Split(m[2], ".")
	for i, n := range nums {
		if n != "%"+strconv.Itoa(l-len(nums)+1+i) {
			return "", 0, "", false
		}
	}
	return m[1], len(nums), m[3], true
}

// outlineCounter is the counter the chapter numbering is: the one whose
// definition numbers headings, else the first a heading draws from, if
// ODF can say its formats.
func (w *writer) outlineCounter() (string, bool) {
	if w.outline != nil {
		return *w.outline, *w.outline != ""
	}
	name := ""
	for n, c := range w.sheet.Numbering {
		if c.Headings && (name == "" || n < name) {
			name = n
		}
	}
	if name == "" {
		model.Walk(w.b.Doc.Blocks, func(b, _ *model.Block) bool {
			if c, ok := w.numbers().Counter[b]; ok && b.Kind == model.Heading && name == "" {
				name = c
			}
			return name == ""
		})
	}
	if name != "" {
		c := w.counterDef(name)
		for l := 1; l <= 9; l++ { // a counter's levels: 9 (ODF's tenth shows its own number)
			if _, _, _, ok := outlineLevel(c.LevelFormat(l), l); !ok {
				name = ""
				break
			}
		}
	}
	w.outline = &name
	return name, name != ""
}

// counterDef is a counter's definition: styles.toml's, else the default.
func (w *writer) counterDef(name string) model.Counter {
	if c, ok := w.sheet.Numbering[name]; ok {
		return c
	}
	return model.DefaultCounter(name)
}

// outlineXML is the chapter numbering's text:outline-style, named after
// its counter ("" when no counter is it).
func (w *writer) outlineXML() string {
	name, ok := w.outlineCounter()
	if !ok {
		return ""
	}
	c := w.counterDef(name)
	var b strings.Builder
	b.WriteString(`<text:outline-style style:name="` + office.Attr(name) + `">`)
	for l := 1; l <= 10; l++ {
		pre, shown, suf, ok := outlineLevel(c.LevelFormat(l), l)
		if !ok {
			pre, shown, suf = "", 1, ""
		}
		start := 1
		if l == 1 {
			start = c.StartAt()
		}
		fmt.Fprintf(&b, `<text:outline-level-style text:level="%d" style:num-format="%s" style:num-prefix="%s" `+
			`style:num-suffix="%s" text:display-levels="%d" text:start-value="%d">`+
			`<style:list-level-properties text:list-level-position-and-space-mode="label-alignment">`+
			`<style:list-level-label-alignment text:label-followed-by="space"/></style:list-level-properties></text:outline-level-style>`,
			l, odfStyles[c.LevelStyle(l)], office.Attr(pre), office.Attr(suf), shown, start)
	}
	b.WriteString(`</text:outline-style>`)
	return b.String()
}

// listHeader reports whether a heading is to have no chapter number: one
// that does not draw from the chapter numbering's counter.
func (w *writer) listHeader(b *model.Block) bool {
	name, ok := w.outlineCounter()
	if !ok || b.Kind != model.Heading {
		return false
	}
	c, has := w.numbers().Counter[b]
	return !has || c != name
}

// labelled is a block's text with its counter's label before it, as
// text around a text:sequence, when the chapter numbering does not show
// it.
func (w *writer) labelled(b *model.Block) []model.Inline {
	name, ok := w.numbers().Counter[b]
	if !ok {
		return b.Inlines
	}
	if o, isOutline := w.outlineCounter(); isOutline && o == name && b.Kind == model.Heading {
		return b.Inlines
	}
	pre, post, one := strings.Cut(w.counterDef(name).LevelFormat(1), "%1")
	if !one || strings.Contains(post, "%") || w.numbers().Level[b] != 1 {
		return append([]model.Inline{model.T(w.numbers().Labels[b] + " ")}, b.Inlines...)
	}
	var out []model.Inline
	if pre != "" {
		out = append(out, model.T(pre))
	}
	out = append(out, model.Inline{Kind: model.Field, Text: model.SeqField + name}, model.T(post+" "))
	return append(out, b.Inlines...)
}

// sequence is a counter's number as a text:sequence: the next of it.
func (w *writer) sequence(name string) string {
	if w.seqCount == nil {
		w.seqCount = map[string]int{}
	}
	if w.seqCount[name] == 0 {
		w.seqNames = append(w.seqNames, name)
	}
	w.seqCount[name]++
	c := w.counterDef(name)
	st := c.LevelStyle(1)
	n := model.NumberLabel(st, c.StartAt()-1+w.seqCount[name])
	seq := seqName(name)
	return `<text:sequence text:name="` + office.Attr(seq) + `" text:formula="ooow:` + office.Attr(seq) + `+1" style:num-format="` +
		odfStyles[st] + `">` + office.Esc(n) + `</text:sequence>`
}

// seqName is a counter's name as a sequence's: one word.
func seqName(s string) string { return strings.Join(strings.Fields(s), "_") }

// sequenceDecls declares the sequences the body uses.
func (w *writer) sequenceDecls() string {
	if len(w.seqNames) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("<text:sequence-decls>")
	for _, n := range w.seqNames {
		b.WriteString(`<text:sequence-decl text:display-outline-level="0" text:name="` + office.Attr(seqName(n)) + `"/>`)
	}
	b.WriteString("</text:sequence-decls>")
	return b.String()
}

// readOutline reads the chapter numbering (text:outline-style in
// styles.xml) as a counter numbering every heading: its name the
// style's (LibreOffice's own "Outline" is "outline"), nothing when it
// numbers no level.
func (r *reader) readOutline(styles *office.Node) {
	if styles == nil {
		return
	}
	o := styles.Child(Text, "outline-style")
	if o == nil {
		return
	}
	var c model.Counter
	numbered := false
	last := 0
	levels := map[int]*office.Node{}
	for _, l := range o.Children(Text, "outline-level-style") {
		n := atoi(l.Get(Text, "level"))
		levels[n] = l
		if l.Get(Style, "num-format") != "" {
			numbered = true
			last = max(last, n)
		}
	}
	if !numbered {
		return
	}
	for n := 1; n <= last; n++ {
		l := levels[n]
		nf := l.Get(Style, "num-format")
		st := "1"
		for k, v := range odfStyles {
			if v == nf && k != model.Decimal {
				st = k
			}
		}
		shown := min(max(atoi(l.Get(Text, "display-levels")), 1), n)
		var nums []string
		for k := n - shown + 1; k <= n; k++ {
			nums = append(nums, "%"+strconv.Itoa(k))
		}
		c.Format = append(c.Format, l.Get(Style, "num-prefix")+strings.Join(nums, ".")+l.Get(Style, "num-suffix"))
		c.Style = append(c.Style, st)
		if n == 1 {
			if s := atoi(l.Get(Text, "start-value")); s > 1 {
				c.Start = s
			}
		}
	}
	c.Headings = true
	name := o.Get(Style, "name")
	if name == "" || name == "Outline" {
		name = "outline"
	}
	r.setCounter(name, c)
	r.outline = name
}

// setCounter defines a counter the document uses, as styles.toml's
// [numbering.NAME].
func (r *reader) setCounter(name string, c model.Counter) {
	if r.sheet.Numbering == nil {
		r.sheet.Numbering = map[string]model.Counter{}
	}
	r.sheet.Numbering[name] = c
}

// caption reads a label written around a text:sequence back as the
// block's counter (model.ReadCaption), with the sequence's numbering.
func (r *reader) caption(b *model.Block) {
	name, f, ok := model.ReadCaption(b)
	if !ok {
		return
	}
	c := model.Counter{Format: []string{f}}
	if st := r.seqStyles[name]; st != "" && st != model.Decimal {
		c.Style = []string{st}
	}
	if d := model.DefaultCounter(name); len(d.Format) == 0 || d.Format[0] != f || strings.Join(d.Style, "") != strings.Join(c.Style, "") {
		r.setCounter(name, c)
	}
}
