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
// style), the master's background and fixed text around them. Speaker
// notes are not printed; pauses and builds show the slide whole. A slide
// whose body does not fit goes on to a page of its own, told as
// overflow.
func slidesPDF(b *bundle.Bundle, w io.Writer, o Options) (*Result, error) {
	lay := slides.Layout(b)
	view := *b // the bundle with the slides' layout
	view.Layout = lay
	r := &renderer{b: &view, o: o}
	r.collectNotes(b.Doc.Blocks)
	ss := slides.Split(b)
	pw, ph := slides.Size(b)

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
		r.listStyle = bodyStyle
		body := r.blocks(s.Body, bodyStyle)
		r.listStyle = ""
		if len(body) > 0 && hasTitle {
			if body[0].Look == nil {
				body[0].Look = &typeset.Look{}
			}
			body[0].Look.Break = typeset.BreakFrame
		}
		blocks = append(blocks, body...)
	}

	res := &Result{}
	slide, cont := -1, false
	masterOfPage := map[int]string{}
	doc := &typeset.Doc{Title: b.Meta.Title, Lang: b.Meta.Lang, Blocks: blocks, Layout: &typeset.Layout{W: pw, H: ph}}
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
	d, err := doc.WritePDF(w, notosans.Fonts())
	if err != nil {
		return nil, err
	}
	res.Drawing = d
	return res, nil
}

func orStyle(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

// slideFrames are a master's title and body frames, in that order (the
// whole slide inside a margin when it has neither).
func slideFrames(lay *layout.Layout, master string, w, h float64) []typeset.Frame {
	var fs []typeset.Frame
	for _, name := range []string{"title", "body"} {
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
