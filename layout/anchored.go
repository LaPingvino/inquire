package layout

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/units"
)

// Region values: a master page's header and footer; margin, a frame on
// every page beside the text (a thumb index), which word processors
// place on the page from the header.
const (
	RegionHeader = "header"
	RegionFooter = "footer"
	RegionMargin = "margin"
)

// The anchors of a frame the content places (Layout.Frames).
const (
	AnchorPage      = "page"      // x and y from the page's top left, on page Page
	AnchorParagraph = "paragraph" // x from the column's left, y from the top of the block after it
	AnchorChar      = "char"      // in its line, as a character: only its size counts
)

// The ways text wraps around an anchored frame.
const (
	WrapNone    = "none"    // no text beside it: above and below only
	WrapLeft    = "left"    // text on its left only
	WrapRight   = "right"   // text on its right only
	WrapAround  = "around"  // text on the wider side of it
	WrapThrough = "through" // text runs over (or under) it
)

// Anchored is the anchored frame of that name.
func (l *Layout) Anchored(name string) (Frame, bool) {
	for _, f := range l.AnchoredFrames {
		if f.Name == name {
			return f, true
		}
	}
	return Frame{}, false
}

// FrameName is a frame's name made fit for an id and a TOML key: what
// an office suite named it, its spaces and other odd bytes as "_".
func FrameName(s string) string {
	b := []byte(strings.TrimSpace(s))
	for i, c := range b {
		ok := c == '-' || c == '_' || c == '.' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80
		if !ok {
			b[i] = '_'
		}
	}
	return string(b)
}

// FrameOf is the frame a block is in: its frame= attribute ("" for the
// main flow).
func FrameOf(b *model.Block) string { return b.Attr.Get("frame") }

// FramePicture is the picture a frame's block holds alone: a paragraph
// holding one picture, or a div holding just such a paragraph. Such a
// frame is a picture frame in every format (the picture fills it), not a
// text box with a picture in its text (nil when it holds anything else).
func FramePicture(b *model.Block) *model.Inline {
	bs := []*model.Block{b}
	if b.Kind == model.Div {
		bs = b.Children
	}
	if len(bs) != 1 || bs[0].Kind != model.Para {
		return nil
	}
	var img *model.Inline
	for i := range bs[0].Inlines {
		in := &bs[0].Inlines[i]
		switch {
		case in.Kind == model.Image && img == nil:
			img = in
		case in.Kind == model.Text && strings.TrimSpace(in.Text) == "", in.Kind == model.SoftBreak:
		default:
			return nil
		}
	}
	return img
}

// FrameBlocks are the blocks a frame's block holds: a div's children,
// else the block itself (a paragraph), its frame= attribute left out.
func FrameBlocks(b *model.Block) []*model.Block {
	if b.Kind == model.Div {
		return b.Children
	}
	c := *b
	c.Attr.Classes, c.Attr.KV = slices.Clone(b.Attr.Classes), slices.Clone(b.Attr.KV)
	c.Attr.Delete("frame")
	c.Attr.ID = ""
	return []*model.Block{&c}
}

// Empty reports whether the layout says nothing: no file is written.
func (l *Layout) Empty() bool {
	return l == nil || l.Page.empty() && len(l.Masters) == 0 && len(l.Sequence) == 0 && len(l.AnchoredFrames) == 0 && len(l.Parts) == 0
}

// Encode writes the layout as layout.toml: lengths in cm.
func (l *Layout) Encode() string {
	var b strings.Builder
	if !l.Page.empty() {
		b.WriteString("[page]\n")
		kv(&b, "paper", l.Page.Paper)
		if l.Page.Margins != nil {
			if s, ok := l.Page.Margins.(string); ok {
				kv(&b, "margins", s)
			}
		}
		if l.Page.Columns > 1 {
			fmt.Fprintf(&b, "columns = %d\n", l.Page.Columns)
			if l.Page.ColumnGap > 0 {
				kv(&b, "column-gap", Cm(l.Page.ColumnGap))
			}
		}
		if l.Page.PageNumbers != nil {
			fmt.Fprintf(&b, "page-numbers = %t\n", *l.Page.PageNumbers)
		}
		if l.Page.FirstNumber != nil {
			fmt.Fprintf(&b, "first-number = %d\n", *l.Page.FirstNumber)
		}
		if l.Page.MirrorMargins {
			b.WriteString("mirror-margins = true\n")
		}
		if l.Page.Gutter > 0 {
			kv(&b, "gutter", Cm(l.Page.Gutter))
		}
		if l.Page.NumberFirstPage != nil {
			fmt.Fprintf(&b, "number-first-page = %t\n", *l.Page.NumberFirstPage)
		}
		if l.Page.SpaceAtTop {
			b.WriteString("space-at-top = true\n")
		}
		kv(&b, "background", l.Page.Background)
		kv(&b, "color-space", l.Page.ColorSpace)
		kv(&b, "color-intent", l.Page.ColorIntent)
		kv(&b, "margin-notes", l.Page.MarginNotes)
		if l.Page.MarginNoteGap > 0 {
			kv(&b, "margin-note-gap", Cm(l.Page.MarginNoteGap))
		}
		if l.Page.MarginNoteWidth > 0 {
			kv(&b, "margin-note-width", Cm(l.Page.MarginNoteWidth))
		}
		kv(&b, "header", l.Page.Header)
		kv(&b, "footer", l.Page.Footer)
		kv(&b, "header-recto", l.Page.HeaderRecto)
		kv(&b, "header-verso", l.Page.HeaderVerso)
		kv(&b, "footer-recto", l.Page.FooterRecto)
		kv(&b, "footer-verso", l.Page.FooterVerso)
		kv(&b, "openings", l.Page.Openings)
		kv(&b, "number-format", l.Page.NumberFormat)
		if l.Page.PadPages > 1 {
			fmt.Fprintf(&b, "pad-pages = %d\n", l.Page.PadPages)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(l.Parts)) {
		p := l.Parts[name]
		if p == nil {
			continue
		}
		fmt.Fprintf(&b, "\n[parts.%s]\n", strconv.Quote(name))
		kv(&b, "master", p.Master)
		kv(&b, "master-rest", p.MasterRest)
		kv(&b, "start", p.Start)
		if n := p.Numbering; n != nil {
			var f []string
			if n.Restart != nil {
				f = append(f, fmt.Sprintf("restart = %d", *n.Restart))
			}
			if n.Format != "" {
				f = append(f, "format = "+strconv.Quote(n.Format))
			}
			b.WriteString("numbering = { " + strings.Join(f, ", ") + " }\n")
		}
	}
	for _, name := range sortedMasters(l.Masters) {
		m := l.Masters[name]
		fmt.Fprintf(&b, "\n[master.%s]\n", strconv.Quote(name))
		kv(&b, "based-on", m.BasedOn)
		kv(&b, "background", m.Background)
		kv(&b, "image", m.Image)
		for _, f := range m.Frames {
			fmt.Fprintf(&b, "\n[[master.%s.frames]]\n", strconv.Quote(name))
			writeFrame(&b, f)
		}
	}
	for _, s := range l.Sequence {
		b.WriteString("\n[[sequence]]\n")
		kv(&b, "master", s.Master)
		if s.Pages > 0 {
			fmt.Fprintf(&b, "pages = %d\n", s.Pages)
		}
	}
	for _, f := range l.AnchoredFrames {
		b.WriteString("\n[[frames]]\n")
		writeFrame(&b, f)
	}
	return strings.TrimLeft(b.String(), "\n")
}

func (p Page) empty() bool {
	return p.Paper == "" && p.Margins == nil && p.Columns == 0 && p.ColumnGap == 0 && p.PageNumbers == nil && !p.SpaceAtTop &&
		p.FirstNumber == nil && p.NumberFirstPage == nil && !p.MirrorMargins && p.Gutter == 0 && p.MarginNotes == "" &&
		p.MarginNoteGap == 0 && p.MarginNoteWidth == 0 && !p.Running() && p.Openings == "" && p.NumberFormat == "" && p.PadPages < 2 &&
		p.Background == "" && p.ColorSpace == ""
}

func sortedMasters(m map[string]*Master) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

func writeFrame(b *strings.Builder, f Frame) {
	kv(b, "name", f.Name)
	kv(b, "anchor", f.Anchor)
	kv(b, "anchor-to", f.AnchorTo)
	if f.Page > 0 {
		fmt.Fprintf(b, "page = %d\n", f.Page)
	}
	kv(b, "pages", f.Pages)
	kv(b, "region", f.Region)
	for _, l := range []struct {
		k string
		v units.Length
	}{{"x", f.X}, {"y", f.Y}, {"w", f.W}, {"h", f.H}} {
		if l.v != 0 || l.k == "w" {
			kv(b, l.k, Cm(l.v))
		}
	}
	if f.Grow {
		b.WriteString("grow = true\n")
	}
	if f.FitWidth {
		b.WriteString("fit-width = true\n")
	}
	kv(b, "hpos", f.HPos)
	kv(b, "vpos", f.VPos)
	kv(b, "hrel", f.HRel)
	kv(b, "vrel", f.VRel)
	kv(b, "wrap", f.Wrap)
	if f.Z != 0 {
		fmt.Fprintf(b, "z = %d\n", f.Z)
	}
	kv(b, "flow", f.Flow)
	kv(b, "text", f.Text)
	kv(b, "style", f.Style)
	kv(b, "background", f.Background)
	kv(b, "border", f.Border)
	if !f.Padding.Zero() {
		kv(b, "padding", CmBox(f.Padding))
	}
	if f.Radius != 0 {
		kv(b, "radius", Cm(f.Radius))
	}
	if f.Rotate != 0 {
		fmt.Fprintf(b, "rotate = %s\n", strconv.FormatFloat(float64(f.Rotate), 'f', -1, 64))
	}
	if f.Clip != nil {
		fmt.Fprintf(b, "clip = %t\n", *f.Clip)
	}
	if s, ok := f.Margin.(string); ok {
		kv(b, "margin", s)
	}
	kv(b, "image", f.Image)
	kv(b, "fit", f.Fit)
	kv(b, "focal", f.Focal)
}

func kv(b *strings.Builder, k, v string) {
	if v != "" {
		fmt.Fprintf(b, "%s = %s\n", k, strconv.Quote(v))
	}
}

// CmBox writes one to four lengths in centimetres, as CSS does: as few
// as say the box.
func CmBox(b units.Box) string {
	c := [4]string{}
	for i, v := range b {
		c[i] = Cm(units.Length(v))
	}
	switch {
	case c[0] == c[1] && c[1] == c[2] && c[2] == c[3]:
		return c[0]
	case c[0] == c[2] && c[1] == c[3]:
		return c[0] + " " + c[1]
	case c[1] == c[3]:
		return c[0] + " " + c[1] + " " + c[2]
	}
	return strings.Join(c[:], " ")
}

// Cm writes a length in centimetres, to a hundredth of a millimetre.
func Cm(l units.Length) string {
	v := math.Round(l.Pt()/72*2.54*1000) / 1000
	return strconv.FormatFloat(v, 'f', -1, 64) + "cm"
}

// HasRegion reports whether a frame anchored to the page is the
// region's (a header or footer: RegionHeader, RegionFooter).
func (l *Layout) HasRegion(region string) bool {
	if l == nil {
		return false
	}
	for _, f := range l.AnchoredFrames {
		if f.Region == region {
			return true
		}
	}
	return false
}
