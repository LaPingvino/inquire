package bundle

import (
	"encoding/base64"
	"fmt"
	"path"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/sexpr"
)

// InqsFile is the zipped bundle's main part: the whole bundle as an
// s-expression, its files beside it in the zip (docs/DESIGN.md §2).
const InqsFile = "content.inqs"

// Files says how Inqs writes the bundle's files.
type Files int

// How the files are written.
const (
	// Embedded: each file's bytes as base64, in (assets …) at the end
	// (a single .inqs file: the whole bundle in one text)
	Embedded Files = iota
	// Named: each file by its name, type and size; the bytes are kept
	// beside it (the zip's other entries)
	Named
	// Hashed: each file by its name and a hash of its bytes (to
	// compare two bundles)
	Hashed
)

// SetBlocks makes the document these blocks: Content is them written
// in the bundle's dialect, and Built keeps the tree itself (a reader's
// last step).
func (b *Bundle) SetBlocks(bs []*model.Block) {
	b.Content = b.WriteBlocks(bs)
	b.Reparse()
	b.Built, b.builtContent = bs, b.Content
}

// Tree is the document's blocks as the bundle holds them: the tree it
// was built from (a reader's, a .inqs file's) while Content is still
// that tree's text, else Content parsed.
func (b *Bundle) Tree() []*model.Block {
	if b.Built != nil && b.Content == b.builtContent {
		return b.Built
	}
	if b.Doc == nil {
		return nil
	}
	return b.Doc.Blocks
}

// Node is the bundle as one s-expression: (inqs (meta …) (doc …)
// (data …) (styles …) (layout …) (assets …)), the document near the top
// and the files last.
func (b *Bundle) Node(files Files) sexpr.Node {
	n := sexpr.L(sexpr.Sym("inqs"))
	if b.Dialect == Markdown {
		n.Items = append(n.Items, sexpr.Kw("dialect"), sexpr.Str("markdown"))
	}
	if m := metaNode(b.Meta); len(m.Items) > 1 {
		n.Items = append(n.Items, m)
	}
	n.Items = append(n.Items, sexpr.L(append([]sexpr.Node{sexpr.Sym("doc")}, sexpr.Blocks(b.Tree())...)...))
	if len(b.Data) > 0 {
		n.Items = append(n.Items, sexpr.Table("data", b.Data))
	}
	for _, l := range []struct{ name, text string }{{"styles", b.StylesTOML}, {"layout", b.LayoutTOML}} {
		var m map[string]any
		if _, err := toml.Decode(l.text, &m); err == nil && len(m) > 0 {
			n.Items = append(n.Items, sexpr.Table(l.name, m))
		}
	}
	if len(b.Files) > 0 {
		as := sexpr.L(sexpr.Sym("assets"))
		names := make([]string, 0, len(b.Files))
		for name := range b.Files {
			names = append(names, name)
		}
		slices.Sort(names)
		for _, name := range names {
			as.Items = append(as.Items, assetNode(name, b.Files[name], files))
		}
		n.Items = append(n.Items, as)
	}
	return n
}

// Inqs is the bundle as .inqs text.
func (b *Bundle) Inqs(files Files) string {
	return "; InQuire bundle: docs/DESIGN.md §3.8\n" + sexpr.Format(b.Node(files), sexpr.ModelLayout) + "\n"
}

func metaNode(m Meta) sexpr.Node {
	n := sexpr.L(sexpr.Sym("meta"))
	for _, f := range metaFields(m) {
		if f.zero {
			continue
		}
		n.Items = append(n.Items, sexpr.Kw(f.key), sexpr.Value(f.value))
	}
	return n
}

func readMeta(n sexpr.Node) (Meta, error) {
	var m Meta
	t, err := sexpr.ReadTable(n)
	if err != nil {
		return m, err
	}
	v := reflect.ValueOf(&m).Elem()
	for i := range v.NumField() {
		k, _, _ := strings.Cut(v.Type().Field(i).Tag.Get("toml"), ",")
		x, ok := t[k]
		if !ok {
			continue
		}
		delete(t, k)
		switch f := v.Field(i); f.Kind() {
		case reflect.String:
			s, ok := x.(string)
			if !ok {
				return m, fmt.Errorf("(meta …): :%s is a string", k)
			}
			f.SetString(s)
		case reflect.Int:
			n, ok := x.(int64)
			if !ok {
				return m, fmt.Errorf("(meta …): :%s is a whole number", k)
			}
			f.SetInt(n)
		}
	}
	for k := range t {
		return m, fmt.Errorf("(meta …) has no :%s", k)
	}
	return m, nil
}

// lineLen is how long a line of base64 is.
const lineLen = 76

func assetNode(name string, data []byte, files Files) sexpr.Node {
	n := sexpr.L(sexpr.Sym("asset"), sexpr.Str(name), sexpr.Kw("type"), sexpr.Str(MediaType(name)))
	switch files {
	case Named:
		n.Items = append(n.Items, sexpr.Kw("size"), sexpr.IntNode(int64(len(data))))
	case Hashed:
		n.Items = append(n.Items, sexpr.Kw("size"), sexpr.IntNode(int64(len(data))), sexpr.Kw("hash"), sexpr.Str(hash(data)))
	default:
		enc := base64.StdEncoding.EncodeToString(data)
		b64 := sexpr.L(sexpr.Sym("base64"))
		for len(enc) > lineLen {
			b64.Items = append(b64.Items, sexpr.Str(enc[:lineLen]))
			enc = enc[lineLen:]
		}
		b64.Items = append(b64.Items, sexpr.Str(enc))
		n.Items = append(n.Items, b64)
	}
	return n
}

// hash is FNV-1a 64 of the bytes: enough to tell two files apart.
func hash(data []byte) string {
	h := uint64(14695981039346656037)
	for _, c := range data {
		h ^= uint64(c)
		h *= 1099511628211
	}
	return strconv.FormatUint(h, 16)
}

// MediaType is a file's media type by its extension (a fixed table, the
// same on every system).
func MediaType(name string) string {
	switch strings.ToLower(path.Ext(name)) {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	case ".svg":
		return "image/svg+xml"
	case ".bmp":
		return "image/bmp"
	case ".tif", ".tiff":
		return "image/tiff"
	case ".emf":
		return "image/emf"
	case ".wmf":
		return "image/wmf"
	case ".bib":
		return "application/x-bibtex"
	case ".json":
		return "application/json"
	case ".csl", ".xml":
		return "application/xml"
	case ".toml":
		return "application/toml"
	case ".txt":
		return "text/plain"
	case ".docx":
		return "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	case ".odt":
		return "application/vnd.oasis.opendocument.text"
	case ".pptx":
		return "application/vnd.openxmlformats-officedocument.presentationml.presentation"
	case ".odp":
		return "application/vnd.oasis.opendocument.presentation"
	case ".ttf":
		return "font/ttf"
	case ".otf":
		return "font/otf"
	case ".woff":
		return "font/woff"
	case ".woff2":
		return "font/woff2"
	}
	return "application/octet-stream"
}

// ParseInqs reads a single .inqs file's text.
func ParseInqs(text string) (*Bundle, error) {
	b := &Bundle{Form: Inqs, Files: map[string][]byte{}}
	if err := b.loadInqs(text, nil); err != nil {
		return nil, err
	}
	return b, nil
}

// loadInqs reads .inqs text into b; zip gives the bytes of the files it
// names (a zipped bundle's), nil when they are embedded.
func (b *Bundle) loadInqs(text string, zip map[string][]byte) error {
	n, err := sexpr.ParseOne(text)
	if err != nil {
		return fmt.Errorf("%s: %w", InqsFile, err)
	}
	if n.Head() != "inqs" {
		return fmt.Errorf("%s: not an (inqs …) bundle", InqsFile)
	}
	var blocks []*model.Block
	for i := 1; i < len(n.Items); i++ {
		it := n.Items[i]
		if it.Kind == sexpr.Keyword {
			if it.Text != "dialect" || i+1 >= len(n.Items) {
				return fmt.Errorf("(inqs …) has no :%s", it.Text)
			}
			i++
			if d := n.Items[i].Text; d == "markdown" {
				b.Dialect = Markdown
			} else if d != "djot" {
				return fmt.Errorf("(inqs …): no dialect %q", d)
			}
			continue
		}
		switch it.Head() {
		case "meta":
			b.Meta, err = readMeta(it)
		case "doc":
			blocks, err = sexpr.ReadBlocks(it.Items[1:])
		case "data":
			b.Data, err = sexpr.ReadTable(it)
		case "styles", "layout":
			var m map[string]any
			if m, err = sexpr.ReadTable(it); err == nil {
				var s string
				s, err = encodeTOML(m)
				if it.Head() == "styles" {
					b.StylesTOML = s
				} else {
					b.LayoutTOML = s
				}
			}
		case "assets":
			err = b.readAssets(it, zip)
		default:
			err = fmt.Errorf("(inqs …) holds meta, doc, data, styles, layout and assets, not %s", it.Head())
		}
		if err != nil {
			return err
		}
	}
	if b.Data == nil {
		b.Data = map[string]any{}
	}
	if err := b.parseStyles(); err != nil {
		return err
	}
	b.metaRead = b.Meta
	b.SetBlocks(blocks)
	b.original = b.Content
	return nil
}

func (b *Bundle) readAssets(n sexpr.Node, zip map[string][]byte) error {
	for _, a := range n.Items[1:] {
		if a.Head() != "asset" || len(a.Items) < 2 || a.Items[1].Kind != sexpr.String {
			return fmt.Errorf("(assets …) holds (asset \"name\" …), not %s", sexpr.Flat(a))
		}
		name := a.Items[1].Text
		var data []byte
		found := false
		for _, it := range a.Items[2:] {
			if it.Head() != "base64" {
				continue
			}
			var sb strings.Builder
			for _, s := range it.Items[1:] {
				sb.WriteString(s.Text)
			}
			d, err := base64.StdEncoding.DecodeString(sb.String())
			if err != nil {
				return fmt.Errorf("asset %s: %w", name, err)
			}
			data, found = d, true
		}
		if !found {
			if data, found = zip[name]; !found {
				return fmt.Errorf("asset %s: its bytes are neither in the text nor beside it", name)
			}
		}
		b.Files[name] = data
	}
	return nil
}
