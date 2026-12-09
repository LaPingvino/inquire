package office

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/LaPingvino/inquire/model"
)

// The bundle files passthrough keeps (docs/DESIGN.md §7).
const (
	SourcePrefix = "passthrough/source."
	IndexFile    = "passthrough/index.toml"
)

// Index is passthrough/index.toml: what an import mapped, so an export to
// the same format can tell what changed.
type Index struct {
	Format string `toml:"format"`
	// Elements is the number of body elements the source has; a source
	// that does not match is not patched.
	Elements int     `toml:"elements"`
	Blocks   []Entry `toml:"block"`
	// Styles are the hashes of the imported styles' properties, by
	// "family/name".
	Styles map[string]string `toml:"styles,omitempty"`
	// Notes are the footnotes by label: the id in the source and the hash
	// of their text.
	Notes map[string]Note `toml:"notes,omitempty"`
	// Comments are the source's comments by id with the hash of their
	// author, date and text.
	Comments []Note `toml:"comment,omitempty"`
	// Data is the field values the source shows, by field name.
	Data map[string]string `toml:"data,omitempty"`
}

// Entry is one top-level block of content.dj and the body elements it
// came from.
type Entry struct {
	ID   string `toml:"id"`
	Kind string `toml:"kind"`
	// Slots are the body elements (their position in the body), one a
	// unit: a paragraph, a table, a list item, …
	Slots []int `toml:"slots"`
	// Hashes are the units' imported text, hashed (Key).
	Hashes []string `toml:"hashes,omitempty"`
	// Opaque are inline pieces of the block that did not map (lost if the
	// block is edited).
	Opaque []string `toml:"opaque,omitempty"`
	// Made is set when the import made the id up (p12): it is not
	// written into the document as a bookmark.
	Made bool `toml:"made,omitempty"`
}

// Note is a footnote's or comment's id in the source and its hash.
type Note struct {
	ID   string `toml:"id"`
	Hash string `toml:"hash"`
}

// Key is the hash a unit's canonical text is known by.
func Key(parts ...string) string {
	h := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(h[:12])
}

// Encode writes the index as TOML.
func (x *Index) Encode() []byte {
	var buf bytes.Buffer
	enc := toml.NewEncoder(&buf)
	enc.Indent = ""
	_ = enc.Encode(x)
	return buf.Bytes()
}

// ReadIndex reads passthrough/index.toml.
func ReadIndex(data []byte) (*Index, error) {
	x := &Index{}
	if _, err := toml.Decode(string(data), x); err != nil {
		return nil, err
	}
	return x, nil
}

// ByID are the entries by block id.
func (x *Index) ByID() map[string]*Entry {
	m := map[string]*Entry{}
	for i := range x.Blocks {
		m[x.Blocks[i].ID] = &x.Blocks[i]
	}
	return m
}

// Body is a body part cut into the pieces passthrough reassembles:
// everything before the first body element, each element with what
// stands between it and the one before (Glue), and everything after the
// last.
type Body struct {
	Prefix string
	Glue   []string
	Elems  []string
	Suffix string
}

// CutBody cuts data around the body elements els (in order, from one
// parent).
func CutBody(data []byte, els []*Node) Body {
	var b Body
	if len(els) == 0 {
		return Body{Prefix: string(data)}
	}
	b.Prefix = string(data[:els[0].Start])
	prev := els[0].Start
	for _, e := range els {
		b.Glue = append(b.Glue, string(data[prev:e.Start]))
		b.Elems = append(b.Elems, string(data[e.Start:e.End]))
		prev = e.End
	}
	b.Suffix = string(data[prev:])
	return b
}

// Slot is element i with the glue before it.
func (b Body) Slot(i int) string { return b.Glue[i] + b.Elems[i] }

// Match pairs new keys with old ones (longest common subsequence): for
// each new key the old index it matches, or -1.
func Match(old, cur []string) []int {
	n, m := len(old), len(cur)
	l := make([][]int, n+1)
	for i := range l {
		l[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if old[i] == cur[j] {
				l[i][j] = l[i+1][j+1] + 1
			} else {
				l[i][j] = max(l[i+1][j], l[i][j+1])
			}
		}
	}
	out := make([]int, m)
	for j := range out {
		out[j] = -1
	}
	for i, j := 0, 0; i < n && j < m; {
		switch {
		case old[i] == cur[j]:
			out[j] = i
			i++
			j++
		case l[i+1][j] >= l[i][j+1]:
			i++
		default:
			j++
		}
	}
	return out
}

// Templates gives each unmatched new unit the old unit it most likely
// replaces: the unmatched old ones between the same matched neighbours,
// in order, else the nearest old one before it (-1 if there is none).
func Templates(match []int, nOld int) []int {
	out := make([]int, len(match))
	lastOld := -1
	for j := 0; j < len(match); {
		if match[j] >= 0 {
			out[j] = match[j]
			lastOld = match[j]
			j++
			continue
		}
		k := j
		for k < len(match) && match[k] < 0 {
			k++
		}
		nextOld := nOld
		if k < len(match) {
			nextOld = match[k]
		}
		for t := j; t < k; t++ {
			o := lastOld + 1 + (t - j)
			if o >= nextOld {
				o = nextOld - 1 // more new than old: the last one again
			}
			if o < 0 && nextOld < nOld {
				o = nextOld
			}
			out[t] = min(o, nOld-1)
		}
		j = k
	}
	return out
}

// Reassemble writes a body part again from the content's top-level
// blocks (footnotes left out): a block the index knows is matched unit
// by unit to the elements it came from, by hash; matched units are their
// original bytes (with what stood before them), the others are generated
// over the element they most likely replace (gen's slot, -1 for none),
// and unknown blocks are generated fresh. Raw blocks are their elements.
func Reassemble[U any](cut Body, idx *Index, tops []*model.Block, units func(*model.Block) []U, key func(U) string,
	gen func(u U, slot int) string) string {
	var s strings.Builder
	s.WriteString(cut.Prefix)
	byID := idx.ByID()
	done := map[string]bool{}
	glued := map[int]bool{}
	for _, top := range tops {
		if top.Kind == model.Footnote {
			continue
		}
		e := byID[top.ID()]
		if e == nil || done[top.ID()] || e.Kind == "raw" && top.Kind != model.Raw {
			if top.Kind != model.Raw {
				for _, u := range units(top) {
					s.WriteString(gen(u, -1))
				}
			}
			continue
		}
		done[top.ID()] = true
		if top.Kind == model.Raw {
			for _, slot := range e.Slots {
				s.WriteString(cut.Slot(slot))
			}
			continue
		}
		us := units(top)
		keys := make([]string, len(us))
		for i, u := range us {
			keys[i] = key(u)
		}
		m := Match(e.Hashes, keys)
		tm := Templates(m, len(e.Hashes))
		for j, u := range us {
			if m[j] >= 0 {
				slot := e.Slots[m[j]]
				glued[slot] = true
				s.WriteString(cut.Slot(slot))
				continue
			}
			slot := -1
			if tm[j] >= 0 && tm[j] < len(e.Slots) {
				slot = e.Slots[tm[j]]
				if !glued[slot] {
					glued[slot] = true
					s.WriteString(cut.Glue[slot])
				}
			}
			s.WriteString(gen(u, slot))
		}
	}
	s.WriteString(cut.Suffix)
	return s.String()
}
