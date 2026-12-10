// Package slots finds where a sample — a template from a gallery, a
// workbook whose text is only filler — wants its text (docs/TEMPLATES.md):
// the filler (Lorem Ipsum, "Click here to enter text.", content controls
// showing their placeholder, ODF placeholders, PowerPoint placeholder
// shapes, picture placeholders), cut into slots, each a spot of filler in
// one container (Lorem Ipsum paragraphs next to each other, a prompt, a
// control: a range of the main flow's paragraphs, a text box, a table
// cell, a shape, a header or footer), each with an id, a guessed
// role, a capacity measured by laying it out and the sample's text
// around it. Merge pours a text into them.
package slots

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/render"
)

// The containers a slot is in (Slot.Container).
const (
	Flow       = "flow"    // the main flow: paragraphs that grow the document
	Frame      = "frame"   // a text box or frame, fixed in size
	Cell       = "cell"    // a table cell: fixed across, growing down
	Header     = "header"  // a running head
	Footer     = "footer"  // a running foot
	Shape      = "shape"   // a slide's shape
	PictureBox = "picture" // a picture's frame
)

// Slot is a place in the sample where text (or a picture) goes.
type Slot struct {
	// ID is the slot's address: a block's id (p4, Sidebar-p2), the
	// first of a range, a cell's (p18/r2c2), a header's paragraph's
	// (header1/p1), a slide's shape's (s2/sp3)
	ID        string `json:"id"`
	Container string `json:"container"`
	Role      string `json:"role"`
	// Filler is what kind of filler holds it (lorem, prompt, control,
	// placeholder, picture)
	Filler string `json:"filler"`
	// Text is the filler's text, Style the paragraph style it is in
	Text  string `json:"text"`
	Style string `json:"style,omitempty"`
	// Blocks are the content blocks it covers, by id, in order
	Blocks []string `json:"blocks,omitempty"`
	// Part is the package part it is in
	Part string `json:"part"`
	// Partial: the filler is part of its paragraph (a content control in
	// a line of text); Before and After are then the paragraph's own
	// text around it, else the text of the blocks next to the slot
	Partial bool   `json:"partial,omitempty"`
	Before  string `json:"before,omitempty"`
	After   string `json:"after,omitempty"`
	// Tag is a content control's tag (or alias), a placeholder's
	// description
	Tag string `json:"tag,omitempty"`
	// Frame is the frame (text box) a frame's slot is in
	Frame    string       `json:"frame,omitempty"`
	Capacity Capacity     `json:"capacity"`
	Boxes    []render.Box `json:"boxes,omitempty"`
	// at is where in Part the slot is filled, for a merge (see locator)
	at locator
	// box is the id of the render's box a slot with no blocks of the
	// bundle's is drawn in (a DOCX header's paragraph: its frame's block)
	box string
	// run is the run of filler a slot was cut from with its neighbours
	// (0: alone): a run of one container and role, cut where the filler
	// changes; content going into its first slot is dealt out over it
	run int
}

// locator is the element a merge fills a slot through: a content
// control (sdt), a paragraph (para, label), a table cell (cell), an ODF
// placeholder, a slide's shape (sp); Pos its start in the sample's Part.
type locator struct {
	Kind string
	Pos  int
}

// Capacity is how much a slot holds, measured by laying text out in its
// style and box. A fixed slot (a frame, a header, a shape) holds about
// Words words in Lines lines; an elastic one (the main flow, a cell's
// height) grows: Words and Lines are what the filler takes, PerLine how
// many words a line holds.
type Capacity struct {
	Elastic bool    `json:"elastic"`
	Words   int     `json:"words"`
	Lines   int     `json:"lines"`
	PerLine int     `json:"words_per_line,omitempty"`
	W       float64 `json:"w_pt,omitempty"`
	H       float64 `json:"h_pt,omitempty"`
}

// Field is a placeholder the sample fills from the content's metadata or
// a row of data: {{title}}, {{data.name}}, a Word MERGEFIELD, a content
// control or ODF field bound to a name.
type Field struct {
	Name string `json:"name"`
	Part string `json:"part"`
	// Kind is how it is written: text ({{name}}), mergefield, control,
	// odf (a user field), bracket ("Dear [Name],": a bracketed
	// placeholder among a paragraph's own text)
	Kind string `json:"kind"`
	// Text is the placeholder as the sample writes it (a bracket's)
	Text string `json:"text,omitempty"`
}

// Sample is what a sample holds: its slots in reading order and its
// placeholders.
type Sample struct {
	Format string  `json:"format"`
	Slots  []Slot  `json:"slots"`
	Fields []Field `json:"fields,omitempty"`
	// Notes are what could not be read or measured, said
	Notes []string `json:"notes,omitempty"`
	// Bundle is the sample imported (with passthrough)
	Bundle *bundle.Bundle `json:"-"`
	// Data is the sample's file
	Data []byte `json:"-"`
	// Layout are the boxes of the sample laid out: every block's,
	// frame's and table cell's (render.Result.Boxes)
	Layout []render.Box `json:"-"`
}

// Slot is the slot of an id (nil if none).
func (s *Sample) Slot(id string) *Slot {
	for i := range s.Slots {
		if s.Slots[i].ID == id {
			return &s.Slots[i]
		}
	}
	return nil
}

// Holding is the slot whose blocks hold a block id (nil if none): a
// block of a run of filler is no slot of its own.
func (s *Sample) Holding(id string) *Slot {
	for i := range s.Slots {
		for _, b := range s.Slots[i].Blocks {
			if b == id {
				return &s.Slots[i]
			}
		}
	}
	return nil
}

// FormatOf is the sample format a file name says ("docx", "odt",
// "pptx"; template extensions too), "" when not one.
func FormatOf(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".docx", ".dotx", ".docm", ".dotm":
		return "docx"
	case ".odt", ".ott":
		return "odt"
	case ".pptx", ".potx":
		return "pptx"
	}
	return ""
}

// Find reads a sample's slots and fields.
func Find(data []byte, format string) (*Sample, error) {
	var s *Sample
	var err error
	switch format {
	case "docx":
		s, err = findDOCX(data)
	case "odt":
		s, err = findODT(data)
	case "pptx":
		s, err = findPPTX(data)
	default:
		return nil, fmt.Errorf("slots: a %s sample is not read (DOCX, ODT and PPTX are)", format)
	}
	if err != nil {
		return nil, err
	}
	s.Format, s.Data = format, data
	return s, nil
}

// preview is a text's first words.
func preview(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > 60 {
		return string(r[:60]) + "…"
	}
	return s
}

// candidate is a unit of filler before slots are cut: a block (or a
// control, cell, header paragraph) and what it is.
type candidate struct {
	Slot
	group string // units of one group and role join into one slot
}

// cut joins candidates into slots: Lorem Ipsum paragraphs next to each
// other in one container and of a joining role (body, list, quote,
// sidebar) make one slot; a prompt, a control, a placeholder is a spot
// of its own ("[Company Name]" then "[Street Address]", a subtitle's
// prompt then a body of Lorem Ipsum are two). The slots a run of one
// container and role is cut into share a run, so a merge deals the
// content that goes to the first over them in order.
func cut(cands []candidate) []Slot {
	var out []Slot
	joins := map[string]bool{RoleBody: true, RoleList: true, RoleQuote: true, RoleSidebar: true}
	var lastGroup string
	runs := 0
	for i, c := range cands {
		n := len(out)
		inRun := n > 0 && i > 0 && c.group != "" && c.group == lastGroup && !c.Partial && !out[n-1].Partial &&
			joins[c.Role] && out[n-1].Role == c.Role && out[n-1].Filler != Picture && c.Filler != Picture
		lastGroup = c.group
		switch {
		case inRun && c.Filler == Lorem && out[n-1].Filler == Lorem:
			prev := &out[n-1]
			prev.Text += "\n" + c.Text
			prev.Blocks = append(prev.Blocks, c.Blocks...)
			prev.After = c.After
			continue
		case inRun:
			if out[n-1].run == 0 {
				runs++
				out[n-1].run = runs
			}
			c.run = out[n-1].run
		}
		out = append(out, c.Slot)
	}
	return out
}

// Run are the slots of a slot's run, from it on, in order: the slot
// alone when it was cut from none.
func (s *Sample) Run(id string) []*Slot {
	for i := range s.Slots {
		if s.Slots[i].ID != id {
			continue
		}
		out := []*Slot{&s.Slots[i]}
		for k := i + 1; s.Slots[i].run != 0 && k < len(s.Slots) && s.Slots[k].run == s.Slots[i].run; k++ {
			out = append(out, &s.Slots[k])
		}
		return out
	}
	return nil
}

// deal deals blocks out over a run's slots in order: each as many as it
// has blocks of filler, the last the rest.
func deal[T any](sls []*Slot, bs []T) [][]T {
	out := make([][]T, len(sls))
	for k, sl := range sls {
		n := max(len(sl.Blocks), 1)
		if k == len(sls)-1 || n > len(bs) {
			n = len(bs)
		}
		out[k], bs = bs[:n], bs[n:]
	}
	return out
}
