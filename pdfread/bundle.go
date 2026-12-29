package pdfread

import (
	"cmp"
	"fmt"
	"io"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/layout"
	"github.com/LaPingvino/inquire/model"
)

// ReadBundle reads a PDF as a document. A tagged PDF (InQuire's own, and
// what accessible PDFs are) is read by its structure: headings, para-
// graphs, lists, tables, quotes, code, figures with their descriptions,
// notes, links, ids. An untagged one's structure is guessed from how it
// looks (guess.go): headings by their size or weight, paragraphs by
// spacing and indents, lists by their marks, columns rebuilt. Either
// way the pages' furniture (a tagged PDF's artifacts, an untagged one's
// running heads and page numbers) is kept as header and footer frames,
// or said to be lost (furniture). Pictures come with their files (PNG
// or JPEG) under assets/.
func ReadBundle(r io.ReaderAt, size int64, opts Options) (*bundle.Bundle, error) {
	lay, err := ReadLayout(r, size, opts)
	if err != nil {
		return nil, err
	}
	return lay.Bundle(), nil
}

// Bundle is the document a layout reads as (ReadBundle).
func (lay *Layout) Bundle() *bundle.Bundle {
	files := map[string][]byte{}
	var blocks []*model.Block
	var furn []Line // the pages' furniture: no part of the text
	if lay.Root != nil {
		blocks = (&tagged{lay: lay, files: files}).document()
		for _, p := range lay.Pages {
			for _, l := range p.Lines {
				if l.Artifact {
					furn = append(furn, l)
				}
			}
		}
	} else {
		blocks = guessed(lay, files)
		pages := make([][]Line, 0, len(lay.Pages))
		for _, p := range lay.Pages {
			pages = append(pages, p.Lines)
		}
		_, furn = proseSplit(pages)
	}
	frames := &layout.Layout{}
	fb, lost := furniture(furn, len(lay.Pages), frames)
	blocks = append(blocks, fb...)
	apart(blocks)
	b := bundle.New("document")
	b.Meta.Title, b.Meta.Author = clean(lay.Info.Title), clean(lay.Info.Author)
	b.Meta.Lang = lay.Info.Lang
	b.Files = files
	b.SetBlocks(blocks)
	b.Notes = append(b.Notes, lost...)
	b.Notes = append(b.Notes, lay.Warnings...)
	if n := suspectWords(lay); n > 0 {
		b.Notes = append(b.Notes, fmt.Sprintf(
			"OCR: %d suspect word(s) marked (probably spots seen as characters; kept in the text, Span.Suspect)", n))
	}
	if len(frames.AnchoredFrames) > 0 {
		b.LayoutTOML = frames.Encode()
		if l, err := layout.Parse(b.LayoutTOML); err == nil {
			b.Layout = l
		}
	}
	return b
}

// apart gives a list that follows one of the same kind another mark,
// so that the two stay two lists (Djot runs lists with the same mark
// together), in blocks and the blocks in them.
func apart(bs []*model.Block) {
	others := map[string]string{"-": "*", "*": "+", "+": "-", ".": ")", ")": "."}
	for i, b := range bs {
		if i > 0 && b.Kind == model.List && bs[i-1].Kind == model.List &&
			bs[i-1].Ordered == b.Ordered && bs[i-1].Marker == b.Marker {
			b.Marker = others[b.Marker]
		}
		apart(b.Children)
	}
}

// clean is s on one line, its spaces tidied.
func clean(s string) string { return strings.Join(strings.Fields(s), " ") }

// addPicture puts a picture's file in the document, and is its name ("":
// none to put).
func addPicture(files map[string][]byte, p Picture) string {
	if p.Data == nil {
		return ""
	}
	name := "assets/picture" + strconv.Itoa(len(files)+1) + p.Ext
	files[name] = p.Data
	return name
}

// tagged reads a tagged PDF's structure as blocks.
type tagged struct {
	lay   *Layout
	files map[string][]byte
	lines map[*Elem][]Line    // each block element's own lines, page by page
	pics  map[*Elem][]Picture // each element's pictures
	owner map[[2]int]*Elem    // (page, MCID) → its element
	notes []*model.Block      // the notes, at the end
	marks map[*Elem]string    // a note's label
	words map[string]int      // the document's words (lineJoin)
	// where each block's text (or picture) starts: its first page's
	// part of it; frame: the blocks of a frame (a Div: a text box)
	place map[*model.Block]Area
	frame map[*model.Block]*Elem
	// looks tells headings by their size and weight, in a tree that tags
	// none (a word processor's paragraphs set large or bold by hand)
	looks *looks
}

func (t *tagged) document() []*model.Block {
	t.lines, t.pics, t.owner, t.marks = map[*Elem][]Line{}, map[*Elem][]Picture{}, map[[2]int]*Elem{}, map[*Elem]string{}
	t.place, t.frame = map[*model.Block]Area{}, map[*model.Block]*Elem{}
	idx := indexTags(t.lay.Root)
	t.owner = idx.owner
	var texts []string
	for _, p := range t.lay.Pages {
		for _, l := range p.Lines {
			if l.Elem != nil && !l.Artifact {
				t.lines[l.Elem] = append(t.lines[l.Elem], l)
				texts = append(texts, l.Text())
			}
		}
		for _, pic := range p.Pictures {
			if pic.Elem != nil {
				t.pics[pic.Elem] = append(t.pics[pic.Elem], pic)
			}
		}
	}
	t.words = words(texts...)
	if !tagsHeadings(t.lay.Root, 0) {
		var all []Line
		for _, p := range t.lay.Pages {
			for _, l := range p.Lines {
				if l.Elem != nil && !l.Artifact {
					all = append(all, l)
				}
			}
		}
		t.looks = looksOf(all)
	}
	out := joinHeadings(t.inPlace(t.blocks(t.lay.Root, 0)))
	return append(out, t.notes...)
}

// heading is a heading element's level (0: none).
func heading(typ string) int {
	if typ == "H" || typ == "Title" {
		return 1
	}
	if len(typ) == 2 && typ[0] == 'H' && typ[1] >= '1' && typ[1] <= '6' {
		return int(typ[1] - '0')
	}
	return 0
}

// blocks are e's blocks: its own text (as a paragraph, a heading, …) and
// its children's.
//
//nolint:gocyclo // a case an element type
func (t *tagged) blocks(e *Elem, depth int) []*model.Block {
	if depth > maxStructDepth {
		return nil
	}
	var out []*model.Block
	add := func(b *model.Block) {
		if b != nil {
			if e.ID != "" && b.Attr.ID == "" && len(out) == 0 {
				b.Attr.ID = e.ID
			}
			out = append(out, b)
		}
	}
	switch typ := e.Type; {
	case heading(typ) > 0:
		add(t.textBlock(e, &model.Block{Kind: model.Heading, Level: heading(typ)}))
		out = append(out, t.children(e, depth)...)
	case typ == "P" && quoteRole(e.Role): // a word processor's quote style its PDF tags as a P (LibreOffice's)
		if p := t.textBlock(e, &model.Block{Kind: model.Para}); p != nil {
			add(&model.Block{Kind: model.Quote, Children: []*model.Block{p}, Attr: model.Attr{KV: []model.KV{{Key: roleQuote, Value: "1"}}}})
		}
		out = append(out, t.children(e, depth)...)
	case typ == "P" && t.looks != nil && inFlow(e) && t.looks.level(t.lines[e]) > 0: // a heading by its looks
		add(t.textBlock(e, &model.Block{Kind: model.Heading, Level: t.looks.level(t.lines[e])}))
		out = append(out, t.children(e, depth)...)
	case typ == "P" || typ == "Caption" || typ == "TOCI" || typ == "Lbl":
		add(t.textBlock(e, &model.Block{Kind: model.Para}))
		out = append(out, t.children(e, depth)...)
	case typ == "L":
		add(t.list(e, depth))
	case typ == "Table":
		add(t.table(e))
	case typ == "Figure" || typ == "Formula":
		out = append(out, t.figure(e)...)
	case typ == "Note":
		t.note(e, depth)
	case typ == "Code":
		add(t.code(e))
	case typ == "BlockQuote":
		q := &model.Block{Kind: model.Quote}
		if p := t.textBlock(e, &model.Block{Kind: model.Para}); p != nil {
			q.Children = append(q.Children, p)
		}
		q.Children = append(q.Children, t.children(e, depth)...)
		if len(q.Children) > 0 {
			add(q)
		}
	default: // a container (Document, Part, Sect, Div, Art, …), or one not known
		add(t.textBlock(e, &model.Block{Kind: model.Para}))
		out = append(out, t.children(e, depth)...)
		if (typ == "Div" || typ == "Aside") && t.frame != nil {
			for _, b := range out { // (a frame in a frame: the outer one's, set last)
				t.frame[b] = e
			}
		}
	}
	return out
}

// inPlace are blocks with a frame's put where it stands on its page. A
// word processor tags a frame (a text box: a section's banner over its
// columns) after the paragraph it is anchored in, or after the page's
// text: one that stands above all the blocks of its page before it that
// share its width (none above it) goes before the first of them.
func (t *tagged) inPlace(bs []*model.Block) []*model.Block {
	for i := 0; i < len(bs); i++ {
		f, ok := t.place[bs[i]]
		if t.frame[bs[i]] == nil || !ok {
			continue
		}
		n := 1 // the frame's blocks, one after another
		for i+n < len(bs) && t.frame[bs[i+n]] == t.frame[bs[i]] {
			n++
		}
		to := -1
		for k := i - 1; k >= 0; k-- {
			p, ok := t.place[bs[k]]
			if !ok || p.Page != f.Page {
				break
			}
			if p.Box.Left >= f.Box.Right || p.Box.Right <= f.Box.Left { // beside it: another column
				continue
			}
			if p.Box.Top < f.Box.Bottom { // a block above it, or beside it
				to = -1
				break
			}
			to = k
		}
		if to >= 0 {
			moved := append([]*model.Block{}, bs[i:i+n]...)
			copy(bs[to+n:], bs[to:i])
			copy(bs[to:], moved)
		}
		i += n - 1
	}
	return bs
}

// flow are the containers a heading told by its looks may be in: not a
// list, a table, a note, a quotation.
var flow = map[string]bool{"Document": true, "DocumentFragment": true, "Part": true, "Sect": true, "Div": true,
	"Art": true, "Aside": true, "NonStruct": true, "Private": true, "StructTreeRoot": true, "": true}

// inFlow: e is in the text's flow, in containers only (flow), up to a
// frame (a Div, an Aside: its own flow, wherever it is anchored).
func inFlow(e *Elem) bool {
	for p := e.Parent; p != nil; p = p.Parent {
		if p.Type == "Div" || p.Type == "Aside" {
			return true
		}
		if !flow[p.Type] {
			return false
		}
	}
	return true
}

// joinHeadings makes a heading the next one goes on (the same level,
// after a comma, or the next starting in lower case: a heading a word
// processor set as two paragraphs) one.
func joinHeadings(bs []*model.Block) []*model.Block {
	var out []*model.Block
	for _, b := range bs {
		if n := len(out); n > 0 && b.Kind == model.Heading && out[n-1].Kind == model.Heading && b.Level == out[n-1].Level {
			prev, next := strings.TrimSpace(plain(out[n-1].Inlines)), strings.TrimSpace(plain(b.Inlines))
			first, _ := utf8.DecodeRuneInString(next)
			if strings.HasSuffix(prev, ",") || unicode.IsLower(first) {
				out[n-1].Inlines = tidyInlines(append(append(out[n-1].Inlines, model.T(" ")), b.Inlines...))
				continue
			}
		}
		out = append(out, b)
	}
	return out
}

// placeOf is where lines start: their first page's part of them.
func placeOf(ls []Line) (Area, bool) {
	if len(ls) == 0 {
		return Area{}, false
	}
	a := Area{Page: ls[0].Page, Box: ls[0].Box()}
	for _, l := range ls[1:] {
		if l.Page != a.Page {
			continue
		}
		b := l.Box()
		a.Box = Box{Left: min(a.Box.Left, b.Left), Top: min(a.Box.Top, b.Top), Right: max(a.Box.Right, b.Right),
			Bottom: max(a.Box.Bottom, b.Bottom)}
	}
	return a, true
}

// children are the blocks of e's child elements that are blocks.
func (t *tagged) children(e *Elem, depth int) []*model.Block {
	var out []*model.Block
	for _, k := range e.Kids {
		if k.Elem != nil && !isInline(k.Elem) {
			out = append(out, t.blocks(k.Elem, depth+1)...)
		} else if k.Elem != nil { // an inline element's blocks (a note in a link)
			out = append(out, t.inlineChildren(k.Elem, depth+1)...)
		}
	}
	return joinRoleQuotes(out)
}

// roleQuote marks a quote read from a paragraph in a quote style (while
// reading: its paragraphs one after another are one quote).
const roleQuote = "pdfread-role-quote"

// quoteRoles are the paragraph styles word processors set quotations
// in (Word's, LibreOffice's, some localised), as a tagged PDF's role.
var quoteRoles = map[string]bool{"quote": true, "quotations": true, "quotation": true, "blocktext": true,
	"intensequote": true, "zitat": true, "citaat": true, "citação": true, "citacao": true, "cita": true, "citation": true}

func quoteRole(role string) bool {
	return quoteRoles[strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(role, " ", ""), "_", ""))]
}

// joinRoleQuotes makes quote-style paragraphs next to each other one
// quote, the mark taken off.
func joinRoleQuotes(bs []*model.Block) []*model.Block {
	var out []*model.Block
	for _, b := range bs {
		if n := len(out); n > 0 && b.Attr.Has(roleQuote) && out[n-1].Attr.Has(roleQuote) {
			out[n-1].Children = append(out[n-1].Children, b.Children...)
			continue
		}
		out = append(out, b)
	}
	for _, b := range out {
		b.Attr.Delete(roleQuote)
	}
	return out
}

// inlineChildren are the blocks inside an inline element.
func (t *tagged) inlineChildren(e *Elem, depth int) []*model.Block {
	if depth > maxStructDepth {
		return nil
	}
	var out []*model.Block
	for _, k := range e.Kids {
		switch {
		case k.Elem == nil:
		case isInline(k.Elem):
			out = append(out, t.inlineChildren(k.Elem, depth+1)...)
		default:
			out = append(out, t.blocks(k.Elem, depth+1)...)
		}
	}
	return out
}

// textBlock is b with e's own text as its inlines; nil when e has none.
func (t *tagged) textBlock(e *Elem, b *model.Block) *model.Block {
	b.Inlines = t.inlines(t.lines[e])
	if len(b.Inlines) == 0 {
		return nil
	}
	if a, ok := placeOf(t.lines[e]); ok && t.place != nil {
		t.place[b] = a
	}
	if e.Lang != "" {
		b.Attr.Set("lang", e.Lang)
	}
	return b
}

// list is an L element as a list: its items' marks say whether it is
// numbered and from what.
func (t *tagged) list(e *Elem, depth int) *model.Block {
	l := &model.Block{Kind: model.List, Marker: "-"}
	first := true
	for _, k := range e.Kids {
		if k.Elem == nil {
			continue
		}
		if k.Elem.Type != "LI" { // a list in a list, or a stray element
			bs := t.blocks(k.Elem, depth+1)
			if len(bs) > 0 && len(l.Children) > 0 {
				last := l.Children[len(l.Children)-1]
				last.Children = append(last.Children, bs...)
			} else if len(bs) > 0 {
				l.Children = append(l.Children, &model.Block{Kind: model.Item, Children: bs})
			}
			continue
		}
		item := &model.Block{Kind: model.Item}
		for _, c := range k.Elem.Kids {
			if c.Elem == nil {
				continue
			}
			switch c.Elem.Type {
			case "Lbl":
				if first {
					mark := strings.TrimSpace(plain(t.inlines(t.lines[c.Elem])))
					if n, sep, ok := number(mark); ok {
						l.Ordered, l.Start, l.Marker = true, n, sep
					}
				}
			case "LBody":
				if p := t.textBlock(c.Elem, &model.Block{Kind: model.Para}); p != nil {
					item.Children = append(item.Children, p)
				}
				item.Children = append(item.Children, t.children(c.Elem, depth+1)...)
			default:
				item.Children = append(item.Children, t.blocks(c.Elem, depth+1)...)
			}
		}
		if p := t.textBlock(k.Elem, &model.Block{Kind: model.Para}); p != nil {
			item.Children = append([]*model.Block{p}, item.Children...)
		}
		first = false
		l.Children = append(l.Children, item)
	}
	if len(l.Children) == 0 {
		return nil
	}
	if l.Ordered && l.Start == 1 {
		l.Start = 0
	}
	return l
}

// number reads a list mark: "3." is 3 and ".", "b)" 2 and ")", "iv." 4.
func number(mark string) (n int, sep string, ok bool) {
	if mark == "" {
		return 0, "", false
	}
	sep = mark[len(mark)-1:]
	if sep != "." && sep != ")" {
		return 0, "", false
	}
	body := strings.TrimPrefix(mark[:len(mark)-1], "(")
	if v, err := strconv.Atoi(body); err == nil {
		return v, sep, true
	}
	if len(body) == 1 && unicode.IsLetter(rune(body[0])) {
		return int(unicode.ToLower(rune(body[0]))-'a') + 1, sep, true
	}
	return 0, "", false
}

// table is a Table element's rows (in THead, TBody, TFoot or the table
// itself) of TH and TD cells, a cell's text all its content's.
func (t *tagged) table(e *Elem) *model.Block {
	var rows []*Elem
	var find func(e *Elem, depth int)
	find = func(e *Elem, depth int) {
		for _, k := range e.Kids {
			if k.Elem == nil || depth > 4 {
				continue
			}
			switch k.Elem.Type {
			case "TR":
				rows = append(rows, k.Elem)
			case "THead", "TBody", "TFoot":
				find(k.Elem, depth+1)
			}
		}
	}
	find(e, 0)
	tb := &model.Block{Kind: model.Table}
	header := false
	width := 0
	for i, r := range rows {
		var row [][]model.Inline
		allTH := true
		for _, k := range r.Kids {
			if k.Elem == nil || k.Elem.Type != "TH" && k.Elem.Type != "TD" {
				continue
			}
			allTH = allTH && k.Elem.Type == "TH"
			row = append(row, t.allInlines(k.Elem, 0))
		}
		if len(row) == 0 {
			continue
		}
		if i == 0 && allTH {
			header = true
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
	if !header { // the model's first row is the header: an empty one
		tb.Rows = append([][][]model.Inline{make([][]model.Inline, width)}, tb.Rows...)
	}
	tb.Header = true
	tb.Align = make([]string, width)
	return tb
}

// allInlines is all the text of e and the elements in it, blocks joined
// by spaces (a table cell's).
func (t *tagged) allInlines(e *Elem, depth int) []model.Inline {
	out := t.inlines(t.lines[e])
	if depth > maxStructDepth {
		return out
	}
	for _, k := range e.Kids {
		if k.Elem == nil {
			continue
		}
		if isInline(k.Elem) { // its text is e's: the pictures in it are not
			for _, c := range t.inlineChildren(k.Elem, depth+1) {
				if c.Kind == model.Para {
					out = append(out, c.Inlines...)
				}
			}
			continue
		}
		if k.Elem.Type == "Note" {
			t.note(k.Elem, depth+1)
			continue
		}
		if k.Elem.Type == "Figure" { // a picture in the cell
			for _, b := range t.figure(k.Elem) {
				out = append(out, b.Inlines...)
			}
			continue
		}
		if more := t.allInlines(k.Elem, depth+1); len(more) > 0 {
			if len(out) > 0 {
				out = append(out, model.T(" "))
			}
			out = append(out, more...)
		}
	}
	return out
}

// figure is a Figure's pictures, each a paragraph of its own with the
// figure's description and caption (a Caption element's text, or its
// title); a figure without a picture that can be read (drawn, not an
// image) keeps its description as an image named by nothing.
func (t *tagged) figure(e *Elem) []*model.Block {
	var pics []Picture
	var caption string
	var walk func(x *Elem, depth int)
	walk = func(x *Elem, depth int) {
		if depth > maxStructDepth {
			return
		}
		pics = append(pics, t.pics[x]...)
		for _, k := range x.Kids {
			if k.Elem == nil {
				continue
			}
			if k.Elem.Type == "Caption" {
				caption = strings.TrimSpace(caption + " " + plain(t.allInlines(k.Elem, depth+1)))
				continue
			}
			walk(k.Elem, depth+1)
		}
	}
	walk(e, 0)
	if caption == "" {
		caption = e.Title
	}
	var out []*model.Block
	if len(pics) == 0 { // a picture that could not be drawn: named by its address
		if uri := cmp.Or(e.Source, linkIn(e, 0)); uri != "" {
			img := model.Inline{Kind: model.Image, Text: e.Alt, URL: uri, Title: caption}
			out = append(out, &model.Block{Kind: model.Para, Inlines: []model.Inline{img}})
		}
	}
	for _, p := range pics {
		name := addPicture(t.files, p)
		if name == "" {
			continue
		}
		img := model.Inline{Kind: model.Image, Text: e.Alt, URL: name, Title: caption}
		b := &model.Block{Kind: model.Para, Inlines: []model.Inline{img}}
		if t.place != nil {
			t.place[b] = Area{Page: p.Page, Box: p.Box}
		}
		out = append(out, b)
	}
	return out
}

// linkIn is the address of the first link in e with one.
func linkIn(e *Elem, depth int) string {
	if e.URI != "" {
		return e.URI
	}
	for _, k := range e.Kids {
		if k.Elem != nil && depth < maxStructDepth {
			if u := linkIn(k.Elem, depth+1); u != "" {
				return u
			}
		}
	}
	return ""
}

var noteLabel = regexp.MustCompile(`^\.?(\d+|[*†‡§])\.?$`)

// note is a Note element as a footnote at the end, labelled by its Lbl.
func (t *tagged) note(e *Elem, depth int) {
	label := ""
	var body []*model.Block
	for _, k := range e.Kids {
		if k.Elem == nil {
			continue
		}
		if k.Elem.Type == "Lbl" && label == "" {
			label = strings.TrimSpace(plain(t.inlines(t.lines[k.Elem])))
			continue
		}
		body = append(body, t.blocks(k.Elem, depth+1)...)
	}
	if p := t.textBlock(e, &model.Block{Kind: model.Para}); p != nil {
		body = append([]*model.Block{p}, body...)
	}
	if m := noteLabel.FindStringSubmatch(label); m != nil {
		label = m[1]
	} else {
		label = strconv.Itoa(len(t.notes) + 1)
	}
	t.marks[e] = label
	t.notes = append(t.notes, &model.Block{Kind: model.Footnote, Label: label, Children: body})
}

// code is a Code element as a code block: its lines, each indented as
// far as it stands in from the block's left edge.
func (t *tagged) code(e *Elem) *model.Block {
	ls := t.lines[e]
	if len(ls) == 0 {
		return nil
	}
	left := math.Inf(1)
	cw := 0.0
	for _, l := range ls {
		left = math.Min(left, l.X())
		for _, r := range l.Runs {
			if n := utf8.RuneCountInString(r.Text); n > 0 && cw == 0 {
				cw = (r.End - r.X) / float64(n)
			}
		}
	}
	var lines []string
	for _, l := range ls {
		var b strings.Builder
		if cw > 0 {
			b.WriteString(strings.Repeat(" ", int(math.Round((l.X()-left)/cw))))
		}
		for i, r := range l.Runs {
			if i > 0 {
				gap := 1
				if cw > 0 {
					gap = max(1, int(math.Round((r.X-l.Runs[i-1].End)/cw)))
				}
				b.WriteString(strings.Repeat(" ", gap))
			}
			b.WriteString(r.Text)
		}
		lines = append(lines, b.String())
	}
	return &model.Block{Kind: model.Code, Text: strings.Join(lines, "\n") + "\n"}
}

// inlines are lines' text as inlines: bold as strong, italic as
// emphasis, raised as superscript and lowered as subscript, a link's
// text as a link to its address, a note's number as its reference;
// lines joined by spaces (a word broken at a line's end, with a soft
// hyphen or a hyphen lineJoin reads as a word processor's, joined
// without; a hyphenated word broken at its hyphen joined with it).
func (t *tagged) inlines(ls []Line) []model.Inline {
	allBold, allItalic := uniform(ls)
	joins := make([]int, len(ls))
	for li := 0; li+1 < len(ls); li++ {
		joins[li] = lineJoin(ls[li].Text(), ls[li+1].Text(), t.words)
	}
	var b inliner
	space := false // a space is owed before the next text
	for li, l := range ls {
		if li > 0 && !strings.HasSuffix(ls[li-1].Text(), "\u00ad") && joins[li-1] == joinSpace {
			space = true
		}
		for ri, r := range l.Runs {
			space = space || ri > 0
			spans := spansOf(r)
			for si, sp := range spans {
				text := sp.Text
				if strings.TrimSpace(text) == "" {
					space = space || text != ""
					continue
				}
				lead := space || text[0] == ' '
				space = strings.HasSuffix(text, " ")
				text = strings.Join(strings.Fields(text), " ")
				if ri == len(l.Runs)-1 && li < len(ls)-1 { // a word broken at the line's end
					text = strings.TrimSuffix(text, "\u00ad")
					if joins[li] == joinBroken && lastText(spans[si+1:]) {
						if text = strings.TrimSuffix(text, "-"); text == "" {
							continue
						}
					}
				}
				url, note := t.linkOf(l, sp, textSize(l))
				if note != "" {
					b.flush()
					b.out = append(b.out, model.Inline{Kind: model.NoteRef, Text: note})
					continue
				}
				b.add(text, lead, look{sp.Bold && !allBold, sp.Italic && !allItalic, sp.Rise, url})
			}
		}
	}
	b.flush()
	return tidyInlines(b.out)
}

// lastText: no span of spans has text (the span before them is a
// line's last).
func lastText(spans []Span) bool {
	for _, sp := range spans {
		if strings.TrimSpace(sp.Text) != "" {
			return false
		}
	}
	return true
}

// uniform: lines all bold, all italic. A block all bold (a heading) or
// all italic is so by its kind, not by emphasis in it.
func uniform(ls []Line) (allBold, allItalic bool) {
	allBold, allItalic = true, true
	for _, l := range ls {
		for _, r := range l.Runs {
			for _, sp := range spansOf(r) {
				if strings.TrimSpace(sp.Text) != "" {
					allBold, allItalic = allBold && sp.Bold, allItalic && sp.Italic
				}
			}
		}
	}
	return allBold, allItalic
}

// look is how a stretch of text is set: its inline's kinds.
type look struct {
	strong, emph bool
	rise         float64
	url          string
}

// inliner gathers text in its looks as inlines.
type inliner struct {
	out  []model.Inline
	cur  look
	text strings.Builder
}

// add is text set in lk, after a space when lead.
func (b *inliner) add(text string, lead bool, lk look) {
	if lk != b.cur {
		if lead { // the space in the look before
			b.text.WriteString(" ")
			lead = false
		}
		b.flush()
		b.cur = lk
	}
	if lead && (b.text.Len() > 0 || len(b.out) > 0) {
		b.text.WriteString(" ")
	}
	b.text.WriteString(text)
}

// flush ends the text gathered as an inline in its look.
func (b *inliner) flush() {
	s := b.text.String()
	b.text.Reset()
	if s == "" {
		return
	}
	in := model.T(s)
	wrap := func(k model.InlineKind) { in = model.Inline{Kind: k, Children: []model.Inline{in}} }
	if b.cur.rise > 0 {
		wrap(model.Sup)
	} else if b.cur.rise < 0 {
		wrap(model.Sub)
	}
	if b.cur.emph {
		wrap(model.Emph)
	}
	if b.cur.strong {
		wrap(model.Strong)
	}
	if b.cur.url != "" {
		in = model.Inline{Kind: model.Link, URL: b.cur.url, Children: []model.Inline{in}}
	}
	b.out = append(b.out, in)
}

// textSize is the size a line's text is set in: its largest (a note's
// number, a superscript, is smaller).
func textSize(l Line) float64 {
	best := 0.0
	for _, r := range l.Runs {
		for _, sp := range spansOf(r) {
			if strings.TrimSpace(sp.Text) != "" {
				best = math.Max(best, sp.Size)
			}
		}
	}
	return best
}

// spansOf are a run's spans; one of the whole run when it has none.
func spansOf(r Run) []Span {
	if len(r.Spans) > 0 {
		return r.Spans
	}
	return []Span{{X: r.X, End: r.End, Text: r.Text, Bold: r.Bold, Italic: r.Italic, Size: r.Size}}
}

// linkOf is the address a span links to (a Link element's with a URI
// over it), or the label of the note it is the reference of (a Link to a
// note: its number).
func (t *tagged) linkOf(l Line, sp Span, size float64) (url, note string) {
	if !sp.Marked {
		return "", ""
	}
	for e := t.owner[[2]int{l.Page, sp.MCID}]; e != nil && isInline(e); e = e.Parent {
		if e.Type != "Link" {
			continue
		}
		if e.URI != "" && covers(e.Areas, l, sp) {
			return e.URI, ""
		}
		// (a note's number set small, raised: a link inside the document
		// in the text's size is a cross-reference)
		if s := strings.TrimSpace(sp.Text); noteLabel.MatchString(s) && sp.Size < 0.9*size {
			return "", strings.Trim(s, ".")
		}
	}
	return "", ""
}

// covers: a link's areas (none: not known) cover the span on line l,
// some of it at least. A link's text is what its annotations cover: one
// the structure gives text elsewhere links that text not.
func covers(areas []Area, l Line, sp Span) bool {
	if len(areas) == 0 || strings.ContainsFunc(l.Text(), isRTL) { // (a right-to-left line is mirrored)
		return true
	}
	size := sp.Size
	if size <= 0 {
		size = 12
	}
	top, bottom := l.Y-sp.Rise-0.8*size/72, l.Y-sp.Rise+0.2*size/72
	const slack = 0.02 // inches: a rectangle drawn a little short of its text
	for _, a := range areas {
		if (a.Page == 0 || a.Page == l.Page) && sp.X < a.Box.Right+slack && sp.End > a.Box.Left-slack &&
			top < a.Box.Bottom+slack && bottom > a.Box.Top-slack {
			return true
		}
	}
	return false
}

// tidyInlines moves spaces at the edges of emphasis, strong and links out
// of them (Djot's marks hold to their text), and leaves out empty ones.
func tidyInlines(ins []model.Inline) []model.Inline {
	var out []model.Inline
	for _, in := range ins {
		if in.Kind == model.Text {
			if in.Text == "" {
				continue
			}
			if n := len(out); n > 0 && out[n-1].Kind == model.Text {
				out[n-1].Text += in.Text
				continue
			}
			out = append(out, in)
			continue
		}
		if in.Kind == model.NoteRef {
			out = append(out, in)
			continue
		}
		txt := plain([]model.Inline{in})
		lead := len(txt) - len(strings.TrimLeft(txt, " "))
		trail := len(txt) - len(strings.TrimRight(txt, " "))
		if strings.TrimSpace(txt) == "" {
			if txt != "" {
				out = tidyInlines(append(out, model.T(" ")))
			}
			continue
		}
		trimInline(&in)
		if lead > 0 {
			out = tidyInlines(append(out, model.T(" ")))
		}
		out = append(out, in)
		if trail > 0 {
			out = append(out, model.T(" "))
		}
	}
	return out
}

// trimInline trims the spaces at the edges of an inline's text.
func trimInline(in *model.Inline) {
	if in.Kind == model.Text {
		in.Text = strings.TrimSpace(in.Text)
		return
	}
	if len(in.Children) > 0 {
		trimInline(&in.Children[0])
		trimInline(&in.Children[len(in.Children)-1])
	}
}

// plain is inlines' text.
func plain(ins []model.Inline) string {
	var b strings.Builder
	var walk func([]model.Inline)
	walk = func(ins []model.Inline) {
		for _, in := range ins {
			b.WriteString(in.Text)
			walk(in.Children)
		}
	}
	walk(ins)
	return b.String()
}

// byPlace sorts pictures top to bottom.
func byPlace(ps []Picture) {
	sort.SliceStable(ps, func(i, j int) bool {
		if ps[i].Page != ps[j].Page {
			return ps[i].Page < ps[j].Page
		}
		return ps[i].Box.Top < ps[j].Box.Top
	})
}
