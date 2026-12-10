package slots

import (
	"fmt"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/model"
)

// Unit is a piece of the content that goes to one slot: a heading, a
// run of body paragraphs, a list, a quote, a picture, a table, a
// sidebar's div, the title.
type Unit struct {
	Role   string
	Blocks []*model.Block
	// Text, when Blocks is empty, is the unit's text (the title from the
	// metadata, a quote's source, a literal from --slots)
	Text string
	// Slot is the slot the content asks for ({slot=id}), if any
	Slot string
}

// Words is a unit's text's word count.
func (u Unit) Words() int { return len(strings.Fields(u.text())) }

func (u Unit) text() string {
	if len(u.Blocks) == 0 {
		return u.Text
	}
	var parts []string
	for _, b := range u.Blocks {
		parts = append(parts, model.BlockText(b))
	}
	return strings.Join(parts, " ")
}

// Name is how the report names a unit: its first block's id, else its
// first words.
func (u Unit) Name() string {
	if len(u.Blocks) > 0 && u.Blocks[0].ID() != "" && u.Blocks[0].Attr.ID != "" {
		return "#" + u.Blocks[0].ID()
	}
	return u.Role + " " + fmt.Sprintf("%q", preview(u.text()))
}

// blockRole is a content block's role.
func blockRole(b *model.Block) string {
	if r := StyleRole(b.Attr.Style(), b.Attr.Style(), 0); r != "" && b.Kind != model.Heading {
		return r
	}
	switch b.Kind {
	case model.Heading:
		return Heading(b.Level)
	case model.List:
		return RoleList
	case model.Quote:
		return RoleQuote
	case model.Table:
		return "table"
	case model.Div:
		if b.Attr.Get("table") == "grid" {
			return "table"
		}
	case model.Para:
		if pictureOnly(b) != nil {
			return RolePicture
		}
	}
	return RoleBody
}

// pictureOnly is the picture a paragraph holds alone (nil if none).
func pictureOnly(b *model.Block) *model.Inline {
	var img *model.Inline
	for i, in := range b.Inlines {
		switch {
		case in.Kind == model.Image && img == nil:
			img = &b.Inlines[i]
		case in.Kind == model.Text && strings.TrimSpace(in.Text) == "", in.Kind == model.SoftBreak:
		default:
			return nil
		}
	}
	return img
}

// units cuts the content into units: body paragraphs next to each other
// make one; a quote with a source gives a source unit after it; the
// metadata's title is the title unit, else a lone top heading is.
func units(c *bundle.Bundle, wantTitle bool) []Unit {
	var out []Unit
	var title *model.Block
	if wantTitle {
		if t := strings.TrimSpace(c.Meta.Title); t != "" {
			out = append(out, Unit{Role: RoleTitle, Text: t})
		} else if title = loneTopHeading(c.Doc.Blocks); title != nil {
			out = append(out, Unit{Role: RoleTitle, Blocks: []*model.Block{title}})
		}
	}
	for _, b := range c.Doc.Blocks {
		if b.Kind == model.Footnote || b == title {
			continue
		}
		role := blockRole(b)
		if slot := b.Attr.Get("slot"); slot != "" {
			out = append(out, Unit{Role: role, Blocks: []*model.Block{b}, Slot: slot})
			continue
		}
		if n := len(out); n > 0 && joins(out[n-1], b, role) {
			out[n-1].Blocks = append(out[n-1].Blocks, b)
			continue
		}
		out = append(out, Unit{Role: role, Blocks: []*model.Block{b}})
		if b.Kind == model.Quote && b.Attr.Get("source") != "" {
			out = append(out, Unit{Role: RoleSource, Text: "— " + b.Attr.Get("source")})
		}
	}
	return out
}

// joins reports whether a block goes on in the unit before it: a
// paragraph of body text (or a sidebar's) after another, a div of body
// text after body text.
func joins(last Unit, b *model.Block, role string) bool {
	if last.Slot != "" || last.Role != role || len(last.Blocks) == 0 {
		return false
	}
	if role == RoleBody && b.Kind == model.Div {
		return true
	}
	return joinsRole[role] && b.Kind == model.Para && last.Blocks[len(last.Blocks)-1].Kind == model.Para
}

// joinsRole are the roles whose paragraphs next to each other make one
// unit (a slot holds them together).
var joinsRole = map[string]bool{RoleBody: true, RoleSidebar: true}

// loneTopHeading is the document's first block when it is the only
// heading of the highest level (a Markdown file's "# Title").
func loneTopHeading(bs []*model.Block) *model.Block {
	if len(bs) == 0 || bs[0].Kind != model.Heading {
		return nil
	}
	for _, b := range bs[1:] {
		if b.Kind == model.Heading && b.Level <= bs[0].Level {
			return nil
		}
	}
	return bs[0]
}

// assignment is which units go to which slot (in slot order), the
// units with no slot of their own that go on after a block of the main
// flow (by its id) or into a slide's body shape, and the units with
// nowhere to go.
type assignment struct {
	to       map[string][]Unit
	after    map[string][]Unit
	appended map[string]bool // into the slot (a shape's text)
	homeless []Unit
	// warnings are what the content asked for and did not get ({slot=}
	// naming no slot)
	warnings []string
}

// fits reports whether a unit can go to a slot by its role.
func fits(u Unit, sl *Slot) bool {
	if sl.Filler == Picture || sl.Role == RolePicture {
		return u.Role == RolePicture
	}
	if u.Role == RolePicture {
		return false
	}
	switch {
	case u.Role == sl.Role:
		return true
	case sl.Container == Shape && sl.Role == RoleTitle && HeadingLevel(u.Role) > 0:
		return true // a slide's title: the content's headings
	case HeadingLevel(u.Role) > 0 && HeadingLevel(sl.Role) > 0:
		return false // another level: in a later pass
	case u.Role == RoleSource && sl.Role == RoleCaption, u.Role == RolePull && sl.Role == RoleQuote:
		return true
	}
	return false
}

// shapeGoesOn are the roles that go on in a slide's body shape after its
// text, for want of a slot of their own.
var shapeGoesOn = map[string]bool{RoleBody: true, RoleList: true, RoleQuote: true, RoleSource: true, RoleCaption: true}

// assign gives the units to the slots: by an explicit slot first, then
// by role (by = "role") or in reading order (by = "order"). Slots are
// looked for from the last one filled on (reading order), then from the
// start.
func assign(s *Sample, us []Unit, by string) assignment {
	as := &assigner{s: s, a: assignment{to: map[string][]Unit{}, after: map[string][]Unit{}, appended: map[string]bool{}},
		used: map[string]bool{}}
	for _, u := range us {
		if u.Slot != "" {
			if sl := s.Slot(u.Slot); sl != nil {
				as.give(sl, u)
				continue
			}
			if sl := s.Holding(u.Slot); sl != nil {
				as.warn("{slot=%s}: %s is not a slot of its own but one of slot %s's blocks (%s): %s went there", u.Slot, u.Slot, sl.ID,
					strings.Join(sl.Blocks, " "), u.Name())
				as.give(sl, u)
				continue
			}
			before := as.placed()
			as.byRole(u, by)
			as.warn("{slot=%s}: the sample has no slot %s: %s went %s instead (inquire slots lists the slots)", u.Slot, u.Slot, u.Name(),
				as.wentTo(before, by))
			continue
		}
		as.byRole(u, by)
	}
	return as.a
}

// byRole gives a unit the first free slot it fits (by role, or in
// order), else puts it on after the content before it.
func (as *assigner) byRole(u Unit, by string) {
	var sl *Slot
	if by == "order" {
		sl = as.free(func(u Unit, sl *Slot) bool {
			return (sl.Filler == Picture) == (u.Role == RolePicture) && u.Role != "table"
		}, u)
	} else {
		sl = as.free(fits, u)
		if sl == nil && HeadingLevel(u.Role) > 0 { // a heading of another level
			sl = as.free(func(u Unit, sl *Slot) bool { return HeadingLevel(sl.Role) > 0 }, u)
		}
		if sl == nil && u.Role == "table" && as.table(u) {
			return
		}
	}
	if sl == nil {
		as.goOn(u)
		return
	}
	as.giveRun(sl, u)
}

// giveRun gives a unit to a slot and, when the slot was cut from a run
// with the free slots after it, deals the unit's blocks out over them
// (a subtitle's prompt and the body of Lorem Ipsum under it: the
// content's first paragraph and the rest).
func (as *assigner) giveRun(sl *Slot, u Unit) {
	var run []*Slot
	for _, r := range as.s.Run(sl.ID) {
		if as.used[r.ID] {
			break
		}
		run = append(run, r)
	}
	if len(run) < 2 || len(u.Blocks) < 2 {
		as.give(sl, u)
		return
	}
	for k, bs := range deal(run, u.Blocks) {
		if len(bs) > 0 {
			as.give(run[k], Unit{Role: u.Role, Blocks: bs, Slot: u.Slot})
		}
	}
}

func (as *assigner) warn(f string, a ...any) {
	as.a.warnings = append(as.a.warnings, fmt.Sprintf(f, a...))
}

// tally is how many units went where so far: to slots, after blocks,
// nowhere.
type tally struct{ to, after, homeless map[string]int }

func (as *assigner) placed() tally {
	t := tally{to: map[string]int{}, after: map[string]int{}, homeless: map[string]int{"": len(as.a.homeless)}}
	for k, v := range as.a.to {
		t.to[k] = len(v)
	}
	for k, v := range as.a.after {
		t.after[k] = len(v)
	}
	return t
}

// wentTo says where the last unit went, against a tally before it.
func (as *assigner) wentTo(before tally, by string) string {
	how := "by its role"
	if by == "order" {
		how = "in order"
	}
	for _, sl := range as.s.Slots {
		if len(as.a.to[sl.ID]) > before.to[sl.ID] {
			return fmt.Sprintf("%s, to %s", how, sl.ID)
		}
	}
	for k, v := range as.a.after {
		if len(v) > before.after[k] {
			return fmt.Sprintf("on after %s, for want of a slot of its own", k)
		}
	}
	if len(as.a.homeless) > before.homeless[""] {
		return "nowhere: it is not in the result"
	}
	return "nowhere"
}

// assigner is an assignment being made.
type assigner struct {
	s      *Sample
	a      assignment
	used   map[string]bool
	cursor int
	// where units with no slot go on: after a block of the main flow,
	// into a body shape
	lastFlow, lastShape string
}

// free is the first free slot a unit fits, from the cursor on.
func (as *assigner) free(pass func(Unit, *Slot) bool, u Unit) *Slot {
	n := len(as.s.Slots)
	for k := range n {
		sl := &as.s.Slots[(as.cursor+k)%n]
		if !as.used[sl.ID] && !strings.HasPrefix(boundName(sl.Tag), "data.") && pass(u, sl) {
			return sl
		}
	}
	return nil
}

// give gives a unit to a slot.
func (as *assigner) give(sl *Slot, u Unit) {
	as.used[sl.ID] = true
	as.a.to[sl.ID] = append(as.a.to[sl.ID], u)
	for i := range as.s.Slots {
		if as.s.Slots[i].ID == sl.ID {
			as.cursor = i + 1
		}
	}
	as.lastShape = ""
	switch {
	case sl.Container == Flow && len(sl.Blocks) > 0:
		as.lastFlow = sl.Blocks[len(sl.Blocks)-1]
	case sl.Container == Shape && sl.Role == RoleBody:
		as.lastShape = sl.ID
	}
}

// goOn puts a unit with no slot of its own where the content before it
// went: in the same slide's body shape, after the same block of the
// main flow; else it has nowhere to go.
func (as *assigner) goOn(u Unit) {
	switch {
	case as.lastShape != "" && (shapeGoesOn[u.Role] || HeadingLevel(u.Role) > 0):
		as.a.to[as.lastShape] = append(as.a.to[as.lastShape], u)
		as.a.appended[as.lastShape] = true
	case as.lastFlow != "" && (len(u.Blocks) > 0 || u.Role == RoleSource):
		as.a.after[as.lastFlow] = append(as.a.after[as.lastFlow], u)
	default:
		as.a.homeless = append(as.a.homeless, u)
	}
}

// table gives a content table's cells to a sample table's cell slots;
// it reports whether there was one.
func (as *assigner) table(u Unit) bool {
	runs := tableSlots(as.s, as.used, u)
	for _, run := range runs {
		for i, id := range run.ids {
			as.a.to[id] = append(as.a.to[id], Unit{Role: RoleCell, Text: run.texts[i]})
			as.used[id] = true
		}
		for _, l := range run.left {
			as.a.homeless = append(as.a.homeless, Unit{Role: "table cell", Text: l})
		}
		if t, _, _ := strings.Cut(run.ids[0], "/"); as.s.Bundle != nil && byID(as.s.Bundle.Doc.Blocks, t) != nil {
			as.lastFlow, as.lastShape = t, "" // a table of the main flow: what has no slot goes on after it
		}
	}
	return len(runs) > 0
}

// cellRun is a sample table's cell slots and the texts a content table
// gives them, in reading order.
type cellRun struct{ ids, texts, left []string }

// tableSlots pairs a content table's cells with the first sample table
// whose cells are free slots, row by row.
func tableSlots(s *Sample, used map[string]bool, u Unit) []cellRun {
	if len(u.Blocks) == 0 {
		return nil
	}
	texts := tableTexts(u.Blocks[0])
	byTable := map[string][]string{}
	var order []string
	for _, sl := range s.Slots {
		if sl.Container != Cell || used[sl.ID] {
			continue
		}
		t, _, _ := strings.Cut(sl.ID, "/")
		if _, ok := byTable[t]; !ok {
			order = append(order, t)
		}
		byTable[t] = append(byTable[t], sl.ID)
	}
	if len(order) == 0 {
		return nil
	}
	var run cellRun
	took := map[[2]int]bool{}
	for _, id := range byTable[order[0]] {
		r, c := cellAt(id)
		if r <= len(texts) && c <= len(texts[r-1]) {
			run.ids = append(run.ids, id)
			run.texts = append(run.texts, texts[r-1][c-1])
			took[[2]int{r, c}] = true
		}
	}
	if len(run.ids) == 0 {
		return nil
	}
	for r, row := range texts {
		for c, t := range row {
			if !took[[2]int{r + 1, c + 1}] && strings.TrimSpace(t) != "" {
				run.left = append(run.left, fmt.Sprintf("r%dc%d %q", r+1, c+1, preview(t)))
			}
		}
	}
	return []cellRun{run}
}

// cellAt is a cell id's row and column (from 1).
func cellAt(id string) (r, c int) {
	_, rc, _ := strings.Cut(id, "/")
	_, _ = fmt.Sscanf(rc, "r%dc%d", &r, &c)
	return
}

// tableTexts are a content table's cells' text, by row.
func tableTexts(b *model.Block) [][]string {
	var out [][]string
	if b.Kind == model.Table {
		for _, row := range b.Rows {
			var r []string
			for _, c := range row {
				r = append(r, model.PlainText(c))
			}
			out = append(out, r)
		}
		return out
	}
	for _, row := range b.Children {
		var r []string
		for _, c := range row.Children {
			r = append(r, model.BlockText(c))
		}
		out = append(out, r)
	}
	return out
}
