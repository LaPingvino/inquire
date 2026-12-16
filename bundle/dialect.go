package bundle

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/mdtext"
	"github.com/LaPingvino/inquire/model"
)

// Dialect is how the content text is spelled: Djot (.dj) or its
// Markdown twin (.md). Both say the same; the file's extension decides
// (*x* is strong in Djot, emphasis in Markdown).
type Dialect int

// The dialects.
const (
	Djot Dialect = iota
	Markdown
)

func (d Dialect) String() string {
	if d == Markdown {
		return "markdown"
	}
	return "djot"
}

// Ext is the dialect's file extension.
func (d Dialect) Ext() string {
	if d == Markdown {
		return ".md"
	}
	return ".dj"
}

// ContentFileMD is a bundle's content in Markdown, instead of content.dj.
const ContentFileMD = "content.md"

// DialectOf is the dialect a file name asks for: .md and .markdown are
// Markdown, anything else Djot.
func DialectOf(name string) Dialect {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".md", ".markdown":
		return Markdown
	}
	if filepath.Base(name) == ContentFileMD {
		return Markdown
	}
	return Djot
}

// ContentName is the content file's name in a folder or zip.
func (b *Bundle) ContentName() string {
	if b.Dialect == Markdown {
		return ContentFileMD
	}
	return ContentFile
}

// ParseText reads content text in the bundle's dialect.
func (b *Bundle) ParseText(text string) *model.Doc { return ParseIn(text, b.Dialect, b.Meta.Slides()) }

// ParseIn reads content text in a dialect; slides makes an HTML comment
// in Markdown a speaker note.
func ParseIn(text string, d Dialect, slides bool) *model.Doc {
	if d == Markdown {
		return mdtext.Parse(text, mdtext.Options{Slides: slides})
	}
	return djot.Parse(text)
}

// WriteBlocks is blocks as content text in the bundle's dialect.
func (b *Bundle) WriteBlocks(bs []*model.Block) string { return WriteIn(bs, b.Dialect) }

// WriteIn is blocks as content text in a dialect, its canonical form.
func WriteIn(bs []*model.Block, d Dialect) string {
	if d == Markdown {
		return mdtext.Write(bs)
	}
	return djot.Write(bs)
}

// WriteBlock is one block as text in the bundle's dialect, without a
// final newline.
func (b *Bundle) WriteBlock(bl *model.Block) string {
	if b.Dialect == Markdown {
		return mdtext.WriteBlock(bl)
	}
	return djot.WriteBlock(bl)
}

// SetDialect respells the content in another dialect (the same blocks);
// YAML front matter becomes TOML for Djot, which has only +++ TOML.
func (b *Bundle) SetDialect(d Dialect) {
	if d == b.Dialect {
		return
	}
	bs := b.Doc.Blocks
	b.Content = WriteIn(bs, d)
	b.Dialect = d
	if b.FrontYAML || b.kindGuessed && b.Front == "" {
		b.Front = b.encodedFront()
		if b.Front != "" && !strings.HasSuffix(b.Front, "\n") {
			b.Front += "\n"
		}
		b.FrontYAML = false
		b.kindGuessed = false
		b.metaRead = b.Meta
	}
	if b.tree { // the same tree, spelled anew
		b.setTree(bs)
		return
	}
	b.Reparse()
}

// cutYAML splits a Markdown text's --- YAML front matter from its body
// (front "" when it has none).
func cutYAML(text string) (front, body string, ok bool) {
	if !strings.HasPrefix(text, "---\n") && !strings.HasPrefix(text, "---\r\n") {
		return "", text, false
	}
	rest := text[strings.IndexByte(text, '\n')+1:]
	for off := 0; off < len(rest); {
		eol := strings.IndexByte(rest[off:], '\n')
		line := rest[off:]
		if eol >= 0 {
			line = rest[off : off+eol]
		}
		if t := strings.TrimRight(line, " \t\r"); t == "---" || t == "..." {
			after := ""
			if eol >= 0 {
				after = rest[off+eol+1:]
			}
			return rest[:off], after, true
		}
		if eol < 0 {
			break
		}
		off += eol + 1
	}
	return "", text, false
}

// parseYAMLFront reads YAML front matter: pandoc's keys (title, author,
// date, lang, bibliography, csl), Marp's (marp, headingDivider),
// InQuire's tables (meta, data, styles, layout); other keys are data.
//
//nolint:gocyclo // one case a key
func (b *Bundle) parseYAMLFront() error {
	var m map[string]any
	if err := yaml.Unmarshal([]byte(b.Front), &m); err != nil {
		return fmt.Errorf("front matter: %w", err)
	}
	b.Data = map[string]any{}
	b.StylesTOML, b.LayoutTOML, b.DataTOML = "", "", ""
	for k, v := range m {
		switch strings.ToLower(k) {
		case "title":
			b.Meta.Title = yamlText(v)
		case "author":
			b.Meta.Author = yamlText(v)
		case "date":
			b.Meta.Date = yamlText(v)
		case "lang":
			b.Meta.Lang = yamlText(v)
		case "bibliography":
			b.Meta.Bibliography = yamlText(v)
		case "csl":
			b.Meta.CSL = yamlText(v)
		case "diagram-style":
			b.Meta.DiagramStyle = yamlText(v)
		case "nocite":
			b.Meta.Nocite = yamlText(v)
		case "bibliography-title":
			b.Meta.BibliographyTitle = yamlText(v)
		case "bibliography-entry-style":
			b.Meta.BibliographyEntryStyle = yamlText(v)
		case "title-case":
			b.Meta.TitleCase = yamlText(v)
		case "kind":
			b.Meta.Kind = yamlText(v)
		case "paper":
			b.Meta.Paper = yamlText(v)
		case "slide-level", "headingdivider":
			if n, err := strconv.Atoi(yamlText(v)); err == nil && n > 0 {
				b.Meta.SlideLevel = n
				b.Meta.Kind = "slides"
			}
		case "marp":
			if yamlText(v) == "true" {
				b.Meta.Kind = "slides"
				if b.Meta.SlideLevel == 0 {
					b.Meta.SlideLevel = -1 // Marp breaks at --- only
				}
			}
		case "meta":
			if t, ok := v.(map[string]any); ok {
				s, _ := encodeTOML(plain(t))
				var mt Meta
				if _, err := decodeTOML(s, &mt); err != nil {
					return fmt.Errorf("front matter meta: %w", err)
				}
				b.Meta = mergeMeta(b.Meta, mt)
			}
		case "data":
			if t, ok := v.(map[string]any); ok {
				for dk, dv := range plain(t) {
					b.Data[dk] = dv
				}
			}
		case "styles", "layout":
			t, ok := v.(map[string]any)
			if !ok {
				continue
			}
			s, err := encodeTOML(plain(t))
			if err != nil {
				return fmt.Errorf("front matter %s: %w", k, err)
			}
			if strings.ToLower(k) == "styles" {
				b.StylesTOML = s
			} else {
				b.LayoutTOML = s
			}
		default:
			b.Data[k] = plainValue(v)
		}
	}
	return nil
}

// mergeMeta is a with b's values that are set.
func mergeMeta(a, b Meta) Meta {
	set := func(x *string, y string) {
		if y != "" {
			*x = y
		}
	}
	set(&a.Title, b.Title)
	set(&a.Author, b.Author)
	set(&a.Date, b.Date)
	set(&a.Lang, b.Lang)
	set(&a.Kind, b.Kind)
	set(&a.Paper, b.Paper)
	set(&a.Bibliography, b.Bibliography)
	set(&a.CSL, b.CSL)
	set(&a.DiagramStyle, b.DiagramStyle)
	set(&a.Nocite, b.Nocite)
	set(&a.BibliographyTitle, b.BibliographyTitle)
	set(&a.BibliographyEntryStyle, b.BibliographyEntryStyle)
	set(&a.TitleCase, b.TitleCase)
	if b.SlideLevel != 0 {
		a.SlideLevel = b.SlideLevel
	}
	return a
}

// yamlText is a YAML value as text: a list joined by ", " (pandoc's
// authors), a date as YYYY-MM-DD.
func yamlText(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case time.Time:
		if x.Hour() == 0 && x.Minute() == 0 && x.Second() == 0 {
			return x.Format("2006-01-02")
		}
		return x.Format(time.RFC3339)
	case []any:
		var parts []string
		for _, e := range x {
			parts = append(parts, yamlText(e))
		}
		return strings.Join(parts, ", ")
	case map[string]any: // pandoc's author: {name: …}
		if n, ok := x["name"]; ok {
			return yamlText(n)
		}
	}
	return fmt.Sprint(v)
}

// plain is a YAML map with values TOML can hold.
func plain(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = plainValue(v)
	}
	return out
}

func plainValue(v any) any {
	switch x := v.(type) {
	case map[string]any:
		return plain(x)
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = plainValue(e)
		}
		return out
	case time.Time:
		return yamlText(x)
	case nil:
		return ""
	}
	return v
}

// TextIn is the single-file text of the bundle's blocks in a dialect,
// with its front matter (YAML only in Markdown).
func (b *Bundle) TextIn(d Dialect) string {
	if d == b.Dialect && b.Doc != nil && sameBlocks(b) {
		return b.Text()
	}
	c := *b
	c.Content = WriteIn(b.Doc.Blocks, d)
	c.Dialect = d
	if c.Form != Single {
		return c.joinedFront() + c.Content
	}
	if d == Djot && c.FrontYAML || c.kindGuessed && c.Front == "" {
		c.Front, c.FrontYAML, c.metaRead = c.encodedFront(), false, c.Meta
	}
	return c.Text()
}

// sameBlocks reports whether the bundle's Doc is its Content parsed (a
// view of it, with a bibliography or pictures moved, is not).
func sameBlocks(b *Bundle) bool {
	return WriteIn(b.ParseText(b.Content).Blocks, b.Dialect) == WriteIn(b.Doc.Blocks, b.Dialect)
}

// ReadAssets reads the pictures and the bibliography the content names
// through read, by the names it gives them.
func (b *Bundle) ReadAssets(read func(name string) ([]byte, bool)) {
	model.WalkInlines(b.Doc.Blocks, func(in *model.Inline) {
		if in.Kind != model.Image || strings.Contains(in.URL, "://") || strings.HasPrefix(in.URL, "data:") || !Inside(in.URL) {
			return
		}
		if _, ok := b.Files[in.URL]; !ok {
			if data, ok := read(in.URL); ok {
				b.Files[in.URL] = data
			}
		}
	})
	for _, name := range []string{b.Meta.Bibliography, b.Meta.CSL} {
		if name != "" && Inside(name) {
			if data, ok := read(name); ok {
				b.Files[name] = data
			}
		}
	}
	b.readDiagramFiles(read)
}
