//go:build js || plan9

package diagram

import "github.com/LaPingvino/inqwire"

// dotEngine in the browser and on Plan 9: none. Graphviz
// (inqwire/gv: a wasm module run by wazero, with a font lookup,
// flopp/go-findfont, that has no js or plan9 build) stays out of
// those builds, so a DOT diagram there is the placeholder box
// saying why (inqwire.ErrNoDOT, which check reports like any
// diagram problem), while map diagrams draw as natively. A host
// that wants DOT there can supply its own engine through InqWire
// directly.
func dotEngine() inqwire.DOTEngine { return nil }
