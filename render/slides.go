package render

import (
	"io"
	"strconv"

	"github.com/LaPingvino/inquire/typeset"
	"github.com/LaPingvino/inquire/typeset/notosans"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/layout"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/slides"
)

func init() { Slides = slidesPDF }

// slidesPDF lays a presentation out a slide a page: each slide's title in
// its master's title frame, its body in the body frame (in the frame's
// style; blocks with frame=body2 in that frame, a second column), the master's background and fixed text around them. Speaker
// notes are not printed; pauses and builds show the slide whole. A slide
// whose body does not fit goes on to a page of its own, told as
// overflow.
func slidesPDF(b *bundle.Bundle, w io.Writer, o Options) (*Result, error) {
	lay := slides.Layout(b)
	view := *b // the bundle with the slides' layout
	view.Layout = lay
	ss := slides.Split(b)
	pw, ph := slides.Size(b)

	// write lays the slides out once: pages, when known, is the count
	// a master's fixed text shows ({{pages}}); stream flushes each
	// slide's page as it is finished and records no marks.
	write := func(pages int, out io.Writer, stream bool) (*Result, error) {
		r := &renderer{b: &view, o: o}
		r.collectNotes(b.Doc.Blocks)
		var blocks []*typeset.Block
		for _, s := range ss {
			master := slides.MasterOf(lay, s.Master)
			titleFrame, hasTitle := lay.Frame(master, "title")
			bodyFrame, _ := lay.Frame(master, "body")
			titleStyle := orStyle(titleFrame.Style, "SlideTitle")
			bodyStyle := orStyle(bodyFrame.Style, "SlideBody")
			title := &typeset.Block{Kind: typeset.Para, Look: Look(view.Styles, titleStyle)}
			title.Look.Break = typeset.BreakPage
			if s.Title != nil {
				title.Spans = r.spans(s.Title)
				title.Tag = "H1" // a tagged PDF's reader knows the title
				if s.Heading != nil && s.Heading.Kind == model.Heading {
					title.Tag = "H" + strconv.Itoa(min(max(s.Heading.Level, 1), 6))
				}
			}
			blocks = append(blocks, title)
			blocks = append(blocks, r.slideBodies(lay, master, s, bodyStyle, hasTitle)...)
		}

		res := &Result{}
		slide, cont := -1, false
		masterOfPage := map[int]string{}
		doc := &typeset.Doc{Title: b.Meta.Title, Lang: b.Meta.Lang, Blocks: blocks, Created: o.Created,
			Layout: &typeset.Layout{W: pw, H: ph, Pages: pages}}
		doc.Layout.Frames = func(n int) []typeset.Frame {
			if !cont || slide < 0 {
				slide++
				res.Slides = append(res.Slides, n)
			}
			cont = false
			master := ""
			if slide < len(ss) {
				master = slides.MasterOf(lay, ss[slide].Master)
			}
			masterOfPage[n] = master
			return slideFrames(lay, master, pw, ph)
		}
		doc.Layout.Overflow = func(n int) {
			cont = true
			res.Overflow = append(res.Overflow, n)
		}
		doc.Layout.Cut = func(n int) { res.Cut = append(res.Cut, n) }
		doc.Layout.Under = func(n int) []typeset.Placed { return r.under(masterOfPage[n], pw, ph) }
		doc.Layout.Over = func(n, pages int) []typeset.Placed { return r.over(masterOfPage[n], n, pages) }
		r.fonts = notosans.Fonts()
		flushed := o.Flushed
		if out == io.Discard {
			flushed = nil
		}
		d, err := doc.WritePDFOpts(out, r.fonts, typeset.PDFOptions{Stream: stream, Flushed: flushed})
		if err != nil {
			return nil, err
		}
		res.Drawing = d
		res.Diagrams = r.diagrams()
		return res, nil
	}

	if fixedShowsPages(lay) {
		// a master's fixed text shows the count, drawn as each page is
		// finished: count the pages in a measure pass first, streamed
		// to nowhere
		counted, err := write(0, io.Discard, true)
		if err != nil {
			return nil, err
		}
		return write(len(counted.Drawing.Pages), w, o.stream)
	}
	return write(0, w, o.stream)
}

// slideBodies are a slide's body blocks frame by frame: the first body
// frame's after the title's, a second column's (frame=body2) in its own
// frame, an empty frame before a filled one passed over.
func (r *renderer) slideBodies(lay *layout.Layout, master string, s slides.Slide, bodyStyle string, hasTitle bool) []*typeset.Block {
	var blocks []*typeset.Block
	byName := map[string][]*model.Block{}
	for _, p := range slides.ByFrame(lay, master, s) {
		byName[p.Name] = p.Slide.Body
	}
	names := slides.BodyFrames(lay, master)
	if len(names) == 0 {
		names = []string{"body"}
	}
	last := 0
	for i, name := range names {
		if len(byName[name]) > 0 {
			last = i
		}
	}
	for i, name := range names[:last+1] {
		st := bodyStyle
		if f, ok := lay.Frame(master, name); ok && i > 0 {
			st = orStyle(f.Style, bodyStyle)
		}
		r.listStyle = st
		body := r.blocks(byName[name], st)
		r.listStyle = ""
		if len(body) == 0 && last > 0 { // an empty frame before a filled one
			body = []*typeset.Block{{Kind: typeset.Para, Look: Look(r.b.Styles, st)}}
		}
		if len(body) > 0 && (hasTitle || i > 0) {
			if body[0].Look == nil {
				body[0].Look = &typeset.Look{}
			}
			body[0].Look.Break = typeset.BreakFrame
		}
		blocks = append(blocks, body...)
	}
	return blocks
}

func orStyle(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

// slideFrames are a master's title and body frames (body, body2, …), in
// that order (the whole slide inside a margin when it has neither).
func slideFrames(lay *layout.Layout, master string, w, h float64) []typeset.Frame {
	var fs []typeset.Frame
	for _, name := range append([]string{"title"}, slides.BodyFrames(lay, master)...) {
		if f, ok := lay.Frame(master, name); ok {
			fs = append(fs, frameOf(f))
		}
	}
	if len(fs) == 0 {
		fs = []typeset.Frame{{X: 0.06 * w, Y: 0.08 * h, W: 0.88 * w, H: 0.84 * h}}
	}
	return fs
}

// slideHeading is a heading inside a slide's body: a bold paragraph.
func slideHeading(b *model.Block) *model.Block {
	return &model.Block{Kind: model.Para, Attr: b.Attr, Inlines: []model.Inline{{Kind: model.Strong, Children: b.Inlines}}}
}
