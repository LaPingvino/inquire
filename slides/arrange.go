package slides

import (
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/model"
)

// Para is a paragraph of a slide's text as an office slide holds it:
// flat, with a list level and a bullet.
type Para struct {
	Inlines []model.Inline
	Level   int    // list depth (0 at the top)
	Bullet  string // "", "bullet" or "number"
	Number  int    // a numbered item's number
	Start   int    // a numbered item's list's first number
	// Numbering and Marker are a numbered item's list's (model.Block's
	// Number and Marker); Char a bulleted one's bullet of its own ("" the
	// usual)
	Numbering, Marker, Char string
	Heading                 bool // a heading inside the slide (shown bold)
	Code                    bool // a code block (monospaced, lines kept)
	Quote                   bool // in a quote (indented, italic)
	Small                   bool // a footnote's text at the slide's foot
	Step                    int  // the build step it appears at (Steps)
}

// Region is a part of a slide's body area: text, a picture or a table.
type Region struct {
	Box     Box
	Paras   []Para        // a text region's paragraphs
	Picture *model.Inline // a figure's picture, or one that stood in text
	Link    string        // the link a picture stood in ("" none)
	// Footnotes marks the slide's footnotes: a text box of its own
	// (named FootnotesName), each note a paragraph that starts with its
	// label in superscript, so a reader takes them back as notes
	Footnotes bool
	Table     *model.Block // a table
	Step      int          // when a picture or table appears
}

// Text reports whether the region holds text.
func (r Region) Text() bool { return r.Picture == nil && r.Table == nil }

// Arrange divides a slide's body area among its content, in order from
// top to bottom: runs of text, figures (a picture alone in a paragraph)
// and tables; `::: columns` divide their share side by side. Text gets
// the height its lines need (an estimate at the body's font size), the
// pictures and tables share the rest. Footnotes come last, small.
// Pictures that stand in text (a paragraph's, a list item's, a table
// cell's, the title's, a note's) are not written in the text: they
// follow it in boxes of their own, side by side (the title's first, the
// notes' and footnotes' last, so none is lost).
func Arrange(s Slide, body Box, fontSize float64) []Region {
	if fontSize <= 0 {
		fontSize = 20
	}
	st := Steps(s.Body)
	a := &arranger{steps: st, size: fontSize}
	units := a.units(s.Body, 0)
	if pics := Pictures(s.Title); len(pics) > 0 {
		units = append([]unit{{pics: pics}}, units...)
	}
	if ps := FootParas(s); len(ps) > 0 {
		units = append(units, unit{paras: ps, foot: true})
	}
	if pics := blockPictures(append(append([]*model.Block{}, s.Footnotes...), s.Notes...)); len(pics) > 0 {
		units = append(units, unit{pics: pics})
	}
	return a.place(units, body)
}

// FootParas are the paragraphs of a slide's footnotes box: each note's
// paragraphs, small, its first opening with its label in superscript
// (nil when the slide cites none).
func FootParas(s Slide) []Para {
	a := &arranger{steps: Build{At: map[*model.Block]int{}}, size: 20}
	var ps []Para
	for _, fn := range s.Footnotes {
		fps := a.paras(fn.Children, 0, 0, false)
		for i := range fps {
			fps[i].Small = true
		}
		label := model.Inline{Kind: model.Sup, Children: []model.Inline{model.T(fn.Label)}}
		if len(fps) == 0 {
			fps = []Para{{Small: true}}
		}
		fps[0].Inlines = append([]model.Inline{label, model.T(" ")}, fps[0].Inlines...)
		ps = append(ps, fps...)
	}
	return ps
}

// Paras flattens blocks (speaker notes, a text frame) into paragraphs,
// without build steps.
func Paras(bs []*model.Block) []Para {
	a := &arranger{steps: Build{At: map[*model.Block]int{}}, size: 20}
	return a.paras(bs, 0, 0, false)
}

type arranger struct {
	steps Build
	size  float64
}

// unit is a run of text, a visual, pictures that stood in text or a set
// of columns.
type unit struct {
	paras   []Para
	visual  *model.Block
	pics    []Pic
	columns *model.Block
	step    int
	foot    bool // the footnotes
}

func (a *arranger) units(bs []*model.Block, step int) []unit {
	var out []unit
	var text []*model.Block
	flush := func() {
		if len(text) > 0 {
			var keep []Para
			for _, p := range a.paras(text, 0, step, false) {
				if len(Pictures(p.Inlines)) == 0 || HasText(p.Inlines) { // a paragraph of only pictures goes
					keep = append(keep, p)
				}
			}
			if len(keep) > 0 {
				out = append(out, unit{paras: keep})
			}
			out = append(out, a.picUnit(text, step)...)
		}
		text = nil
	}
	for _, bl := range bs {
		switch {
		case IsFigure(bl) || bl.Kind == model.Table:
			flush()
			out = append(out, unit{visual: bl, step: a.steps.Of(bl, step)})
			if bl.Kind == model.Table {
				out = append(out, a.picUnit([]*model.Block{bl}, step)...)
			}
		case bl.Kind == model.Div && bl.Attr.HasClass("columns"):
			flush()
			out = append(out, unit{columns: bl, step: a.steps.Of(bl, step)})
		default:
			text = append(text, bl)
		}
	}
	flush()
	return out
}

// picUnit is the pictures standing in blocks' text, as one unit (none
// if there are none), shown with the first block that holds one.
func (a *arranger) picUnit(bs []*model.Block, step int) []unit {
	var pics []Pic
	st := -1
	for _, bl := range bs {
		if p := blockPictures([]*model.Block{bl}); len(p) > 0 {
			if st < 0 {
				st = a.steps.Of(bl, step)
			}
			pics = append(pics, p...)
		}
	}
	if len(pics) == 0 {
		return nil
	}
	return []unit{{pics: pics, step: st}}
}

// HasText reports whether inlines show any text (pictures left out).
func HasText(ins []model.Inline) bool {
	for _, in := range ins {
		switch in.Kind {
		case model.Text, model.CodeSpan:
			if strings.TrimSpace(in.Text) != "" {
				return true
			}
		case model.Field, model.NoteRef:
			return true
		case model.Image, model.Delete, model.Comment, model.RawInline, model.SoftBreak, model.HardBreak:
		default:
			if HasText(in.Children) {
				return true
			}
		}
	}
	return false
}

// paras flattens blocks into paragraphs.
//
//nolint:gocyclo // one case a kind of block
func (a *arranger) paras(bs []*model.Block, level, step int, quote bool) []Para {
	var out []Para
	for _, bl := range bs {
		st := a.steps.Of(bl, step)
		switch bl.Kind {
		case model.Para:
			out = append(out, Para{Inlines: bl.Inlines, Level: level, Quote: quote, Step: st})
		case model.Heading:
			out = append(out, Para{Inlines: bl.Inlines, Level: level, Heading: true, Quote: quote, Step: st})
		case model.Code:
			if strings.HasPrefix(bl.Lang, "=") {
				continue
			}
			var ins []model.Inline
			for i, l := range strings.Split(strings.TrimSuffix(bl.Text, "\n"), "\n") {
				if i > 0 {
					ins = append(ins, model.Inline{Kind: model.HardBreak})
				}
				ins = append(ins, model.T(l))
			}
			out = append(out, Para{Inlines: ins, Level: level, Code: true, Step: st})
		case model.Quote:
			out = append(out, a.paras(bl.Children, level, st, true)...)
		case model.List:
			out = append(out, a.list(bl, level, st, quote)...)
		case model.Div:
			if bl.Attr.HasClass("notes") {
				continue
			}
			if t := bl.Attr.Get("title"); t != "" {
				out = append(out, Para{Inlines: []model.Inline{model.T(t)}, Level: level, Heading: true, Step: st})
			}
			out = append(out, a.paras(bl.Children, level, st, quote)...)
		case model.Table:
			// a table inside a list or quote: its cells as lines
			for _, r := range bl.Rows {
				var ins []model.Inline
				for c, cell := range r {
					if c > 0 {
						ins = append(ins, model.T(" | "))
					}
					ins = append(ins, cell...)
				}
				out = append(out, Para{Inlines: ins, Level: level, Step: st})
			}
		}
	}
	return out
}

func (a *arranger) list(bl *model.Block, level, step int, quote bool) []Para {
	var out []Para
	for i, it := range bl.Children {
		st := a.steps.Of(it, step)
		first := true
		for _, ch := range it.Children {
			if first && (ch.Kind == model.Para || ch.Kind == model.Heading) {
				p := Para{Inlines: ch.Inlines, Level: level, Bullet: "bullet", Quote: quote, Step: st}
				if bl.Ordered {
					p.Bullet, p.Number, p.Start = "number", max(bl.Start, 1)+i, max(bl.Start, 1)
					p.Numbering, p.Marker = bl.Number, bl.Marker
				} else if bl.Attr.Get("bullet-font") == "" {
					p.Char = bl.Attr.Get("bullet")
				}
				out = append(out, p)
				first = false
				continue
			}
			if ch.Kind == model.List {
				out = append(out, a.list(ch, level+1, st, quote)...)
			} else {
				out = append(out, a.paras([]*model.Block{ch}, level+1, st, quote)...)
			}
			first = false
		}
		if first { // an empty item
			out = append(out, Para{Level: level, Bullet: "bullet", Step: st})
		}
	}
	return out
}

// estimate is a text unit's height: lines at the font size, wrapped at
// half an em a character.
func (a *arranger) estimate(ps []Para, w float64) float64 {
	h := 0.0
	for _, p := range ps {
		size := a.size
		if p.Small {
			size *= 0.6
		}
		perLine := max(int((w-float64(p.Level+1)*size)/(size*0.5)), 8)
		lines := 0
		for _, l := range strings.Split(model.PlainText(p.Inlines), "\n") {
			lines += 1 + len([]rune(l))/perLine
		}
		if p.Code {
			lines = strings.Count(textOf(p.Inlines), "\n") + 1
		}
		h += float64(lines)*size*1.25 + size*0.4
	}
	return h
}

func textOf(ins []model.Inline) string {
	var b strings.Builder
	for _, in := range ins {
		if in.Kind == model.HardBreak {
			b.WriteString("\n")
		} else {
			b.WriteString(model.PlainText([]model.Inline{in}))
		}
	}
	return b.String()
}

// place stacks the units in the box.
func (a *arranger) place(units []unit, box Box) []Region {
	if len(units) == 0 {
		return nil
	}
	if len(units) == 1 && units[0].paras != nil {
		return []Region{{Box: box, Paras: units[0].paras, Footnotes: units[0].foot}}
	}
	hs := make([]float64, len(units))
	textH, shares := 0.0, 0
	for i, u := range units {
		if u.paras != nil {
			hs[i] = a.estimate(u.paras, box.W)
			textH += hs[i]
		} else {
			shares++
		}
	}
	gap := a.size * 0.5
	free := box.H - textH - gap*float64(len(units)-1)
	minShare := box.H * 0.3
	if shares > 0 && free < minShare*float64(shares) || shares == 0 && free < 0 {
		// text yields: scale it into what is left after the minimum shares
		room := box.H - gap*float64(len(units)-1) - minShare*float64(shares)
		if shares == 0 {
			room = box.H - gap*float64(len(units)-1)
		}
		scale := max(room, 0) / max(textH, 1)
		for i, u := range units {
			if u.paras != nil {
				hs[i] *= scale
			}
		}
		free = minShare * float64(shares)
	}
	var out []Region
	y := box.Y
	for i, u := range units {
		h := hs[i]
		if u.paras == nil {
			h = free / float64(shares)
		}
		b := Box{box.X, y, box.W, max(h, 0)}
		switch {
		case u.paras != nil:
			out = append(out, Region{Box: b, Paras: u.paras, Footnotes: u.foot})
		case u.columns != nil:
			out = append(out, a.columns(u.columns, b, u.step)...)
		case u.pics != nil:
			for i, pb := range grid(len(u.pics), b, gap) {
				pic := u.pics[i]
				out = append(out, Region{Box: pb, Picture: &pic.Image, Link: pic.Link, Step: u.step})
			}
		case u.visual.Kind == model.Table:
			out = append(out, Region{Box: b, Table: u.visual, Step: u.step})
		default:
			pic := Figure(u.visual)
			out = append(out, Region{Box: b, Picture: &pic, Link: FigureLink(u.visual), Step: u.step})
		}
		y += h + gap
	}
	return out
}

// columns divides a box among a columns div's columns (their width
// attributes as fractions: 40%, 0.4\textwidth, 0.4; else equal).
func (a *arranger) columns(d *model.Block, box Box, step int) []Region {
	n := len(d.Children)
	if n == 0 {
		return nil
	}
	fr := make([]float64, n)
	total := 0.0
	for i, c := range d.Children {
		fr[i] = fraction(c.Attr.Get("width"))
		if fr[i] <= 0 {
			fr[i] = 1 / float64(n)
		}
		total += fr[i]
	}
	gap := a.size
	room := box.W - gap*float64(n-1)
	var out []Region
	x := box.X
	for i, c := range d.Children {
		w := room * fr[i] / total
		kids := c.Children
		if c.Kind != model.Div {
			kids = []*model.Block{c}
		}
		sub := &arranger{steps: a.steps, size: a.size}
		out = append(out, sub.place(sub.units(kids, step), Box{x, box.Y, w, box.H})...)
		x += w + gap
	}
	return out
}

// fraction reads a column width: 40%, 0.4\textwidth, 0.4\linewidth,
// 0.4 (0 if none).
func fraction(v string) float64 {
	v = strings.TrimSpace(v)
	if p, ok := strings.CutSuffix(v, "%"); ok {
		f, _ := strconv.ParseFloat(p, 64)
		return f / 100
	}
	if i := strings.IndexByte(v, '\\'); i >= 0 {
		v = v[:i]
	}
	f, _ := strconv.ParseFloat(v, 64)
	if f > 1 {
		return 0
	}
	return f
}

// Run is a piece of text with one look, as office formats write runs.
type Run struct {
	Text                                 string
	Bold, Italic, Code, Strike, Sub, Sup bool
	Underline                            bool
	URL                                  string // a link's target
	Break                                bool   // a line break (Text empty)
	Field                                string // a page field: "page", "pages"
	// Note marks a note reference's label (also Sup): office writers
	// raise it by NoteRaise, which their readers know it by
	Note bool
}

// NoteRaise is how far (in % of the font size) PPTX and ODP raise a
// note reference's label: a little above an ordinary superscript's 30
// (PPTX) or "super" (ODF, 33), so a reader tells "x²" from a reference.
const NoteRaise = 35

// Runs flattens inlines into runs: fields take the bundle's values
// (page fields stay fields), tracked insertions show, deletions and
// comments do not, footnote references are superscript labels; pictures
// are left to Arrange, which places them beside the text.
//
//nolint:gocyclo // one case a kind of inline
func Runs(ins []model.Inline, b *bundle.Bundle) []Run {
	var out []Run
	var walk func(ins []model.Inline, look Run)
	walk = func(ins []model.Inline, look Run) {
		for _, in := range ins {
			r := look
			switch in.Kind {
			case model.Text:
				r.Text = in.Text
				out = append(out, r)
			case model.CodeSpan:
				r.Text, r.Code = in.Text, true
				out = append(out, r)
			case model.SoftBreak:
				r.Text = " "
				out = append(out, r)
			case model.HardBreak:
				out = append(out, Run{Break: true})
			case model.Emph:
				r.Italic = true
				walk(in.Children, r)
			case model.Strong:
				r.Bold = true
				walk(in.Children, r)
			case model.Strike:
				r.Strike = true
				walk(in.Children, r)
			case model.Sub:
				r.Sub = true
				walk(in.Children, r)
			case model.Sup:
				r.Sup = true
				walk(in.Children, r)
			case model.Link:
				if !strings.HasPrefix(in.URL, "#") {
					r.URL = in.URL
				}
				walk(in.Children, r)
			case model.Image: // Arrange gives it a box of its own
			case model.NoteRef:
				r.Text, r.Sup, r.Note = in.Text, true, true
				out = append(out, r)
			case model.Field:
				if in.Text == "page" || in.Text == "pages" {
					r.Field, r.Text = in.Text, "#"
				} else if v, ok := b.Field(in.Text); ok {
					r.Text = v
				} else {
					r.Text = "{{" + in.Text + "}}"
				}
				out = append(out, r)
			case model.Span, model.Insert, model.Mark:
				walk(in.Children, r)
			case model.Delete, model.Comment, model.RawInline:
			}
		}
	}
	walk(ins, Run{})
	return out
}
