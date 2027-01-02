package slots

import (
	"io"
	"math"
	"strings"

	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/render"
	"github.com/LaPingvino/inquire/style"
	"github.com/LaPingvino/inquire/typeset"
)

// measure lays the sample out (render) for its slots' boxes, and
// measures each slot's capacity in its style; it fills in Before and
// After from the blocks around each slot.
func measure(s *Sample) {
	b := s.Bundle
	context(s)
	res, err := render.PDF(b, io.Discard, render.Options{Final: true})
	if err != nil {
		s.Notes = append(s.Notes, "not laid out: "+err.Error()+" (no boxes or capacity)")
		return
	}
	s.Layout = res.Boxes
	pw, _ := render.PageSize(b)
	text := textWidth(res, pw)
	for i := range s.Slots {
		sl := &s.Slots[i]
		ids := sl.Blocks
		switch {
		case sl.Container == Cell:
			ids = []string{sl.ID}
		case sl.box != "":
			ids = []string{sl.box}
		}
		for _, id := range ids {
			sl.Boxes = append(sl.Boxes, res.BoxesOf(id)...)
		}
		if len(sl.Boxes) == 0 && (sl.Container == Header || sl.Container == Footer) {
			s.Notes = append(s.Notes, sl.ID+": not drawn on any page (no section's header or footer is its part's): no box")
		}
		capacity(s, sl, res, text)
	}
}

// textWidth is the width of the main flow's text: the widest box of a
// top-level paragraph, or the page less two inches.
func textWidth(res *render.Result, pw float64) float64 {
	wd := 0.0
	for _, bx := range res.Boxes {
		if !strings.Contains(bx.ID, "/") && !strings.Contains(bx.ID, "-") {
			wd = max(wd, bx.W)
		}
	}
	if wd == 0 {
		wd = pw - 144
	}
	return wd
}

// capacity measures a slot.
func capacity(s *Sample, sl *Slot, res *render.Result, text float64) {
	sheet := s.Bundle.Styles
	if sheet == nil {
		sheet = style.Default()
	}
	st := sl.Style
	if st == "" {
		st = "Body"
	}
	c := &sl.Capacity
	c.Words = len(strings.Fields(sl.Text))
	switch sl.Container {
	case PictureBox:
		if c.W == 0 && len(sl.Boxes) > 0 {
			c.W, c.H = sl.Boxes[0].W, sl.Boxes[0].H
		}
		c.Words = 0
		return
	case Frame:
		f := frameBox(s, sl, res)
		if f.W > 0 {
			c.W, c.H = f.W, f.H
			others := 0.0 // what the frame's other blocks take
			if lf, ok := s.Bundle.Layout.Anchored(f.ID); ok {
				c.W, c.H = f.W-lf.Padding.Horizontal(), f.H-lf.Padding.Vertical()
			}
			mine := map[string]bool{}
			for _, id := range sl.Blocks {
				mine[id] = true
			}
			for _, bx := range res.Boxes {
				if strings.HasPrefix(bx.ID, f.ID+"-") && !mine[bx.ID] && bx.Page == f.Page {
					others += bx.H
				}
			}
			c.Lines, c.PerLine, c.Words = fit(sheet, st, c.W, max(c.H-others, 0))
			c.W, c.H = round1(c.W), round1(max(c.H-others, 0))
			return
		}
	case Cell:
		if len(sl.Boxes) > 0 {
			c.W = sl.Boxes[0].W - 8 // the cell's padding
		}
	case Header, Footer:
		c.W = text
		c.Lines, c.PerLine, _ = fit(sheet, st, c.W, 0)
		c.Lines = 1
		c.Words = c.PerLine
		c.W = round1(c.W)
		return
	}
	// elastic: the flow, a cell's height
	c.Elastic = true
	if c.W == 0 {
		c.W = text
		if len(sl.Boxes) > 0 {
			c.W = sl.Boxes[0].W
		}
	}
	_, per, _ := fit(sheet, st, c.W, 0)
	c.PerLine = per
	if per > 0 {
		c.Lines = int(math.Ceil(float64(c.Words) / float64(per)))
	}
	c.W = round1(c.W)
}

func round1(f float64) float64 { return math.Round(f*10) / 10 }

// frameBox is the box of the frame a slot is in: its size in the
// layout, its page where it is drawn.
func frameBox(s *Sample, sl *Slot, res *render.Result) render.Box {
	if sl.Frame == "" || s.Bundle.Layout == nil {
		return render.Box{}
	}
	lf, ok := s.Bundle.Layout.Anchored(sl.Frame)
	if !ok {
		return render.Box{}
	}
	bx := render.Box{ID: sl.Frame, W: lf.W.Pt(), H: lf.H.Pt(), Page: 1}
	if drawn := res.BoxesOf(sl.Frame); len(drawn) > 0 {
		bx = drawn[0]
	}
	return bx
}

// sampleWords are English words of usual length the measure lays out.
const sampleWords = "every river starts small high in the hills where rain gathers in tiny streams that run downhill and join together "

// fit lays text out in a style in a box w wide: the lines it took, the
// words a line holds, and (h > 0) the words that fit in h.
func fit(sheet *style.Sheet, st string, wd, h float64) (lines, perLine, words int) {
	return fitLook(render.Look(sheet, st), wd, h)
}

// fitLook is fit for a look.
func fitLook(look *typeset.Look, wd, h float64) (lines, perLine, words int) {
	if wd <= 0 {
		return 0, 0, 0
	}
	const n = 200
	text := strings.TrimSpace(strings.Repeat(sampleWords, n/len(strings.Fields(sampleWords))+1))
	ws := strings.Fields(text)[:n]
	l := *look
	look = &l
	look.SpaceBefore, look.SpaceAfter = new(float64), new(float64)
	var heights []float64
	doc := &typeset.Doc{Blocks: []*typeset.Block{{Kind: typeset.Para, Spans: []typeset.Span{{Text: strings.Join(ws, " ")}}, Look: look,
		Boxes: []string{"m"}}}}
	doc.Layout = &typeset.Layout{W: wd, H: 100000, Frames: func(int, string) []typeset.Frame { return []typeset.Frame{{W: wd, H: 100000}} },
		Placed: func(_ string, _ int, _, _, _, lh float64) { heights = append(heights, lh) }}
	fonts, _ := typeset.HostFonts() // the host's faces; none: no capacity measured
	fonts.Family = render.Family
	fonts.Face = render.Face
	if _, err := doc.WritePDF(io.Discard, fonts); err != nil || len(heights) == 0 {
		return 0, 0, 0
	}
	lines = len(heights)
	perLine = n / lines
	if h > 0 {
		fitLines := int(h / heights[0])
		return fitLines, perLine, fitLines * perLine
	}
	return lines, perLine, 0
}

// context sets each whole-block slot's Before and After: the text of
// the nearest block before and after it that is no slot's.
func context(s *Sample) {
	inSlot := map[string]bool{}
	for _, sl := range s.Slots {
		for _, id := range sl.Blocks {
			inSlot[id] = true
		}
		if sl.Container == Cell { // a table with filler cells is no text's neighbour
			t, _, _ := strings.Cut(sl.ID, "/")
			inSlot[t] = true
		}
	}
	order := readingOrder(s)
	at := map[string]int{}
	for i, p := range order {
		at[p.id] = i
	}
	// text is the text of the block at k, if it is the sample's own
	text := func(k int) string {
		if t := order[k].text; !inSlot[order[k].id] && strings.TrimSpace(t) != "" && FillerOf(t) == "" {
			return preview(t)
		}
		return ""
	}
	for i := range s.Slots {
		sl := &s.Slots[i]
		if sl.Partial || len(sl.Blocks) == 0 {
			continue
		}
		if j, ok := at[sl.Blocks[0]]; ok {
			for k := j - 1; k >= 0 && sl.Before == ""; k-- {
				sl.Before = text(k)
			}
		}
		if j, ok := at[sl.Blocks[len(sl.Blocks)-1]]; ok {
			for k := j + 1; k < len(order) && sl.After == ""; k++ {
				sl.After = text(k)
			}
		}
	}
}

// para is a block's id and text.
type para struct{ id, text string }

// readingOrder are a sample's blocks with their text, in reading order
// (the running heads left out: they are no text's neighbours).
func readingOrder(s *Sample) []para {
	var order []para
	model.Walk(s.Bundle.Doc.Blocks, func(b, _ *model.Block) bool {
		if name := b.Attr.Get("frame"); name != "" && s.Bundle.Layout != nil {
			if lf, ok := s.Bundle.Layout.Anchored(name); ok && lf.Region != "" {
				return false
			}
		}
		switch b.Kind {
		case model.Para, model.Heading:
			order = append(order, para{b.ID(), model.PlainText(b.Inlines)})
		case model.List, model.Quote, model.Table:
			order = append(order, para{b.ID(), model.BlockText(b)})
			return false
		case model.Raw:
			order = append(order, para{b.ID(), ""})
		}
		return true
	})
	return order
}
