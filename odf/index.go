package odf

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
func (r *reader) index(b *bundle.Bundle) error {
	notes := map[string]*model.Block{}
	var tops []*model.Block
	for _, bl := range b.Doc.Blocks {
		if bl.Kind == model.Footnote {
			notes[bl.Label] = bl
		} else {
			tops = append(tops, bl)
		}
	}
	if len(tops) != len(r.entries) {
		return fmt.Errorf("odt: %d blocks read back from %d elements", len(tops), len(r.entries))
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
				return fmt.Errorf("odt: block #%s: %d units for %d elements", top.ID(), len(us), len(e.slots))
			}
			for _, u := range us {
				ent.Hashes = append(ent.Hashes, key(u, b, notes))
			}
		}
		r.idx.Blocks = append(r.idx.Blocks, ent)
	}
	return nil
}

func dedupe(s []string) []string {
	var out []string
	for _, x := range s {
		if !slices.Contains(out, x) {
			out = append(out, x)
		}
	}
	return out
}
