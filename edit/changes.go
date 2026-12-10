package edit

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/model"
)

// ErrDuplicateID is an id given twice where one place is meant.
var ErrDuplicateID = errors.New("duplicate_id")

// TrackedChange is one CriticMarkup change (docs/DESIGN.md §3.2) with
// its id: the explicit one in the attribute block after it ({++x++}{#c3})
// or one derived from its own bytes, kind-hash (ins-3fa91b), so it stays
// the same however the text around it, or another change, is edited.
type TrackedChange struct {
	ID       string `json:"id"`
	Explicit bool   `json:"explicit,omitempty"`
	Kind     string `json:"kind"`  // insert, delete, subst, comment
	Block    string `json:"block"` // the address of the top-level block it is in
	Old      string `json:"old,omitempty"`
	New      string `json:"new,omitempty"`
	Marked   string `json:"marked,omitempty"`
	Comment  string `json:"comment,omitempty"`
	Author   string `json:"author,omitempty"`
	Date     string `json:"date,omitempty"`
	Source   string `json:"source"`

	start, end     int // in the content
	accept, reject string
}

var kindPrefix = map[string]string{"insert": "ins", "delete": "del", "subst": "sub", "comment": "com"}

// Changes are the document's tracked changes and comments, in order.
func Changes(b *bundle.Bundle) []TrackedChange {
	var out []TrackedChange
	addrs := Addresses(b.Doc)
	seen := map[string]int{}
	for i, bl := range b.Doc.Blocks {
		if bl.Kind == model.Code || bl.Kind == model.Raw {
			continue
		}
		r := bl.Src
		for _, c := range djot.Critics(b.Content[r.Start:r.End]) {
			src := b.Content[r.Start+c.Start : r.Start+c.End]
			tc := TrackedChange{ID: c.Attr.ID, Explicit: c.Attr.ID != "", Kind: c.Kind, Block: addrs[i],
				Old: c.Old, New: c.New, Marked: c.Marked, Comment: c.Comment,
				Author: c.Attr.Get("author"), Date: c.Attr.Get("date"), Source: src,
				start: r.Start + c.Start, end: r.Start + c.End, accept: c.Accept, reject: c.Reject}
			if !tc.Explicit {
				sum := sha256.Sum256([]byte(src))
				tc.ID = kindPrefix[c.Kind] + "-" + hex.EncodeToString(sum[:3])
				seen[tc.ID]++
				if n := seen[tc.ID]; n > 1 { // the same change twice: the second is -2
					tc.ID += "-" + strconv.Itoa(n)
				}
			}
			out = append(out, tc)
		}
	}
	return out
}

// FindChange is the change an id names.
func FindChange(b *bundle.Bundle, id string) (TrackedChange, error) {
	id = strings.TrimPrefix(strings.TrimSpace(id), "#")
	var found []TrackedChange
	for _, c := range Changes(b) {
		if c.ID == id {
			found = append(found, c)
		}
	}
	switch len(found) {
	case 0:
		return TrackedChange{}, fmt.Errorf("%w: no change #%s", ErrNotFound, id)
	case 1:
		return found[0], nil
	}
	return TrackedChange{}, fmt.Errorf("%w: change id #%s is used %d times", ErrDuplicateID, id, len(found))
}

// Settle accepts (or rejects) the changes the ids name, all or none:
// an insertion accepted keeps its text, a deletion accepted drops it, a
// substitution accepted takes the new text; rejecting does the reverse;
// a comment is removed either way, the text it was on kept. Only the
// changes' own bytes are replaced.
func Settle(b *bundle.Bundle, ids []string, accept bool) ([]TrackedChange, error) {
	var picked []TrackedChange
	done := map[int]bool{}
	for _, id := range ids {
		c, err := FindChange(b, id)
		if err != nil {
			return nil, err
		}
		if !done[c.start] {
			done[c.start] = true
			picked = append(picked, c)
		}
	}
	settle(b, picked, accept)
	return picked, nil
}

// SettleAll accepts (or rejects) every change; changes inside another
// come out when the outer one is settled, and are settled in turn.
func SettleAll(b *bundle.Bundle, accept bool) []TrackedChange {
	var all []TrackedChange
	for range 100 {
		cs := Changes(b)
		if len(cs) == 0 {
			break
		}
		settle(b, cs, accept)
		all = append(all, cs...)
	}
	return all
}

func settle(b *bundle.Bundle, cs []TrackedChange, accept bool) {
	if len(cs) == 0 {
		return
	}
	sorted := append([]TrackedChange(nil), cs...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].start > sorted[j].start })
	s := b.Content
	for _, c := range sorted {
		rep := c.reject
		if accept {
			rep = c.accept
		}
		start, end := c.start, c.end
		if rep == "" { // the change goes: one space, not two, where it was
			before, after := byte('\n'), byte('\n')
			if start > 0 {
				before = s[start-1]
			}
			if end < len(s) {
				after = s[end]
			}
			switch {
			case after == ' ' && (before == ' ' || before == '\n'):
				end++
			case before == ' ' && after == '\n':
				start--
			}
		}
		s = s[:start] + rep + s[end:]
	}
	b.Content = s
	b.Reparse()
}

// IDCounts counts the explicit ids of blocks and spans (a substitution's
// two halves, which share their attributes, once).
func IDCounts(d *model.Doc) map[string]int {
	ids := map[string]int{}
	model.Walk(d.Blocks, func(bl, _ *model.Block) bool {
		if bl.Attr.ID != "" {
			ids[bl.Attr.ID]++
		}
		return true
	})
	model.WalkInlines(d.Blocks, func(in *model.Inline) {
		if in.Attr.ID != "" && (in.Kind != model.Delete || !in.Subst) {
			ids[in.Attr.ID]++
		}
	})
	return ids
}
