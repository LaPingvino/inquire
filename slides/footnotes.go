package slides

import (
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/model"
)

// NoteClass is the class a reader gives a superscript raised as a note
// reference (NoteRaise): Join makes it a reference when its note is on
// the slide.
const NoteClass = "noteref"

// FootnotesName is the name the PPTX and ODP writers give a slide's
// footnotes box, and by which their readers know it.
const FootnotesName = "Footnotes"

// FootNotes reads a footnotes box's paragraphs back as footnotes: a
// paragraph that starts with a superscript label starts a note, those
// after it without one continue it. ok is false when the first does
// not start with a label (not a box the writers made).
func FootNotes(paras []*model.Block) (notes []*model.Block, ok bool) {
	for _, p := range paras {
		label, rest := leadLabel(p)
		switch {
		case label != "":
			fn := &model.Block{Kind: model.Footnote, Label: label}
			if len(rest) > 0 {
				fn.Children = []*model.Block{{Kind: model.Para, Inlines: rest}}
			}
			notes = append(notes, fn)
		case len(notes) == 0:
			return nil, false
		default:
			last := notes[len(notes)-1]
			last.Children = append(last.Children, p)
		}
	}
	return notes, len(notes) > 0
}

// leadLabel is a paragraph's leading superscript label and the
// inlines after it, leading space trimmed.
func leadLabel(p *model.Block) (string, []model.Inline) {
	if p.Kind != model.Para || len(p.Inlines) == 0 || p.Inlines[0].Kind != model.Sup {
		return "", nil
	}
	label := strings.TrimSpace(model.PlainText(p.Inlines[0].Children))
	if label == "" || strings.ContainsAny(label, " \t\n") {
		return "", nil
	}
	rest := append([]model.Inline(nil), p.Inlines[1:]...)
	for len(rest) > 0 && rest[0].Kind == model.Text {
		rest[0].Text = strings.TrimLeft(rest[0].Text, " \t ")
		if rest[0].Text != "" {
			break
		}
		rest = rest[1:]
	}
	return label, rest
}

// joinFootnotes makes the parts' footnotes boxes footnotes, a label
// once in the document (the same note on two slides once; another note
// under a label already taken a new label), and the superscript labels
// in each part's title, body and notes that cite them note references.
// A box that is not the writers' stays text.
func joinFootnotes(parts []Part) []*model.Block {
	var out []*model.Block
	texts := map[string]string{} // label → the note's text
	for i := range parts {
		p := &parts[i]
		if len(p.Foot) == 0 {
			continue
		}
		fns, ok := FootNotes(p.Foot)
		if !ok {
			p.Body = append(p.Body, p.Foot...)
			continue
		}
		rename := map[string]string{}
		for _, fn := range fns {
			text := noteText(fn)
			label := fn.Label
			if t, seen := texts[label]; seen && t == text {
				rename[fn.Label] = label
				continue
			}
			for n := 2; texts[label] != "" && texts[label] != text; n++ {
				label = fn.Label + "-" + strconv.Itoa(n)
			}
			rename[fn.Label] = label
			if _, seen := texts[label]; seen {
				continue
			}
			texts[label] = text
			fn.Label = label
			out = append(out, fn)
		}
		p.Title = refNotes(p.Title, rename)
		var walk func(bs []*model.Block)
		walk = func(bs []*model.Block) {
			for _, bl := range bs {
				bl.Inlines = refNotes(bl.Inlines, rename)
				for _, r := range bl.Rows {
					for c := range r {
						r[c] = refNotes(r[c], rename)
					}
				}
				walk(bl.Children)
			}
		}
		walk(p.Body)
		walk(p.Notes)
	}
	for i := range parts { // raised labels whose note is not on the slide: ordinary superscripts
		p := &parts[i]
		p.Title = plainSup(p.Title)
		model.Walk(append(append([]*model.Block{}, p.Body...), p.Notes...), func(bl, _ *model.Block) bool {
			bl.Inlines = plainSup(bl.Inlines)
			for _, r := range bl.Rows {
				for c := range r {
					r[c] = plainSup(r[c])
				}
			}
			return true
		})
	}
	return out
}

// plainSup takes NoteClass off superscripts.
func plainSup(ins []model.Inline) []model.Inline {
	for i := range ins {
		if ins[i].Kind == model.Sup && ins[i].Attr.HasClass(NoteClass) {
			var cls []string
			for _, c := range ins[i].Attr.Classes {
				if c != NoteClass {
					cls = append(cls, c)
				}
			}
			ins[i].Attr.Classes = cls
		}
		ins[i].Children = plainSup(ins[i].Children)
	}
	return ins
}

func noteText(fn *model.Block) string {
	var parts []string
	for _, c := range fn.Children {
		parts = append(parts, model.BlockText(c))
	}
	return "\x00" + strings.Join(parts, "\n")
}

// refNotes turns superscripts that are labels of notes (or runs of
// them, as adjacent references read back) into note references, the
// labels renamed.
func refNotes(ins []model.Inline, rename map[string]string) []model.Inline {
	if len(rename) == 0 {
		return ins
	}
	var out []model.Inline
	for _, in := range ins {
		if in.Kind == model.Sup && in.Attr.HasClass(NoteClass) {
			if labels := splitLabels(strings.TrimSpace(model.PlainText(in.Children)), rename); labels != nil {
				for _, l := range labels {
					out = append(out, model.Inline{Kind: model.NoteRef, Text: rename[l]})
				}
				continue
			}
		}
		if len(in.Children) > 0 {
			in.Children = refNotes(in.Children, rename)
		}
		out = append(out, in)
	}
	return out
}

// splitLabels splits s into labels known to rename, the fewest that
// make it (nil if none do).
func splitLabels(s string, rename map[string]string) []string {
	if s == "" {
		return nil
	}
	if _, ok := rename[s]; ok {
		return []string{s}
	}
	best := make([][]string, len(s)+1) // best[i]: labels making s[:i]
	best[0] = []string{}
	for i := 0; i < len(s); i++ {
		if best[i] == nil {
			continue
		}
		for j := i + 1; j <= len(s); j++ {
			if _, ok := rename[s[i:j]]; ok && (best[j] == nil || len(best[i])+1 < len(best[j])) {
				best[j] = append(append([]string{}, best[i]...), s[i:j])
			}
		}
	}
	return best[len(s)]
}
