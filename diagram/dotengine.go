//go:build !js && !plan9

package diagram

import (
	"github.com/LaPingvino/inqwire"
	"github.com/LaPingvino/inqwire/gv"
)

// dotEngine is the Graphviz DOT engine diagrams are laid out with.
// It is the one part of the diagram path that cannot go to the
// browser or to Plan 9: gv wraps Graphviz as a wasm module run by
// wazero, and its font lookup (flopp/go-findfont) has no js or
// plan9 build (getFontDirectories is undefined there, which broke
// GOOS=plan9 builds outright). dotengine_none.go is those
// platforms' answer.
func dotEngine() inqwire.DOTEngine { return gv.Engine{} }
