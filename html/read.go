package html

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"io"
	"mime"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	xhtml "golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"golang.org/x/net/html/charset"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/style"
)

// ReadOptions change how HTML is read.
type ReadOptions struct {
	// Asset gives the bytes of a file a page refers to (a picture), by
	// the page's name and the file's path resolved against it; nil keeps
	// only data: URIs as pictures of the document.
	Asset func(name string) ([]byte, bool)
}

// Read reads one HTML file into a document.
func Read(r io.ReaderAt, size int64, opt ReadOptions) (*bundle.Bundle, error) {
	im := NewImporter(opt)
	if err := im.Add("", io.NewSectionReader(r, 0, size)); err != nil {
		return nil, err
	}
	return im.Bundle()
}

// Importer reads one or more (X)HTML pages, in order, into one document:
// an EPUB's spine. Links between the pages become links inside the
// document; footnotes may sit on another page than their reference.
type Importer struct {
	// Meta is the document's metadata; Add fills what is still empty
	// from each page's head.
	Meta bundle.Meta

	opt     ReadOptions
	pages   []page
	isPage  map[string]bool
	css     strings.Builder
	files   map[string][]byte
	assetOf map[string]string // a picture's resolved src → its path in the bundle

	cur       string            // the page being converted
	notes     map[string]string // a note's key (page#id) → its label
	noteRefs  map[string]bool   // keys of the references to notes
	noteOrder []string          // note keys by first reference
	noteSeen  map[string]bool
	uncited   []string                // notes nothing refers to
	ids       map[string]string       // key → the id it has in the document
	used      map[string]bool         // ids given out
	firstID   map[string]string       // a page → the key of its first block's id
	first     map[string]*model.Block // a page → its first block
	// atStart are the keys of ids inside a title block left out (it
	// repeats the metadata), by page: a link to one goes to where the
	// page's content starts
	atStart    map[string]string
	top        map[string]*model.Block // a page → the first block read from it or after it
	outside    []string                // notes cited from a file not read
	blockClass map[string]bool
	spanClass  map[string]bool
	trimLead   bool // a note's leading back link was dropped: drop its "1." too
}

type page struct {
	name string
	root *xhtml.Node
}

// NewImporter is an importer.
func NewImporter(opt ReadOptions) *Importer {
	return &Importer{opt: opt, isPage: map[string]bool{}, files: map[string][]byte{}, assetOf: map[string]string{},
		notes: map[string]string{}, noteRefs: map[string]bool{}, noteSeen: map[string]bool{}, ids: map[string]string{},
		used: map[string]bool{}, firstID: map[string]string{}, first: map[string]*model.Block{},
		atStart: map[string]string{}, top: map[string]*model.Block{}, blockClass: map[string]bool{}, spanClass: map[string]bool{}}
}

// Add reads a page; name is its path (in an EPUB, in the zip), against
// which its links and pictures resolve.
func (im *Importer) Add(name string, r io.Reader) error {
	data, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	data = utf8Page(data)
	root, err := xhtml.Parse(bytes.NewReader(fixSelfClosing(data)))
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	im.pages = append(im.pages, page{name, root})
	im.isPage[name] = true
	im.head(root)
	return nil
}

// fixSelfClosing writes XHTML's <a id="x"/> and <title/> as start and
// end tags: an HTML parser reads a self-closed non-void element as only
// its start (and <title/> as the start of a title holding the rest).
func fixSelfClosing(data []byte) []byte {
	if !bytes.Contains(data, []byte("/>")) {
		return data
	}
	return selfClosing.ReplaceAllFunc(data, func(m []byte) []byte {
		sub := selfClosing.FindSubmatch(m)
		name := string(sub[1])
		if voidElements[strings.ToLower(name)] {
			return m
		}
		return append(append(append([]byte("<"), name...), sub[2]...), []byte("></"+name+">")...)
	})
}

var selfClosing = regexp.MustCompile(`<([A-Za-z][\w:.-]*)((?:\s+[^\s=/>]+(?:\s*=\s*(?:"[^"]*"|'[^']*'|[^\s"'>]+))?)*)\s*/>`)

var voidElements = map[string]bool{"area": true, "base": true, "br": true, "col": true, "embed": true, "hr": true,
	"img": true, "input": true, "link": true, "meta": true, "source": true, "track": true, "wbr": true}

func attr(n *xhtml.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func hasWord(s, w string) bool {
	for _, x := range strings.Fields(s) {
		if x == w {
			return true
		}
	}
	return false
}

func textOf(n *xhtml.Node) string {
	var b strings.Builder
	var walk func(*xhtml.Node)
	walk = func(n *xhtml.Node) {
		if n.Type == xhtml.TextNode {
			b.WriteString(n.Data)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return b.String()
}

func find(n *xhtml.Node, a atom.Atom) *xhtml.Node {
	if n.Type == xhtml.ElementNode && n.DataAtom == a {
		return n
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if f := find(c, a); f != nil {
			return f
		}
	}
	return nil
}

// head takes a page's title, metadata, language and style sheet.
func (im *Importer) head(root *xhtml.Node) {
	if h := find(root, atom.Html); h != nil && im.Meta.Lang == "" {
		im.Meta.Lang = attr(h, "lang")
		if im.Meta.Lang == "" {
			im.Meta.Lang = attr(h, "xml:lang")
		}
	}
	head := find(root, atom.Head)
	if head == nil {
		return
	}
	for c := head.FirstChild; c != nil; c = c.NextSibling {
		if c.Type != xhtml.ElementNode {
			continue
		}
		switch c.DataAtom {
		case atom.Title:
			if im.Meta.Title == "" {
				im.Meta.Title = strings.Join(strings.Fields(textOf(c)), " ")
			}
		case atom.Meta:
			v := attr(c, "content")
			switch strings.ToLower(attr(c, "name")) {
			case "author", "dc.creator", "dcterms.creator":
				if im.Meta.Author == "" {
					im.Meta.Author = v
				} else if !strings.Contains(im.Meta.Author, v) {
					im.Meta.Author += ", " + v
				}
			case "date", "dcterms.date", "dc.date":
				if im.Meta.Date == "" {
					im.Meta.Date = v
				}
			}
		case atom.Style:
			im.css.WriteString(textOf(c) + "\n")
		}
	}
}

// AddFile adds a file the pages may not name (an EPUB's cover) to the
// document's assets, as name; it is the file's path in the bundle.
func (im *Importer) AddFile(name string, data []byte) string { return im.newAsset(name, data) }

// AddCSS adds a style sheet the pages link to (an EPUB's).
func (im *Importer) AddCSS(css string) { im.css.WriteString(css + "\n") }

// key is where an href points: page#id, or page alone ("" for outside
// the pages read).
func (im *Importer) key(href string) (string, bool) {
	if href == "" {
		return "", false
	}
	if u, err := url.Parse(href); err != nil || u.Scheme != "" || u.Host != "" {
		return "", false
	}
	file, frag, _ := strings.Cut(href, "#")
	if f, err := url.PathUnescape(file); err == nil {
		file = f
	}
	p := im.cur
	if file != "" {
		p = path.Join(path.Dir(im.cur), file)
		if im.cur == "" {
			p = path.Clean(file)
		}
		if !im.isPage[p] {
			return "", false
		}
	}
	if frag == "" {
		return p, true
	}
	return p + "#" + frag, true
}

// isNoteRef reports whether an anchor says it refers to a note.
func isNoteRef(n *xhtml.Node) bool {
	return hasWord(attr(n, "epub:type"), "noteref") || attr(n, "role") == "doc-noteref" ||
		hasWord(attr(n, "class"), "footnote-ref") || hasWord(attr(n, "class"), "noteref")
}

// isNote reports whether an element says it is a note's text.
func isNote(n *xhtml.Node) bool {
	t := attr(n, "epub:type")
	r := attr(n, "role")
	return hasWord(t, "footnote") || hasWord(t, "endnote") || hasWord(t, "rearnote") || hasWord(t, "note") ||
		r == "doc-footnote" || r == "doc-endnote"
}

// isNotes reports whether an element is a list of notes.
func isNotes(n *xhtml.Node) bool {
	t := attr(n, "epub:type")
	c := attr(n, "class")
	return hasWord(t, "footnotes") || hasWord(t, "endnotes") || hasWord(t, "rearnotes") ||
		attr(n, "role") == "doc-endnotes" || hasWord(c, "footnotes") || hasWord(c, "endnotes")
}

func isBackLink(n *xhtml.Node) bool {
	return hasWord(attr(n, "class"), "footnote-back") || attr(n, "role") == "doc-backlink" ||
		hasWord(attr(n, "epub:type"), "backlink")
}

// findNotes finds the notes and the references to them on every page.
func (im *Importer) findNotes() {
	var walk func(n *xhtml.Node, inNotes bool)
	walk = func(n *xhtml.Node, inNotes bool) {
		if n.Type == xhtml.ElementNode {
			id := attr(n, "id")
			switch {
			case n.DataAtom == atom.A && isNoteRef(n):
				if k, ok := im.key(attr(n, "href")); ok && strings.Contains(k, "#") {
					im.addNote(k)
				}
			case id != "" && (isNote(n) || inNotes && n.DataAtom == atom.Li):
				im.addNote(im.cur + "#" + id)
			}
			if isNotes(n) {
				inNotes = true
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c, inNotes)
		}
	}
	for _, p := range im.pages {
		im.cur = p.name
		walk(p.root, false)
	}
	// every anchor pointing at a note refers to it
	var refs func(n *xhtml.Node)
	refs = func(n *xhtml.Node) {
		if n.Type == xhtml.ElementNode && n.DataAtom == atom.A && attr(n, "id") != "" {
			if k, ok := im.key(attr(n, "href")); ok && im.notes[k] != "" {
				im.noteRefs[im.cur+"#"+attr(n, "id")] = true
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			refs(c)
		}
	}
	for _, p := range im.pages {
		im.cur = p.name
		refs(p.root)
	}
	im.dropOutsideNotes()
}

// dropOutsideNotes keeps as content the notes nothing read cites whose
// back link points to a file not read: their references live there (an
// EPUB's endnotes page read alone). As footnotes nothing would cite them.
func (im *Importer) dropOutsideNotes() {
	cited := map[string]bool{}
	var walk func(n *xhtml.Node)
	walk = func(n *xhtml.Node) {
		if n.Type == xhtml.ElementNode {
			if n.DataAtom == atom.A {
				if k, ok := im.key(attr(n, "href")); ok && im.notes[k] != "" && !im.within(n, k) {
					cited[k] = true
				}
			}
			if id := attr(n, "id"); id != "" {
				if k := im.cur + "#" + id; im.notes[k] != "" && !cited[k] && im.backOutside(n) {
					im.outside = append(im.outside, k)
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	for _, p := range im.pages {
		im.cur = p.name
		walk(p.root)
	}
	for _, k := range im.outside {
		if !cited[k] {
			delete(im.notes, k)
		}
	}
	im.outside = nil
}

// within reports whether an anchor sits inside the note it points to
// (a link from a note to itself does not cite it).
func (im *Importer) within(a *xhtml.Node, k string) bool {
	for n := a.Parent; n != nil; n = n.Parent {
		if id := attr(n, "id"); id != "" && im.cur+"#"+id == k {
			return true
		}
	}
	return false
}

// backOutside reports whether a note has a back link to a file outside
// the pages read.
func (im *Importer) backOutside(note *xhtml.Node) bool {
	found := false
	var walk func(n *xhtml.Node)
	walk = func(n *xhtml.Node) {
		if n.Type == xhtml.ElementNode && n.DataAtom == atom.A && isBackLink(n) {
			href := attr(n, "href")
			if u, err := url.Parse(href); err == nil && u.Scheme == "" && u.Host == "" && u.Path != "" {
				if _, ok := im.key(href); !ok {
					found = true
				}
			}
		}
		for c := n.FirstChild; c != nil && !found; c = c.NextSibling {
			walk(c)
		}
	}
	walk(note)
	return found
}

var notePrefix = regexp.MustCompile(`^(fn-|fn|footnote-|footnote|note-|note|n-|en-)`)

func (im *Importer) addNote(k string) {
	if im.notes[k] != "" {
		return
	}
	_, id, _ := strings.Cut(k, "#")
	label := notePrefix.ReplaceAllString(id, "")
	label = strings.Trim(regexp.MustCompile(`[^\w-]+`).ReplaceAllString(label, "-"), "-")
	if label == "" {
		label = "n"
	}
	taken := map[string]bool{}
	for _, l := range im.notes {
		taken[l] = true
	}
	l := label
	for i := 2; taken[l]; i++ {
		l = label + "-" + strconv.Itoa(i)
	}
	im.notes[k] = l
}

// Bundle is the document the pages make.
func (im *Importer) Bundle() (*bundle.Bundle, error) {
	im.findNotes()
	var blocks []*model.Block
	var empty []string
	for _, p := range im.pages {
		im.cur = p.name
		body := find(p.root, atom.Body)
		if body == nil {
			body = p.root
		}
		bs := im.blocks(body)
		empty = append(empty, p.name)
		if len(bs) > 0 {
			// a link to a page with nothing read (a title page) goes to
			// what follows it
			for _, name := range empty {
				im.top[name] = bs[0]
				im.first[name] = bs[0]
				if id := blockID(bs[0]); id != "" {
					im.firstID[name] = id
				}
			}
			empty = nil
		}
		blocks = append(blocks, bs...)
	}
	blocks = append(blocks, im.noteBlocks()...)
	im.resolveLinks(blocks)

	b := bundle.New("document")
	b.Meta = im.Meta
	b.Meta.Kind = "document"
	b.Files = im.files
	b.SetBlocks(blocks)
	StylesFromCSS(b.Styles, im.css.String(), im.blockClass, im.spanClass)
	toml, err := b.Styles.Encode()
	if err != nil {
		return nil, err
	}
	if len(b.Styles.Own[style.Paragraph])+len(b.Styles.Own[style.Character]) > 0 {
		b.StylesTOML = toml
	}
	return b, nil
}

// noteBlocks are the notes' texts, in the order they are referred to.
func (im *Importer) noteBlocks() []*model.Block {
	type at struct {
		n    *xhtml.Node
		page string
	}
	byKey := map[string]at{}
	var walk func(n *xhtml.Node)
	walk = func(n *xhtml.Node) {
		if n.Type == xhtml.ElementNode && attr(n, "id") != "" {
			if k := im.cur + "#" + attr(n, "id"); im.notes[k] != "" && byKey[k].n == nil {
				byKey[k] = at{n, im.cur}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	for _, p := range im.pages {
		im.cur = p.name
		walk(p.root)
	}
	var out []*model.Block
	im.findUncited()
	for i := 0; i < len(im.noteOrder)+len(im.uncited); i++ { // notes may refer to notes: the order grows
		var k string
		if i < len(im.noteOrder) {
			k = im.noteOrder[i]
		} else {
			k = im.uncited[i-len(im.noteOrder)]
		}
		a := byKey[k]
		if a.n == nil {
			continue
		}
		im.cur = a.page
		im.trimLead = false
		fn := &model.Block{Kind: model.Footnote, Label: im.notes[k], Children: im.blocks(a.n)}
		if im.trimLead && len(fn.Children) > 0 && fn.Children[0].Kind == model.Para {
			p := fn.Children[0]
			if len(p.Inlines) > 0 && p.Inlines[0].Kind == model.Text {
				p.Inlines[0].Text = leadPunct.ReplaceAllString(p.Inlines[0].Text, "")
				if p.Inlines[0].Text == "" {
					p.Inlines = p.Inlines[1:]
				}
			}
		}
		out = append(out, fn)
	}
	return out
}

// findUncited lists the notes nothing cites, to come last.
func (im *Importer) findUncited() {
	for _, p := range im.pages {
		var walk func(n *xhtml.Node)
		walk = func(n *xhtml.Node) {
			if n.Type == xhtml.ElementNode && attr(n, "id") != "" {
				if k := p.name + "#" + attr(n, "id"); im.notes[k] != "" && !im.noteSeen[k] {
					im.noteSeen[k] = true
					im.uncited = append(im.uncited, k)
				}
			}
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c)
			}
		}
		walk(p.root)
	}
}

// leadPunct is what is left of "1. " when a note's number was a back link.
var leadPunct = regexp.MustCompile(`^\s*[.):\]]\s*`)

// resolveLinks points links at the ids the document gave their targets.
func (im *Importer) resolveLinks(bs []*model.Block) {
	model.WalkInlines(bs, func(in *model.Inline) {
		if in.Kind != model.Link {
			return
		}
		k, ok := strings.CutPrefix(in.URL, "\x00")
		if !ok {
			return
		}
		if id, ok := im.ids[k]; ok {
			in.URL = "#" + id
		} else if id, ok := im.firstID[k]; ok {
			in.URL = "#" + id
		} else if b := im.first[k]; b != nil { // a page whose first block has no id: give it the page's name
			if b.Attr.ID == "" { // another link to an empty page before it may have named it
				b.Attr.ID = im.freshID(strings.TrimSuffix(path.Base(k), path.Ext(k)))
			}
			im.firstID[k] = b.Attr.ID
			in.URL = "#" + b.Attr.ID
		} else if pg, ok := im.atStart[k]; ok && im.top[pg] != nil { // the title block left out: the page's start
			b := im.top[pg]
			if blockID(b) == "" {
				b.Attr.ID = im.freshID(strings.TrimPrefix(k[len(pg):], "#"))
			}
			im.ids[k] = blockID(b)
			in.URL = "#" + blockID(b)
		} else if _, frag, ok := strings.Cut(k, "#"); ok {
			in.URL = "#" + frag
		} else {
			in.URL = "#"
		}
	})
}

// blockID is the id a block has (its automatic one for a heading).
func blockID(b *model.Block) string {
	if b.Attr.ID != "" {
		return b.Attr.ID
	}
	if b.Kind == model.Heading {
		return model.Slug(model.PlainText(b.Inlines))
	}
	return ""
}

var idChars = regexp.MustCompile(`[^\w.-]+`)

// giveID is the document id for an element's id, unique in the document.
func (im *Importer) giveID(id string) string {
	if id == "" {
		return ""
	}
	k := im.cur + "#" + id
	if v, ok := im.ids[k]; ok {
		return v
	}
	v := im.freshID(id)
	im.ids[k] = v
	return v
}

// freshID is an id made of s that no block has yet.
func (im *Importer) freshID(s string) string {
	base := strings.Trim(idChars.ReplaceAllString(s, "-"), "-")
	if base == "" {
		base = "id"
	}
	v := base
	for i := 2; im.used[v]; i++ {
		v = base + "-" + strconv.Itoa(i)
	}
	im.used[v] = true
	return v
}

// internalClass are classes writers add for their own use.
func internalClass(c string) bool {
	switch c {
	case "footnote-ref", "footnote-back", "footnotes", "footnote", "noteref", "sourceCode", "comment":
		return true
	}
	return strings.HasPrefix(c, "language-") || structural.MatchString(c) && strings.HasPrefix(c, "calibre")
}

// attrOf is an element's id, classes and data- properties.
func (im *Importer) attrOf(n *xhtml.Node, span bool) model.Attr {
	var a model.Attr
	for _, x := range n.Attr {
		switch {
		case x.Key == "id":
			a.ID = im.giveID(x.Val)
		case x.Key == "class":
			for _, c := range strings.Fields(x.Val) {
				if internalClass(c) || !validClass(c) {
					continue
				}
				a.Classes = append(a.Classes, c)
				if span {
					im.spanClass[c] = true
				} else {
					im.blockClass[c] = true
				}
			}
		case strings.HasPrefix(x.Key, "data-") && validName(x.Key[5:]):
			a.KV = append(a.KV, model.KV{Key: x.Key[5:], Value: x.Val})
		case x.Key == "lang" && !a.Has("lang"): // (xml:lang says the same)
			a.KV = append(a.KV, model.KV{Key: "lang", Value: x.Val})
		}
	}
	return a
}

var classRE = regexp.MustCompile(`^[A-Za-z_][\w-]*$`)

func validClass(c string) bool { return classRE.MatchString(c) }

// skipped are elements that hold nothing for the text.
var skipped = map[atom.Atom]bool{atom.Head: true, atom.Script: true, atom.Style: true, atom.Template: true,
	atom.Noscript: true, atom.Nav: true, atom.Button: true, atom.Input: true, atom.Select: true, atom.Textarea: true,
	atom.Iframe: true, atom.Object: true, atom.Video: true, atom.Audio: true, atom.Canvas: true, atom.Link: true,
	atom.Meta: true, atom.Title: true}

var blockAtoms = map[atom.Atom]bool{atom.P: true, atom.H1: true, atom.H2: true, atom.H3: true, atom.H4: true,
	atom.H5: true, atom.H6: true, atom.Ul: true, atom.Ol: true, atom.Dl: true, atom.Dt: true, atom.Dd: true,
	atom.Blockquote: true, atom.Pre: true, atom.Table: true, atom.Hr: true, atom.Div: true, atom.Section: true,
	atom.Article: true, atom.Main: true, atom.Header: true, atom.Footer: true, atom.Aside: true, atom.Nav: true,
	atom.Figure: true, atom.Figcaption: true, atom.Body: true, atom.Html: true, atom.Address: true,
	atom.Center: true, atom.Li: true, atom.Details: true, atom.Summary: true, atom.Fieldset: true, atom.Form: true,
	atom.Hgroup: true, atom.Caption: true, atom.Tr: true, atom.Td: true, atom.Th: true, atom.Tbody: true,
	atom.Thead: true, atom.Tfoot: true, atom.Legend: true}

func isBlock(n *xhtml.Node) bool { return n.Type == xhtml.ElementNode && blockAtoms[n.DataAtom] }

// skip reports whether an element is left out where it stands: notes
// (they become footnotes), lists of notes, pandoc's title block.
func (im *Importer) skip(n *xhtml.Node) bool {
	if n.Type == xhtml.CommentNode || n.Type == xhtml.DoctypeNode {
		return true
	}
	if n.Type != xhtml.ElementNode {
		return false
	}
	if attr(n, "id") == "title-block-header" || hasWord(attr(n, "epub:type"), "titlepage") || im.repeatsMeta(n) {
		im.idsAtStart(n)
		return true
	}
	if skipped[n.DataAtom] || repeatsAlt(n) {
		return true
	}
	if id := attr(n, "id"); id != "" && im.notes[im.cur+"#"+id] != "" {
		return true
	}
	return false
}

// idsAtStart records the ids in a title block left out, so links to
// them go to the start of the page's content.
func (im *Importer) idsAtStart(n *xhtml.Node) {
	var walk func(n *xhtml.Node)
	walk = func(n *xhtml.Node) {
		if n.Type == xhtml.ElementNode {
			if id := attr(n, "id"); id != "" {
				im.atStart[im.cur+"#"+id] = im.cur
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
}

// repeatsMeta reports whether an element is a title page's title,
// author or date (pandoc's classes) that the metadata already has.
func (im *Importer) repeatsMeta(n *xhtml.Node) bool {
	cls := attr(n, "class")
	if cls == "" {
		return false
	}
	t := strings.Join(strings.Fields(textOf(n)), " ")
	switch {
	case hasWord(cls, "title"):
		return t == im.Meta.Title
	case hasWord(cls, "author"):
		return t != "" && strings.Contains(im.Meta.Author, t)
	case hasWord(cls, "date"):
		return t == im.Meta.Date
	}
	return false
}

// repeatsAlt reports whether an element is a figure's caption that only
// repeats its picture's alt text (pandoc writes both).
func repeatsAlt(n *xhtml.Node) bool {
	if n.Type != xhtml.ElementNode || n.Parent == nil || n.DataAtom != atom.Figcaption && !hasWord(attr(n, "class"), "figcaption") {
		return false
	}
	img := find(n.Parent, atom.Img)
	return img != nil && strings.TrimSpace(attr(img, "alt")) == strings.Join(strings.Fields(textOf(n)), " ")
}

// structural are classes that say what a div stands for in XHTML 1.1
// (pandoc's section, figure) or are a converter's own (Calibre's): not
// styles.
var structural = regexp.MustCompile(`^(section|level[1-6]|float|figure|chapter|part|calibre\d*)$`)

// blocks are an element's children as blocks; inline runs between
// blocks become paragraphs.
func (im *Importer) blocks(n *xhtml.Node) []*model.Block {
	var out []*model.Block
	var run []*xhtml.Node
	flush := func() {
		if len(run) == 0 {
			return
		}
		if ins := im.inlineRun(run); len(ins) > 0 {
			out = append(out, &model.Block{Kind: model.Para, Inlines: ins})
		}
		run = nil
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if im.skip(c) {
			continue
		}
		if isBlock(c) {
			flush()
			out = append(out, im.block(c)...)
			continue
		}
		run = append(run, c)
	}
	flush()
	return out
}

// withID gives an unwrapped container's id to the first block it holds
// (or maps links to it there).
func (im *Importer) withID(n *xhtml.Node, bs []*model.Block) []*model.Block {
	id := attr(n, "id")
	if id == "" || len(bs) == 0 {
		return bs
	}
	k := im.cur + "#" + id
	if _, ok := im.ids[k]; ok {
		return bs
	}
	first := bs[0]
	switch {
	case first.Attr.ID == "" && first.Kind == model.Heading: // pandoc's <section id> around a heading
		if slug := model.Slug(model.PlainText(first.Inlines)); slug == id && !im.used[slug] {
			im.used[slug], im.ids[k] = true, slug
		} else {
			first.Attr.ID = im.giveID(id)
		}
	case first.Attr.ID == "":
		first.Attr.ID = im.giveID(id)
	default:
		im.ids[k] = first.Attr.ID
	}
	return bs
}

//nolint:gocyclo,funlen // one case an element
func (im *Importer) block(n *xhtml.Node) []*model.Block {
	if isNotes(n) { // its notes became footnotes; what else it holds stays, but its rule
		var out []*model.Block
		for _, b := range im.blocks(n) {
			if b.Kind != model.Break {
				out = append(out, b)
			}
		}
		return out
	}
	switch n.DataAtom {
	case atom.P:
		ins := im.inlineRun(children(n))
		if len(ins) == 0 {
			return nil
		}
		return []*model.Block{{Kind: model.Para, Attr: im.attrOf(n, false), Inlines: ins}}
	case atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6:
		ins := im.inlineRun(children(n))
		if len(ins) == 0 {
			return nil
		}
		h := &model.Block{Kind: model.Heading, Level: int(n.Data[1] - '0'), Inlines: ins}
		id := attr(n, "id")
		n2 := *n
		n2.Attr = nil
		for _, a := range n.Attr {
			if a.Key != "id" {
				n2.Attr = append(n2.Attr, a)
			}
		}
		h.Attr = im.attrOf(&n2, false)
		if id != "" {
			slug := model.Slug(model.PlainText(ins))
			if k := im.cur + "#" + id; id == slug && !im.used[slug] {
				im.used[slug], im.ids[k] = true, slug // its automatic id
			} else {
				h.Attr.ID = im.giveID(id)
			}
		}
		return []*model.Block{h}
	case atom.Ul, atom.Ol:
		l := &model.Block{Kind: model.List, Ordered: n.DataAtom == atom.Ol, Attr: im.attrOf(n, false), Marker: "-"}
		if l.Ordered {
			l.Marker, l.Start = ".", 1
			if s, err := strconv.Atoi(attr(n, "start")); err == nil {
				l.Start = s
			}
			switch t := attr(n, "type"); t {
			case "a", "A", "i", "I":
				l.Number = t
			}
			if m := l.Attr.Get("marker"); m == ")" || m == "()" {
				l.Marker = m
			}
			l.Attr.Delete("marker")
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if im.skip(c) {
				continue
			}
			if c.Type == xhtml.ElementNode && c.DataAtom == atom.Li {
				it := &model.Block{Kind: model.Item, Attr: im.attrOf(c, false), Children: im.blocks(c)}
				if first := firstOf(it); first != nil && (first.Attr.ID == "" || it.Attr.ID == "") {
					// Djot gives an item no attributes of its own: an
					// <li id> is its first block's, as Djot reads it back
					first.Attr = model.Attr{ID: it.Attr.ID + first.Attr.ID,
						Classes: append(it.Attr.Classes, first.Attr.Classes...), KV: append(it.Attr.KV, first.Attr.KV...)}
					it.Attr = model.Attr{}
				} else if !it.Attr.Empty() { // two ids: the item's on a div around its blocks
					it.Children = []*model.Block{{Kind: model.Div, Attr: it.Attr, Children: it.Children}}
					it.Attr = model.Attr{}
				}
				for k := c.FirstChild; k != nil; k = k.NextSibling {
					if k.Type == xhtml.ElementNode && k.DataAtom == atom.P {
						l.Loose = true // <p> in an item: a loose list
					}
				}
				l.Children = append(l.Children, it)
			} else if bs := im.block(c); len(bs) > 0 && len(l.Children) > 0 { // stray content: the last item's
				last := l.Children[len(l.Children)-1]
				last.Children = append(last.Children, bs...)
			}
		}
		if len(l.Children) == 0 {
			return nil
		}
		return []*model.Block{l}
	case atom.Blockquote:
		kids := im.blocks(n)
		if len(kids) == 0 {
			return nil
		}
		return []*model.Block{{Kind: model.Quote, Attr: im.attrOf(n, false), Children: kids}}
	case atom.Pre:
		return []*model.Block{im.pre(n)}
	case atom.Table:
		if t := im.table(n); t != nil {
			return []*model.Block{t}
		}
		return nil
	case atom.Hr:
		return []*model.Block{{Kind: model.Break, Attr: im.attrOf(n, false)}}
	case atom.Div:
		if hasWord(attr(n, "class"), "figcaption") {
			ins := im.inlineRun(children(n))
			if len(ins) == 0 {
				return nil
			}
			return []*model.Block{{Kind: model.Para, Attr: model.Attr{Classes: []string{"Caption"}}, Inlines: ins}}
		}
		a := im.attrOf(n, false)
		var cls []string
		for _, c := range a.Classes {
			if !structural.MatchString(c) {
				cls = append(cls, c)
			}
		}
		a.Classes = cls
		kids := im.blocks(n)
		if len(a.Classes) == 0 && len(a.KV) == 0 {
			if a.ID != "" {
				im.used[a.ID] = false // given to what it holds instead
				delete(im.ids, im.cur+"#"+attr(n, "id"))
			}
			return im.withID(n, kids)
		}
		if len(kids) == 0 {
			return nil
		}
		return []*model.Block{{Kind: model.Div, Attr: a, Children: kids}}
	case atom.Aside:
		if hasWord(attr(n, "class"), "notes") || hasWord(attr(n, "epub:type"), "notes") { // speaker notes
			kids := im.blocks(n)
			if len(kids) == 0 {
				return nil
			}
			return []*model.Block{{Kind: model.Div, Attr: model.Attr{Classes: []string{"notes"}}, Children: kids}}
		}
	case atom.Figcaption, atom.Caption, atom.Dt, atom.Summary, atom.Legend:
		ins := im.inlineRun(children(n))
		if len(ins) == 0 {
			return nil
		}
		b := &model.Block{Kind: model.Para, Attr: im.attrOf(n, false), Inlines: ins}
		switch n.DataAtom {
		case atom.Dt:
			b.Inlines = []model.Inline{{Kind: model.Strong, Children: ins}}
		case atom.Figcaption, atom.Caption:
			if len(b.Attr.Classes) == 0 {
				b.Attr.Classes = []string{"Caption"}
			}
		}
		return []*model.Block{b}
	case atom.Dd:
		kids := im.blocks(n)
		if len(kids) == 0 {
			return nil
		}
		return []*model.Block{{Kind: model.Quote, Children: kids}}
	}
	return im.withID(n, im.blocks(n)) // section, article, body, figure, …: what they hold
}

func children(n *xhtml.Node) []*xhtml.Node {
	var out []*xhtml.Node
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		out = append(out, c)
	}
	return out
}

func (im *Importer) pre(n *xhtml.Node) *model.Block {
	b := &model.Block{Kind: model.Code, Attr: im.attrOf(n, false)}
	langOf := func(cls string) string {
		for _, c := range strings.Fields(cls) {
			if l, ok := strings.CutPrefix(c, "language-"); ok {
				return l
			}
			if l, ok := strings.CutPrefix(c, "lang-"); ok {
				return l
			}
		}
		return ""
	}
	b.Lang = langOf(attr(n, "class"))
	defer func() { // the language is not a style
		var cls []string
		for _, c := range b.Attr.Classes {
			if c != b.Lang {
				cls = append(cls, c)
			}
		}
		b.Attr.Classes = cls
	}()
	if code := find(n, atom.Code); code != nil && b.Lang == "" {
		b.Lang = langOf(attr(code, "class"))
		if b.Lang == "" && hasWord(attr(code, "class"), "sourceCode") {
			for _, c := range strings.Fields(attr(code, "class")) {
				if c != "sourceCode" {
					b.Lang = c
				}
			}
		}
	}
	text := strings.ReplaceAll(strings.ReplaceAll(textOf(n), "\r\n", "\n"), "\r", "\n") // a line end is one
	if b.Text = strings.TrimPrefix(text, "\n"); b.Text != "" && !strings.HasSuffix(b.Text, "\n") {
		b.Text += "\n" // a code block's lines each end with one, as the model has them
	}
	return b
}

//nolint:gocyclo // walks rows and cells
func (im *Importer) table(n *xhtml.Node) *model.Block {
	t := &model.Block{Kind: model.Table, Attr: im.attrOf(n, false)}
	rows, heads, rowIDs := tableRows(n)
	width := 0
	// covered[c] is how many rows, counting the one being read, the
	// column c is still covered in by a rowspan from above.
	var covered []int
	var spans [][]model.CellSpan
	spanAt := func(r, c int, sp model.CellSpan) {
		for len(spans) <= r {
			spans = append(spans, nil)
		}
		for len(spans[r]) <= c {
			spans[r] = append(spans[r], model.CellSpan{})
		}
		spans[r][c] = sp
	}
	var backgrounds [][]string
	for i, r := range rows {
		var row [][]model.Inline
		var bgs []string
		allTH := true
		ids := rowIDs[r]
		ri := len(t.Rows) // the row's index, if it is kept
		c := 0
		place := func(cell []model.Inline, bg string) {
			row = append(row, cell)
			bgs = append(bgs, bg)
			c++
		}
		skipCovered := func() {
			for c < len(covered) && covered[c] > 0 {
				place(nil, "") // a cell a rowspan from above covers: empty
			}
		}
		for cell := r.FirstChild; cell != nil; cell = cell.NextSibling {
			if cell.Type != xhtml.ElementNode || cell.DataAtom != atom.Td && cell.DataAtom != atom.Th {
				continue
			}
			if cell.DataAtom == atom.Td {
				allTH = false
			}
			skipCovered()
			col := c
			in := im.inlineRun(children(cell))
			if id := attr(cell, "id"); id != "" {
				ids = append(ids, id)
			}
			for j := len(ids) - 1; j >= 0; j-- {
				in = []model.Inline{{Kind: model.Span, Attr: model.Attr{ID: im.giveID(ids[j])}, Children: in}}
			}
			ids = nil
			bg := attr(cell, "bgcolor")
			if m := regexp.MustCompile(`background-color:\s*([^;]+)`).FindStringSubmatch(attr(cell, "style")); m != nil {
				bg = strings.TrimSpace(m[1])
			}
			place(in, bg)
			cs, rs := atoi(attr(cell, "colspan")), atoi(attr(cell, "rowspan"))
			if cs > 1 || rs > 1 {
				spanAt(ri, col, model.CellSpan{Cols: cs, Rows: rs})
				for len(covered) < col+max(cs, 1) {
					covered = append(covered, 0)
				}
				for k := 0; k+1 < cs; k++ {
					place(nil, "") // the cells its colspan covers
				}
				if rs > 1 {
					for k := 0; k < cs; k++ {
						covered[col+k] = rs
					}
				}
			}
			if i == 0 || len(t.Align) < len(row) {
				al := attr(cell, "align")
				if m := regexp.MustCompile(`text-align:\s*(\w+)`).FindStringSubmatch(attr(cell, "style")); m != nil {
					al = m[1]
				}
				if al != "left" && al != "right" && al != "center" {
					al = ""
				}
				if len(t.Align) < len(row) {
					t.Align = append(t.Align, al)
				}
			}
		}
		skipCovered()
		for k := range covered {
			if covered[k] > 0 {
				covered[k]--
			}
		}
		if len(row) == 0 {
			continue
		}
		if len(t.Rows) == 0 && (heads[i] || allTH) {
			t.Header = true
		}
		width = max(width, len(row))
		t.Rows = append(t.Rows, row)
		backgrounds = append(backgrounds, bgs)
	}
	if len(t.Rows) == 0 {
		return nil
	}
	for i := range t.Rows {
		for len(t.Rows[i]) < width {
			t.Rows[i] = append(t.Rows[i], nil)
		}
	}
	for len(t.Align) < width {
		t.Align = append(t.Align, "")
	}
	t.CellBackgrounds = backgrounds
	if !t.HasCellBackgrounds() {
		t.CellBackgrounds = nil
	}
	for _, row := range spans {
		for _, s := range row {
			if s.Cols > 1 || s.Rows > 1 {
				t.Spans = spans
				return t
			}
		}
	}
	return t
}

// atoi is an attribute's number (0 when it is none).
func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

// tableRows are a table's rows, whether each is a header row, and the
// ids of each row and of the row groups it starts (they go on its first
// cell).
func tableRows(n *xhtml.Node) (rows []*xhtml.Node, heads []bool, rowIDs map[*xhtml.Node][]string) {
	rowIDs = map[*xhtml.Node][]string{}
	var walk func(n *xhtml.Node, head bool, ids []string) []string
	walk = func(n *xhtml.Node, head bool, ids []string) []string {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if c.Type != xhtml.ElementNode {
				continue
			}
			if id := attr(c, "id"); id != "" && c.DataAtom != atom.Td && c.DataAtom != atom.Th {
				ids = append(ids, id)
			}
			switch c.DataAtom {
			case atom.Thead:
				ids = walk(c, true, ids)
			case atom.Tbody, atom.Tfoot:
				ids = walk(c, false, ids)
			case atom.Tr:
				rows = append(rows, c)
				heads = append(heads, head)
				rowIDs[c], ids = ids, nil
			}
		}
		return ids
	}
	walk(n, false, nil)
	return rows, heads, rowIDs
}

// inlineRun is nodes as inlines, with HTML's white space rules applied.
func (im *Importer) inlineRun(ns []*xhtml.Node) []model.Inline {
	var out []model.Inline
	for _, n := range ns {
		out = append(out, im.inline(n)...)
	}
	return CollapseSpace(out)
}

// CollapseSpace applies HTML's (and FB2's) white space rules to a
// paragraph's inlines read from markup: runs of white space become one
// space, none at the paragraph's ends or after a line break, and spaces
// at a container's edges move out of it.
func CollapseSpace(ins []model.Inline) []model.Inline {
	space := true
	return trimRight(normSpace(ins, &space))
}

// inline is a node's inlines.
func (im *Importer) inline(n *xhtml.Node) []model.Inline {
	if im.skip(n) {
		return nil
	}
	if n.Type == xhtml.TextNode {
		return []model.Inline{model.T(n.Data)}
	}
	if n.Type != xhtml.ElementNode {
		return nil
	}
	out := im.element(n)
	if id := attr(n, "id"); id != "" && n.DataAtom != atom.A {
		// an id the element's inline did not take (code, a picture, abbr, …)
		id = im.giveID(id)
		for _, in := range out {
			if in.Attr.ID == id {
				return out
			}
		}
		return []model.Inline{{Kind: model.Span, Attr: model.Attr{ID: id}, Children: out}}
	}
	return out
}

// element is an inline element's inlines.
//
//nolint:gocyclo,funlen // one case an element
func (im *Importer) element(n *xhtml.Node) []model.Inline {
	kids := func() []model.Inline {
		var out []model.Inline
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			out = append(out, im.inline(c)...)
		}
		return out
	}
	wrap := func(k model.InlineKind) []model.Inline {
		in := model.Inline{Kind: k, Children: kids()}
		if id := attr(n, "id"); id != "" {
			return []model.Inline{{Kind: model.Span, Attr: model.Attr{ID: im.giveID(id)}, Children: []model.Inline{in}}}
		}
		return []model.Inline{in}
	}
	switch n.DataAtom {
	case atom.Em, atom.I, atom.Cite, atom.Dfn, atom.Var:
		return wrap(model.Emph)
	case atom.Strong, atom.B:
		return wrap(model.Strong)
	case atom.S, atom.Strike:
		return wrap(model.Strike)
	case atom.Sub:
		return wrap(model.Sub)
	case atom.Sup:
		return wrap(model.Sup)
	case atom.Mark:
		return wrap(model.Mark)
	case atom.Ins, atom.Del:
		if attr(n, "datetime") == "" && attr(n, "data-author") == "" { // not a tracked change: struck text, or plain
			if n.DataAtom == atom.Del {
				return wrap(model.Strike)
			}
			return kids()
		}
		k := model.Insert
		if n.DataAtom == atom.Del {
			k = model.Delete
		}
		in := model.Inline{Kind: k, Children: kids()}
		if v := attr(n, "data-author"); v != "" {
			in.Attr.Set("author", v)
		}
		if v := attr(n, "datetime"); v != "" {
			in.Attr.Set("date", v)
		}
		return []model.Inline{in}
	case atom.Code, atom.Kbd, atom.Samp, atom.Tt:
		out := []model.Inline{{Kind: model.CodeSpan, Text: textOf(n)}}
		// code is flat: the ids inside it go on spans around it
		for _, id := range innerIDs(n) {
			out = []model.Inline{{Kind: model.Span, Attr: model.Attr{ID: im.giveID(id)}, Children: out}}
		}
		return out
	case atom.Br:
		return []model.Inline{{Kind: model.HardBreak}}
	case atom.Img:
		return []model.Inline{im.image(n, attr(n, "src"))}
	case atom.Svg:
		if img := find(n, atom.Image); img != nil {
			src := attr(img, "xlink:href")
			if src == "" {
				src = attr(img, "href")
			}
			if src != "" {
				return []model.Inline{im.image(img, src)}
			}
		}
		return nil
	case atom.A:
		return im.anchor(n, kids)
	case atom.Span:
		a := im.attrOf(n, true)
		if a.Empty() {
			return kids()
		}
		return []model.Inline{{Kind: model.Span, Attr: a, Children: kids()}}
	case atom.Q:
		return append(append([]model.Inline{model.T("“")}, kids()...), model.T("”"))
	}
	if isBlock(n) { // a block inside inline content (a cell's paragraphs): set apart by spaces
		return append(append([]model.Inline{model.T(" ")}, kids()...), model.T(" "))
	}
	return kids()
}

func (im *Importer) anchor(n *xhtml.Node, kids func() []model.Inline) []model.Inline {
	href := attr(n, "href")
	k, internal := im.key(href)
	if internal && im.notes[k] != "" {
		if !im.noteSeen[k] {
			im.noteSeen[k] = true
			im.noteOrder = append(im.noteOrder, k)
		}
		return []model.Inline{{Kind: model.NoteRef, Text: im.notes[k]}}
	}
	if isBackLink(n) || internal && im.noteRefs[k] {
		im.trimLead = true
		return nil
	}
	if href == "" {
		if id := attr(n, "id"); id != "" {
			return []model.Inline{{Kind: model.Span, Attr: model.Attr{ID: im.giveID(id)}, Children: kids()}}
		}
		return kids()
	}
	l := model.Inline{Kind: model.Link, URL: href, Title: attr(n, "title"), Children: kids()}
	if internal {
		l.URL = "\x00" + k
	}
	if id := attr(n, "id"); id != "" {
		l.Attr.ID = im.giveID(id)
	}
	return []model.Inline{l}
}

// image is a picture: its file taken into assets/ when the page's
// resolver (or a data: URI) has it.
func (im *Importer) image(n *xhtml.Node, src string) model.Inline {
	// an alt's white space is a space where it breaks a line: a line's
	// indentation in the source is none of the text
	alt := attr(n, "alt")
	if strings.ContainsAny(alt, "\n\r") {
		alt = strings.Join(strings.Fields(alt), " ")
	}
	in := model.Inline{Kind: model.Image, Text: alt, Title: attr(n, "title"), URL: src}
	for _, x := range n.Attr {
		if strings.HasPrefix(x.Key, "data-") && validName(x.Key[5:]) {
			in.Attr.KV = append(in.Attr.KV, model.KV{Key: x.Key[5:], Value: x.Val})
		}
	}
	if p, ok := im.asset(src); ok {
		in.URL = p
	} else if strings.HasPrefix(src, "//") { // protocol-relative: a remote picture
		in.URL = "https:" + src
	}
	return in
}

func (im *Importer) asset(src string) (string, bool) {
	if strings.HasPrefix(src, "data:") {
		if p, ok := im.assetOf[src]; ok {
			return p, true
		}
		meta, payload, ok := strings.Cut(src[5:], ",")
		if !ok {
			return "", false
		}
		var data []byte
		if strings.HasSuffix(meta, ";base64") {
			d, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(payload), ""))
			if err != nil {
				return "", false
			}
			data = d
		} else {
			d, err := url.PathUnescape(payload)
			if err != nil {
				return "", false
			}
			data = []byte(d)
		}
		mt, _, _ := strings.Cut(strings.TrimSuffix(meta, ";base64"), ";")
		ext := ".bin"
		if exts, _ := mime.ExtensionsByType(mt); len(exts) > 0 {
			ext = exts[0]
		}
		switch mt {
		case "image/jpeg":
			ext = ".jpg"
		case "image/png":
			ext = ".png"
		case "image/svg+xml":
			ext = ".svg"
		}
		p := im.newAsset("image"+strconv.Itoa(len(im.files)+1)+ext, data)
		im.assetOf[src] = p
		return p, true
	}
	if im.opt.Asset == nil {
		return "", false
	}
	if u, err := url.Parse(src); err != nil || u.Scheme != "" || u.Host != "" {
		return "", false
	}
	file, _, _ := strings.Cut(src, "#")
	file, _, _ = strings.Cut(file, "?")
	if f, err := url.PathUnescape(file); err == nil {
		file = f
	}
	full := path.Join(path.Dir(im.cur), file)
	if im.cur == "" {
		full = path.Clean(file)
	}
	if p, ok := im.assetOf[full]; ok {
		return p, true
	}
	data, ok := im.opt.Asset(full)
	if !ok {
		return "", false
	}
	p := im.newAsset(path.Base(full), data)
	im.assetOf[full] = p
	return p, true
}

func (im *Importer) newAsset(name string, data []byte) string {
	name = strings.Trim(idChars.ReplaceAllString(name, "-"), "-")
	ext := path.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	p := "assets/" + name
	for i := 2; im.files[p] != nil; i++ {
		if bytes.Equal(im.files[p], data) {
			return p
		}
		p = "assets/" + stem + "-" + strconv.Itoa(i) + ext
	}
	im.files[p] = data
	return p
}

var spaceRE = regexp.MustCompile(`[ \t\n\r\f]+`)

// normSpace collapses white space as HTML shows it: runs become one
// space, none after a space or a line break, and spaces at a
// container's edges move out of it.
func normSpace(ins []model.Inline, space *bool) []model.Inline {
	var out []model.Inline
	for _, in := range ins {
		switch in.Kind {
		case model.Text:
			t := spaceRE.ReplaceAllString(strings.ReplaceAll(in.Text, " ", " "), " ")
			if *space {
				t = strings.TrimLeft(t, " ")
			}
			if t == "" {
				continue
			}
			*space = strings.HasSuffix(t, " ")
			if n := len(out); n > 0 && out[n-1].Kind == model.Text {
				out[n-1].Text += t
				continue
			}
			out = append(out, model.T(t))
		case model.HardBreak:
			out = trimRight(out)
			out = append(out, in)
			*space = true
		case model.CodeSpan:
			in.Text = spaceRE.ReplaceAllString(in.Text, " ")
			out = append(out, in)
			*space = false
		case model.Image, model.NoteRef, model.Field, model.Comment, model.RawInline:
			out = append(out, in)
			*space = false
		default:
			in.Children = normSpace(in.Children, space)
			lead, trail := hoist(&in)
			anchor := in.Kind == model.Span && in.Attr.ID != "" || in.Kind == model.Link && in.URL != ""
			if len(in.Children) == 0 && !anchor {
				if lead || trail {
					out = append(out, model.T(" "))
				}
				continue
			}
			if lead {
				out = append(out, model.T(" "))
			}
			out = append(out, in)
			if trail {
				out = append(out, model.T(" "))
			}
		}
	}
	return out
}

// hoist strips a container's leading and trailing spaces.
func hoist(in *model.Inline) (lead, trail bool) {
	if len(in.Children) == 0 {
		return false, false
	}
	first := &in.Children[0]
	switch first.Kind {
	case model.Text:
		if strings.HasPrefix(first.Text, " ") {
			first.Text = strings.TrimLeft(first.Text, " ")
			lead = true
		}
	case model.Emph, model.Strong, model.Strike, model.Sub, model.Sup, model.Span, model.Link,
		model.Insert, model.Delete, model.Mark:
		lead, _ = hoist(first)
	}
	last := &in.Children[len(in.Children)-1]
	switch last.Kind {
	case model.Text:
		if strings.HasSuffix(last.Text, " ") {
			last.Text = strings.TrimRight(last.Text, " ")
			trail = true
		}
	case model.Emph, model.Strong, model.Strike, model.Sub, model.Sup, model.Span, model.Link,
		model.Insert, model.Delete, model.Mark:
		_, trail = hoist(last)
	}
	var kept []model.Inline
	for _, c := range in.Children {
		if c.Kind != model.Text || c.Text != "" {
			kept = append(kept, c)
		}
	}
	in.Children = kept
	return lead, trail
}

// trimRight drops trailing spaces and line breaks.
func trimRight(ins []model.Inline) []model.Inline {
	for len(ins) > 0 {
		last := &ins[len(ins)-1]
		switch last.Kind {
		case model.Text:
			last.Text = strings.TrimRight(last.Text, " ")
			if last.Text != "" {
				return ins
			}
		case model.HardBreak, model.SoftBreak:
		default:
			return ins
		}
		ins = ins[:len(ins)-1]
	}
	return ins
}

// innerIDs are the ids of an element's descendants.
func innerIDs(n *xhtml.Node) []string {
	var ids []string
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == xhtml.ElementNode {
			if id := attr(c, "id"); id != "" {
				ids = append(ids, id)
			}
			ids = append(ids, innerIDs(c)...)
		}
	}
	return ids
}

// utf8Page is a page in UTF-8: one in another encoding (its <meta
// charset>, a byte order mark, else Windows-1252 for bytes that are not
// UTF-8) decoded, as a browser reads it.
func utf8Page(data []byte) []byte {
	enc, name, certain := charset.DetermineEncoding(data, "")
	if name == "utf-8" || !certain && utf8.Valid(data) {
		return data
	}
	out, err := enc.NewDecoder().Bytes(data)
	if err != nil {
		return data
	}
	return out
}

// firstOf is an item's first block, nil when it has none.
func firstOf(it *model.Block) *model.Block {
	if len(it.Children) == 0 {
		return nil
	}
	return it.Children[0]
}
