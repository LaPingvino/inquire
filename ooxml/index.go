package ooxml

import (
	"fmt"
	"slices"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/model"
)

// index records what the import mapped: each top-level block's body
// elements and the hashes of its units as content.dj has them.
func (r *reader) index(b *bundle.Bundle, _ []*model.Block) error {
	var tops []*model.Block
	for _, bl := range b.Doc.Blocks {
		if bl.Kind != model.Footnote {
			tops = append(tops, bl)
		}
	}
	if len(tops) != len(r.entries) {
		return fmt.Errorf("docx: %d blocks read back from %d elements", len(tops), len(r.entries))
	}
	for i, top := range tops {
		e := r.entries[i]
		ent := office.Entry{ID: top.ID(), Kind: top.Kind.String(), Slots: e.slots, Opaque: dedupe(e.opaque), Made: e.made}
		if len(ent.Opaque) > 0 {
			ent.Source = office.Key(djot.WriteBlock(top))
		}
		if top.Kind != model.Raw {
			us := unitsOf(top)
			if len(us) != len(e.slots) {
				return fmt.Errorf("docx: block #%s: %d units for %d elements", top.ID(), len(us), len(e.slots))
			}
			for _, u := range us {
				ent.Hashes = append(ent.Hashes, key(u, b))
			}
		}
		r.idx.Blocks = append(r.idx.Blocks, ent)
	}
	for _, bl := range b.Doc.Blocks {
		if bl.Kind != model.Footnote {
			continue
		}
		for id, l := range r.noteLbl {
			if l == bl.Label {
				r.idx.Notes[l] = office.Note{ID: id, Hash: noteHash(bl)}
			}
		}
	}
	return nil
}

func noteHash(bl *model.Block) string { return office.Key(djot.WriteBlock(bl)) }

func dedupe(s []string) []string {
	var out []string
	for _, x := range s {
		if !slices.Contains(out, x) {
			out = append(out, x)
		}
	}
	return out
}
