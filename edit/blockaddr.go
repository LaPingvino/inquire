package edit

import "github.com/LaPingvino/inquire/model"

// BlockAddresses are the addresses check gives each block of d: a
// top-level block's own (edit.Addresses), a nested block's #id, else
// its top-level block's.
func BlockAddresses(d *model.Doc) map[*model.Block]string {
	out := map[*model.Block]string{}
	addrs := Addresses(d)
	for i, top := range d.Blocks {
		where := addrs[i]
		model.Walk([]*model.Block{top}, func(bl, _ *model.Block) bool {
			out[bl] = where
			if bl != top && bl.ID() != "" {
				out[bl] = "#" + bl.ID()
			}
			return true
		})
	}
	return out
}
