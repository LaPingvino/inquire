//go:build !js

package diagram

import (
	"github.com/LaPingvino/inqwire"
	"github.com/LaPingvino/inqwire/gv"
)

// dotEngine is the Graphviz DOT engine diagrams are laid out with.
// It is the one part of the diagram path that cannot go to the
// browser: gv wraps Graphviz as a wasm module run by wazero, and its
// font lookup (flopp/go-findfont) has no js build. dotengine_js.go
// is the browser's answer.
func dotEngine() inqwire.DOTEngine { return gv.Engine{} }
