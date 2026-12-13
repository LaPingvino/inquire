package bundle

import (
	"bytes"
	"path"
	"strings"

	"github.com/BurntSushi/toml"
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
// its map spec names itself ([map] style), and the files those sheets
// extend (SheetFiles).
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
	return append(out, SheetFiles(mapSheet(src), read)...)
}

// SheetFiles are the files a diagram style sheet's name stands for:
// none for a sheet InqWire ships, else the file and every file its
// extends chain names, as InqWire follows it (each name from the
// bundle's top, as style.FSLookup reads it). A file read does not find
// is named, and the chain past it is not followed.
func SheetFiles(name string, read func(name string) ([]byte, bool)) []string {
	if !SheetFile(name) {
		return nil
	}
	var out []string
	_, _ = iwstyle.Resolve(strings.TrimSpace(name), func(n string) ([]byte, error) {
		n = path.Clean(n)
		out = append(out, n)
		if data, ok := read(n); ok {
			return data, nil
		}
		return nil, errNoFile
	})
	return out
}

// SheetFile reports whether a diagram style sheet's name is a file (it
// ends in .toml): else it is the name of a sheet InqWire ships.
func SheetFile(name string) bool { return strings.HasSuffix(strings.TrimSpace(name), ".toml") }

type noFile struct{}

func (noFile) Error() string { return "no such file in the bundle" }

var errNoFile error = noFile{}

// mapSheet is the sheet a map spec names itself ([map] style), "" for
// none, or for a spec that is not InqWire's map language (DOT names its
// sheet in its graph's style, which takes Graphviz to read: not
// followed here).
func mapSheet(src []byte) string {
	if !bytes.Contains(src, []byte("[map]")) {
		return ""
	}
	var m struct {
		Map struct {
			Style string `toml:"style"`
		} `toml:"map"`
	}
	if _, err := toml.Decode(string(src), &m); err != nil {
		return ""
	}
	return m.Map.Style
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
