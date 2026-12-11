package slots

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/odf"
	"github.com/LaPingvino/inquire/ooxml"
)

// ErrByPlace is Merge asked to go by place: the content by place is
// FromPDF's, its blocks naming their slots, merged by role.
var ErrByPlace = errors.New("merge by place: make the content with FromPDF (each block names its slot) and merge it by role")

// Options are how a merge goes.
type Options struct {
	// By is how content goes to slots: "role" (the default), "order",
	// "place" (FromPDF's content, merged by role: Merge itself refuses
	// it with ErrByPlace)
	By string
	// Map is --slots map.toml: slots given content by hand, styles
	// mapped by hand
	Map *Map
	// Values are field values over the content's: a row of data
	// ("name" and "data.name" are the same), title, author, date
	Values map[string]string
}

// Map is a --slots file: [slots] gives a slot a content block ("#id")
// or a literal text; [like] maps a content style to a sample style.
type Map struct {
	Slots map[string]string `toml:"slots"`
	Like  map[string]string `toml:"like"`
}

// ReadMap reads a --slots file.
func ReadMap(data []byte) (*Map, error) {
	m := &Map{}
	if _, err := toml.Decode(string(data), m); err != nil {
		return nil, fmt.Errorf("--slots: %w", err)
	}
	return m, nil
}

// Report is what a merge did: what went where, what did not fit, the
// filler left, the content with nowhere to go, the fields filled and
// left, the styles mapped, and what could not be kept (docs/DESIGN.md
// principle 7).
type Report struct {
	Mode     string      `json:"mode"` // slots, content (a {{content}} paragraph), body (the body replaced), fields
	Placed   []Placement `json:"placed,omitempty"`
	Left     []string    `json:"filler_left,omitempty"`
	Homeless []string    `json:"nowhere,omitempty"`
	Fields   []FieldUse  `json:"fields,omitempty"`
	Styles   []string    `json:"styles,omitempty"`
	Changed  []string    `json:"changed_parts"`
	Notes    []string    `json:"notes,omitempty"`
	// Warnings are what was asked for and not done as asked: a
	// {slot=ID} or a --slots entry naming no slot of the sample
	Warnings []string `json:"warnings,omitempty"`
}

// Placement is one slot filled.
type Placement struct {
	Slot     string   `json:"slot"`
	Role     string   `json:"role"`
	From     []string `json:"from"`
	Words    int      `json:"words"`
	Capacity int      `json:"capacity,omitempty"` // a fixed slot's words
	Over     bool     `json:"over,omitempty"`     // more words than the slot holds
	Appended bool     `json:"appended,omitempty"` // content with no slot of its own went on here
	// SampleWords and SampleLines are what an elastic slot's Lorem Ipsum
	// took; Lines what the text takes at the slot's words a line;
	// Longer: noticeably more than the sample's (Longer)
	SampleWords int  `json:"sample_words,omitempty"`
	SampleLines int  `json:"sample_lines,omitempty"`
	Lines       int  `json:"lines,omitempty"`
	Longer      bool `json:"longer,omitempty"`
}

// FieldUse is a placeholder filled (or left: no value).
type FieldUse struct {
	Name   string `json:"name"`
	Kind   string `json:"kind"` // text ({{name}}), if ({{#if name}}: Filled is whether its text stays), field, control`
	Part   string `json:"part"`
	Value  string `json:"value,omitempty"`
	Filled bool   `json:"filled"`
	// Text is the placeholder as written, when it is not {{Name}} (a
	// bracket's "[Company Name]")
	Text string `json:"text,omitempty"`
}

func (r *Report) note(f string, a ...any) { r.Notes = append(r.Notes, fmt.Sprintf(f, a...)) }

func (r *Report) warn(f string, a ...any) { r.Warnings = append(r.Warnings, fmt.Sprintf(f, a...)) }

// Merge pours content into a sample (docs/TEMPLATES.md): the sample's
// package patched in place — its parts other than those the new text
// lives in byte for byte — with the content in its slots (by role, in
// order, or as Map says), or at its {{content}} paragraph, or as its
// whole body when it has neither; then its placeholders filled from
// the content's metadata and data and Options.Values. content nil
// fills the placeholders only (a letter whose text is the sample's).
func Merge(s *Sample, content *bundle.Bundle, o Options) ([]byte, *Report, error) {
	if o.By == "place" {
		return nil, nil, ErrByPlace
	}
	if o.By != "" && o.By != "role" && o.By != "order" {
		return nil, nil, fmt.Errorf("--by %s: role, order or place", o.By)
	}
	rep := &Report{Mode: "fields"}
	values := fieldValues(content, o.Values)
	var out []byte
	var err error
	switch s.Format {
	case "pptx":
		out, err = mergePPTX(s, content, o, values, rep)
	case "docx", "odt":
		out, err = mergeDocument(s, content, o, values, rep)
	default:
		err = fmt.Errorf("merge: a %s sample is not filled", s.Format)
	}
	if err != nil {
		return nil, nil, err
	}
	if content != nil && strings.TrimSpace(content.Meta.Title) != "" && !titlePlaced(rep) {
		rep.note("the content's title %q has no place in the sample (no title slot, no {{title}} field): it is not in the result",
			content.Meta.Title)
	}
	if content == nil && s.Bundle != nil && findContentPara(s.Bundle.Doc.Blocks) != nil {
		rep.note("the sample's {{content}} paragraph is kept as it is: no content was given")
	}
	if err := changedParts(s.Data, out, rep); err != nil {
		return nil, nil, err
	}
	return out, rep, nil
}

// mergePPTX fills a deck's placeholder shapes (their text: a picture
// placeholder is not filled yet), then its placeholders.
func mergePPTX(s *Sample, content *bundle.Bundle, o Options, values map[string]string, rep *Report) ([]byte, error) {
	m := &merger{s: s, o: o, rep: rep, values: values, styles: sampleStyles(s), xml: map[string][]Unit{}, flow: map[string][]Unit{}}
	data := s.Data
	if content != nil {
		rep.Mode = "slots"
		m.plan(content)
		var err error
		if data, err = m.phase2(data, content); err != nil {
			return nil, err
		}
	}
	return fillFields("pptx", data, values, rep)
}

// titlePlaced reports whether the content's title went somewhere: a
// title slot, a title field.
func titlePlaced(rep *Report) bool {
	for _, p := range rep.Placed {
		if p.Role == RoleTitle {
			return true
		}
	}
	for _, f := range rep.Fields {
		if f.Name == "title" && f.Filled {
			return true
		}
	}
	return false
}

// fieldValues are the values placeholders take: the content's title,
// author, date and data, then the given values (a row's) over them.
func fieldValues(c *bundle.Bundle, given map[string]string) map[string]string {
	v := map[string]string{}
	if c != nil {
		for k, x := range map[string]string{"title": c.Meta.Title, "author": c.Meta.Author, "date": c.Meta.Date} {
			if x != "" {
				v[k] = x
			}
		}
		flatten("data", c.Data, v)
	}
	for k, x := range given {
		v[FieldName(k)] = x
	}
	return v
}

func flatten(prefix string, m map[string]any, into map[string]string) {
	for k, x := range m {
		switch t := x.(type) {
		case map[string]any:
			flatten(prefix+"."+k, t, into)
		default:
			into[prefix+"."+k] = fmt.Sprint(t)
		}
	}
}

// changedParts lists the parts a merge changed; a sample's part gone
// means the package was written anew instead of patched: an error.
func changedParts(src, out []byte, rep *Report) error {
	a, err := office.OpenPackage(src)
	if err != nil {
		return err
	}
	b, err := office.OpenPackage(out)
	if err != nil {
		return fmt.Errorf("merge: the result is not a package: %w", err)
	}
	for _, n := range a.Names() {
		if !b.Has(n) {
			return fmt.Errorf("merge: the sample's %s is gone from the result: it was written anew, not patched in place", n)
		}
		x, _ := a.Read(n)
		y, _ := b.Read(n)
		if !bytes.Equal(x, y) {
			rep.Changed = append(rep.Changed, n)
		}
	}
	for _, n := range b.Names() {
		if !a.Has(n) {
			rep.Changed = append(rep.Changed, n+" (added)")
		}
	}
	sort.Strings(rep.Changed)
	return nil
}

// patchable are the parts the DOCX and ODT writers change when they patch
// a package's text; any other changed means the package was written anew.
var patchable = regexp.MustCompile(`^(word/(document|styles|numbering|footnotes|endnotes|comments|commentsExtended)\.xml|` +
	`word/_rels/.*|word/media/.*|\[Content_Types\]\.xml|docProps/core\.xml|content\.xml|styles\.xml|meta\.xml|` +
	`META-INF/manifest\.xml|Pictures/.*)$`)

// patchedOnly makes sure the writer patched the package rather than
// wrote it anew (it does when the passthrough index does not fit): a
// merge must keep the sample's parts.
func patchedOnly(before, after []byte) error {
	a, err := office.OpenPackage(before)
	if err != nil {
		return err
	}
	b, err := office.OpenPackage(after)
	if err != nil {
		return err
	}
	for _, n := range a.Names() {
		x, _ := a.Read(n)
		y, err := b.Read(n)
		if err != nil || !bytes.Equal(x, y) && !patchable.MatchString(n) {
			return fmt.Errorf("merge: the sample came out written anew, not patched (its %s is not kept): "+
				"InQuire cannot pour into this sample without losing its look", n)
		}
	}
	return nil
}

// reimport reads a package (the sample after the first pass) as a
// passthrough bundle to change.
func reimport(format string, data []byte) (*bundle.Bundle, error) {
	if format == "odt" {
		return odf.Read(data, odf.Options{Passthrough: true})
	}
	return ooxml.Read(data, ooxml.Options{Passthrough: true})
}

// export writes the bundle patched back into its package, what the
// patch cannot keep said in the report.
func export(format string, b *bundle.Bundle, rep *Report) ([]byte, error) {
	var buf bytes.Buffer
	var err error
	warn := func(loss string) { rep.warn("%s", loss) }
	if format == "odt" {
		err = odf.ExportWarn(b, &buf, warn)
	} else {
		err = ooxml.ExportWarn(b, &buf, warn)
	}
	return buf.Bytes(), err
}

// mergeDocument merges into a DOCX or ODT in two passes over the
// sample's package. The first writes into the package's XML in place:
// content controls, table cells, headers and footers, fill-in labels,
// ODF placeholders, pictures. The second edits the text the package
// holds as blocks (the main flow, text boxes) through its passthrough
// bundle, which the text's own writer patches back in: only the
// elements that changed are written anew. Then the placeholders in
// every part are filled.
func mergeDocument(s *Sample, content *bundle.Bundle, o Options, values map[string]string, rep *Report) ([]byte, error) {
	m := &merger{s: s, o: o, rep: rep, values: values, styles: sampleStyles(s), xml: map[string][]Unit{}, flow: map[string][]Unit{}}
	data := s.Data
	var edit func() bool // the second pass's edit of m.b
	if content != nil {
		switch at := findContentPara(s.Bundle.Doc.Blocks); {
		case at != nil:
			rep.Mode = "content"
			edit = func() bool { return m.pour(content, at.ID()) }
		case len(s.Slots) > 0:
			rep.Mode = "slots"
			m.plan(content)
			edit = func() bool { return m.fillFlow() }
		default:
			rep.Mode = "body"
			edit = func() bool { return m.replaceBody(content) }
		}
	}
	data, err := m.phase2(data, content)
	if err != nil {
		return nil, err
	}
	if edit != nil && (rep.Mode != "slots" || len(m.flow) > 0 || len(m.after) > 0) {
		if m.b, err = reimport(s.Format, data); err != nil {
			return nil, err
		}
		m.copyFiles(content)
		if edit() {
			m.b.Data = mergeData(m.b.Data, content.Data)
			before := data
			if data, err = export(s.Format, m.b, m.rep); err != nil {
				return nil, err
			}
			if err := patchedOnly(before, data); err != nil {
				return nil, err
			}
		}
	}
	return fillFields(s.Format, data, values, rep)
}

// merger is one merge into a document sample.
type merger struct {
	s      *Sample
	b      *bundle.Bundle // the second pass's bundle
	o      Options
	rep    *Report
	values map[string]string
	styles *styleSet
	// xml are the slots the first pass fills (in the package's XML),
	// flow those the second (in the bundle's blocks), with their units;
	// after the units that go on after a slot (in the bundle's blocks)
	xml, flow, after map[string][]Unit
}

// mergeData is the sample's data with the content's over it (the
// writers fill the content's fields from it).
func mergeData(a, c map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range a {
		out[k] = v
	}
	for k, v := range c {
		out[k] = v
	}
	return out
}

// copyFiles gives the sample's bundle the content's pictures.
func (m *merger) copyFiles(c *bundle.Bundle) {
	for name, data := range c.Files {
		if strings.HasPrefix(name, "passthrough/") {
			continue
		}
		if old, ok := m.b.Files[name]; ok && !bytes.Equal(old, data) {
			m.rep.note("the content's %s has the name of a picture of the sample's: the content's is used", name)
		}
		m.b.Files[name] = data
	}
}

// findContentPara is the paragraph that holds only {{content}}.
func findContentPara(bs []*model.Block) *model.Block {
	var found *model.Block
	model.Walk(bs, func(b, _ *model.Block) bool {
		if found == nil && b.Kind == model.Para && strings.TrimSpace(model.PlainText(b.Inlines)) == "{{content}}" {
			found = b
		}
		return found == nil
	})
	return found
}

// contentBlocks are a content's blocks to pour: cloned, their ids
// cleared where the sample has them, their styles the sample's.
func (m *merger) contentBlocks(bs []*model.Block, def string) []*model.Block {
	out := model.CloneBlocks(bs)
	model.Walk(out, func(b, _ *model.Block) bool {
		if b.Attr.ID != "" && m.styles.ids[b.Attr.ID] {
			b.Attr.ID = ""
		}
		return true
	})
	for _, b := range out {
		m.mapStyles(b, def)
	}
	return out
}

// pour puts the content where {{content}} is (the paragraph at).
func (m *merger) pour(c *bundle.Bundle, id string) bool {
	at := byID(m.b.Doc.Blocks, id)
	if at == nil {
		m.rep.note("the {{content}} paragraph (%s) was not found again after the first pass: the content is not placed", id)
		return false
	}
	var body, notes []*model.Block
	for _, b := range c.Doc.Blocks {
		if b.Kind == model.Footnote {
			notes = append(notes, b)
		} else {
			body = append(body, b)
		}
	}
	nb := m.contentBlocks(body, at.Attr.Style())
	if len(nb) > 0 && (nb[0].Kind == model.Para || nb[0].Kind == model.Heading) {
		nb[0].Attr.ID = at.ID() // over the {{content}} paragraph: its look
	}
	m.b.Doc.Blocks = replaceIn(m.b.Doc.Blocks, []string{at.ID()}, nb)
	m.b.Doc.Blocks = append(m.b.Doc.Blocks, m.contentBlocks(notes, "")...)
	m.rep.Placed = append(m.rep.Placed, Placement{Slot: "{{content}}", Role: RoleBody, From: []string{fmt.Sprintf("%d blocks", len(body))},
		Words: words0(body)})
	m.leftFiller()
	return true
}

// replaceBody puts the content in place of the sample's whole body
// (its frames kept: they stand on the page, not in the text).
func (m *merger) replaceBody(c *bundle.Bundle) bool {
	var keep []*model.Block
	n := 0
	for _, b := range m.b.Doc.Blocks {
		if b.Kind == model.Div && b.Attr.Get("frame") != "" {
			keep = append(keep, b)
			continue
		}
		n++
	}
	body := c.Doc.Blocks
	m.b.Doc.Blocks = append(keep, m.contentBlocks(body, "")...)
	m.rep.note("the sample has no filler and no {{content}}: its body (%d blocks) is replaced by the content whole", n)
	m.rep.Placed = append(m.rep.Placed, Placement{Slot: "body", Role: RoleBody, From: []string{fmt.Sprintf("%d blocks", len(body))},
		Words: words0(body)})
	return true
}

func words0(bs []*model.Block) int {
	n := 0
	for _, b := range bs {
		n += len(strings.Fields(model.BlockText(b)))
	}
	return n
}

// replaceIn replaces the blocks ids name (a range, first to last) in a
// list, or in a div under it, by with.
func replaceIn(bs []*model.Block, ids []string, with []*model.Block) []*model.Block {
	first, last := -1, -1
	for i, b := range bs {
		if b.ID() == ids[0] && first < 0 {
			first = i
		}
		if b.ID() == ids[len(ids)-1] && first >= 0 {
			last = i
		}
	}
	if first >= 0 && last >= first {
		out := append([]*model.Block{}, bs[:first]...)
		out = append(out, with...)
		return append(out, bs[last+1:]...)
	}
	for _, b := range bs {
		if b.Kind == model.Div {
			b.Children = replaceIn(b.Children, ids, with)
		}
	}
	return bs
}

// byID finds a block anywhere in the document.
func byID(bs []*model.Block, id string) *model.Block {
	var found *model.Block
	model.Walk(bs, func(b, _ *model.Block) bool {
		if found == nil && b.ID() == id {
			found = b
		}
		return found == nil
	})
	return found
}

// phase1 reports whether a slot is filled through the bundle: text of
// the main flow or a frame held in whole blocks, not a content control.
func phase1(sl *Slot) bool {
	return (sl.Container == Flow || sl.Container == Frame) && !sl.Partial && sl.Filler != Control && sl.Filler != Placeholder &&
		sl.Role != RoleLabel && len(sl.Blocks) > 0
}

// plan gives the content's units to the slots, for the two passes.
func (m *merger) plan(c *bundle.Bundle) {
	wantTitle := false
	for _, sl := range m.s.Slots {
		wantTitle = wantTitle || sl.Role == RoleTitle
	}
	us := m.mapped(c, units(c, wantTitle))
	a := assign(m.s, us, m.o.By)
	m.rep.Warnings = append(m.rep.Warnings, a.warnings...)
	for i := range m.s.Slots {
		sl := &m.s.Slots[i]
		got := a.to[sl.ID]
		if len(got) == 0 {
			continue
		}
		pl := Placement{Slot: sl.ID, Role: sl.Role, Appended: a.appended[sl.ID]}
		for _, u := range got {
			pl.From = append(pl.From, u.Name())
			pl.Words += u.Words()
		}
		if !sl.Capacity.Elastic && sl.Capacity.Words > 0 {
			pl.Capacity = sl.Capacity.Words
			pl.Over = pl.Words > sl.Capacity.Words
		}
		longer(&pl, sl)
		m.rep.Placed = append(m.rep.Placed, pl)
		if phase1(sl) {
			m.flow[sl.ID] = got
		} else {
			m.xml[sl.ID] = got
		}
	}
	for _, id := range sortedKeys(a.after) {
		pl := Placement{Slot: "after " + id, Role: "flow", Appended: true}
		for _, u := range a.after[id] {
			pl.From = append(pl.From, u.Name())
			pl.Words += u.Words()
		}
		m.rep.Placed = append(m.rep.Placed, pl)
	}
	m.after = a.after
	for _, u := range a.homeless {
		m.rep.Homeless = append(m.rep.Homeless, u.Name())
	}
	m.leftFiller()
}

// longer measures a placement into an elastic slot of Lorem Ipsum
// against the filler it replaces: the lines the text takes at the
// slot's words a line against the lines the filler took. Longer is
// half again as many lines and two more at least (a one-line subtitle
// may take two; a four-line body seven, not six). A prompt or a
// control holds no size ("Click here to enter text." asks for any
// length), and a fixed slot has its capacity (Over) instead.
func longer(pl *Placement, sl *Slot) {
	c := sl.Capacity
	if !c.Elastic || c.PerLine <= 0 || c.Lines <= 0 || sl.Filler != Lorem {
		return
	}
	pl.SampleWords, pl.SampleLines = c.Words, c.Lines
	pl.Lines = (pl.Words + c.PerLine - 1) / c.PerLine
	pl.Longer = pl.Lines >= c.Lines+2 && 2*pl.Lines >= 3*c.Lines
}

// fillFlow fills the slots of the main flow and the text boxes in the
// second pass's bundle, and puts the content with no slot of its own
// after the slot before it.
func (m *merger) fillFlow() bool {
	for _, last := range sortedKeys(m.after) {
		var nb []*model.Block
		for _, u := range m.after[last] {
			def := m.styles.byRole[u.Role] // a quote's source in the sample's source style
			if def == "" || len(u.Blocks) > 0 {
				def = m.styles.byRole[RoleBody]
			}
			nb = append(nb, m.contentBlocks(unitBlocks(u), def)...)
		}
		if !insertAt(&m.b.Doc.Blocks, last, nb) {
			m.b.Doc.Blocks = append(m.b.Doc.Blocks, nb...)
			m.rep.note("%s was not found again: what goes after it is at the end", last)
		}
	}
	for i := range m.s.Slots {
		sl := &m.s.Slots[i]
		if got := m.flow[sl.ID]; len(got) > 0 {
			m.fillBlocks(sl, got)
		}
	}
	return len(m.flow) > 0 || len(m.after) > 0
}

// insertAt puts blocks after the block id names (in a div too).
func insertAt(bs *[]*model.Block, id string, with []*model.Block) bool {
	for i, b := range *bs {
		if b.ID() == id {
			out := append(append(append([]*model.Block{}, (*bs)[:i+1]...), with...), (*bs)[i+1:]...)
			*bs = out
			return true
		}
		if b.Kind == model.Div && insertAt(&b.Children, id, with) {
			return true
		}
	}
	return false
}

// mapped takes out the units --slots gives a slot by hand.
func (m *merger) mapped(c *bundle.Bundle, us []Unit) []Unit {
	if m.o.Map == nil || len(m.o.Map.Slots) == 0 {
		return us
	}
	taken := map[*model.Block]bool{}
	var out []Unit
	ids := make([]string, 0, len(m.o.Map.Slots))
	for id := range m.o.Map.Slots {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		v := m.o.Map.Slots[id]
		if m.s.Slot(id) == nil {
			if sl := m.s.Holding(id); sl != nil {
				m.rep.warn("--slots names %s: it is not a slot of its own but one of slot %s's blocks (%s): what it gives goes there",
					id, sl.ID, strings.Join(sl.Blocks, " "))
				id = sl.ID
			} else {
				what := "the text it gives is not placed"
				if strings.HasPrefix(v, "#") {
					what = "the block it gives (" + v + ") goes with the rest of the content instead"
				} else {
					m.rep.Homeless = append(m.rep.Homeless, fmt.Sprintf("--slots %s %q", id, preview(v)))
				}
				m.rep.warn("--slots names %s: the sample has no slot %s: %s (inquire slots lists the slots)", id, id, what)
				continue
			}
		}
		if ref, ok := strings.CutPrefix(v, "#"); ok {
			b := byID(c.Doc.Blocks, ref)
			if b == nil {
				m.rep.note("--slots gives %s #%s: the content has no such block", id, ref)
				continue
			}
			taken[b] = true
			out = append(out, Unit{Role: blockRole(b), Blocks: []*model.Block{b}, Slot: id})
			continue
		}
		out = append(out, Unit{Role: m.s.Slot(id).Role, Text: v, Slot: id})
	}
	for _, u := range us {
		var keep []*model.Block
		for _, b := range u.Blocks {
			if !taken[b] {
				keep = append(keep, b)
			}
		}
		if len(u.Blocks) > 0 && len(keep) == 0 {
			continue
		}
		if len(u.Blocks) > 0 {
			u.Blocks = keep
		}
		out = append(out, u)
	}
	return out
}

// leftFiller reports the slots no content filled.
func (m *merger) leftFiller() {
	filled := map[string]bool{}
	for _, p := range m.rep.Placed {
		filled[p.Slot] = true
	}
	for _, sl := range m.s.Slots {
		if !filled[sl.ID] {
			if m.rep.Mode == "content" && sl.Container == Flow {
				continue // the text around {{content}} is the sample's own
			}
			m.rep.Left = append(m.rep.Left, fmt.Sprintf("%s (%s, %s: %q)", sl.ID, sl.Role, sl.Filler, preview(sl.Text)))
		}
	}
}

// unitBlocks are the blocks a unit is (a text unit a paragraph).
func unitBlocks(u Unit) []*model.Block {
	if len(u.Blocks) > 0 {
		return u.Blocks
	}
	return []*model.Block{{Kind: model.Para, Inlines: []model.Inline{model.T(u.Text)}}}
}

// fillBlocks puts units in place of a slot's blocks; the new blocks take
// the old ones' ids (so each is written over its element: its paragraph
// properties and its first run's look), those past them the slot's
// style.
func (m *merger) fillBlocks(sl *Slot, us []Unit) {
	var olds []*model.Block
	for _, id := range sl.Blocks {
		if b := byID(m.b.Doc.Blocks, id); b != nil {
			olds = append(olds, b)
		}
	}
	var src []*model.Block
	for _, u := range us {
		src = append(src, unitBlocks(u)...)
	}
	def := sl.Style // what goes on past the slot's own blocks: in its style when it is text, else the body's
	if HeadingLevel(sl.Role) > 0 || sl.Role == RoleTitle || sl.Role == RoleSubtitle || sl.Role == RoleCaption || sl.Role == RoleSource {
		def = m.styles.byRole[RoleBody]
	}
	nb := m.contentBlocks(src, def)
	if len(olds) != len(sl.Blocks) {
		m.rep.note("%s: some of its blocks were not found again: its content goes where the first is", sl.ID)
	}
	for i, b := range nb {
		if len(olds) == 0 {
			break
		}
		old := olds[min(i, len(olds)-1)]
		if b.Kind != old.Kind && (!isPara(b) || !isPara(old)) {
			continue
		}
		keepLook(b, old)
		if i >= len(olds) {
			continue // past the slot's own blocks: their look, not their place
		}
		takePlace(b, old)
	}
	m.b.Doc.Blocks = replaceIn(m.b.Doc.Blocks, sl.Blocks, nb)
}

// takePlace puts a block in a filler block's place: its id (so the
// writer writes it over that element, keeping its paragraph properties
// and first run's look) and its style (a list's or quote's paragraphs
// the filler's first paragraph's).
func takePlace(b, old *model.Block) {
	b.Attr.ID = old.ID()
	if b.Kind == old.Kind && (b.Kind != model.Heading || b.Level == old.Level) {
		setClass(b, old.Attr.Style())
	}
	if b.Kind == model.List || b.Kind == model.Quote {
		cls := firstStyle(old)
		model.Walk(b.Children, func(c, _ *model.Block) bool {
			if isPara(c) {
				setClass(c, cls)
			}
			return true
		})
	}
}

// keepLook gives a block the filler's paragraph settings it does not set
// itself (alignment, indents, spacing, tab stops): the slot keeps its
// look; a quote's or list's paragraphs those of the filler's first.
func keepLook(b, old *model.Block) {
	carry := func(to *model.Block, from model.Attr) {
		for _, kv := range from.KV {
			if !to.Attr.Has(kv.Key) && kv.Key != "source" {
				to.Attr.Set(kv.Key, kv.Value)
			}
		}
	}
	carry(b, old.Attr)
	if b.Kind == model.List || b.Kind == model.Quote {
		var first *model.Block
		model.Walk(old.Children, func(c, _ *model.Block) bool {
			if first == nil && isPara(c) {
				first = c
			}
			return first == nil
		})
		if first != nil {
			model.Walk(b.Children, func(c, _ *model.Block) bool {
				if isPara(c) {
					carry(c, first.Attr)
				}
				return true
			})
		}
	}
}

func isPara(b *model.Block) bool { return b.Kind == model.Para || b.Kind == model.Heading }

// setClass makes a block's style cls ("" none).
func setClass(b *model.Block, cls string) {
	if len(b.Attr.Classes) > 0 {
		b.Attr.Classes = b.Attr.Classes[1:]
	}
	if cls != "" {
		b.Attr.Classes = append([]string{cls}, b.Attr.Classes...)
	}
}

// templateTypes are a template's main content type and its document's.
var templateTypes = [][2]string{
	{"wordprocessingml.template.main+xml", "wordprocessingml.document.main+xml"},
	{"presentationml.template.main+xml", "presentationml.presentation.main+xml"},
	{"opendocument.text-template", "opendocument.text"},
}

// AsDocument makes a package written from a template (.dotx, .ott,
// .potx) a document (.docx, .odt, .pptx): its main part's content type
// (its mimetype) the document's.
func AsDocument(data []byte) ([]byte, error) {
	pkg, err := office.OpenPackage(data)
	if err != nil {
		return nil, err
	}
	changed := map[string][]byte{}
	for _, name := range []string{"[Content_Types].xml", "mimetype", "META-INF/manifest.xml"} {
		d, err := pkg.Read(name)
		if err != nil {
			continue
		}
		s := string(d)
		for _, t := range templateTypes {
			s = strings.ReplaceAll(s, t[0], t[1])
		}
		if s != string(d) {
			changed[name] = []byte(s)
		}
	}
	if len(changed) == 0 {
		return data, nil
	}
	var buf bytes.Buffer
	if err := pkg.Rewrite(&buf, changed, nil); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
