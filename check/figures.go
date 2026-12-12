package check

import (
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/model"
)

// The codes of figures and their captions.
const (
	CodeFigureNoText   = "figure_no_text"
	CodeCaptionAlone   = "caption_alone"
	captionStyle       = "Caption"
	figureNoTextReader = "a screen reader says only \"Picture\" and an export to another format has no words for it"
)

// figures pairs pictures and captions: a picture standing as a block (a
// paragraph of it alone) with neither alt text nor a caption (its title,
// or a caption paragraph beside it); a caption paragraph with no picture
// or table beside it.
func figures(b *bundle.Bundle, addrs []string) []Problem {
	var ps []Problem
	var walk func(bs []*model.Block, at func(int) string)
	walk = func(bs []*model.Block, at func(int) string) {
		for i, bl := range bs {
			near := func(ok func(*model.Block) bool) bool {
				return i > 0 && ok(bs[i-1]) || i+1 < len(bs) && ok(bs[i+1])
			}
			if img := blockPicture(bl); img != nil && strings.TrimSpace(img.Text) == "" && strings.TrimSpace(img.Title) == "" &&
				!near(isCaption) {
				ps = append(ps, Problem{Severity: Warning, Code: CodeFigureNoText, Address: at(i),
					Message: "the picture " + img.URL + " has neither alt text (![what it shows](…)) nor a caption: " + figureNoTextReader})
			}
			if isCaption(bl) && !near(func(n *model.Block) bool { return blockPicture(n) != nil || n.Kind == model.Table }) {
				ps = append(ps, Problem{Severity: Warning, Code: CodeCaptionAlone, Address: at(i),
					Message: "a caption (" + firstWords(model.BlockText(bl)) + ") with no picture or table right before or after it"})
			}
			if len(bl.Children) > 0 {
				addr := at(i)
				walk(bl.Children, func(j int) string {
					if id := bl.Children[j].ID(); id != "" {
						return "#" + id
					}
					return addr
				})
			}
		}
	}
	walk(b.Doc.Blocks, func(i int) string {
		if i < len(addrs) {
			return addrs[i]
		}
		return ""
	})
	return ps
}

// blockPicture is the picture a paragraph holds alone (in a link or
// not), nil if it holds other text or more than one.
func blockPicture(bl *model.Block) *model.Inline {
	if bl.Kind != model.Para {
		return nil
	}
	var img *model.Inline
	var walk func(ins []model.Inline) bool
	walk = func(ins []model.Inline) bool {
		for i := range ins {
			in := &ins[i]
			switch in.Kind {
			case model.Image:
				if img != nil || in.Attr.Get("anchor") != "" {
					return false
				}
				img = in
			case model.Link, model.Span:
				if !walk(in.Children) {
					return false
				}
			case model.Text, model.SoftBreak:
				if strings.TrimSpace(in.Text) != "" {
					return false
				}
			default:
				return false
			}
		}
		return true
	}
	if !walk(bl.Inlines) {
		return nil
	}
	return img
}

// isCaption: a paragraph in the Caption style, or numbered from a
// counter of figures or tables.
func isCaption(bl *model.Block) bool {
	if bl.Kind != model.Para {
		return false
	}
	if strings.EqualFold(bl.Attr.Style(), captionStyle) {
		return true
	}
	switch strings.ToLower(model.CounterName(bl)) {
	case "figure", "figures", "table", "tables":
		return true
	}
	return false
}

// firstWords are a text's first words, for a message.
func firstWords(s string) string {
	w := strings.Fields(s)
	if len(w) > 6 {
		w = append(w[:6], "…")
	}
	return strings.Join(w, " ")
}
