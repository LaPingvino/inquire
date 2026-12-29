//go:build js

package diagram

import "github.com/LaPingvino/inqwire"

// dotEngine in the browser: none. Graphviz (inqwire/gv: a wasm
// module inside our wasm, run by wazero, with a font lookup that has
// no js build) stays out of the browser build, so a DOT diagram
// there is the placeholder box saying why (inqwire.ErrNoDOT, which
// check reports like any diagram problem), while map diagrams draw
// as natively. A host that wants DOT in the browser can supply its
// own engine through InqWire directly.
func dotEngine() inqwire.DOTEngine { return nil }
