package ooxml

import (
	"fmt"
	"slices"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/layout"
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
	if err := r.indexBody(tops, r.entries, "", b); err != nil {
		return err
	}
	for _, top := range tops {
		if top.Kind == model.Div && isFrame(top) {
			name := layout.FrameOf(top)
			if err := r.indexBody(top.Children, r.frameEntries[name], office.FrameBody(name), b); err != nil {
				return err
			}
		}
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

// indexBody records a body's blocks with the elements they came from.
func (r *reader) indexBody(tops []*model.Block, entries []entry, body string, b *bundle.Bundle) error {
	if len(tops) != len(entries) {
		return fmt.Errorf("docx: %d blocks read back from %d elements", len(tops), len(entries))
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
				return fmt.Errorf("docx: block #%s: %d units for %d elements", top.ID(), len(us), len(e.slots))
			}
			for _, u := range us {
				ent.Hashes = append(ent.Hashes, key(u, b))
			}
		}
		r.idx.Blocks = append(r.idx.Blocks, ent)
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
