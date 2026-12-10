package edit

import (
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/model"
)

// Positional reports whether an address names a block by its place
// (#heading/N or #/N) rather than by id: such an address names another
// block once blocks are inserted or deleted before it.
func Positional(addr string) bool {
	segs := strings.Split(strings.TrimPrefix(strings.TrimSpace(addr), "#"), "/")
	for _, s := range segs[1:] { // a path of ids only names its block wherever it goes
		if _, err := strconv.Atoi(s); err == nil || s == "" {
			return true
		}
	}
	return false
}

// Moved is a block whose positional address an edit changed.
type Moved struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// Effect is what an edit did to the document's top-level blocks: the
// addresses of the blocks it wrote (new or changed), those of the
// blocks it removed (as they were), and the blocks after them whose
// positional address shifted.
type Effect struct {
	Written []string `json:"written,omitempty"`
	Removed []string `json:"removed,omitempty"`
	Moved   []Moved  `json:"moved,omitempty"`
}

// Empty reports whether the edit changed no block.
func (e Effect) Empty() bool { return len(e.Written)+len(e.Removed)+len(e.Moved) == 0 }

// String is the effect as lines: written, removed, and old → new.
func (e Effect) String() string {
	var b strings.Builder
	for _, a := range e.Written {
		b.WriteString("written " + a + "\n")
	}
	for _, a := range e.Removed {
		b.WriteString("removed " + a + "\n")
	}
	for _, m := range e.Moved {
		b.WriteString("moved   " + m.From + " → " + m.To + "\n")
	}
	return b.String()
}

// Affected compares a document's top-level blocks before an edit
// (oldContent parsed as old) with the bundle now: the blocks the same at
// the start and at the end are kept, the ones between were removed and
// written; kept blocks whose address changed moved.
func Affected(oldContent string, old *model.Doc, b *bundle.Bundle) Effect {
	src := func(content string, d *model.Doc, i int) string {
		r := d.Blocks[i].Src
		return content[r.Start:r.End]
	}
	ob, nb := old.Blocks, b.Doc.Blocks
	pre := 0
	for pre < len(ob) && pre < len(nb) && src(oldContent, old, pre) == src(b.Content, b.Doc, pre) {
		pre++
	}
	suf := 0
	for suf < len(ob)-pre && suf < len(nb)-pre &&
		src(oldContent, old, len(ob)-1-suf) == src(b.Content, b.Doc, len(nb)-1-suf) {
		suf++
	}
	oa, na := Addresses(old), Addresses(b.Doc)
	var e Effect
	e.Removed = append(e.Removed, oa[pre:len(ob)-suf]...)
	e.Written = append(e.Written, na[pre:len(nb)-suf]...)
	for i := 0; i < len(ob); i++ {
		j := i
		switch {
		case i >= pre && i < len(ob)-suf:
			continue
		case i >= len(ob)-suf:
			j = i - len(ob) + len(nb)
		}
		if oa[i] != na[j] {
			e.Moved = append(e.Moved, Moved{oa[i], na[j]})
		}
	}
	return e
}

// PinWritten gives every block an edit wrote that has no id (and is not
// a heading, which has its own) an id made from its text: its kind and
// the first six hex digits of the SHA-256 of its source, -2, -3 when
// taken. It returns the effect with the new addresses.
func PinWritten(b *bundle.Bundle, oldContent string, old *model.Doc) (Effect, error) {
	e := Affected(oldContent, old, b)
	first := -1
	addrs := Addresses(b.Doc)
	for i, a := range addrs {
		if len(e.Written) > 0 && a == e.Written[0] {
			first = i
			break
		}
	}
	if first < 0 {
		return e, nil
	}
	for i := first; i < first+len(e.Written); i++ {
		bl := b.Doc.Blocks[i]
		// (a break with an id is a slide kept even when empty: not one to make)
		if bl.ID() != "" || bl.Kind == model.Footnote || bl.Kind == model.Raw || bl.Kind == model.Break || bl.Kind == model.Pause {
			continue
		}
		r := bl.Src
		sum := sha256.Sum256([]byte(b.Content[r.Start:r.End]))
		base := bl.Kind.String() + "-" + hex.EncodeToString(sum[:])[:6]
		id := base
		counts := IDCounts(b.Doc)
		for n := 2; counts[id] > 0; n++ {
			id = base + "-" + strconv.Itoa(n)
		}
		if err := Pin(b, "#/"+strconv.Itoa(i+1), id); err != nil {
			return e, err
		}
	}
	return Affected(oldContent, old, b), nil
}
