package office

import (
	"maps"
	"slices"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/layout"
	"github.com/LaPingvino/inquire/model"
)

// HasMainFlow reports whether the layout's masters have frames the main
// flow runs through (docs/DESIGN.md §5: flow = "main").
func HasMainFlow(lay *layout.Layout) bool {
	return lay != nil && slices.ContainsFunc(slices.Collect(maps.Keys(lay.Masters)), func(m string) bool {
		return len(lay.FlowFrames(m, "main")) > 0
	})
}

// FlowHasNotes reports whether the main flow's text (the body outside
// anchored frames) refers to a note.
func FlowHasNotes(b *bundle.Bundle) bool {
	var flow []*model.Block
	for _, bl := range b.Doc.Blocks {
		if bl.Attr.Get("frame") == "" && bl.Kind != model.Footnote {
			flow = append(flow, bl)
		}
	}
	notes := false
	model.WalkInlines(flow, func(in *model.Inline) { notes = notes || in.Kind == model.NoteRef })
	return notes
}

// The losses an office file's frame chain brings (convert says them; the
// formats' Lossy lists name them).
const (
	// ChainFixedLoss: a fresh file's chain.
	ChainFixedLoss = "the frame chain is written as boxes over the pages InQuire's layout takes: " +
		"text that runs longer in a word processor stays hidden in the last box (no boxes are added)"
	// ChainKeptLoss: a patched file's chain.
	ChainKeptLoss = "the frame chain's boxes are kept as they were: " +
		"text that grows past the last box stays hidden there (no boxes are added)"
	// ChainNotesLoss: a DOCX whose chained text has notes.
	ChainNotesLoss = "the text has notes, which Word allows in no text box: " +
		"it is written as a plain body, not through the masters' linked frames"
	// ChainNotesKeptLoss: a patched DOCX chain whose text has notes.
	ChainNotesKeptLoss = "the frame chain's text has notes, kept in its text box, where Word allows none"
)

// ChainLosses are what writing b as an office file loses of its frame
// chain: patched (an imported file written back) or fresh; noNotes, a
// format that allows no notes in a text box (DOCX).
func ChainLosses(b *bundle.Bundle, patched, noNotes bool) []string {
	if b == nil || b.Doc == nil || !HasMainFlow(b.Layout) {
		return nil
	}
	switch {
	case patched && noNotes && FlowHasNotes(b):
		return []string{ChainKeptLoss, ChainNotesKeptLoss}
	case patched:
		return []string{ChainKeptLoss}
	case noNotes && FlowHasNotes(b):
		return []string{ChainNotesLoss}
	}
	return []string{ChainFixedLoss}
}
