package bundle

import "github.com/LaPingvino/inquire/model"

// Numbers are the document's named lists and counters, numbered with
// the counters styles.toml defines (docs/DESIGN.md §3.9).
func (b *Bundle) Numbers() *model.Numbers {
	var defs map[string]model.Counter
	if b.Styles != nil {
		defs = b.Styles.Numbering
	}
	var bs []*model.Block
	if b.Doc != nil {
		bs = b.Doc.Blocks
	}
	return model.Number(bs, defs)
}
