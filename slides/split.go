// Package slides is the slide structure of a document (docs/DESIGN.md
// §9, §10): where slides break, their masters, bodies and speaker notes,
// and the conversions between documents and slides.
//
// Split is deterministic and is what every slide writer (PPTX, ODP,
// Beamer, PDF) lays out: per slide a master name, a title, the body
// blocks in order and the notes blocks. Body blocks keep pauses
// (model.Pause), incremental lists and divs, and `::: columns`; Steps
// says at which build step each of them appears.
package slides

import (
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/edit"
	"github.com/LaPingvino/inquire/model"
)

// The masters a slide gets when it names none (DESIGN.md §5.1).
const (
	TitleMaster   = "Title"
	SectionMaster = "Section"
	ContentMaster = "Content"
)

// Slide is one slide.
type Slide struct {
	// Title is the slide's title (the heading's inlines; nil untitled).
	Title []model.Inline
	// Heading is the block the title came from (nil: an untitled slide,
	// started by a break, {slide=new} or content before any heading).
	Heading *model.Block
	// Anchor is the break with an id that started an untitled slide (an
	// imported deck's slide that has no title): such a slide is kept even
	// when it is empty.
	Anchor *model.Block
	// Master is the master the slide uses.
	Master string
	// Section is a section title slide (a heading above the slide level).
	Section bool
	// Body is the slide's content in order, notes left out.
	Body []*model.Block
	// Notes are the speaker notes' blocks.
	Notes []*model.Block
	// Footnotes are the definitions of the footnotes the slide refers to.
	Footnotes []*model.Block
	// Before are raw blocks that stand outside any slide, before this one
	// (a Beamer \appendix, text an import kept for its own format);
	// After, on the last slide only, those after it.
	Before, After []*model.Block
	// Source are the addresses (#id, #heading/N, #/N) of the top-level
	// blocks the slide was made from, in order.
	Source []string
}

// Level is the heading level that starts a slide: meta's slide-level if
// set, else pandoc's rule: the highest level (smallest number) of a
// heading followed directly by content. A heading with an explicit
// master=…, and a first block that is a heading and the only one of its
// level (the deck's title), are left out of that count. With no such
// heading the deepest heading's level is used; 0 when there are no
// headings (slides break at --- only). Meta's slide-level -1 (Marp's
// rule) is breaks only, whatever the headings: a heading that opens a
// slide is its title.
func Level(b *bundle.Bundle) int {
	if b.Meta.SlideLevel != 0 {
		return b.Meta.SlideLevel
	}
	return LevelOf(b.Doc)
}

// LevelOf is Level's rule on a document without meta.
func LevelOf(d *model.Doc) int {
	count := map[int]int{}
	deepest := 0
	for _, bl := range d.Blocks {
		if bl.Kind == model.Heading {
			count[bl.Level]++
			deepest = max(deepest, bl.Level)
		}
	}
	best := 0
	for i, bl := range d.Blocks {
		if bl.Kind != model.Heading || bl.Attr.Has("master") || i+1 >= len(d.Blocks) {
			continue
		}
		if i == firstContent(d.Blocks) && count[bl.Level] == 1 {
			continue // the title
		}
		next := d.Blocks[i+1]
		if next.Kind == model.Heading || next.Kind == model.Break || next.Kind == model.Footnote {
			continue
		}
		if best == 0 || bl.Level < best {
			best = bl.Level
		}
	}
	if best == 0 {
		return deepest
	}
	return best
}

// firstContent is the index of the first block that is not raw.
func firstContent(bs []*model.Block) int {
	for i, bl := range bs {
		if !IsRaw(bl) {
			return i
		}
	}
	return len(bs)
}

// IsRaw reports whether a block is content for one format only: a
// passthrough block or a raw code block (```=latex).
func IsRaw(bl *model.Block) bool {
	return bl.Kind == model.Raw || bl.Kind == model.Code && strings.HasPrefix(bl.Lang, "=")
}

// IsNotes reports whether a top-level block is speaker notes: a
// `::: notes` div (or a div with the class notes), or a block with
// notes=true.
func IsNotes(bl *model.Block) bool {
	return bl.Kind == model.Div && bl.Attr.HasClass("notes") || bl.Attr.Get("notes") == "true"
}

// Split breaks a document into slides (DESIGN.md §9.1, §10.1 rule 6):
//
//   - a thematic break ends a slide; a break with an id starts one,
//     kept even when it stays empty (an imported untitled slide), and a
//     heading right after it is that slide's title;
//   - a heading at the slide level starts one, a heading above it starts
//     a section slide, headings below it stay in the slide's body;
//   - `::: notes` divs and blocks with notes=true are the speaker notes;
//   - {slide=new} starts an untitled slide at the block, {slide=same} on
//     a heading keeps it in the slide before, {slide=skip} leaves the
//     block out, a div {.slide} is one slide (its first heading the
//     title);
//   - the first slide uses the Title master, section slides Section,
//     the rest Content; master=… on the heading (or on the break or the
//     first block that starts the slide) overrides;
//   - raw blocks before any content, or marked outside=slide, stand
//     between slides (Before/After), not on one;
//   - footnote definitions go with the slides that refer to them, those
//     no slide refers to with the last.
//
// A slide with no title, body or notes is dropped.
func Split(b *bundle.Bundle) []Slide { return SplitDoc(b.Doc, Level(b)) }

// SplitDoc is Split with the slide level given.
//
//nolint:gocyclo,funlen // one case a kind of block that starts or ends a slide
func SplitDoc(d *model.Doc, level int) []Slide {
	addrs := edit.Addresses(d)
	notes := map[string]*model.Block{}
	for _, bl := range d.Blocks {
		if bl.Kind == model.Footnote {
			notes[bl.Label] = bl
		}
	}
	var out []Slide
	var cur *Slide
	var before []*model.Block
	pendingMaster := ""
	content := false // a slide has been started
	closeSlide := func() {
		if cur != nil && (cur.Heading != nil || cur.Anchor != nil || len(cur.Body) > 0 || len(cur.Notes) > 0) {
			out = append(out, *cur)
		} else if cur != nil {
			before = append(before, cur.Before...)
		}
		cur = nil
	}
	start := func(h *model.Block, addr string, master string) {
		closeSlide()
		content = true
		cur = &Slide{Heading: h, Before: before, Master: master}
		before = nil
		if master == "" {
			cur.Master = pendingMaster
		}
		pendingMaster = ""
		if h != nil {
			cur.Title = h.Inlines
			cur.Section = h.Level < level
			cur.Source = append(cur.Source, addr)
			if m := h.Attr.Get("master"); m != "" {
				cur.Master = m
			}
		}
	}
	for i, bl := range d.Blocks {
		addr := addrs[i]
		slide := bl.Attr.Get("slide")
		switch {
		case slide == "skip", bl.Kind == model.Footnote:
			continue
		case IsRaw(bl) && (!content || bl.Attr.Get("outside") == "slide"):
			closeSlide()
			before = append(before, bl)
			continue
		case bl.Kind == model.Break && bl.Attr.ID != "":
			start(nil, "", bl.Attr.Get("master"))
			cur.Anchor = bl
			cur.Source = append(cur.Source, addr)
			continue
		case bl.Kind == model.Break:
			closeSlide()
			pendingMaster = bl.Attr.Get("master")
			content = true
			continue
		case bl.Kind == model.Heading && bl.Level <= level && slide != "same" && cur != nil && cur.Anchor != nil &&
			cur.Heading == nil && len(cur.Body) == 0 && len(cur.Notes) == 0 && bl.Attr.ID == "":
			// a title given to an untitled slide: the heading right after its
			// anchoring break (one with an id of its own anchors its own
			// slide: the break's slide is an empty one)
			cur.Heading, cur.Title = bl, bl.Inlines
			cur.Section = bl.Level < level
			cur.Source = append(cur.Source, addr)
			if m := bl.Attr.Get("master"); m != "" {
				cur.Master = m
			}
			continue
		case bl.Kind == model.Heading && bl.Level <= level && slide != "same":
			start(bl, addr, "")
			continue
		case bl.Kind == model.Heading && level <= 0 && slide != "same" &&
			(cur == nil || cur.Heading == nil && len(cur.Body) == 0 && len(cur.Notes) == 0):
			if cur == nil {
				start(bl, addr, "")
			} else {
				cur.Heading, cur.Title = bl, bl.Inlines
				cur.Source = append(cur.Source, addr)
				if m := bl.Attr.Get("master"); m != "" {
					cur.Master = m
				}
			}
			continue
		case bl.Kind == model.Div && bl.Attr.HasClass("slide"):
			var h *model.Block
			kids := bl.Children
			if len(kids) > 0 && kids[0].Kind == model.Heading {
				h, kids = kids[0], kids[1:]
			}
			start(h, addr, bl.Attr.Get("master"))
			if h == nil {
				cur.Source = append(cur.Source, addr)
			}
			for _, k := range kids {
				if IsNotes(k) {
					cur.Notes = append(cur.Notes, notesOf(k)...)
				} else if k.Attr.Get("slide") != "skip" {
					cur.Body = append(cur.Body, k)
				}
			}
			closeSlide()
			continue
		case slide == "new" || cur == nil:
			start(nil, "", bl.Attr.Get("master"))
		}
		cur.Source = append(cur.Source, addr)
		if IsNotes(bl) {
			cur.Notes = append(cur.Notes, notesOf(bl)...)
			continue
		}
		if cur.Master == "" && cur.Heading == nil && len(cur.Body) == 0 {
			cur.Master = bl.Attr.Get("master")
		}
		cur.Body = append(cur.Body, bl)
	}
	closeSlide()
	if len(before) > 0 && len(out) > 0 {
		out[len(out)-1].After = before
	} else if len(before) > 0 {
		out = append(out, Slide{Before: before, Master: TitleMaster})
	}
	for n := range out {
		s := &out[n]
		if s.Master == "" {
			switch {
			case n == 0:
				s.Master = TitleMaster
			case s.Section:
				s.Master = SectionMaster
			default:
				s.Master = ContentMaster
			}
		}
		if s.Master == TitleMaster {
			s.Section = false // the deck's title, not a section
		}
		s.Footnotes = footnotesOf(s, notes)
	}
	if len(out) > 0 { // notes no slide cites (endnotes, notes cited from notes) go with the last
		cited := map[string]bool{}
		for _, s := range out {
			for _, fn := range s.Footnotes {
				cited[fn.Label] = true
			}
		}
		last := &out[len(out)-1]
		for _, bl := range d.Blocks {
			if bl.Kind == model.Footnote && !cited[bl.Label] {
				cited[bl.Label] = true
				last.Footnotes = append(last.Footnotes, bl)
			}
		}
	}
	return out
}

// notesOf are a notes block's blocks: a div's children, or the block.
func notesOf(bl *model.Block) []*model.Block {
	if bl.Kind == model.Div && bl.Attr.HasClass("notes") {
		return bl.Children
	}
	return []*model.Block{bl}
}

func footnotesOf(s *Slide, defs map[string]*model.Block) []*model.Block {
	var out []*model.Block
	seen := map[string]bool{}
	title := &model.Block{Kind: model.Para, Inlines: s.Title}
	all := append(append([]*model.Block{title}, s.Body...), s.Notes...)
	model.WalkInlines(all, func(in *model.Inline) {
		if in.Kind == model.NoteRef && !seen[in.Text] && defs[in.Text] != nil {
			seen[in.Text] = true
			out = append(out, defs[in.Text])
		}
	})
	return out
}

// Incremental reports whether a list's items appear one at a time: it
// has the class incremental, or stands in an incremental div (inherited)
// and has not the class nonincremental.
func Incremental(list *model.Block, inherited bool) bool {
	if list.Attr.HasClass("nonincremental") {
		return false
	}
	return inherited || list.Attr.HasClass("incremental")
}

// Steps numbers the build steps of a slide's body: each block, list item
// and nested block maps to the step at which it appears (0: with the
// slide; blocks missing from the map appear with their parent). A pause
// starts a new step for what follows it; each item of an incremental
// list is a step of its own. The result's Count is the number of steps
// after the first.
func Steps(body []*model.Block) Build {
	bd := Build{At: map[*model.Block]int{}}
	step := 0
	var walk func(bs []*model.Block, inc bool)
	walk = func(bs []*model.Block, inc bool) {
		for _, bl := range bs {
			switch {
			case bl.Kind == model.Pause:
				step++
				bd.At[bl] = step
			case bl.Kind == model.List && Incremental(bl, inc):
				bd.At[bl] = step + 1
				for _, it := range bl.Children {
					step++
					bd.At[it] = step
				}
			case bl.Kind == model.Div && !bl.Attr.HasClass("notes"):
				bd.At[bl] = step
				in := inc
				if bl.Attr.HasClass("incremental") {
					in = true
				} else if bl.Attr.HasClass("nonincremental") {
					in = false
				}
				walk(bl.Children, in)
			default:
				bd.At[bl] = step
			}
		}
	}
	walk(body, false)
	bd.Count = step
	return bd
}

// Build is a slide's build steps (Steps).
type Build struct {
	At    map[*model.Block]int
	Count int
}

// Of is the step a block appears at, given its parent's (for blocks
// Steps did not number, such as an item's paragraphs).
func (b Build) Of(bl *model.Block, parent int) int {
	if s, ok := b.At[bl]; ok {
		return s
	}
	return parent
}

// TitleText is a slide's title as plain text.
func (s Slide) TitleText() string { return model.PlainText(s.Title) }

// IsFigure reports whether a paragraph is a picture alone (a figure),
// or a picture alone in a link (a picture to click).
func IsFigure(bl *model.Block) bool {
	if bl.Kind != model.Para {
		return false
	}
	_, _, ok := figure(bl.Inlines)
	return ok
}

// figure is the one picture of inlines that hold nothing else but
// blank text, and the link around it.
func figure(ins []model.Inline) (model.Inline, string, bool) {
	var img model.Inline
	link := ""
	n := 0
	for _, in := range ins {
		switch {
		case in.Kind == model.Image:
			img = in
			n++
		case in.Kind == model.Link && !strings.HasPrefix(in.URL, "#"):
			inner, l, ok := figure(in.Children)
			if !ok || l != "" {
				return img, "", false
			}
			img, link = inner, in.URL
			n++
		case in.Kind == model.Text && strings.TrimSpace(in.Text) == "", in.Kind == model.SoftBreak:
		default:
			return img, "", false
		}
	}
	return img, link, n == 1
}

// Figure is a figure paragraph's picture.
func Figure(bl *model.Block) model.Inline {
	img, _, _ := figure(bl.Inlines)
	return img
}

// FigureLink is the link a figure's picture stands in ("" none).
func FigureLink(bl *model.Block) string {
	_, link, _ := figure(bl.Inlines)
	return link
}
