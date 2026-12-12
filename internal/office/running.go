package office

import (
	"fmt"
	"strings"

	"github.com/BurntSushi/toml"
	"strconv"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/layout"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/style"
)

// Running heads and feet, parts and recto/verso starts in a fresh office
// document (docs/SECTIONS.md): the document cut where a new page role
// begins, as Word's sections and ODF's master pages say it. A section
// starts at a part's first block, at a block whose page break asks for a
// side (recto, verso), and at a level-1 heading on a new page (an
// opening page: Word's first-page header, ODF's first master page).

// Section is where a section starts: the top-level block (by index in
// Doc.Blocks; 0 the document's start), the side it starts on ("" a new
// page, "recto", "verso"), whether its first page is an opening one, and
// its numbering (Restart nil: going on) in its form (resolved: the one
// in force). Every section after the first starts on a new page.
type Section struct {
	Block   int
	Side    string
	Opening bool
	Restart *int
	Format  string
}

// Sections are a fresh document's sections, the first at its start (nil
// when it needs none: no running content, parts, sides nor number form).
func Sections(b *bundle.Bundle, s *style.Sheet) []Section {
	lay := b.Layout
	if lay == nil {
		return nil
	}
	format := lay.Page.NumberFormat
	first := Section{Format: format, Restart: lay.Page.FirstNumber}
	out := []Section{first}
	cut := false
	for i, bl := range b.Doc.Blocks {
		side, broken, opening, part := startOf(lay, s, bl)
		numbered := part != nil && part.Numbering != nil
		if !numbered && (!broken || side == "" && (!opening || !lay.Page.Running())) {
			continue // (a plain page break; a level-1 heading not on a new page, or with no running content to leave off)
		}
		sec := Section{Block: i, Side: side, Opening: opening, Format: format}
		if numbered {
			sec.Restart = part.Numbering.Restart
			if part.Numbering.Format != "" {
				format = part.Numbering.Format
				sec.Format = format
			}
		}
		if i == 0 { // the document's start: its own
			sec.Side = ""
			if sec.Restart == nil {
				sec.Restart = first.Restart
			}
			out[0] = sec
			continue
		}
		out = append(out, sec)
		cut = true
	}
	if !cut && !lay.Page.Running() && lay.Page.NumberFormat == "" && !out[0].Opening {
		return nil
	}
	return out
}

// startOf is how a block starts: its page break (on a new page, the
// side), whether it opens a page (a level-1 heading or a part), its part.
func startOf(lay *layout.Layout, s *style.Sheet, bl *model.Block) (side string, broken, opening bool, part *layout.Part) {
	side, broken = breakOf(s, bl)
	opening = bl.Kind == model.Heading && bl.Level == 1
	if name := bl.Attr.Get("part"); name != "" {
		part = lay.Parts[name]
		if part == nil {
			part = &layout.Part{}
		}
		opening = true
		if st := part.PartStart(); st != "" {
			side, broken = map[string]string{"page": "", "recto": "recto", "verso": "verso"}[st], true
		}
	}
	return side, broken, opening, part
}

// SectionAt is the section starting at top-level block i, if one does.
func SectionAt(secs []Section, i int) (Section, bool) {
	for _, s := range secs {
		if s.Block == i && i > 0 {
			return s, true
		}
	}
	return Section{}, false
}

// breakOf is a block's page break: on a new page at all, and the side.
func breakOf(s *style.Sheet, b *model.Block) (side string, on bool) {
	var br *style.PageBreak
	if v, ok := style.ParseBreak(b.Attr.Get("page-break-before")); ok {
		br = &v
	} else if b.Kind == model.Para || b.Kind == model.Heading {
		name := b.Attr.Style()
		if name == "" || !s.Has(style.Paragraph, name) {
			name = "Body"
			if b.Kind == model.Heading {
				name = "Heading" + strconv.Itoa(min(max(b.Level, 1), 6))
			}
		}
		br = s.Resolve(style.Paragraph, name).PageBreakBefore
	}
	if b.Attr.HasClass("PageBreak") && !br.On() {
		return "", true
	}
	return string(br.Side()), br.On()
}

// RunningText is a [page] header's or footer's text for a side: "" (every
// page, when no side has its own), "recto", "verso"; and the paragraph
// style it prints in.
func RunningText(p layout.Page, region, side string) (text, st string) {
	all, recto, verso := p.Header, p.HeaderRecto, p.HeaderVerso
	st = "Header"
	if region == layout.RegionFooter {
		all, recto, verso, st = p.Footer, p.FooterRecto, p.FooterVerso, "Footer"
	}
	switch {
	case side == "recto" && recto != "":
		return recto, st + "Recto"
	case side == "verso" && verso != "":
		return verso, st + "Verso"
	}
	return all, st
}

// Sided reports whether the running content differs by side.
func Sided(p layout.Page) bool {
	return p.HeaderRecto != "" || p.HeaderVerso != "" || p.FooterRecto != "" || p.FooterVerso != ""
}

// OnOpening reports whether a region's running content prints on an
// opening page ([page] openings: the footer by default).
func OnOpening(p layout.Page, region string) bool {
	switch p.Openings {
	case layout.OpeningsBoth:
		return true
	case layout.OpeningsNone:
		return false
	case layout.OpeningsHeader:
		return region == layout.RegionHeader
	}
	return region == layout.RegionFooter
}

// RunningLosses says what of the running content an office document
// does not do: the padding (kept, not done), a part going on mid-page
// that restarts its numbers (a new page), the running content beside
// region frames (theirs give way).
func RunningLosses(b *bundle.Bundle, regions, patched bool) []string {
	lay := b.Layout
	if lay == nil {
		return nil
	}
	if patched && (lay.Page.Running() || len(lay.Parts) > 0) {
		return []string{"[page] header/footer and parts: a patched office document keeps its own headers, footers and sections (not exported)"}
	}
	var out []string
	if lay.Page.PadPages > 1 {
		out = append(out, "[page] pad-pages: the office document has no blank pages padding its count (kept, done again on the way back)")
	}
	if lay.Page.Running() && regions {
		out = append(out, "[page] header/footer beside header or footer frames: the running heads and feet are written, the frames are not")
	}
	for name, p := range lay.Parts {
		if p != nil && p.PartStart() == "" && p.Numbering != nil {
			out = append(out, "part "+name+": its numbering restarts on a new page (the office document restarts only there)")
		}
	}
	return out
}

// RunningProp keeps, in a fresh office document, the running content's
// layout ([page] header, footer, their sides, openings, number-format,
// pad-pages; the parts) and where parts and sides start (the blocks, by
// their text, and the styles asking for a side) as TOML: the office
// document says them as its own sections and master pages, which read
// back as region frames and page breaks.
const RunningProp = PropPrefix + "running"

type runningKeep struct {
	Page   layout.Page             `toml:"page"`
	Parts  map[string]*layout.Part `toml:"parts,omitempty"`
	Starts []runningStart          `toml:"starts,omitempty"`
	Sides  map[string]string       `toml:"sides,omitempty"` // paragraph style: recto or verso
}

type runningStart struct {
	Text string `toml:"text"`
	Part string `toml:"part,omitempty"`
	Side string `toml:"side,omitempty"`
}

// startKey is a block's text as runningStart has it.
func startKey(b *model.Block) string {
	t := []rune(model.BlockText(b))
	return string(t[:min(len(t), 60)])
}

// leading is the block a div starts with (its first block's, down to one
// that is no div): where a part set on the div starts, the block an
// office document has once the div is gone.
func leading(b *model.Block) *model.Block {
	for b.Kind == model.Div && len(b.Children) > 0 {
		b = b.Children[0]
	}
	return b
}

// RunningOut is the custom property keeping the running content (none
// when there is none).
func RunningOut(b *bundle.Bundle, s *style.Sheet) []Prop {
	lay := b.Layout
	if lay == nil {
		return nil
	}
	var k runningKeep
	p := lay.Page
	k.Page = layout.Page{Header: p.Header, Footer: p.Footer, HeaderRecto: p.HeaderRecto, HeaderVerso: p.HeaderVerso,
		FooterRecto: p.FooterRecto, FooterVerso: p.FooterVerso, Openings: p.Openings, NumberFormat: p.NumberFormat, PadPages: p.PadPages}
	k.Parts = lay.Parts
	for _, bl := range b.Doc.Blocks {
		part := bl.Attr.Get("part")
		side := ""
		if br, ok := style.ParseBreak(bl.Attr.Get("page-break-before")); ok {
			side = string(br.Side())
		}
		if part != "" || side != "" {
			k.Starts = append(k.Starts, runningStart{startKey(leading(bl)), part, side})
		}
	}
	for _, name := range s.Names(style.Paragraph) {
		if side := s.Get(style.Paragraph, name).PageBreakBefore.Side(); side != "" {
			if k.Sides == nil {
				k.Sides = map[string]string{}
			}
			k.Sides[name] = string(side)
		}
	}
	if k.Page == (layout.Page{}) && len(k.Parts) == 0 && len(k.Starts) == 0 && len(k.Sides) == 0 {
		return nil
	}
	var out strings.Builder
	if err := toml.NewEncoder(&out).Encode(k); err != nil {
		return nil
	}
	return []Prop{{Name: RunningProp, Value: out.String()}}
}

// RunningIn takes the running content back from its custom property:
// the layout's keys, the parts and sides on their blocks and styles, the
// region frames the office document's headers and footers read as (and
// their blocks) dropped for them. What it cannot take back as it was
// (a header edited in the office program: its frames kept, the keys not;
// a part's or side's block no longer found) is said in the notes.
func RunningIn(blocks []*model.Block, lay *layout.Layout, s *style.Sheet, props map[string]string) ([]*model.Block, []string) {
	v := props[RunningProp]
	if v == "" || lay == nil {
		return blocks, nil
	}
	var k runningKeep
	if _, err := toml.Decode(v, &k); err != nil {
		return blocks, []string{"the running heads' and parts' keys InQuire kept cannot be read: " + err.Error()}
	}
	var notes []string
	regions := runningRegions(blocks, lay)
	if k.Page.Running() && !sameRunning(regions, k.Page) {
		notes = append(notes, "the headers or footers were edited since InQuire wrote them: read as they are now "+
			"(frames), not as [page] header and footer")
		k.Page.Header, k.Page.Footer, k.Page.HeaderRecto, k.Page.HeaderVerso, k.Page.FooterRecto, k.Page.FooterVerso = "", "", "", "", "", ""
		regions = nil
	}
	p := &lay.Page
	p.Header, p.Footer, p.HeaderRecto, p.HeaderVerso = k.Page.Header, k.Page.Footer, k.Page.HeaderRecto, k.Page.HeaderVerso
	p.FooterRecto, p.FooterVerso, p.Openings = k.Page.FooterRecto, k.Page.FooterVerso, k.Page.Openings
	p.NumberFormat, p.PadPages = k.Page.NumberFormat, k.Page.PadPages
	if len(k.Parts) > 0 {
		lay.Parts = k.Parts
	}
	for name, side := range k.Sides {
		if st := s.Get(style.Paragraph, name); st != nil {
			b := style.PageBreak(side)
			st.PageBreakBefore = &b
		}
	}
	var frames []layout.Frame
	for _, f := range lay.AnchoredFrames {
		if regions[f.Name] == nil {
			frames = append(frames, f)
		}
	}
	lay.AnchoredFrames = frames
	var out []*model.Block
	for _, bl := range blocks {
		if regions[layout.FrameOf(bl)] == nil {
			out = append(out, bl)
		}
	}
	return out, append(notes, placeStarts(out, k.Starts)...)
}

// runningRegions are the region frames' blocks, by frame name.
func runningRegions(blocks []*model.Block, lay *layout.Layout) map[string]*model.Block {
	names := map[string]bool{}
	for _, f := range lay.AnchoredFrames {
		if f.Region == layout.RegionHeader || f.Region == layout.RegionFooter {
			names[f.Name] = true
		}
	}
	out := map[string]*model.Block{}
	for _, bl := range blocks {
		if n := layout.FrameOf(bl); names[n] {
			out[n] = bl
		}
	}
	return out
}

// sameRunning reports whether each region frame's text is one the page's
// running heads and feet say (an opening's empty one too).
func sameRunning(regions map[string]*model.Block, p layout.Page) bool {
	texts := map[string]bool{"": true}
	for _, t := range []string{p.Header, p.Footer, p.HeaderRecto, p.HeaderVerso, p.FooterRecto, p.FooterVerso} {
		texts[strings.Join(strings.Fields(djot.WriteInlines(djot.ParseInlines(t))), " ")] = true
	}
	for _, b := range regions {
		var parts []string
		model.Walk(b.Children, func(c, _ *model.Block) bool {
			if c.Kind == model.Para {
				parts = append(parts, djot.WriteInlines(c.Inlines))
			}
			return true
		})
		if !texts[strings.Join(strings.Fields(strings.Join(parts, " ")), " ")] {
			return false
		}
	}
	return true
}

// placeStarts puts the parts and sides back on their blocks, each found
// by its text after the one before (a block edited or gone is said); a
// part's or side's first paragraph loses the page-break-before = false a
// DOCX section's start reads as.
func placeStarts(blocks []*model.Block, starts []runningStart) []string {
	var notes []string
	from := 0
	for _, st := range starts {
		at := -1
		for i := from; i < len(blocks); i++ {
			if startKey(blocks[i]) == st.Text || startKey(leading(blocks[i])) == st.Text {
				at = i
				break
			}
		}
		if at < 0 {
			what := "part " + st.Part
			if st.Part == "" {
				what = "the " + st.Side + " start"
			}
			notes = append(notes, fmt.Sprintf("%s of the block starting %q: no such block now (edited?), left out", what, st.Text))
			continue
		}
		bl := blocks[at]
		if bl.Attr.Get("page-break-before") == "false" {
			bl.Attr.Delete("page-break-before")
		}
		if st.Part != "" {
			bl.Attr.Set("part", st.Part)
		}
		if st.Side != "" {
			bl.Attr.Set("page-break-before", st.Side)
		}
		from = at + 1
	}
	for _, bl := range blocks { // an opening's own section (a level-1 heading on a new page) read so too
		if bl.Kind == model.Heading && bl.Level == 1 && bl.Attr.Get("page-break-before") == "false" {
			bl.Attr.Delete("page-break-before")
		}
	}
	return notes
}
