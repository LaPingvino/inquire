package pdfread

import (
	"strings"

	"github.com/LaPingvino/inquire/model"
)

// guessed is an untagged PDF's document, its structure guessed from how
// its lines look (proseOf: headings by size or weight, paragraphs by
// spacing and indents, lists by marks; page numbers and running headers
// and footers left out), its pages' lines in reading order (columns
// rebuilt: readingOrder), each picture before the text under it.
func guessed(lay *Layout, files map[string][]byte) []*model.Block {
	pages := make([][]Line, 0, len(lay.Pages))
	var pics []Picture
	for _, p := range lay.Pages {
		pages = append(pages, p.Lines)
		for _, pic := range p.Pictures {
			if !pic.Artifact && pic.Data != nil {
				pics = append(pics, pic)
			}
		}
	}
	byPlace(pics)
	var out []*model.Block
	var list *model.Block
	picture := func(p Picture) {
		if name := addPicture(files, p); name != "" {
			list = nil
			out = append(out, &model.Block{Kind: model.Para, Inlines: []model.Inline{{Kind: model.Image, URL: name}}})
		}
	}
	for _, b := range proseOf(pages) {
		for len(pics) > 0 && (pics[0].Page < b.Page || pics[0].Page == b.Page && pics[0].Box.Top < b.Y) {
			picture(pics[0])
			pics = pics[1:]
		}
		ins := []model.Inline{model.T(unpresent(b.Text))}
		switch {
		case b.Heading > 0:
			list = nil
			out = append(out, &model.Block{Kind: model.Heading, Level: min(b.Heading, 6), Inlines: ins})
		case b.List != "":
			n, sep, numbered := number(b.List)
			if list == nil || list.Ordered != numbered {
				list = &model.Block{Kind: model.List, Marker: "-"}
				if numbered {
					list.Ordered, list.Marker = true, sep
					if n != 1 {
						list.Start = n
					}
				}
				out = append(out, list)
			}
			list.Children = append(list.Children, &model.Block{Kind: model.Item,
				Children: []*model.Block{{Kind: model.Para, Inlines: ins}}})
		default:
			list = nil
			if strings.TrimSpace(b.Text) != "" {
				out = append(out, &model.Block{Kind: model.Para, Inlines: ins})
			}
		}
	}
	for _, p := range pics {
		picture(p)
	}
	return out
}
