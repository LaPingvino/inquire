package bundle

import (
	"context"
	"path"
	"strings"

	"github.com/LaPingvino/inqwire"
	iwstyle "github.com/LaPingvino/inqwire/style"

	"github.com/LaPingvino/inquire/model"
)

// DiagramFiles are the files the document's diagrams name, each once,
// in the order met (docs/DIAGRAMS.md): each diagram block's
// (DiagramBlockFiles), then the document's house sheet's (meta's
// diagram-style, SheetFiles). read finds a file by the name the
// document gives it (the bundle's files, or the disk beside a single
// file); a file it does not find is named all the same.
func (b *Bundle) DiagramFiles(read func(name string) ([]byte, bool)) []string {
	var out []string
	seen := map[string]bool{}
	add := func(names []string) {
		for _, n := range names {
			if !seen[n] {
				seen[n] = true
				out = append(out, n)
			}
		}
	}
	if b.Doc != nil {
		model.Walk(b.Doc.Blocks, func(bl, _ *model.Block) bool {
			add(DiagramBlockFiles(bl, read))
			return true
		})
	}
	add(SheetFiles(b.Meta.DiagramStyle, read))
	return out
}

// DiagramBlockFiles are the files a diagram block names (none for
// another block): its spec, the style sheet its style= names, the sheet
// its spec names itself (a map's [map] style, a DOT graph's style), and
// the files those sheets extend (SheetFiles).
func DiagramBlockFiles(bl *model.Block, read func(name string) ([]byte, bool)) []string {
	if bl.Kind != model.Diagram {
		return nil
	}
	var out []string
	src := []byte(bl.Text)
	if name := bl.DiagramSpec(); name != "" {
		name = path.Clean(name)
		out = append(out, name)
		src = nil
		if data, ok := read(name); ok {
			src = data
		}
	}
	out = append(out, SheetFiles(bl.Attr.Get("style"), read)...)
	return append(out, SheetFiles(specSheet(bl, src), read)...)
}

// SheetFiles are the files a diagram style sheet's name stands for:
// none for a sheet InqWire ships, else the file and every file its
// extends chain names, as InqWire follows it (style.Resolve: the name
// from the bundle's top; an extends relative to its sheet's folder,
// else from the top). A file read does not find is named (as InqWire
// first tried it), and the chain past it is not followed.
func SheetFiles(name string, read func(name string) ([]byte, bool)) []string {
	if !SheetFile(name) {
		return nil
	}
	var out, missed []string
	_, err := iwstyle.Resolve(strings.TrimSpace(name), func(n string) ([]byte, error) {
		n = path.Clean(n)
		if data, ok := read(n); ok {
			out, missed = append(out, n), nil
			return data, nil
		}
		missed = append(missed, n)
		return nil, errNoFile
	})
	if err != nil && len(missed) > 0 {
		out = append(out, missed[0])
	}
	return out
}

// SheetFile reports whether a diagram style sheet's name is a file (it
// ends in .toml): else it is the name of a sheet InqWire ships.
func SheetFile(name string) bool { return strings.HasSuffix(strings.TrimSpace(name), ".toml") }

type noFile struct{}

func (noFile) Error() string { return "no such file in the bundle" }

var errNoFile error = noFile{}

// specSheet is the sheet a spec names itself, as InqWire reads it
// (inqwire.SheetFor, no Graphviz: a map's [map] style, a DOT graph's
// style); "" for none. The spec's language is the block's, else its
// file's extension (as diagram.SourceOf has it), else InqWire tells it
// by the first word.
func specSheet(bl *model.Block, src []byte) string {
	if src == nil {
		return ""
	}
	var f inqwire.Format
	switch bl.Lang {
	case model.DiagramDOT:
		f = inqwire.DOT
	case model.DiagramInqWire:
		f = inqwire.Map
	default:
		switch strings.ToLower(path.Ext(bl.DiagramSpec())) {
		case ".dot", ".gv":
			f = inqwire.DOT
		case ".toml":
			f = inqwire.Map
		}
	}
	use, err := inqwire.SheetFor(context.Background(), src, inqwire.Options{Format: f})
	if err != nil {
		return ""
	}
	return use.Named
}

// readDiagramFiles puts the files the diagrams name (DiagramFiles) into
// the bundle through read, those inside its folder that it does not
// have yet.
func (b *Bundle) readDiagramFiles(read func(name string) ([]byte, bool)) {
	if b.Files == nil {
		b.Files = map[string][]byte{}
	}
	b.DiagramFiles(func(name string) ([]byte, bool) {
		if data, ok := b.Files[name]; ok {
			return data, true
		}
		if !Inside(name) {
			return nil, false
		}
		data, ok := read(name)
		if ok {
			b.Files[name] = data
		}
		return data, ok
	})
}

// file is a bundle file by name.
func (b *Bundle) file(name string) ([]byte, bool) {
	data, ok := b.Files[name]
	return data, ok
}
