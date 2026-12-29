package pdfread

import (
	"context"
	"fmt"
	"io"
	"math"
	"sort"

	"github.com/LaPingvino/inquire/pdfparse"
)

// Layout is a PDF read with its geometry: per page, its lines in reading
// order (each with its runs and their spans: position, font, size,
// weight, slant, ink), its pictures, and in a tagged PDF the structure
// element each line's text belongs to. It is what a reader by place
// needs (a slot's box on a sample's page filled with the text inside the
// same box of a PDF), and what the "pdf" format's reader builds a
// document from.
type Layout struct {
	Pages []PageLayout
	// Root is the tagged PDF's structure tree; nil when it has none
	// (or Options.Untagged).
	Root *Elem
	Info Info
	// Warnings are the reading's caveats (Options.Warn), each once:
	// an OCR engine's per-page warnings on a scan.
	Warnings []string
}

// Info is what a PDF says about itself: its Info dictionary's title,
// author, subject, creator and producer, and its catalogue's language.
type Info struct {
	Title, Author, Subject, Creator, Producer, Lang string
}

// PageLayout is a page: its number (from 1), its paper in inches, its
// lines in reading order and its pictures. In a tagged PDF the lines go
// by their elements' order in the structure, those of artifacts (page
// numbers, running headers) last; in an untagged one top to bottom, a
// page in columns column by column (readingOrder).
type PageLayout struct {
	Number        int
	Width, Height float64
	Lines         []Line
	Pictures      []Picture
}

// Box is a rectangle on a page, in inches from its top left.
type Box struct {
	Left, Top, Right, Bottom float64
}

// Overlap is the area two boxes share, in square inches.
func (b Box) Overlap(o Box) float64 {
	w := math.Min(b.Right, o.Right) - math.Max(b.Left, o.Left)
	h := math.Min(b.Bottom, o.Bottom) - math.Max(b.Top, o.Top)
	if w <= 0 || h <= 0 {
		return 0
	}
	return w * h
}

// Box is the line's box: from its first run's start to its last run's
// end, from its tallest run's ascent above the baseline to its descent
// below (a font's usual, 0.8 and 0.2 of its size: the PDF's own font
// metrics are not read).
func (l Line) Box() Box {
	size := 0.0
	for _, r := range l.Runs {
		size = math.Max(size, r.Size)
	}
	if size <= 0 {
		size = 12
	}
	return Box{Left: l.X(), Top: l.Y - 0.8*size/72, Right: l.End(), Bottom: l.Y + 0.2*size/72}
}

// Picture is a picture drawn on a page: its box, its file (PNG or JPEG
// bytes, Ext ".png" or ".jpg"; nil when it could not be decoded), and in
// a tagged PDF its element (a Figure) or whether it is an artifact.
type Picture struct {
	Page     int
	Box      Box
	Data     []byte
	Ext      string
	Elem     *Elem
	Artifact bool
}

// ReadLayout reads a PDF's layout. A tagged PDF's lines are grouped by
// their structure elements (Options.Untagged reads it as untagged); an
// untagged one's pages are read as Read reads them (with OCR for scans,
// if opts has one), their columns rebuilt.
func ReadLayout(r io.ReaderAt, size int64, opts Options) (lay *Layout, err error) {
	defer func() {
		if p := recover(); p != nil { // the PDF library panics on some files
			err = fmt.Errorf("reading the PDF: %v", p)
		}
	}()
	doc, err := pdfparse.NewReader(r, size)
	if err != nil {
		return nil, err
	}
	lay = &Layout{Info: infoOf(doc)}
	collectWarnings(&opts, &lay.Warnings)
	all := doc.Pages()
	if !opts.Untagged {
		lay.Root = readStruct(doc, all)
	}
	ctx := opts.Context
	if ctx == nil {
		ctx = context.Background()
	}
	var tags *tagIndex
	if lay.Root != nil {
		tags = indexTags(lay.Root)
		tags.lang = lay.Info.Lang
	}
	last := len(all)
	if opts.MaxPages > 0 && opts.MaxPages < last {
		last = opts.MaxPages
	}
	width := 8.5
	for i := 1; i <= last; i++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		p := all[i-1]
		pl := PageLayout{Number: i, Width: 8.5, Height: 11}
		if _, _, w, h, ok := MediaBox(p); ok {
			pl.Width, pl.Height, width = w, h, w
		}
		perr := layoutPage(ctx, &pl, p, tags, width, opts)
		if opts.Progress != nil {
			opts.Progress(i, last)
		}
		if perr != nil {
			if opts.Skipped != nil {
				opts.Skipped(i, perr)
			}
			continue
		}
		lay.Pages = append(lay.Pages, pl)
	}
	if len(lay.Pages) == 0 {
		return nil, fmt.Errorf("no pages")
	}
	if lay.Root != nil && !owned(lay) {
		// a structure tree that leaves text out (or has none: a scan):
		// read as though untagged, the structure guessed
		opts.Untagged = true
		return ReadLayout(r, size, opts)
	}
	return lay, nil
}

// layoutPage reads page p's lines and pictures into pl: by the structure
// tree's elements (tags), else in the reading order its looks give.
func layoutPage(ctx context.Context, pl *PageLayout, p pdfparse.Page, tags *tagIndex, width float64, opts Options) (err error) {
	defer func() {
		if r := recover(); r != nil { // broken data on one page
			err = fmt.Errorf("%v", r)
		}
	}()
	i := pl.Number
	c := p.Content()
	if tags != nil {
		pl.Lines = tags.lines(i, pageGlyphs(p, c), pl.Width)
	} else {
		ls, err := readPage(ctx, i, p, &c, width, opts)
		if err != nil {
			return err
		}
		pl.Lines = readingOrder(ls)
	}
	pl.Pictures = pictures(i, p, c, pl.Height, tags)
	for k := range pl.Lines {
		pl.Lines[k].PageH = pl.Height
	}
	return nil
}

// owned: the structure tree holds the text of a tagged layout, all but
// a little (a hundredth) of what is not an artifact, and there is some.
func owned(lay *Layout) bool {
	in, out := 0, 0
	for _, p := range lay.Pages {
		for _, l := range p.Lines {
			n := len([]rune(l.Text()))
			switch {
			case l.Artifact:
			case l.Elem != nil:
				in += n
			default:
				out += n
			}
		}
	}
	return in > 0 && out*100 <= in+out
}

// infoOf is what a PDF says about itself.
func infoOf(doc *pdfparse.Reader) Info {
	info := doc.Trailer().Key("Info")
	return Info{Title: info.Key("Title").Text(), Author: info.Key("Author").Text(),
		Subject: info.Key("Subject").Text(), Creator: info.Key("Creator").Text(),
		Producer: info.Key("Producer").Text(), Lang: doc.Trailer().Key("Root").Key("Lang").Text()}
}

// tagIndex finds a tagged PDF's marked content's elements.
type tagIndex struct {
	owner map[[2]int]*Elem // (page, MCID) → the element whose content it is
	order map[*Elem]int    // an element's place in the tree, depth first
	lang  string           // the document's language (its /Lang)
}

// inline are the element types whose content is part of the text of
// the block they are in.
var inline = map[string]bool{"Span": true, "Link": true, "Quote": true, "Reference": true, "BibEntry": true,
	"Em": true, "Strong": true, "Sub": true, "Sup": true, "Annot": true, "Ruby": true, "RB": true, "RT": true,
	"RP": true, "Warichu": true, "WT": true, "WP": true, "Code:inline": true}

// isInline: e's text is part of the block it is in.
func isInline(e *Elem) bool { return e != nil && inline[e.Type] }

// blockOf is the element whose text e's content is part of: e, or the
// block it is inline in.
func blockOf(e *Elem) *Elem {
	for e != nil && isInline(e) && e.Parent != nil {
		e = e.Parent
	}
	return e
}

func indexTags(root *Elem) *tagIndex {
	t := &tagIndex{owner: map[[2]int]*Elem{}, order: map[*Elem]int{}}
	var walk func(e *Elem)
	walk = func(e *Elem) {
		t.order[e] = len(t.order)
		for _, k := range e.Kids {
			if k.Elem != nil {
				walk(k.Elem)
			} else {
				t.owner[[2]int{k.Page, k.MCID}] = e
			}
		}
	}
	walk(root)
	return t
}

// elemOf is the element a span or glyph drawn in marked content is the
// content of (nil: none, or no element claims it).
func (t *tagIndex) elemOf(page, mcid int, marked bool) *Elem {
	if t == nil || !marked {
		return nil
	}
	return t.owner[[2]int{page, mcid}]
}

// lines are a tagged page's lines (the page width inches wide): those of each block's content
// together, in the structure's order; an artifact's, and text no
// element claims, after them, top to bottom.
func (t *tagIndex) lines(page int, gs []glyph, width float64) []Line {
	type key struct {
		e        *Elem
		artifact bool
	}
	groups := map[key][]glyph{}
	var keys []key
	for _, g := range gs {
		k := key{artifact: g.artifact}
		if !g.artifact {
			k.e = blockOf(t.elemOf(page, g.mcid, g.marked))
		}
		if _, ok := groups[k]; !ok {
			keys = append(keys, k)
		}
		groups[k] = append(groups[k], g)
	}
	rank := func(k key) int {
		if k.e == nil {
			return math.MaxInt
		}
		return t.order[k.e]
	}
	sort.SliceStable(keys, func(a, b int) bool { return rank(keys[a]) < rank(keys[b]) })
	var out []Line
	var rest []Line
	for _, k := range keys {
		onBaseline(groups[k])
		ls := linesWith(page, groups[k], true)
		for i := range ls {
			ls[i].Elem, ls[i].Artifact = k.e, k.artifact
			readLine(&ls[i], width, rtlLang(langOf(k.e, t.lang)))
		}
		if k.e == nil {
			rest = append(rest, ls...)
		} else {
			out = append(out, ls...)
		}
	}
	sort.SliceStable(rest, func(a, b int) bool { return rest[a].Y < rest[b].Y })
	return append(out, rest...)
}

// pictures are the pictures drawn on a page whose content is c, h
// inches high.
func pictures(page int, p pdfparse.Page, c pdfparse.Content, h float64, tags *tagIndex) []Picture {
	x0, y0 := 0.0, 0.0
	if bx, by, _, _, ok := MediaBox(p); ok {
		x0, y0 = bx, by
	}
	var out []Picture
	for _, im := range c.Images {
		pic := Picture{Page: page, Box: Box{Left: im.X/72 - x0, Top: h - (im.Y+im.H)/72 + y0,
			Right: (im.X+im.W)/72 - x0, Bottom: h - im.Y/72 + y0}, Artifact: im.Artifact}
		if !im.Artifact {
			pic.Elem = tags.elemOf(page, im.MCID, im.Marked)
		}
		if (im.W < 2 || im.H < 2) && (pic.Elem == nil || pic.Elem.Type != "Figure") {
			continue // a dot, a rule drawn as an image (not a figure, however small)
		}
		pic.Data, pic.Ext = pictureFile(im.V)
		out = append(out, pic)
	}
	return out
}
