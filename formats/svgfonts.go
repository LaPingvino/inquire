package formats

import (
	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/metafile"
	"github.com/LaPingvino/inquire/model"
)

// svgFontLosses are what a format that draws an SVG as a PNG (RTF, .doc,
// PowerPoint's drawing beside the SVG) prints of its text otherwise than
// asked: a font the computer lacks, a stand-in, another weight (the PNG
// is drawn with the computer's fonts: metafile.DrawableSVG). Each
// picture once.
func svgFontLosses(b *bundle.Bundle, format string) []string {
	var out []string
	seen := map[string]bool{}
	model.WalkInlines(b.Doc.Blocks, func(in *model.Inline) {
		if in.Kind != model.Image || seen[in.URL] {
			return
		}
		seen[in.URL] = true
		data, ok := b.Files[in.URL]
		if !ok || !metafile.IsSVG(data) {
			return
		}
		if p := metafile.DrawableSVG(data); p != nil {
			for _, n := range p.Notes {
				out = append(out, in.URL+" (drawn as a PNG for "+format+"): "+n.Message)
			}
		}
	})
	return out
}
