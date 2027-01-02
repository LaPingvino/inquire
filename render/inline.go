package render

import (
	"strings"

	"github.com/LaPingvino/inquire/barcode"
	"github.com/LaPingvino/inquire/canvas"
	"github.com/LaPingvino/inquire/typeset"

	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/style"
	"github.com/LaPingvino/inquire/units"
)

// fmtState is the formatting inlines inherit from those around them.
type fmtState struct {
	bold, italic, code, strike bool
	link                       string
	look                       *typeset.SpanLook
}

func (r *renderer) spans(ins []model.Inline) []typeset.Span {
	var out []typeset.Span
	r.inlines(&out, ins, fmtState{})
	return out
}

var (
	insertColor  = canvas.RGBInk(0, 110, 40)
	deleteColor  = canvas.RGBInk(180, 30, 30)
	commentColor = canvas.RGBInk(110, 90, 20)
)

func withLook(f fmtState, change func(l *typeset.SpanLook)) fmtState {
	l := typeset.SpanLook{}
	if f.look != nil {
		l = *f.look
	}
	change(&l)
	f.look = &l
	return f
}

//nolint:gocyclo,funlen // one case a kind of inline
func (r *renderer) inlines(out *[]typeset.Span, ins []model.Inline, f fmtState) {
	text := func(s string, f fmtState) {
		*out = append(*out, typeset.Span{Text: s, Bold: f.bold, Italic: f.italic, Code: f.code, Strike: f.strike,
			Link: f.link, Look: f.look})
	}
	for _, in := range ins {
		switch in.Kind {
		case model.Text:
			text(in.Text, f)
		case model.SoftBreak:
			text(" ", f)
		case model.HardBreak:
			*out = append(*out, typeset.Span{Break: true})
		case model.CodeSpan:
			g := f
			g.code = true
			text(in.Text, g)
		case model.RawInline:
		case model.Emph:
			g := f
			g.italic = true
			r.inlines(out, in.Children, g)
		case model.Strong:
			g := f
			g.bold = true
			r.inlines(out, in.Children, g)
		case model.Strike:
			g := f
			g.strike = true
			r.inlines(out, in.Children, g)
		case model.Sub, model.Sup:
			rise := 0.35
			if in.Kind == model.Sub {
				rise = -0.15
			}
			r.inlines(out, in.Children, withLook(f, func(l *typeset.SpanLook) { l.Rise = rise }))
		case model.Link:
			g := f
			g.link = in.URL
			r.inlines(out, in.Children, g)
		case model.Image:
			img := r.image(in.URL)
			img.Alt, img.Title = in.Text, in.Title
			img.W, img.H = attrLen(in.Attr, "width"), attrLen(in.Attr, "height")
			applyFit(img, r.pictureProps(&in))
			if in.Attr.Get("anchor") == "paragraph" {
				img.Anchored, img.X, img.Y = true, signedLen(in.Attr, "x"), signedLen(in.Attr, "y")
				img.Through = in.Attr.Get("wrap") == "through"
			}
			*out = append(*out, typeset.Span{Text: in.Text, Link: f.link, Image: img})
		case model.Span:
			if name := in.Attr.Get("frame"); name != "" && len(in.Children) == 0 {
				if box := r.box(name); box != nil {
					*out = append(*out, typeset.Span{Box: box, Look: f.look})
				}
				continue
			}
			g := f
			if s := in.Attr.Style(); s != "" && r.b.Styles.Has(style.Character, s) {
				g = r.charStyle(g, s)
			}
			if d, ok := style.Direct(in.Attr, true); ok {
				g = r.withProps(g, d)
			}
			r.inlines(out, in.Children, g)
		case model.NoteRef:
			if n := r.notes[in.Text]; n != nil {
				*out = append(*out, typeset.Span{Note: r.note(in.Text, n)})
			} else {
				text("[^"+in.Text+"]", f)
			}
		case model.Field:
			if code, is, err := barcode.Parse(in.Text); is && err == nil {
				// a barcode field is a picture: its bars, the value its
				// caption and alt text; a module 0.75pt, so an EAN-13
				// stands about 86pt wide. One that cannot be encoded
				// prints as written (check's barcode_invalid)
				img := &typeset.Image{Src: in.Text, Alt: "Barcode " + code.Value, Title: code.Value,
					Data: []byte(code.SVG()), W: float64(len(code.Modules)) * 0.75, H: 41.25}
				*out = append(*out, typeset.Span{Text: code.Value, Link: f.link, Image: img})
				continue
			}
			text(r.field(in.Text), f)
		case model.Insert:
			if r.o.Final {
				r.inlines(out, in.Children, f)
				continue
			}
			r.inlines(out, in.Children, withLook(f, func(l *typeset.SpanLook) {
				c := insertColor
				l.Color, l.Underline = &c, true
			}))
		case model.Delete:
			if r.o.Final {
				continue
			}
			g := withLook(f, func(l *typeset.SpanLook) { c := deleteColor; l.Color = &c })
			g.strike = true
			r.inlines(out, in.Children, g)
		case model.Mark:
			r.inlines(out, in.Children, f)
		case model.Comment:
			if r.o.Final {
				continue
			}
			who := in.Attr.Get("author")
			if who != "" {
				who += ": "
			}
			g := withLook(f, func(l *typeset.SpanLook) { c := commentColor; l.Color = &c })
			g.italic = true
			text(" ["+who+in.Text+"]", g)
		}
	}
}

// note is a footnote's blocks, lowered once: a note referred to again
// is the same note, its number kept.
func (r *renderer) note(label string, n *model.Block) []*typeset.Block {
	if bs, ok := r.lowNotes[label]; ok {
		return bs
	}
	if r.lowNotes == nil {
		r.lowNotes = map[string][]*typeset.Block{}
	}
	r.lowNotes[label] = nil // (a note that refers to itself: none inside)
	bs := r.blocks(n.Children, "FootnoteText")
	r.lowNotes[label] = bs
	return bs
}

// charStyle is the formatting a character style adds.
func (r *renderer) charStyle(f fmtState, name string) fmtState {
	return r.withProps(f, r.b.Styles.Resolve(style.Character, name))
}

// withProps is the formatting a character style's (or a span's own)
// properties add.
func (r *renderer) withProps(f fmtState, p style.Props) fmtState {
	if p.Bold != nil && *p.Bold {
		f.bold = true
	}
	if p.Italic != nil && *p.Italic {
		f.italic = true
	}
	if p.Mono != nil && *p.Mono {
		f.code = true
	}
	if p.Strike != nil && *p.Strike {
		f.strike = true
	}
	return withLook(f, func(l *typeset.SpanLook) {
		if p.Color != nil {
			l.Color = rgb(*p.Color)
		}
		if p.Size != nil {
			l.Size = p.Size.Pt()
		}
		if p.Font != nil {
			l.Font = *p.Font
		}
		if p.Underline != nil && *p.Underline {
			l.Underline = true
		}
		if p.SmallCaps != nil && *p.SmallCaps {
			l.SmallCaps = true
		}
		if p.LetterSpacing != nil {
			ls := p.LetterSpacing.Pt()
			l.LetterSpacing = &ls
		}
		if p.Weight != nil {
			l.Weight = int(*p.Weight)
		}
		if p.Background != nil {
			l.Background = rgb(*p.Background)
			l.Padding, l.Radius = p.Padding.Box(), 0
			if p.Radius != nil {
				l.Radius = p.Radius.Pt()
			}
		}
	})
}

// field is a field's value: the page's number in a fixed frame, data's
// values, else the field as written.
func (r *renderer) field(name string) string {
	if target, ok := strings.CutPrefix(name, "pageref:"); ok && target != "" {
		// a page reference: the page of the block with that id, as
		// printed, from an earlier laying out (0 until one is known);
		// in the text (not a page's frame) it is recorded, so a test
		// can hold the printed number against the block's page
		printed := r.o.refPages[target]
		if printed == "" {
			printed = "0"
		}
		if r.page == "" {
			r.hasRefs = true
			r.refs = append(r.refs, Ref{Target: target, Printed: printed})
		}
		return printed
	}
	switch name {
	case "page":
		if r.page != "" {
			return r.page
		}
	case "pages":
		if r.pages != "" {
			return r.pages
		}
	case "section", "subsection":
		if r.page != "" { // (in a page's frame: the heading on its page, maybe none)
			return map[string]string{"section": r.section, "subsection": r.subsection}[name]
		}
	}
	if v, ok := r.b.Field(name); ok {
		return v
	}
	return "{{" + name + "}}"
}

// signedLen is a length attribute in points, negative or not (0: none).
func signedLen(a model.Attr, key string) float64 {
	l, err := units.ParseLength(a.Get(key))
	if err != nil {
		return 0
	}
	return l
}

// attrLen is a length attribute in points (0: none, or not a length).
func attrLen(a model.Attr, key string) float64 {
	v := a.Get(key)
	if v == "" {
		return 0
	}
	l, err := units.ParseLength(v)
	if err != nil || l < 0 {
		return 0
	}
	return l
}
