package fb2

import (
	"encoding/base64"
	"encoding/xml"
	"fmt"
	"io"
	"mime"
	"path"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/text/encoding/htmlindex"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/html"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/style"
)

// node is an element of the book (name "") or a run of its text.
type node struct {
	name string
	attr []xml.Attr
	kids []*node
	text string
}

func (n *node) get(local string) string {
	for _, a := range n.attr {
		if a.Name.Local == local {
			return a.Value
		}
	}
	return ""
}

func (n *node) child(name string) *node {
	for _, k := range n.kids {
		if k.name == name {
			return k
		}
	}
	return nil
}

func (n *node) all(name string) []*node {
	var out []*node
	for _, k := range n.kids {
		if k.name == name {
			out = append(out, k)
		}
	}
	return out
}

func (n *node) textOf() string {
	if n.name == "" {
		return n.text
	}
	var b strings.Builder
	for _, k := range n.kids {
		b.WriteString(k.textOf())
	}
	return b.String()
}

func flat(s string) string { return strings.Join(strings.Fields(s), " ") }

// parse reads the XML into nodes; encodings other than UTF-8
// (windows-1251 is common) are decoded.
func parse(r io.Reader) (*node, error) {
	d := xml.NewDecoder(r)
	d.Strict = false
	d.Entity = xml.HTMLEntity
	d.CharsetReader = func(label string, in io.Reader) (io.Reader, error) {
		enc, err := htmlindex.Get(label)
		if err != nil {
			return nil, fmt.Errorf("fb2: unknown encoding %q", label)
		}
		return enc.NewDecoder().Reader(in), nil
	}
	root := &node{name: "#root"}
	stack := []*node{root}
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("fb2: %w", err)
		}
		cur := stack[len(stack)-1]
		switch t := tok.(type) {
		case xml.StartElement:
			n := &node{name: t.Name.Local, attr: t.Attr}
			cur.kids = append(cur.kids, n)
			stack = append(stack, n)
		case xml.EndElement:
			if len(stack) > 1 {
				stack = stack[:len(stack)-1]
			}
		case xml.CharData:
			cur.kids = append(cur.kids, &node{text: string(t)})
		}
	}
	fb := root.child("FictionBook")
	if fb == nil {
		return nil, fmt.Errorf("fb2: no FictionBook element")
	}
	return fb, nil
}

type reader struct {
	files      map[string][]byte
	bins       map[string]string // a binary's id → its path in the bundle
	notes      map[string]string // a note section's id → its label
	noteBody   map[string]*node
	noteOrder  []string
	noteSeen   map[string]bool
	blockClass map[string]bool
	spanClass  map[string]bool
	meta       bundle.Meta
	speaker    map[string]*node // a speaker-notes section's id → it
	speakerIDs []string         // their ids in order
	placed     map[string]bool  // the speaker notes read where they stood
}

// Read reads an FB2 book.
func Read(r io.ReaderAt, size int64) (*bundle.Bundle, error) {
	fb, err := parse(io.NewSectionReader(r, 0, size))
	if err != nil {
		return nil, err
	}
	rd := &reader{files: map[string][]byte{}, bins: map[string]string{}, notes: map[string]string{},
		noteBody: map[string]*node{}, noteSeen: map[string]bool{}, blockClass: map[string]bool{}, spanClass: map[string]bool{}}
	rd.description(fb.child("description"))
	rd.binaries(fb)
	var css strings.Builder
	for _, st := range fb.all("stylesheet") {
		css.WriteString(st.textOf() + "\n")
	}
	var mains []*node
	rd.speaker, rd.placed = map[string]*node{}, map[string]bool{}
	for _, body := range fb.all("body") {
		if name := body.get("name"); name == "notes" || name == "comments" || name == "footnotes" {
			rd.collectNotes(body)
		} else if name == SpeakerNotes {
			for _, sec := range body.all("section") {
				rd.speaker[sec.get("id")] = sec
				rd.speakerIDs = append(rd.speakerIDs, sec.get("id"))
			}
		} else {
			mains = append(mains, body)
		}
	}
	var blocks []*model.Block
	for _, body := range mains {
		blocks = append(blocks, rd.body(body)...)
	}
	for _, id := range rd.speakerIDs { // speaker notes whose place is not marked: at the end
		if !rd.placed[id] {
			blocks = append(blocks, rd.speakerNotes(rd.speaker[id], 1))
		}
	}
	for i := 0; i < len(rd.noteOrder); i++ { // notes may refer to notes: the order grows
		id := rd.noteOrder[i]
		blocks = append(blocks, &model.Block{Kind: model.Footnote, Label: rd.notes[id],
			Children: rd.content(rd.noteBody[id].kids, 1)})
	}
	b := bundle.New("document")
	b.Meta = rd.meta
	b.Meta.Kind = "document"
	b.Files = rd.files
	b.Content = djot.Write(blocks)
	b.Reparse()
	html.StylesFromCSS(b.Styles, css.String(), rd.blockClass, rd.spanClass)
	if len(b.Styles.Own[style.Paragraph])+len(b.Styles.Own[style.Character]) > 0 {
		if b.StylesTOML, err = b.Styles.Encode(); err != nil {
			return nil, err
		}
	}
	return b, nil
}

func (rd *reader) description(d *node) {
	if d == nil {
		return
	}
	ti := d.child("title-info")
	if ti == nil {
		return
	}
	if t := ti.child("book-title"); t != nil {
		rd.meta.Title = flat(t.textOf())
	}
	var authors []string
	for _, a := range ti.all("author") {
		var parts []string
		for _, k := range []string{"first-name", "middle-name", "last-name"} {
			if c := a.child(k); c != nil && flat(c.textOf()) != "" {
				parts = append(parts, flat(c.textOf()))
			}
		}
		if len(parts) == 0 {
			if c := a.child("nickname"); c != nil && flat(c.textOf()) != "Unknown" {
				parts = append(parts, flat(c.textOf()))
			}
		}
		if len(parts) > 0 {
			authors = append(authors, strings.Join(parts, " "))
		}
	}
	rd.meta.Author = strings.Join(authors, ", ")
	if l := ti.child("lang"); l != nil {
		rd.meta.Lang = flat(l.textOf())
	}
	if dt := ti.child("date"); dt != nil {
		rd.meta.Date = flat(dt.textOf())
		if rd.meta.Date == "" {
			rd.meta.Date = dt.get("value")
		}
	}
}

var idChars = regexp.MustCompile(`[^\w.-]+`)

func (rd *reader) binaries(fb *node) {
	for _, bin := range fb.all("binary") {
		id := bin.get("id")
		data, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(bin.textOf()), ""))
		if id == "" || err != nil {
			continue
		}
		name := strings.Trim(idChars.ReplaceAllString(id, "-"), "-")
		if path.Ext(name) == "" {
			if exts, _ := mime.ExtensionsByType(bin.get("content-type")); len(exts) > 0 {
				name += exts[0]
			}
			if bin.get("content-type") == "image/jpeg" {
				name = strings.TrimSuffix(name, path.Ext(name)) + ".jpg"
			}
		}
		p := "assets/" + name
		for i := 2; rd.files[p] != nil; i++ {
			p = "assets/" + strings.TrimSuffix(name, path.Ext(name)) + "-" + strconv.Itoa(i) + path.Ext(name)
		}
		rd.files[p] = data
		rd.bins[id] = p
	}
}

var notePrefix = regexp.MustCompile(`^(fn-|fn|footnote-|footnote|note-|note|n-|n_|n)`)

func (rd *reader) collectNotes(body *node) {
	taken := map[string]bool{}
	for _, sec := range body.all("section") {
		id := sec.get("id")
		if id == "" {
			continue
		}
		label := strings.Trim(idChars.ReplaceAllString(notePrefix.ReplaceAllString(id, ""), "-"), "-")
		if label == "" {
			label = "n"
		}
		l := label
		for i := 2; taken[l]; i++ {
			l = label + "-" + strconv.Itoa(i)
		}
		taken[l] = true
		rd.notes[id] = l
		var kids []*node // the note's text without its title
		for _, k := range sec.kids {
			if k.name != "title" {
				kids = append(kids, k)
			}
		}
		rd.noteBody[id] = &node{name: "section", kids: kids}
	}
}

// speakerNotes is a speaker-notes section as a notes div.
func (rd *reader) speakerNotes(sec *node, depth int) *model.Block {
	return &model.Block{Kind: model.Div, Attr: model.Attr{Classes: []string{"notes"}}, Children: rd.content(sec.kids, depth)}
}

// body is a body's sections as blocks.
func (rd *reader) body(body *node) []*model.Block {
	var out []*model.Block
	for _, k := range body.kids {
		switch k.name {
		case "title":
			if t := flat(k.textOf()); t != "" && t != rd.meta.Title {
				out = append(out, &model.Block{Kind: model.Para, Attr: model.Attr{Classes: []string{"Title"}},
					Inlines: []model.Inline{model.T(t)}})
			}
		case "epigraph":
			out = append(out, &model.Block{Kind: model.Quote, Children: rd.content(k.kids, 1)})
		case "image":
			out = append(out, rd.imageBlock(k))
		case "section":
			out = append(out, rd.section(k, 1)...)
		}
	}
	return out
}

// section is a section's heading and blocks; depth is its heading's
// level.
func (rd *reader) section(sec *node, depth int) []*model.Block {
	var out []*model.Block
	if t := sec.child("title"); t != nil {
		var ins []model.Inline
		for _, p := range t.all("p") {
			if len(ins) > 0 {
				ins = append(ins, model.T(" "))
			}
			ins = append(ins, rd.inlines(p.kids)...)
		}
		ins = html.CollapseSpace(ins)
		h := &model.Block{Kind: model.Heading, Level: min(depth, 6), Inlines: ins}
		if id := sec.get("id"); id != "" && id != model.Slug(model.PlainText(ins)) {
			h.Attr.ID = id
		}
		out = append(out, h)
	} else {
		depth-- // an untitled section: its text belongs to the one around it
	}
	var kids []*node
	for _, k := range sec.kids {
		if k.name != "title" {
			kids = append(kids, k)
		}
	}
	return append(out, rd.content(kids, depth+1)...)
}

// content is a section's (or cite's, or note's) elements as blocks.
//
//nolint:gocyclo // one case an element
func (rd *reader) content(ns []*node, depth int) []*model.Block {
	var out []*model.Block
	for _, k := range ns {
		switch k.name {
		case "section":
			out = append(out, rd.section(k, depth)...)
		case "p":
			if sec := rd.speaker[strings.TrimSuffix(k.get("id"), "-at")]; sec != nil && strings.HasSuffix(k.get("id"), "-at") {
				rd.placed[sec.get("id")] = true
				out = append(out, rd.speakerNotes(sec, depth))
				continue
			}
			if ins := html.CollapseSpace(rd.inlines(k.kids)); len(ins) > 0 || onlyCode(k) {
				out = append(out, &model.Block{Kind: model.Para, Attr: rd.pAttr(k), Inlines: ins})
			}
		case "subtitle":
			t := flat(k.textOf())
			if strings.Trim(t, "*-–—~ ") == "" && t != "" {
				out = append(out, &model.Block{Kind: model.Break})
				continue
			}
			a := rd.pAttr(k)
			if len(a.Classes) == 0 {
				a.Classes = []string{"Subtitle"}
			}
			out = append(out, &model.Block{Kind: model.Para, Attr: a, Inlines: html.CollapseSpace(rd.inlines(k.kids))})
		case "cite", "epigraph", "annotation":
			out = append(out, &model.Block{Kind: model.Quote, Attr: model.Attr{ID: k.get("id")}, Children: rd.content(k.kids, depth)})
		case "poem":
			out = append(out, &model.Block{Kind: model.Quote, Children: rd.poem(k)})
		case "text-author":
			out = append(out, &model.Block{Kind: model.Para, Attr: model.Attr{Classes: []string{"Attribution"}},
				Inlines: html.CollapseSpace(rd.inlines(k.kids))})
		case "image":
			out = append(out, rd.imageBlock(k))
		case "table":
			if t := rd.table(k); t != nil {
				out = append(out, t)
			}
		}
	}
	return regroup(out)
}

func onlyCode(p *node) bool {
	code := false
	for _, k := range p.kids {
		switch {
		case k.name == "code":
			code = true
		case k.name == "" && strings.TrimSpace(k.text) == "":
		default:
			return false
		}
	}
	return code
}

func (rd *reader) pAttr(p *node) model.Attr {
	a := model.Attr{ID: p.get("id")}
	for _, c := range strings.Fields(p.get("style")) {
		a.Classes = append(a.Classes, c)
		rd.blockClass[c] = true
	}
	return a
}

// poem is a poem's stanzas as paragraphs of lines.
func (rd *reader) poem(p *node) []*model.Block {
	var out []*model.Block
	for _, k := range p.kids {
		switch k.name {
		case "title":
			out = append(out, &model.Block{Kind: model.Para, Inlines: []model.Inline{{Kind: model.Strong,
				Children: []model.Inline{model.T(flat(k.textOf()))}}}})
		case "stanza":
			var ins []model.Inline
			for _, v := range k.all("v") {
				if len(ins) > 0 {
					ins = append(ins, model.Inline{Kind: model.HardBreak})
				}
				ins = append(ins, html.CollapseSpace(rd.inlines(v.kids))...)
			}
			if len(ins) > 0 {
				out = append(out, &model.Block{Kind: model.Para, Inlines: ins})
			}
		case "text-author":
			out = append(out, &model.Block{Kind: model.Para, Attr: model.Attr{Classes: []string{"Attribution"}},
				Inlines: html.CollapseSpace(rd.inlines(k.kids))})
		}
	}
	return out
}

func (rd *reader) imageBlock(k *node) *model.Block {
	return &model.Block{Kind: model.Para, Attr: model.Attr{ID: k.get("id")}, Inlines: []model.Inline{rd.image(k)}}
}

func (rd *reader) image(k *node) model.Inline {
	href := strings.TrimPrefix(k.get("href"), "#")
	in := model.Inline{Kind: model.Image, Text: k.get("alt"), Title: k.get("title"), URL: href}
	if p, ok := rd.bins[href]; ok {
		in.URL = p
	}
	return in
}

func (rd *reader) table(t *node) *model.Block {
	tb := &model.Block{Kind: model.Table, Attr: model.Attr{ID: t.get("id")}}
	width := 0
	for i, tr := range t.all("tr") {
		var row [][]model.Inline
		allTH := true
		for _, c := range tr.kids {
			if c.name != "td" && c.name != "th" {
				continue
			}
			allTH = allTH && c.name == "th"
			row = append(row, html.CollapseSpace(rd.inlines(c.kids)))
			if len(tb.Align) < len(row) {
				al := c.get("align")
				if al != "left" && al != "right" && al != "center" {
					al = ""
				}
				tb.Align = append(tb.Align, al)
			}
		}
		if len(row) == 0 {
			continue
		}
		if i == 0 && allTH {
			tb.Header = true
		}
		width = max(width, len(row))
		tb.Rows = append(tb.Rows, row)
	}
	if len(tb.Rows) == 0 {
		return nil
	}
	for i := range tb.Rows {
		for len(tb.Rows[i]) < width {
			tb.Rows[i] = append(tb.Rows[i], nil)
		}
	}
	for len(tb.Align) < width {
		tb.Align = append(tb.Align, "")
	}
	return tb
}

//nolint:gocyclo // one case an element
func (rd *reader) inlines(ns []*node) []model.Inline {
	var out []model.Inline
	wrap := func(k model.InlineKind, n *node) {
		out = append(out, model.Inline{Kind: k, Children: rd.inlines(n.kids)})
	}
	for _, n := range ns {
		switch n.name {
		case "":
			out = append(out, model.T(n.text))
		case "emphasis":
			wrap(model.Emph, n)
		case "strong":
			wrap(model.Strong, n)
		case "strikethrough":
			wrap(model.Strike, n)
		case "sub":
			wrap(model.Sub, n)
		case "sup":
			wrap(model.Sup, n)
		case "code":
			out = append(out, model.Inline{Kind: model.CodeSpan, Text: n.textOf()})
		case "image":
			out = append(out, rd.image(n))
		case "style":
			if name := n.get("name"); name != "" && idChars.FindString(name) == "" {
				rd.spanClass[name] = true
				out = append(out, model.Inline{Kind: model.Span, Attr: model.Attr{Classes: []string{name}}, Children: rd.inlines(n.kids)})
			} else {
				out = append(out, rd.inlines(n.kids)...)
			}
		case "a":
			href := n.get("href")
			if id, ok := strings.CutPrefix(href, "#"); ok && rd.notes[id] != "" {
				if !rd.noteSeen[id] {
					rd.noteSeen[id] = true
					rd.noteOrder = append(rd.noteOrder, id)
				}
				out = append(out, model.Inline{Kind: model.NoteRef, Text: rd.notes[id]})
				continue
			}
			out = append(out, model.Inline{Kind: model.Link, URL: href, Children: rd.inlines(n.kids)})
		default:
			out = append(out, rd.inlines(n.kids)...)
		}
	}
	return out
}

var (
	bulletRE  = regexp.MustCompile(`^((?:\x{a0}\x{a0})*)([•◦▪] )`)
	numberRE  = regexp.MustCompile(`^((?:\x{a0}\x{a0})*)(\(?)(\d+|[a-zA-Z]|[ivxlcdm]+|[IVXLCDM]+)([.)]) `)
	codeBlock = func(b *model.Block) bool {
		return b.Kind == model.Para && b.Attr.Empty() && (len(b.Inlines) == 0 ||
			len(b.Inlines) == 1 && b.Inlines[0].Kind == model.CodeSpan)
	}
)

// regroup makes the paragraphs that stand for lists and code blocks
// (as Write writes them) lists and code blocks again.
func regroup(bs []*model.Block) []*model.Block {
	var out []*model.Block
	for i := 0; i < len(bs); i++ {
		b := bs[i]
		if codeBlock(b) && len(b.Inlines) == 1 {
			var lines []string
			j := i
			for ; j < len(bs) && codeBlock(bs[j]); j++ {
				if len(bs[j].Inlines) == 1 {
					lines = append(lines, bs[j].Inlines[0].Text)
				} else {
					lines = append(lines, "")
				}
			}
			out = append(out, &model.Block{Kind: model.Code, Text: strings.Join(lines, "\n")})
			i = j - 1
			continue
		}
		if _, _, _, ok := listMark(b); ok {
			if l, n := list(bs[i:], 0); l != nil {
				out = append(out, l)
				i += n - 1
				continue
			}
		}
		if b.Kind == model.Para && len(b.Inlines) == 0 {
			continue
		}
		out = append(out, b)
	}
	return out
}

// listMark is a paragraph's list mark: its depth, and its label and
// marker ("" for a bullet).
func listMark(b *model.Block) (depth int, label, marker string, ok bool) {
	if b.Kind != model.Para || len(b.Inlines) == 0 || b.Inlines[0].Kind != model.Text {
		return 0, "", "", false
	}
	t := b.Inlines[0].Text
	if m := bulletRE.FindStringSubmatch(t); m != nil {
		return len([]rune(m[1])) / 2, "", "", true
	}
	if m := numberRE.FindStringSubmatch(t); m != nil {
		marker = m[4]
		if m[2] == "(" {
			if marker != ")" {
				return 0, "", "", false
			}
			marker = "()"
		}
		return len([]rune(m[1])) / 2, m[3], marker, true
	}
	return 0, "", "", false
}

// reading is the numbering under which the most of a list's marks
// follow on from its first (label, marker), its start, and how many do.
func reading(bs []*model.Block, depth int, label, marker string) (number string, start, best int) {
	best = -1
	for _, num := range numberings(label) {
		first, _ := numbered(label, num)
		run, next := 0, first
		for _, b := range bs {
			d, lb, mk, ok := listMark(b)
			if !ok || d < depth {
				break
			}
			if d > depth {
				continue
			}
			if k, ok := numbered(lb, num); !ok || k != next || mk != marker {
				break
			}
			run, next = run+1, next+1
		}
		if run > best {
			number, start, best = num, first, run
		}
	}
	return number, start, best
}

// nested reports whether the paragraph after bs[0] is a deeper list
// item (bs[0] then an item with a list under it).
func nested(bs []*model.Block) bool {
	if len(bs) < 2 {
		return false
	}
	d, _, _, ok := listMark(bs[1])
	return ok && d > 0
}

// numberings are the readings of a mark's label, roman numerals first
// ("c" is 100 or 3: the marks after it settle which).
func numberings(label string) []string {
	switch {
	case label == "":
		return nil
	case label[0] >= '0' && label[0] <= '9':
		return []string{model.Decimal}
	}
	var out []string
	if strings.Trim(label, "ivxlcdm") == "" {
		out = append(out, model.LowerRoman)
	}
	if strings.Trim(label, "IVXLCDM") == "" {
		out = append(out, model.UpperRoman)
	}
	if len(label) == 1 {
		out = append(out, map[bool]string{true: model.LowerAlpha, false: model.UpperAlpha}[label[0] >= 'a'])
	}
	return out
}

// numbered is a mark's number in a numbering (ok false: not one).
func numbered(label, number string) (int, bool) {
	if number != model.Decimal && len(label) > 0 && label[0] >= '0' && label[0] <= '9' {
		return 0, false
	}
	return model.ParseNumberLabel(number, label)
}

// list reads marked paragraphs at depth (and deeper ones into its
// items) as a list; n is how many blocks it took.
func list(bs []*model.Block, depth int) (l *model.Block, n int) {
	_, label, marker, _ := listMark(bs[0])
	l = &model.Block{Kind: model.List, Ordered: label != "", Marker: "-"}
	if l.Ordered {
		var best int
		l.Number, l.Start, best = reading(bs, depth, label, marker)
		if depth == 0 && l.Number != model.Decimal && best < 2 && !nested(bs) {
			return nil, 0 // "I. Overview" alone is a paragraph, not a list
		}
		l.Marker = marker
	}
	for n < len(bs) {
		d, lb, mk, ok := listMark(bs[n])
		if !ok || d < depth {
			break
		}
		k := 0
		if lb != "" {
			if k, ok = numbered(lb, l.Number); !ok || mk != l.Marker {
				k = -1
			}
		}
		if d > depth && len(l.Children) > 0 {
			sub, m := list(bs[n:], d)
			last := l.Children[len(l.Children)-1]
			last.Children = append(last.Children, sub)
			n += m
			continue
		}
		if (lb != "") != l.Ordered || l.Ordered && k != l.Start+len(l.Children) {
			break // another kind of list, or numbers that do not follow on
		}
		p := bs[n]
		ins := append([]model.Inline{}, p.Inlines...)
		mark := bulletRE
		if l.Ordered {
			mark = numberRE
		}
		ins[0].Text = mark.ReplaceAllString(ins[0].Text, "")
		if ins[0].Text == "" {
			ins = ins[1:]
		}
		var kids []*model.Block
		if len(ins) > 0 {
			kids = []*model.Block{{Kind: model.Para, Attr: p.Attr, Inlines: ins}}
		}
		l.Children = append(l.Children, &model.Block{Kind: model.Item, Children: kids})
		n++
	}
	return l, n
}
