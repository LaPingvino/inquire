package slides

import "github.com/LaPingvino/inquire/model"

// JoinLevel is the slide level of the content Join writes.
const JoinLevel = 2

// Part is one slide as a reader of a deck (PPTX, ODP) found it.
type Part struct {
	// ID is the slide's anchor: its title heading's id, or, untitled,
	// the id of the break that starts it.
	ID string
	// Master is the master (layout) the slide uses.
	Master string
	// Title is the title's text (nil: untitled).
	Title []model.Inline
	// Body is the content in order; Notes the speaker notes.
	Body, Notes []*model.Block
	// Foot are the paragraphs of the slide's footnotes box (a text box
	// named FootnotesName): Join makes them footnotes again, and the
	// superscript labels on the slide that cite them note references.
	Foot []*model.Block
}

// Join is the inverse of Split for a deck a reader found: blocks that
// Split, at slide level JoinLevel (which the bundle's meta must say),
// gives back as the same slides, in order, with the same masters,
// titles, bodies and notes. A titled slide starts at a level-2 heading
// (level 1 for a Section slide) carrying the slide's id; an untitled one
// at a break with the id, so that it is kept even when empty. master=…
// is written only where Split's default would differ.
func Join(parts []Part) []*model.Block {
	var out []*model.Block
	notes := joinFootnotes(parts)
	for n, p := range parts {
		var anchor *model.Block
		if len(p.Title) > 0 {
			level := JoinLevel
			def := ContentMaster
			if p.Master == SectionMaster {
				level, def = JoinLevel-1, SectionMaster
			}
			if n == 0 {
				def = TitleMaster
			}
			anchor = &model.Block{Kind: model.Heading, Level: level, Inlines: p.Title}
			if p.Master != "" && p.Master != def {
				anchor.Attr.Set("master", p.Master)
			}
		} else {
			def := ContentMaster
			if n == 0 {
				def = TitleMaster
			}
			anchor = &model.Block{Kind: model.Break}
			if p.Master != "" && p.Master != def {
				anchor.Attr.Set("master", p.Master)
			}
		}
		anchor.Attr.ID = p.ID
		out = append(out, anchor)
		out = append(out, p.Body...)
		if len(p.Notes) > 0 {
			out = append(out, &model.Block{Kind: model.Div, Attr: model.Attr{Classes: []string{"notes"}}, Children: p.Notes})
		}
	}
	return append(out, notes...)
}
