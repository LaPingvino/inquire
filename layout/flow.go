package layout

import (
	"fmt"
	"strings"
)

// A story that flows through frames on pages (Scribus's linked frames,
// an ODT's chained text boxes, a DOCX's linked text boxes) is the main
// flow of masters' frames: FlowPage is one page's frames of it as a
// reader finds them, SetFlow makes the masters and the sequence.

// FlowPage is a page's frames of the main flow, in their order: Master
// names the master the page should have ("" for none: one is named by
// the frames' places), BasedOn the master it is based on.
type FlowPage struct {
	Page    int
	Master  string
	BasedOn string
	Frames  []Frame
}

// SetFlow makes masters of the pages' flow frames: one per name when
// its pages have the frames in the same places, else one for each page
// that differs ("<base or name> p<n>"); pages without a name get one per
// set of places (Flow, Flow 2, …). pages are the document's pages in
// order (one without frames keeps its master's name and makes none);
// the last master goes on.
func (l *Layout) SetFlow(pages []FlowPage) {
	if l.Masters == nil {
		l.Masters = map[string]*Master{}
	}
	mixed := mixedMasters(pages)
	unnamed := map[string]string{} // places → the name made for them
	var seq []Step
	for _, p := range pages {
		name := p.Master
		switch {
		case len(p.Frames) == 0:
		case name == "":
			k := flowKey(p.Frames)
			if name = unnamed[k]; name == "" {
				name = "Flow"
				if n := len(unnamed); n > 0 {
					name = fmt.Sprintf("Flow %d", n+1)
				}
				unnamed[k] = name
			}
		case mixed[name]:
			base := p.BasedOn
			if base == "" {
				base = name
			}
			name = fmt.Sprintf("%s p%d", base, p.Page)
		}
		if len(p.Frames) > 0 {
			m := l.Masters[name]
			if m == nil {
				m = &Master{BasedOn: p.BasedOn}
				l.Masters[name] = m
			}
			if len(l.FlowFrames(name, "main")) == 0 {
				m.Frames = append(m.Frames, p.Frames...)
			}
		}
		if k := len(seq); k > 0 && seq[k-1].Master == name {
			seq[k-1].Pages++
			continue
		}
		seq = append(seq, Step{Master: name, Pages: 1})
	}
	if k := len(seq); k > 0 {
		seq[k-1].Pages = 0 // the last master goes on
	}
	l.Sequence = seq
}

// flowKey is a set of frames' places.
func flowKey(fs []Frame) string {
	var b strings.Builder
	for _, f := range fs {
		fmt.Fprintf(&b, "%.1f,%.1f,%.1f,%.1f;", f.X.Pt(), f.Y.Pt(), f.W.Pt(), f.H.Pt())
	}
	return b.String()
}

// mixedMasters are the masters' names whose pages have their flow
// frames in different places.
func mixedMasters(pages []FlowPage) map[string]bool {
	byName := map[string]string{} // a master's name → the places its pages have
	mixed := map[string]bool{}
	for _, p := range pages {
		if p.Master == "" || len(p.Frames) == 0 {
			continue
		}
		k := flowKey(p.Frames)
		if v, ok := byName[p.Master]; ok && v != k {
			mixed[p.Master] = true
		}
		byName[p.Master] = k
	}
	return mixed
}

// FlowPages are the main flow's frames on each of a document's pages
// (from 1): its masters' flow frames as the sequence gives them; nil
// when no master has any (the text flows in the page's margins).
func (l *Layout) FlowPages(pages int) [][]Frame {
	if l == nil {
		return nil
	}
	out := make([][]Frame, pages)
	any := false
	for n := 1; n <= pages; n++ {
		out[n-1] = l.FlowFrames(l.MasterOf(n), "main")
		any = any || len(out[n-1]) > 0
	}
	if !any {
		return nil
	}
	return out
}
