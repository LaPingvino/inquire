package slides

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/edit"
	"github.com/LaPingvino/inquire/model"
)

// The marks a conversion leaves so that the way back can undo it
// (DESIGN.md §10):
//
//	rule                              mark                               way back
//	heading below the slide level     bold paragraph {heading=N}         the heading again
//	long paragraph                    a bullet {from=ID} + the paragraph  the paragraph in the bullet's place
//	                                  in ::: notes
//	figure or table on its own slide  a title {made=slides}, and          dropped
//	                                  "<title> (cont.)" {made=slides}
//	a block that had no id            {#ID auto-id=true}                 the id dropped
//	speaker notes (slides → doc)      {notes=true} after the content     back to the notes
const (
	keyHeading = "heading"
	keyFrom    = "from"
	keyMade    = "made"
	keyAutoID  = "auto-id"
)

// Options are a conversion's settings.
type Options struct {
	SlideLevel int // 0: the bundle's (meta, else pandoc's rule)
	MaxWords   int // a longer paragraph moves to the notes (0: 30)
}

// Plan is what a conversion does, for --dryrun.
type Plan struct {
	Direction string      `json:"direction"`
	Level     int         `json:"slide_level"`
	Slides    []PlanSlide `json:"slides"`
	Dropped   []PlanBlock `json:"dropped,omitempty"`
}

// PlanSlide is one slide (or, towards a document, the section a slide
// becomes) and where its blocks come from.
type PlanSlide struct {
	N      int         `json:"n"`
	Master string      `json:"master,omitempty"`
	Title  string      `json:"title"`
	Blocks []PlanBlock `json:"blocks"`
	Notes  []PlanBlock `json:"notes,omitempty"`
}

// PlanBlock is a block by its address in the input, and what happens to
// it.
type PlanBlock struct {
	Address string `json:"address"`
	What    string `json:"what,omitempty"`
}

// String is the plan as text.
func (p Plan) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s, slide level %d\n", p.Direction, p.Level)
	for _, s := range p.Slides {
		if s.Master != "" {
			fmt.Fprintf(&b, "slide %d [%s] %q\n", s.N, s.Master, s.Title)
		} else {
			fmt.Fprintf(&b, "slide %d %q\n", s.N, s.Title)
		}
		for _, bl := range s.Blocks {
			line(&b, "  ", bl)
		}
		for _, bl := range s.Notes {
			line(&b, "  notes: ", bl)
		}
	}
	for _, bl := range p.Dropped {
		line(&b, "dropped: ", bl)
	}
	return b.String()
}

func line(b *strings.Builder, lead string, bl PlanBlock) {
	b.WriteString(lead + bl.Address)
	if bl.What != "" {
		b.WriteString("  " + bl.What)
	}
	b.WriteString("\n")
}

// regrouped is a conversion's output: blocks, the source text of those
// unchanged (so their formatting survives), where each came from.
type regrouped struct {
	src     *bundle.Bundle
	addrs   []string
	out     []*model.Block
	same    map[*model.Block]bool   // unchanged: written as in the source
	origin  map[*model.Block]string // input address
	what    map[*model.Block]string // what happened to it
	ids     map[string]bool         // ids in use
	dropped []PlanBlock
}

func newRegrouped(b *bundle.Bundle) *regrouped {
	r := &regrouped{src: b, addrs: edit.Addresses(b.Doc), same: map[*model.Block]bool{}, origin: map[*model.Block]string{},
		what: map[*model.Block]string{}, ids: map[string]bool{}}
	model.Walk(b.Doc.Blocks, func(bl, _ *model.Block) bool {
		if id := bl.ID(); id != "" {
			r.ids[id] = true
		}
		return true
	})
	return r
}

func (r *regrouped) keep(bl *model.Block, i int) {
	r.out = append(r.out, bl)
	r.same[bl] = true
	r.origin[bl] = r.addrs[i]
}

func (r *regrouped) add(bl *model.Block, origin, what string) {
	r.out = append(r.out, bl)
	if origin != "" {
		r.origin[bl] = origin
	}
	if what != "" {
		r.what[bl] = what
	}
}

// newID is an id no block has, from a base.
func (r *regrouped) newID(base string) string {
	id := base
	for n := 2; r.ids[id]; n++ {
		id = base + "-" + strconv.Itoa(n)
	}
	r.ids[id] = true
	return id
}

// text is the output content: unchanged blocks as written in the source.
func (r *regrouped) text() string {
	var parts []string
	for _, bl := range r.out {
		if r.same[bl] && bl.Src.End > bl.Src.Start {
			parts = append(parts, r.src.Content[bl.Src.Start:bl.Src.End])
		} else {
			parts = append(parts, djot.WriteBlock(bl))
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, "\n\n") + "\n"
}

// bundle is the output bundle: the source's layers and files, the new
// content, kind and slide level.
func (r *regrouped) bundle(kind string, level int) *bundle.Bundle {
	nb := bundle.New(kind)
	nb.Meta = r.src.Meta
	nb.Meta.Kind = kind
	nb.Meta.SlideLevel = level
	nb.StylesTOML, nb.LayoutTOML = r.src.StylesTOML, r.src.LayoutTOML
	nb.Styles, nb.Layout = r.src.Styles, r.src.Layout
	nb.Data = r.src.Data
	for k, v := range r.src.Files {
		nb.Files[k] = v
	}
	nb.Content = r.text()
	nb.Reparse()
	return nb
}

func copyBlock(bl *model.Block) *model.Block {
	c := *bl
	c.Attr = model.Attr{Classes: append([]string{}, bl.Attr.Classes...), ID: bl.Attr.ID, KV: append([]model.KV{}, bl.Attr.KV...)}
	c.Src = model.Range{}
	return &c
}

func words(bl *model.Block) int { return len(strings.Fields(model.PlainText(bl.Inlines))) }

// ToSlides re-groups a document as slides (DESIGN.md §10.1): headings
// at the slide level start slides, those above are section slides and
// those below become bold paragraphs; lists stay; a paragraph longer
// than MaxWords moves to the notes and its first sentence stays as a
// bullet; figures and tables get a slide of their own; slide=…, notes=…,
// .slide and .notes are kept for Split to honour. Every block keeps its
// id; the marks the way back needs are listed at the top of this file.
// Overflow (a slide too full for its body frame) is not measured.
//
//nolint:gocyclo,funlen // one case a rule
func ToSlides(b *bundle.Bundle, o Options) (*bundle.Bundle, Plan) {
	level := o.SlideLevel
	if level == 0 {
		level = Level(b)
	}
	if level == 0 { // no headings: slides break at breaks (Marp's rule)
		level = -1
	}
	maxWords := o.MaxWords
	if maxWords <= 0 {
		maxWords = 30
	}
	r := newRegrouped(b)
	var title []model.Inline
	body, cont := false, false
	for i, bl := range b.Doc.Blocks {
		addr := r.addrs[i]
		slide := bl.Attr.Get("slide")
		switch {
		case bl.Kind == model.Footnote, IsNotes(bl), slide == "skip", IsRaw(bl):
			r.keep(bl, i)
			continue
		case bl.Kind == model.Div && bl.Attr.HasClass("slide"):
			r.keep(bl, i)
			title, body, cont = nil, false, false
			continue
		case bl.Kind == model.Break:
			r.keep(bl, i)
			title, body, cont = nil, false, false
			continue
		case bl.Kind == model.Heading && (bl.Level <= level || level <= 0) && slide != "same":
			r.keep(bl, i)
			title, body, cont = bl.Inlines, false, false
			continue
		}
		if cont { // after a figure's own slide, the rest goes on a continuation slide
			var t []model.Inline
			if len(title) > 0 {
				t = append(append(t, title...), model.T(" (cont.)"))
			}
			r.made(level, t, "continuation slide")
			cont = false
		}
		switch {
		case bl.Kind == model.Heading && bl.Level > level && level > 0:
			p := copyBlock(bl)
			p.Kind, p.Level = model.Para, 0
			p.Inlines = []model.Inline{{Kind: model.Strong, Children: bl.Inlines}}
			p.Attr.Set(keyHeading, strconv.Itoa(bl.Level))
			if bl.Attr.ID == "" {
				p.Attr.ID = bl.AutoID
				p.Attr.Set(keyAutoID, "true")
			}
			r.add(p, addr, fmt.Sprintf("heading %d as a bold paragraph", bl.Level))
			body = true
		case (IsFigure(bl) || bl.Kind == model.Table) && slide != "same":
			if body {
				caption := model.PlainText(title)
				if IsFigure(bl) && Figure(bl).Text != "" {
					caption = Figure(bl).Text
				} else if c := bl.Attr.Get("caption"); c != "" {
					caption = c
				}
				var t []model.Inline
				if caption != "" {
					t = []model.Inline{model.T(caption)}
				}
				r.made(level, t, "a slide of its own")
			}
			r.keep(bl, i)
			body, cont = true, true
		case bl.Kind == model.Para && words(bl) > maxWords && bl.Attr.Get("notes") == "":
			note := bl
			if bl.Attr.ID == "" {
				note = copyBlock(bl)
				note.Attr.ID = r.newID("para")
				note.Attr.Set(keyAutoID, "true")
			}
			first := &model.Block{Kind: model.Para, Inlines: firstSentence(bl.Inlines, maxWords)}
			first.Attr.Set(keyFrom, note.Attr.ID)
			bullet := &model.Block{Kind: model.List, Marker: "-", Children: []*model.Block{{Kind: model.Item, Children: []*model.Block{first}}}}
			r.add(bullet, addr, fmt.Sprintf("first sentence as a bullet (from=%s)", note.Attr.ID))
			notes := &model.Block{Kind: model.Div, Attr: model.Attr{Classes: []string{"notes"}}, Children: []*model.Block{note}}
			r.add(notes, "", "")
			r.origin[note] = addr
			r.what[note] = fmt.Sprintf("paragraph of %d words", words(bl))
			body = true
		default:
			r.keep(bl, i)
			body = true
		}
	}
	nb := r.bundle("slides", level)
	return nb, r.plan("document → slides", level)
}

// made starts a slide the conversion made: a heading at the slide
// level; without slide headings (level -1, Marp's rule) a break, and the
// title, if any, as the heading that opens the slide.
func (r *regrouped) made(level int, ins []model.Inline, what string) {
	if level <= 0 {
		br := &model.Block{Kind: model.Break}
		br.Attr.Set(keyMade, "slides")
		r.add(br, "", what)
		if len(ins) == 0 {
			return
		}
		what = ""
	}
	h := &model.Block{Kind: model.Heading, Level: max(level, 1), Inlines: ins}
	h.Attr.ID = r.newID("slide-" + model.Slug(model.PlainText(ins)))
	h.Attr.Set(keyMade, "slides")
	r.add(h, "", what)
}

var sentenceEnd = regexp.MustCompile(`[.!?…]["'”’)\]]*(\s|$)`)

// firstSentence is a paragraph's first sentence (up to its first end
// mark in plain text); when there is none, or it is longer than
// maxWords, its first maxWords words and "…".
func firstSentence(ins []model.Inline, maxWords int) []model.Inline {
	var out []model.Inline
	add := func(in model.Inline) {
		if n := len(out); n > 0 && in.Kind == model.Text && out[n-1].Kind == model.Text {
			out[n-1].Text += in.Text
			return
		}
		out = append(out, in)
	}
	for _, in := range ins {
		switch in.Kind {
		case model.Text:
			if loc := sentenceEnd.FindStringIndex(in.Text); loc != nil {
				add(model.T(strings.TrimRight(in.Text[:loc[1]], " \t\n")))
				if len(strings.Fields(model.PlainText(out))) <= maxWords {
					return out
				}
				return truncated(ins, maxWords)
			}
			add(in)
		case model.SoftBreak, model.HardBreak:
			add(model.T(" "))
		default:
			add(in)
		}
	}
	return truncated(ins, maxWords)
}

func truncated(ins []model.Inline, maxWords int) []model.Inline {
	fs := strings.Fields(model.PlainText(ins))
	return []model.Inline{model.T(strings.Join(fs[:min(maxWords, len(fs))], " ") + " …")}
}

// plan splits the output and names each slide's blocks by their input
// addresses.
func (r *regrouped) plan(dir string, level int) Plan {
	p := Plan{Direction: dir, Level: level}
	for n, s := range SplitDoc(&model.Doc{Blocks: r.out}, level) {
		ps := PlanSlide{N: n + 1, Master: s.Master, Title: s.TitleText()}
		if s.Heading != nil {
			ps.Blocks = append(ps.Blocks, r.planBlock(s.Heading))
		}
		for _, bl := range s.Body {
			ps.Blocks = append(ps.Blocks, r.planBlock(bl))
		}
		for _, bl := range s.Notes {
			ps.Notes = append(ps.Notes, r.planBlock(bl))
		}
		p.Slides = append(p.Slides, ps)
	}
	return p
}

func (r *regrouped) planBlock(bl *model.Block) PlanBlock {
	a := r.origin[bl]
	if a == "" {
		a = "(new)"
		if bl.Kind == model.Heading {
			a = "(new) " + model.PlainText(bl.Inlines)
		}
	}
	return PlanBlock{Address: a, What: r.what[bl]}
}
