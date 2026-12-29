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
	if err := r.indexBody(tops, r.entries, "", b, notes); err != nil {
		return err
	}
	for _, top := range tops {
		if top.Kind == model.Div && isFrame(top) {
			name := top.Attr.Get("frame")
			if err := r.indexBody(top.Children, r.frameEntries[name], office.FrameBody(name), b, notes); err != nil {
				return err
			}
		}
	}
	return nil
}

// indexBody records a body's blocks with the elements they came from.
func (r *reader) indexBody(tops []*model.Block, entries []entry, body string, b *bundle.Bundle, notes map[string]*model.Block) error {
	if len(tops) != len(entries) {
		return fmt.Errorf("odt: %d blocks read back from %d elements", len(tops), len(entries))
	}
	for i, top := range tops {
		e := entries[i]
		ent := office.Entry{ID: top.ID(), Kind: top.Kind.String(), Slots: e.slots, Opaque: dedupe(e.opaque), Carried: dedupe(e.carried), Made: e.made, Body: body}
		if len(ent.Opaque) > 0 || len(ent.Carried) > 0 {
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
