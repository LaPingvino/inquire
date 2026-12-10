package office

import (
	"strings"

	"github.com/LaPingvino/inquire/model"
)

// ODF namespaces the shared run reading needs.
const (
	odfStyle = "urn:oasis:names:tc:opendocument:xmlns:style:1.0"
	odfFO    = "urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0"
)

// MonoFonts are the font families read as code.
var MonoFonts = map[string]bool{"Courier New": true, "Consolas": true, "Courier": true, "Liberation Mono": true,
	"DejaVu Sans Mono": true, "Noto Sans Mono": true, "Menlo": true, "Monaco": true}

// ODFPropMarks are the marks an ODF style:text-properties element gives
// (ODT and ODP): bold, italic, strike-through, super- and subscript, and
// a monospaced font as a CodeSpan mark (the text under it is code).
func ODFPropMarks(tp *Node) []Mark {
	var ms []Mark
	if tp == nil {
		return nil
	}
	if w := tp.Get(odfFO, "font-weight"); w == "bold" || w == "700" || w == "800" || w == "900" {
		ms = append(ms, Mark{Kind: model.Strong})
	}
	if s := tp.Get(odfFO, "font-style"); s == "italic" || s == "oblique" {
		ms = append(ms, Mark{Kind: model.Emph})
	}
	if s := tp.Get(odfStyle, "text-line-through-style"); s != "" && s != "none" {
		ms = append(ms, Mark{Kind: model.Strike})
	}
	pos := strings.Fields(tp.Get(odfStyle, "text-position"))
	if len(pos) > 0 {
		switch {
		case pos[0] == "super" || strings.HasSuffix(pos[0], "%") && !strings.HasPrefix(pos[0], "-") && pos[0] != "0%":
			ms = append(ms, Mark{Kind: model.Sup})
		case pos[0] == "sub" || strings.HasPrefix(pos[0], "-"):
			ms = append(ms, Mark{Kind: model.Sub})
		}
	}
	if f := strings.Trim(tp.Get(odfFO, "font-family"), "'\""); MonoFonts[f] || MonoFonts[tp.Get(odfStyle, "font-name")] {
		ms = append(ms, Mark{Kind: model.CodeSpan})
	}
	return ms
}
