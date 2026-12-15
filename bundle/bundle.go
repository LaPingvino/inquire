// Package bundle loads and saves an InQuire document in its shapes
// (docs/DESIGN.md §2): a folder (content.dj, styles.toml, layout.toml,
// data.toml, assets/, passthrough/) and a single .dj file with the other
// layers as TOML front matter between +++ lines, both for writing by
// hand; a zipped .inq, whose main part is content.inqs (the whole
// bundle as an s-expression, §3.8) with the files beside it; and a
// single .inqs, the same with the files embedded. An .inq of the older
// layout (content.dj and the TOML layers zipped) still reads. The
// content may be spelled in Markdown instead (content.md, a single .md
// file, which may have YAML front matter between --- lines): the twin
// of Djot, saying the same (docs/DESIGN.md §3.7).
//
// Edits change Content (the text of content.dj) only; Save writes back
// what changed and leaves every other byte as it was.
package bundle

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/LaPingvino/inquire/layout"
	"github.com/LaPingvino/inquire/mdtext"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/style"
)

// Form is a bundle's shape on disk.
type Form int

// The shapes.
const (
	Folder Form = iota
	Zip
	Single
	// Inqs is a single .inqs file: the whole bundle as an s-expression,
	// its files embedded
	Inqs
)

// The files of a bundle.
const (
	ContentFile = "content.dj"
	StylesFile  = "styles.toml"
	LayoutFile  = "layout.toml"
	DataFile    = "data.toml"
)

// Meta is the document's metadata (front matter's [meta], or data.toml's).
type Meta struct {
	Title  string `toml:"title,omitempty"`
	Author string `toml:"author,omitempty"`
	Date   string `toml:"date,omitempty"`
	Lang   string `toml:"lang,omitempty"`
	Kind   string `toml:"kind,omitempty"` // "document" or "slides"
	Paper  string `toml:"paper,omitempty"`
	// SlideLevel is the heading level that starts a slide (0: found)
	SlideLevel int `toml:"slide-level,omitzero"`
	// Bibliography is the file [@key] citations are looked up in
	// (BibTeX .bib, CSL-JSON .json), beside the document; CSL the
	// citation style (a name of the cite package's, or a .csl file).
	Bibliography string `toml:"bibliography,omitempty"`
	CSL          string `toml:"csl,omitempty"`
	// DiagramStyle is the house style sheet every diagram block is drawn
	// in unless it names its own (style=) or its spec does: a sheet
	// InqWire ships by name ("pocket-guide"), or a .toml file in the
	// bundle (docs/DIAGRAMS.md).
	DiagramStyle string `toml:"diagram-style,omitempty"`
	// Nocite are works the bibliography lists though the text does not
	// cite them, pandoc's way: "@key, @key", "@*" for every one
	Nocite string `toml:"nocite,omitempty"`
	// BibliographyTitle is the generated bibliography's heading
	// ("Diplomas citados"; "": References in the document's language,
	// or the heading a ::: {#refs} div already holds);
	// BibliographyEntryStyle the paragraph style of its entries
	// ("": Bibliography); TitleCase "preserve" keeps a work's title
	// as written where a style would sentence-case it (a legal
	// title's capitals), "sentence" sentence-cases even a
	// non-English document's titles
	BibliographyTitle      string `toml:"bibliography-title,omitempty"`
	BibliographyEntryStyle string `toml:"bibliography-entry-style,omitempty"`
	TitleCase              string `toml:"title-case,omitempty"`
}

// TitleLines are a title page's lines (layout.toml's title-page): the
// title (the first heading's text without one), then who wrote it.
func (b *Bundle) TitleLines() []string {
	title := b.Meta.Title
	if title == "" && b.Doc != nil {
		for _, bl := range b.Doc.Blocks {
			if bl.Kind == model.Heading {
				title = strings.TrimSpace(model.PlainText(bl.Inlines))
				break
			}
		}
	}
	lines := []string{title}
	if b.Meta.Author != "" {
		lines = append(lines, b.Meta.Author)
	}
	return lines
}

// Slides reports whether the document is a presentation.
func (m Meta) Slides() bool { return m.Kind == "slides" }

// Bundle is a loaded document.
type Bundle struct {
	Path string
	Form Form

	// Content is content.dj's text (content.md's, in Markdown); Doc is
	// it parsed (Reparse after changing Content).
	Content string
	Doc     *model.Doc
	// Dialect is how Content is spelled.
	Dialect Dialect

	// The other layers' text as on disk ("" if absent). For a single
	// file they are re-encoded from its front matter when it is split.
	StylesTOML, LayoutTOML, DataTOML string
	// Front is a single file's front matter as written (without the +++
	// lines), kept byte for byte.
	Front string
	// FrontYAML: Front is YAML between --- lines (a Markdown file's),
	// not TOML between +++ lines.
	FrontYAML bool
	// contentFront: a folder's or zip's content.dj carries that front
	// matter itself (and is written back with it)
	contentFront bool
	// kindGuessed: a Markdown file's slide conventions made it a deck,
	// its front matter does not say so
	kindGuessed bool
	// metaRead is Meta as the front matter said it when read: while
	// Meta is the same, Front is written back as it was
	metaRead Meta

	Meta   Meta
	Data   map[string]any
	Styles *style.Sheet
	Layout *layout.Layout

	// Notes are what a read could not keep as it was, said (convert
	// reports them; they are not saved)
	Notes []string

	// Files are the bundle's other files (assets/…, passthrough/…), by
	// their path in it with / separators.
	Files map[string][]byte

	// Built is the tree the document was built from (a reader's, a
	// .inqs file's) before it was written as Content: the corpus
	// compares it with Doc (docs/DESIGN.md §3.8).
	Built []*model.Block

	original string // Content as loaded

	// tree: the document is a tree (a reader's, a .inqs file's), not
	// its text parsed; docText is the Content Doc stands for
	tree    bool
	docText string
}

// New is an empty document.
func New(kind string) *Bundle {
	b := &Bundle{Form: Folder, Files: map[string][]byte{}, Meta: Meta{Kind: kind}}
	_ = b.parseLayers()
	b.Reparse()
	return b
}

// Load reads a bundle folder, a .inq zip, a .inqs file or a single .dj
// (or .md) file.
func Load(path string) (*Bundle, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	b := &Bundle{Path: path, Files: map[string][]byte{}}
	switch {
	case st.IsDir():
		b.Form = Folder
		err = b.loadFolder(path)
	case strings.HasSuffix(strings.ToLower(path), ".inq"):
		b.Form = Zip
		err = b.loadZip(path)
	case strings.HasSuffix(strings.ToLower(path), ".inqs"):
		b.Form = Inqs
		var data []byte
		if data, err = os.ReadFile(path); err == nil {
			err = b.loadInqs(string(data), nil)
		}
		if err != nil {
			return nil, err
		}
		b.Path = path
		return b, nil
	default:
		b.Form = Single
		b.Dialect = DialectOf(path)
		var data []byte
		if data, err = os.ReadFile(path); err == nil {
			err = b.loadSingle(string(data))
			if err == nil {
				err = b.loadSiblingAssets(filepath.Dir(path))
			}
		}
	}
	if err != nil {
		return nil, err
	}
	if b.Built == nil {
		b.original = b.Content
		b.Reparse()
	}
	return b, nil
}

// Parse reads a single .dj file's text (front matter and content).
func Parse(text string) (*Bundle, error) { return ParseAs(text, Djot) }

// ParseAs reads a single file's text in a dialect.
func ParseAs(text string, d Dialect) (*Bundle, error) {
	b := &Bundle{Form: Single, Files: map[string][]byte{}, Dialect: d}
	if err := b.loadSingle(text); err != nil {
		return nil, err
	}
	b.original = b.Content
	b.Reparse()
	return b, nil
}

// Changed reports whether Content differs from what was loaded.
func (b *Bundle) Changed() bool { return b.Content != b.original }

// Original is Content as loaded.
func (b *Bundle) Original() string { return b.original }

func (b *Bundle) loadFolder(dir string) error {
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if strings.HasPrefix(d.Name(), ".") && p != dir {
				return filepath.SkipDir
			}
			return nil
		}
		rel, _ := filepath.Rel(dir, p)
		rel = filepath.ToSlash(rel)
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		b.setFile(rel, data)
		return nil
	})
	if err != nil {
		return err
	}
	if err := b.frontInContent(); err != nil {
		return err
	}
	return b.parseLayers()
}

func (b *Bundle) setFile(name string, data []byte) {
	switch name {
	case ContentFile:
		b.Content = string(data)
	case ContentFileMD:
		b.Content, b.Dialect = string(data), Markdown
	case StylesFile:
		b.StylesTOML = string(data)
	case LayoutFile:
		b.LayoutTOML = string(data)
	case DataFile:
		b.DataTOML = string(data)
	default:
		b.Files[name] = data
	}
}

func (b *Bundle) loadZip(path string) error {
	z, err := zip.OpenReader(path)
	if err != nil {
		return err
	}
	defer z.Close()
	return b.loadZipFiles(z.File)
}

func (b *Bundle) loadZipFiles(files []*zip.File) error {
	var inqs []byte
	for _, f := range files {
		if f.FileInfo().IsDir() {
			continue
		}
		r, err := f.Open()
		if err != nil {
			return err
		}
		data, err := io.ReadAll(r)
		r.Close()
		if err != nil {
			return err
		}
		if f.Name == InqsFile {
			inqs = data
			continue
		}
		b.setFile(f.Name, data)
	}
	if inqs != nil { // the zip's main part: the bundle as an s-expression
		return b.loadInqs(string(inqs), b.Files)
	}
	if err := b.frontInContent(); err != nil {
		return err
	}
	return b.parseLayers()
}

// ReadZip reads a bundle zipped (.inq) from a reader.
func ReadZip(r io.ReaderAt, size int64) (*Bundle, error) {
	z, err := zip.NewReader(r, size)
	if err != nil {
		return nil, err
	}
	b := &Bundle{Form: Zip, Files: map[string][]byte{}}
	if err := b.loadZipFiles(z.File); err != nil {
		return nil, err
	}
	if b.Built == nil {
		b.original = b.Content
		b.Reparse()
	}
	return b, nil
}

// WriteZip writes the bundle zipped (.inq) to w: content.inqs, the
// bundle as an s-expression, then its files as they are.
func (b *Bundle) WriteZip(w io.Writer) error {
	z := zip.NewWriter(w)
	files := map[string][]byte{InqsFile: []byte(b.Inqs(Named))}
	for k, v := range b.Files {
		files[k] = v
	}
	for _, name := range sortedNames(files) {
		h := &zip.FileHeader{Name: name, Method: zip.Deflate}
		switch strings.ToLower(path.Ext(name)) {
		case ".jpg", ".jpeg", ".png", ".gif", ".webp", ".woff", ".woff2", ".zip", ".gz", ".mp3", ".mp4", ".ogg":
			h.Method = zip.Store // compressed already: deflating again only costs time
		}
		fw, err := z.CreateHeader(h)
		if err != nil {
			return err
		}
		if _, err := fw.Write(files[name]); err != nil {
			return err
		}
	}
	return z.Close()
}

// loadSiblingAssets reads the files a single file's text names beside it
// (assets/… relative to its folder) when they exist.
func (b *Bundle) loadSiblingAssets(dir string) error {
	model.WalkInlines(b.Doc.Blocks, func(in *model.Inline) {
		if in.Kind != model.Image || strings.Contains(in.URL, "://") || strings.HasPrefix(in.URL, "data:") || !Inside(in.URL) {
			return
		}
		if _, ok := b.Files[in.URL]; ok {
			return
		}
		if data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(in.URL))); err == nil {
			b.Files[in.URL] = data
		}
	})
	b.readDiagramFiles(func(name string) ([]byte, bool) { // diagrams' specs and style sheets
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
		return data, err == nil
	})
	for _, name := range []string{b.Meta.Bibliography, b.Meta.CSL} { // files the meta names
		if name == "" || !Inside(name) {
			continue
		}
		if data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name))); err == nil {
			b.Files[name] = data
		}
	}
	return nil
}

// Inside reports whether a file name the document gives stays inside
// its folder: relative, no .. step.
func Inside(name string) bool {
	n := filepath.ToSlash(name)
	if n == "" || strings.HasPrefix(n, "/") || filepath.IsAbs(name) || filepath.VolumeName(name) != "" {
		return false
	}
	for _, part := range strings.Split(n, "/") {
		if part == ".." {
			return false
		}
	}
	return true
}

// front matter's tables
type frontMatter struct {
	Meta   Meta           `toml:"meta"`
	Data   map[string]any `toml:"data"`
	Styles toml.Primitive `toml:"styles"`
	Layout toml.Primitive `toml:"layout"`
}

// cutFrontIn splits a content text's front matter from its body: +++
// TOML, or in Markdown --- YAML too.
func cutFrontIn(text string, d Dialect) (front, body string, isYAML bool, err error) {
	if d == Markdown {
		if f, rest, ok := cutYAML(text); ok {
			return f, rest, true, nil
		}
	}
	front, body, err = cutFront(text)
	return front, body, false, err
}

// cutFront splits a content text's +++ front matter from its body
// (front "" when it has none).
func cutFront(text string) (front, body string, err error) {
	if !strings.HasPrefix(text, "+++\n") && !strings.HasPrefix(text, "+++\r\n") {
		return "", text, nil
	}
	rest := text[strings.IndexByte(text, '\n')+1:]
	end := strings.Index(rest, "\n+++")
	if end < 0 {
		return "", text, fmt.Errorf("front matter: no closing +++")
	}
	after := rest[end+4:]
	return rest[:end+1], strings.TrimPrefix(strings.TrimPrefix(after, "\r"), "\n"), nil
}

// frontInContent takes a folder's or zip's content.dj front matter as a
// single file's (a bundle written by hand that way), when the layers have
// no files of their own; with both, which one counts is unclear.
func (b *Bundle) frontInContent() error {
	front, body, isYAML, err := cutFrontIn(b.Content, b.Dialect)
	if err != nil || front == "" {
		return err
	}
	b.FrontYAML = isYAML
	if b.StylesTOML != "" || b.LayoutTOML != "" || b.DataTOML != "" {
		return fmt.Errorf("%s has front matter, and the bundle has %s, %s or %s as well: keep the tables in one place",
			b.ContentName(), StylesFile, LayoutFile, DataFile)
	}
	b.Front, b.Content, b.contentFront = front, body, true
	return nil
}

func (b *Bundle) loadSingle(text string) error {
	front, body, isYAML, err := cutFrontIn(text, b.Dialect)
	if err != nil {
		return err
	}
	b.Front, b.Content, b.FrontYAML = front, body, isYAML
	if err := b.parseLayers(); err != nil {
		return err
	}
	b.Doc = b.ParseText(b.Content)
	return nil
}

// parseLayers reads the TOML layers (front matter's, or the files').
func (b *Bundle) parseLayers() error {
	defer func() {
		b.guessKind()
		b.metaRead = b.Meta
	}()
	if (b.Form == Single || b.contentFront) && b.Front != "" && b.FrontYAML {
		if err := b.parseYAMLFront(); err != nil {
			return err
		}
		return b.parseStyles()
	}
	b.Data = map[string]any{}
	if (b.Form == Single || b.contentFront) && b.Front != "" {
		if err := b.parseTOMLFront(); err != nil {
			return err
		}
	} else if b.DataTOML != "" {
		var data map[string]any
		if _, derr := toml.Decode(b.DataTOML, &data); derr != nil {
			return fmt.Errorf("data.toml: %w", derr)
		}
		if m, ok := data["meta"].(map[string]any); ok {
			mt, _ := encodeTOML(m)
			_, _ = toml.Decode(mt, &b.Meta)
			delete(data, "meta")
		}
		b.Data = data
	}
	return b.parseStyles()
}

// parseTOMLFront reads +++ TOML front matter: its tables' values, and
// the layers' text moved out of it.
func (b *Bundle) parseTOMLFront() error {
	var fm frontMatter
	md, ferr := toml.Decode(b.Front, &fm)
	if ferr != nil {
		return fmt.Errorf("front matter: %w", ferr)
	}
	b.Meta = fm.Meta
	if fm.Data != nil {
		b.Data = fm.Data
	}
	if err := b.topLevelFront(); err != nil {
		return err
	}
	// the layers' text is the front matter's tables moved, when
	// that gives the same values; else the values encoded
	st, la, da, ok := splitFront(b.Front)
	if ok {
		b.StylesTOML, b.LayoutTOML, b.DataTOML = st, la, da
		joined, jok := b.joinText()
		ok = jok && sameTOML(joined, checkInLayout(b.Front)) && sameTOML(st, primitiveTOML(md, fm.Styles)) &&
			sameTOML(la, withFrontCheck(b.Front, primitiveTOML(md, fm.Layout)))
	}
	if !ok {
		b.StylesTOML, b.LayoutTOML = primitiveTOML(md, fm.Styles), primitiveTOML(md, fm.Layout)
		b.DataTOML = ""
		if len(b.Data) > 0 {
			b.DataTOML, _ = encodeTOML(b.Data)
		}
	}
	b.LayoutTOML = withFrontCheck(b.Front, b.LayoutTOML)
	return nil
}

// checkInLayout is a front matter with its own [check] as
// [layout.check], as the layers joined write it (for comparing values).
func checkInLayout(front string) string {
	var all map[string]any
	if _, err := toml.Decode(front, &all); err != nil {
		return front
	}
	ck, ok := all["check"]
	if !ok {
		return front
	}
	delete(all, "check")
	lay, _ := all["layout"].(map[string]any)
	if lay == nil {
		lay = map[string]any{}
	}
	if _, has := lay["check"]; !has {
		lay["check"] = ck
	}
	all["layout"] = lay
	s, err := encodeTOML(all)
	if err != nil {
		return front
	}
	return s
}

// withFrontCheck is the layout's text with the front matter's own
// [check] table (how check checks the document: layout.toml's [check],
// docs/CHECKS.md) as its [check], when it has none of its own. Written
// back, it is [layout.check].
func withFrontCheck(front, layoutTOML string) string {
	var all map[string]any
	if _, err := toml.Decode(front, &all); err != nil {
		return layoutTOML
	}
	ck, ok := all["check"].(map[string]any)
	if !ok {
		return layoutTOML
	}
	var lay map[string]any
	if _, err := toml.Decode(layoutTOML, &lay); err == nil && lay["check"] != nil {
		return layoutTOML
	}
	s, err := encodeTOML(map[string]any{"check": ck})
	if err != nil {
		return layoutTOML
	}
	if layoutTOML != "" && !strings.HasSuffix(layoutTOML, "\n") {
		layoutTOML += "\n"
	}
	return layoutTOML + s
}

// topLevelFront reads the keys of a TOML front matter outside its
// tables, as its YAML twin's are (pandoc's and Hugo's way): a meta key
// (title, author, lang…) is metadata, any other a field ({{data.key}});
// [meta]'s and [data]'s own values come first.
func (b *Bundle) topLevelFront() error {
	var all map[string]any
	if _, err := toml.Decode(b.Front, &all); err != nil {
		return fmt.Errorf("front matter: %w", err)
	}
	top := map[string]any{}
	for k, v := range all {
		switch {
		case k == "meta" || k == "data" || k == "styles" || k == "layout" || k == "check":
		case k == "slide-level":
			top[k] = v
		case MetaKeys()[k]:
			top[k] = yamlText(v) // a date unquoted, a list of authors: as text, as in YAML
		default:
			if _, ok := b.Data[k]; !ok {
				b.Data[k] = v
			}
		}
	}
	if len(top) == 0 {
		return nil
	}
	s, _ := encodeTOML(top)
	var m Meta
	if _, err := toml.Decode(s, &m); err != nil {
		return fmt.Errorf("front matter: %w", err)
	}
	b.Meta = mergeMeta(m, b.Meta)
	return nil
}

// MetaKeys are the keys metadata has (Meta's fields).
func MetaKeys() map[string]bool {
	out := map[string]bool{}
	for _, f := range metaFields(Meta{}) {
		out[f.key] = true
	}
	return out
}

// parseStyles reads the styles and layout layers' text.
func (b *Bundle) parseStyles() error {
	var err error
	if b.Styles, err = style.Parse(b.StylesTOML); err != nil {
		return err
	}
	if b.Layout, err = layout.Parse(b.LayoutTOML); err != nil {
		return err
	}
	// styles.toml's [page] first-number, where it was before layout.toml
	// had it (the .doc writer's): the page InQuire lays out counts so too
	if v, ok := b.Styles.Page["first-number"].(int64); ok && b.Layout.Page.FirstNumber == nil {
		n := int(v)
		b.Layout.Page.FirstNumber = &n
	}
	return nil
}

// guessKind makes Markdown with slide conventions and no kind a deck,
// as pandoc reads it.
func (b *Bundle) guessKind() {
	if b.Dialect == Markdown && b.Meta.Kind == "" && mdtext.UsesSlides(b.Content) {
		b.Meta.Kind, b.kindGuessed = "slides", true
	}
}

func decodeTOML(s string, v any) (toml.MetaData, error) { return toml.Decode(s, v) }

// primitiveTOML is a front-matter table as a TOML file of its own.
func primitiveTOML(md toml.MetaData, p toml.Primitive) string {
	var m map[string]any
	if err := md.PrimitiveDecode(p, &m); err != nil || len(m) == 0 {
		return ""
	}
	s, _ := encodeTOML(m)
	return s
}

func encodeTOML(v any) (string, error) {
	var buf bytes.Buffer
	enc := toml.NewEncoder(&buf)
	enc.Indent = ""
	err := enc.Encode(v)
	return buf.String(), err
}

// Text is the single-file text: front matter and content.
func (b *Bundle) Text() string {
	if b.Form != Single {
		return b.joinedFront() + b.Content
	}
	return b.fenced() + b.Content
}

// fenced is the single file's front matter between its fences ("" none):
// as written, its changed metadata written again (frontOut).
func (b *Bundle) fenced() string {
	front, isYAML := b.frontOut()
	switch {
	case front == "":
		return ""
	case isYAML:
		return "---\n" + front + "---\n"
	}
	return "+++\n" + front + "+++\n"
}

// joinedFront is the front matter a bundle has when it becomes a single
// file: the layers' tables as written, in the order meta, data, styles,
// layout (a table whose values changed in the model is written again).
func (b *Bundle) joinedFront() string {
	front, ok := b.joinText()
	if !ok {
		front = b.encodedFront()
	}
	if front == "" {
		return ""
	}
	return "+++\n" + front + "+++\n"
}

// encodedFront is the front matter of the layers' values, encoded.
func (b *Bundle) encodedFront() string {
	var parts []string
	if b.Meta != (Meta{}) {
		s, _ := encodeTOML(map[string]any{"meta": b.Meta})
		parts = append(parts, s)
	}
	if len(b.Data) > 0 {
		s, _ := encodeTOML(map[string]any{"data": b.Data})
		parts = append(parts, s)
	}
	for _, l := range []struct{ name, text string }{{"styles", b.StylesTOML}, {"layout", b.LayoutTOML}} {
		if strings.TrimSpace(l.text) == "" {
			continue
		}
		var m map[string]any
		if _, err := toml.Decode(l.text, &m); err == nil {
			s, _ := encodeTOML(map[string]any{l.name: m})
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, "\n")
}

// dataTOML is data.toml for a folder: the data's own keys, [meta], then
// the data's tables; as written where it still holds the values.
func (b *Bundle) dataTOML() string {
	if b.Form != Single && b.DataTOML != "" {
		if meta, data, ok := b.dataParts(); ok {
			if m, d, _ := splitData(b.DataTOML); m == meta && d == data {
				return b.DataTOML
			}
			return joinData(meta, data)
		}
		return b.DataTOML
	}
	if b.Meta == (Meta{}) && len(b.Data) == 0 {
		return ""
	}
	if meta, data, ok := b.dataParts(); ok {
		return joinData(meta, data)
	}
	m := map[string]any{}
	for k, v := range b.Data {
		m[k] = v
	}
	if b.Meta != (Meta{}) {
		m["meta"] = b.Meta
	}
	s, _ := encodeTOML(m)
	return s
}

// files are the bundle's files as a folder holds them.
func (b *Bundle) files() map[string][]byte {
	if b.contentFront { // the tables stay where they were written
		out := map[string][]byte{b.ContentName(): []byte(b.fenced() + b.Content)}
		for k, v := range b.Files {
			out[k] = v
		}
		return out
	}
	out := map[string][]byte{b.ContentName(): []byte(b.Content)}
	if b.StylesTOML != "" {
		out[StylesFile] = []byte(b.StylesTOML)
	}
	if b.LayoutTOML != "" {
		out[LayoutFile] = []byte(b.LayoutTOML)
	}
	if d := b.dataTOML(); d != "" {
		out[DataFile] = []byte(d)
	}
	for k, v := range b.Files {
		out[k] = v
	}
	return out
}

// Save writes the bundle back where it was loaded from.
func (b *Bundle) Save() error { return b.SaveAs(b.Path, b.Form) }

// FormOf is the shape a path asks for: a .inq zip, a .inqs file, a .dj
// or .md single file, else a folder.
func FormOf(path string) Form {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".inq":
		return Zip
	case ".inqs":
		return Inqs
	case ".dj", ".md", ".markdown":
		return Single
	}
	return Folder
}

// SaveAs writes the bundle to path in a shape.
func (b *Bundle) SaveAs(path string, form Form) error {
	switch form {
	case Inqs:
		if err := os.WriteFile(path, []byte(b.Inqs(Embedded)), 0o644); err != nil {
			return err
		}
	case Single:
		if err := b.saveSingle(path); err != nil {
			return err
		}
	case Zip:
		var buf bytes.Buffer
		if err := b.WriteZip(&buf); err != nil {
			return err
		}
		if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
			return err
		}
	default:
		for name, data := range b.files() {
			p := filepath.Join(path, filepath.FromSlash(name))
			if old, err := os.ReadFile(p); err == nil && bytes.Equal(old, data) {
				continue // unchanged: not touched
			}
			if err := writeFile(p, data); err != nil {
				return err
			}
		}
	}
	if b.Form == Single && form == Single || b.contentFront && form != Single {
		b.Front, b.FrontYAML = b.frontOut() // as written now
		b.metaRead = b.Meta
	}
	b.Path, b.Form, b.original = path, form, b.Content
	return nil
}

// saveSingle writes a single .dj or .md file, its assets, bibliography
// and diagrams' specs beside it.
func (b *Bundle) saveSingle(path string) error {
	b.SetDialect(DialectOf(path)) // the extension says the spelling
	if err := os.WriteFile(path, []byte(b.Text()), 0o644); err != nil {
		return err
	}
	dir := filepath.Dir(path)
	specs := map[string]bool{} // the diagrams' specs and style sheets
	for _, name := range b.DiagramFiles(b.file) {
		specs[name] = true
	}
	for name, data := range b.Files { // assets beside it, the bibliography, the diagrams' specs and sheets
		if !strings.HasPrefix(name, "assets/") && (name != b.Meta.Bibliography && name != b.Meta.CSL && !specs[name] || !Inside(name)) {
			continue
		}
		if err := writeFile(filepath.Join(dir, filepath.FromSlash(name)), data); err != nil {
			return err
		}
	}
	return nil
}

func writeFile(p string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return os.WriteFile(p, data, 0o644)
}

// sortedNames are the files' names in a bundle's order: content first,
// then the layers, then the rest sorted.
func sortedNames(files map[string][]byte) []string {
	rank := map[string]int{InqsFile: 0, ContentFile: 0, ContentFileMD: 0, StylesFile: 1, LayoutFile: 2, DataFile: 3}
	var names []string
	for n := range files {
		names = append(names, n)
	}
	sort.Slice(names, func(i, j int) bool {
		ri, iok := rank[names[i]]
		rj, jok := rank[names[j]]
		switch {
		case iok && jok:
			return ri < rj
		case iok:
			return true
		case jok:
			return false
		}
		return names[i] < names[j]
	})
	return names
}

// Field is the value a {{field}} shows ("", false when unknown); page
// fields are the renderer's.
func (b *Bundle) Field(name string) (string, bool) {
	switch name {
	case "title":
		return b.Meta.Title, true
	case "author":
		return b.Meta.Author, true
	case "date":
		return b.Meta.Date, true
	}
	key, ok := strings.CutPrefix(name, "data.")
	if !ok {
		return "", false
	}
	var cur any = b.Data
	for _, k := range strings.Split(key, ".") {
		m, ok := cur.(map[string]any)
		if !ok {
			return "", false
		}
		if cur, ok = m[k]; !ok {
			return "", false
		}
	}
	switch v := cur.(type) {
	case string:
		return v, true
	case map[string]any, []any:
		return "", false
	default:
		return fmt.Sprint(v), true
	}
}
