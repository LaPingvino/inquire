package canvas

import (
	"strings"

	"github.com/LaPingvino/inquire/pdfw"
)

// Tagged PDF. A Doc made tagged (Tag) writes, beside its pages, the
// structure a screen reader (and a braille display) reads: the writer
// opens an element (OpenStruct: "H1", "P", "L", "LI", "Table", "TD",
// "Figure", …) before it draws what is in it and closes it after
// (CloseStruct), in reading order; the text and pictures drawn while it
// is open are its content. What is drawn with no element open (page
// numbers, rules, a table's lines, a code block's grey) is an artifact,
// left out of the reading. A link drawn in an open Link element is that
// element's, described by its text.
//
// What is laid out now and drawn later (a footnote at the page's foot)
// keeps its element: Struct is the element open, SetStruct opens it
// again for the drawing.
//
// An element's content on a page is one marked-content sequence (one
// MCID) however many draws it takes — a paragraph's words, drawn a
// word at a time, are one, their underline rects artifacts inside it —
// closed when content of another element is drawn, at a page's end,
// where a place is kept to draw under (Here), and at the document's
// end; not when the element is opened or closed, so an element with
// nothing drawn in it, or a stretch of artifacts, does not split the
// one around it. A raw marked-content span (RawWriteStr: an
// ActualText) nests inside it likewise.

type tagState struct {
	root  *pdfw.StructElem
	cur   *pdfw.StructElem // the element drawn into; root or nil: an artifact
	stack []*pdfw.StructElem
	link  strings.Builder // the text drawn in the Link element open
	// artifacts: what is drawn is an artifact, elements opened none
	// (Artifacts)
	artifacts bool
	// open is the element whose marked content is open on openPage,
	// opened at raw depth openRaw; rawDepth is the raw spans open
	// (RawWriteStr), rawDebt the raw EMCs still to come for spans
	// closed early to close the marked content inside them
	open      *pdfw.StructElem
	openPage  *pdfw.Page
	openRaw   int
	openScope int // Turn and Clip scopes open when it was opened
	rawDepth  int
	rawDebt   int
}

// Tag makes the PDF tagged, its text in language lang (a BCP 47 tag; ""
// unknown).
func (d *Doc) Tag(lang string) {
	if d.tags != nil {
		return
	}
	d.pdf.Lang = lang
	root := d.pdf.Tag()
	d.tags = &tagState{root: root, cur: root}
}

// Tagged reports whether the PDF is tagged.
func (d *Doc) Tagged() bool { return d.tags != nil }

// OpenStruct opens an element of type typ in the one open, and is it;
// nil if the PDF is not tagged.
func (d *Doc) OpenStruct(typ string) *pdfw.StructElem {
	if d == nil {
		return nil
	}
	t := d.tags
	if t == nil {
		return nil
	}
	if t.artifacts {
		t.stack = append(t.stack, t.cur)
		t.cur = nil
		return nil
	}
	parent := t.cur
	if parent == nil {
		parent = t.root
	}
	e := parent.Add(typ)
	t.stack = append(t.stack, t.cur)
	t.cur = e
	if typ == "Link" {
		t.link.Reset()
	}
	return e
}

// CloseStruct closes the element opened last.
func (d *Doc) CloseStruct() {
	if d == nil {
		return
	}
	t := d.tags
	if t == nil || len(t.stack) == 0 {
		return
	}
	t.cur = t.stack[len(t.stack)-1]
	t.stack = t.stack[:len(t.stack)-1]
}

// Struct is the element open (nil if the PDF is not tagged).
func (d *Doc) Struct() *pdfw.StructElem {
	if d == nil || d.tags == nil {
		return nil
	}
	return d.tags.cur
}

// Artifacts makes all that is drawn from now on an artifact, the
// elements opened none (on: a page's furniture, a master's fixed text),
// or content again (off); it gives what it was.
func (d *Doc) Artifacts(on bool) bool {
	if d == nil || d.tags == nil {
		return false
	}
	was := d.tags.artifacts
	d.tags.artifacts = on
	if on {
		d.tags.cur = nil
	}
	return was
}

// SetStruct makes e the element drawn into (nil: what is drawn is an
// artifact), and gives the one it was; while all is drawn as artifacts
// (Artifacts) it does nothing.
func (d *Doc) SetStruct(e *pdfw.StructElem) *pdfw.StructElem {
	if d == nil || d.tags == nil {
		return nil
	}
	if d.tags.artifacts { // all is an artifact (Artifacts)
		return nil
	}
	was := d.tags.cur
	d.tags.cur = e
	return was
}

// closeMarked closes the marked content open, if any, on its page:
// raw spans opened inside it are closed first, their EMCs, when they
// come, swallowed (rawDebt).
func (d *Doc) closeMarked() {
	t := d.tags
	if t == nil || t.open == nil {
		return
	}
	p := t.openPage
	for t.rawDepth > t.openRaw {
		p.Raw("EMC")
		t.rawDepth--
		t.rawDebt++
	}
	p.EndMarked()
	t.open, t.openPage = nil, nil
}

// ensureMarked opens e's marked content on p, unless it is open there
// already: another element's, or another page's, is closed first.
func (d *Doc) ensureMarked(e *pdfw.StructElem, p *pdfw.Page) {
	t := d.tags
	if t.open == e && t.openPage == p {
		return
	}
	d.closeMarked()
	p.BeginContent(e)
	t.open, t.openPage, t.openRaw = e, p, t.rawDepth
	t.openScope = len(d.turns) + len(d.clips)
}

// closeScoped closes the marked content open if it was opened in the
// Turn or Clip scope now ending (EndTurn, EndClip): one opened before
// it has the scope's q … Q inside it, and stays open.
func (d *Doc) closeScoped() {
	if t := d.tags; t != nil && t.open != nil && t.openScope >= len(d.turns)+len(d.clips) {
		d.closeMarked()
	}
}

// ensureContentMarked opens the open element's marked content on the
// current page, if what is drawn next is its content: before a saved
// graphics state around the drawing, so the q … Q is inside it.
func (d *Doc) ensureContentMarked() {
	if t, p := d.tags, d.cur(); t != nil && p != nil && !t.artifacts && t.cur != nil && t.cur != t.root {
		d.ensureMarked(t.cur, p)
	}
}

// content marks what draw draws as the open element's content (text and
// pictures: asContent), else as an artifact. Content joins the
// element's marked content already open on the page; an artifact
// nests inside it.
func (d *Doc) content(asContent bool, draw func()) {
	t, p := d.tags, d.cur()
	if t == nil || p == nil {
		draw()
		return
	}
	if asContent && !t.artifacts && t.cur != nil && t.cur != t.root {
		d.ensureMarked(t.cur, p)
		draw()
		return
	}
	if t.open != nil && t.openPage != p {
		d.closeMarked()
	}
	p.BeginArtifact("", "")
	draw()
	p.EndMarked()
}

// rawMarked writes a raw marked-content operator (RawWriteStr) to p,
// keeping the element's marked content around it: a span opened while
// an element is drawn into goes inside that element's marked content
// (opened first if need be), so what follows the span is the
// element's still; a span the marked content was opened inside is
// closed after it.
func (d *Doc) rawMarked(p *pdfw.Page, s string) {
	t := d.tags
	if t == nil {
		p.Raw(s)
		return
	}
	switch trimmed := strings.TrimSpace(s); {
	case trimmed == "EMC":
		if t.rawDebt > 0 { // closed early already (closeMarked)
			t.rawDebt--
			p.FlushText()
			return
		}
		if t.open != nil && t.rawDepth > 0 && t.openRaw >= t.rawDepth {
			d.closeMarked() // opened inside this span: it ends with it
		}
		if t.rawDepth > 0 {
			t.rawDepth--
		}
		p.Raw(s)
	case strings.HasSuffix(trimmed, " BDC") || strings.HasSuffix(trimmed, " BMC"):
		if !t.artifacts && t.cur != nil && t.cur != t.root {
			d.ensureMarked(t.cur, p)
		} else if t.open != nil && t.openPage != p {
			d.closeMarked()
		}
		t.rawDepth++
		p.Raw(s)
	default:
		p.Raw(s)
	}
}

// linking is the Link element open, if one is.
func (d *Doc) linking() *pdfw.StructElem {
	if t := d.tags; t != nil && t.cur != nil && t.cur.Type == "Link" {
		return t.cur
	}
	return nil
}
