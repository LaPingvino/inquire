package diagram

import (
	"hash/maphash"
	"slices"

	"github.com/LaPingvino/inquire/model"
)

// A stamp is what a drawing (or an answer of Ask) was made from: the
// block's spec text and attributes, the document's house sheet and
// family, and every file of the bundle it looked for (its spec file,
// its sheets and what they extend, its data files, and the names tried
// before them), each found or not, by a hash of its content. Cache
// takes a drawing only while its stamp is fresh: editing a GeoJSON the
// map reads, or adding the file it lacked, draws it again.
type stamp struct {
	names []string // the files looked for, sorted
	sum   uint64
}

var stampSeed = maphash.MakeSeed()

// stamp is the stamp of what r recorded, for b in doc.
func (r *reads) stamp(b *model.Block, doc Doc) stamp {
	r.mu.Lock()
	names := make([]string, 0, len(r.looked))
	for n := range r.looked {
		names = append(names, n)
	}
	r.mu.Unlock()
	slices.Sort(names)
	st := stamp{names: names}
	st.sum = st.digest(b, doc)
	return st
}

// digest hashes b's text and attributes, doc's house sheet and family,
// and each of the stamp's files as doc has it now.
func (st stamp) digest(b *model.Block, doc Doc) uint64 {
	var h maphash.Hash
	h.SetSeed(stampSeed)
	str := func(s string) {
		_, _ = h.WriteString(s)
		_ = h.WriteByte(0)
	}
	str(b.Lang)
	str(b.Text)
	str(b.Attr.String())
	str(doc.Style)
	str(doc.Family)
	for _, n := range st.names {
		str(n)
		data, ok := doc.Files[n]
		if !ok {
			_ = h.WriteByte(0)
			continue
		}
		_ = h.WriteByte(1)
		_, _ = h.Write(data)
		_ = h.WriteByte(0)
	}
	return h.Sum64()
}

// fresh reports whether a drawing stamped st is what b in doc draws now:
// the same text, attributes and house sheet, and the same files.
func (st stamp) fresh(b *model.Block, doc Doc) bool { return st.digest(b, doc) == st.sum }
