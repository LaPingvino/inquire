package formats

import (
	"io"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/diagram"
	"github.com/LaPingvino/inquire/render"
)

// Diagram blocks (docs/DIAGRAMS.md) in formats that have none: InQuire's
// own forms, Markdown and the PDF write them as they are (the PDF draws
// them); every other format gets each as a picture of it, drawn as the
// PDF draws it (render.DiagramView). The SVG keeps the spec, so the
// formats that keep an SVG as it is and read it back (keepsDiagrams)
// read the picture back as the diagram block; the others lose the spec
// and say so (Options.Warn, and their Lossy list).

// nativeDiagrams are the formats that write diagram blocks themselves.
var nativeDiagrams = map[string]bool{"inquire": true, "inq": true, "inqs": true, "markdown": true, "pdf": true, "brf": true}

// keepsDiagrams are the formats whose pictures of diagrams read back as
// diagram blocks: they keep the SVG (with its spec) as it is and read it
// back. RTF and Word 97 get a PNG drawing of it, LaTeX is not read, plain
// text has its caption only: those say the spec is lost
// (TestDiagramsThroughFormats holds the list).
var keepsDiagrams = map[string]bool{"odt": true, "docx": true, "html": true, "epub": true, "fb2": true, "odp": true,
	"pptx": true, "sile": true, "sla": true, "xliff": true, "beamer": true}

// diagramLoss is what a format that does not keep a diagram's spec
// says, once a document.
const diagramLoss = "diagram blocks: written as pictures of them (their spec is not kept: they read back as pictures)"

func drawnDiagrams(name string, w WriteFunc) WriteFunc {
	return func(b *bundle.Bundle, out io.Writer, opt Options) error {
		v, notes := render.DiagramView(b)
		if v != b && !keepsDiagrams[name] {
			opt.warn([]string{diagramLoss})
		}
		opt.warn(notes)
		return w(v, out, opt)
	}
}

func restoredDiagrams(r ReadFunc) ReadFunc {
	return func(in io.ReaderAt, size int64, opt Options) (*bundle.Bundle, error) {
		b, err := r(in, size, opt)
		if err == nil && diagram.Restore(b) > 0 {
			b.SetBlocks(b.Doc.Blocks) // its text, and the tree it is, again
		}
		return b, err
	}
}
