package ooxml

import (
	"fmt"
	"strings"

	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/layout"
	"github.com/LaPingvino/inquire/model"
)

// Running heads and feet, parts and recto/verso starts in a fresh DOCX
// (office.Sections): each section a w:sectPr, the one ending a section in
// an empty paragraph of its own before the next one's first block (the
// last the body's); its w:type the side it starts on (oddPage, evenPage,
// nextPage), w:pgNumType its numbers' form and restart, w:titlePg on an
// opening section (its first page's header and footer: what [page]
// openings leaves). Every section names the same header and footer
// parts; w:evenAndOddHeaders in settings.xml when the sides differ.

// sectRefs stands for the header and footer references in a section's
// w:sectPr until the parts are written.
const sectRefs = "\x00refs\x00"

// pageFmts are the numbers' forms as w:pgNumType's w:fmt.
var pageFmts = map[string]string{"decimal": "decimal", "lower-roman": "lowerRoman", "upper-roman": "upperRoman",
	"lower-alpha": "lowerLetter", "upper-alpha": "upperLetter"}

// sectionBreak is the paragraph ending section k (its w:sectPr), written
// before the next one's first block.
func (w *writer) sectionBreak(k int) string {
	// (a line of its own in Word: as low as it can be, so it pushes nothing over a page)
	return `<w:p><w:pPr><w:spacing w:before="0" w:after="0" w:line="20" w:lineRule="exact"/><w:rPr><w:sz w:val="2"/></w:rPr>` +
		w.sectPr(sectRefs, false, k) + `</w:pPr></w:p>`
}

// sectExtra are section k's w:type, w:pgNumType and whether it has a
// first page of its own (w:titlePg).
func (w *writer) sectExtra(k int) (typ, num string, title bool) {
	if k < 0 || k >= len(w.sections) {
		return "", "", false
	}
	s := w.sections[k]
	if k > 0 {
		typ = `<w:type w:val="` + map[string]string{"recto": "oddPage", "verso": "evenPage"}[s.Side] + `"/>`
		if s.Side == "" {
			typ = `<w:type w:val="nextPage"/>`
		}
	}
	if f := pageFmts[s.Format]; f != "" && f != "decimal" || s.Restart != nil {
		num = "<w:pgNumType"
		if f := pageFmts[s.Format]; f != "" && f != "decimal" {
			num += ` w:fmt="` + f + `"`
		}
		if s.Restart != nil {
			num += fmt.Sprintf(` w:start="%d"`, *s.Restart)
		}
		num += "/>"
	}
	return typ, num, s.Opening && w.b.Layout.Page.Running()
}

// runningParts are the [page] header and footer as header and footer
// parts (default, even when the sides differ, first when a section
// opens): the references, whether the sides differ, the parts.
func (w *writer) runningParts(pw, ph float64, n *int) (refs string, sided bool, parts []office.Part) {
	pg := w.b.Layout.Page
	sided = office.Sided(pg)
	opening := false
	for _, s := range w.sections {
		opening = opening || s.Opening
	}
	for _, region := range []string{layout.RegionHeader, layout.RegionFooter} {
		types := []string{"default"}
		if sided {
			types = append(types, "even")
		}
		if opening {
			types = append(types, "first")
		}
		for _, typ := range types {
			side := map[string]string{"default": "", "even": "verso", "first": "recto"}[typ]
			if sided && typ == "default" {
				side = "recto"
			}
			text, st := office.RunningText(pg, region, side)
			if typ == "first" && !office.OnOpening(pg, region) {
				text = ""
			}
			if !w.sheet.Has("paragraph", st) {
				st = strings.TrimSuffix(strings.TrimSuffix(st, "Recto"), "Verso")
			}
			p := &model.Block{Kind: model.Para, Inlines: djot.ParseInlines(text)}
			p.Attr.Classes = []string{st}
			*n++
			rl := newRels("rId")
			body := w.regionBody(&model.Block{Kind: model.Div, Children: []*model.Block{p}}, false, rl, pw, ph)
			el, rel := "w:hdr", relHeader
			if region == layout.RegionFooter {
				el, rel = "w:ftr", relFooter
			}
			name := fmt.Sprintf("%s%d.xml", region, *n)
			rid := w.docRels.id(rel, name, false)
			refs += fmt.Sprintf(`<w:%sReference w:type="%s" r:id="%s"/>`, region, typ, rid)
			parts = append(parts, office.Part{Name: "word/" + name, Data: []byte(xmlHeader + `<` + el + ` ` + docNS + `>` + body + `</` + el + `>`)})
			if len(rl.added) > 0 {
				parts = append(parts, office.Part{Name: "word/_rels/" + name + ".rels", Data: rl.xml()})
			}
		}
	}
	return refs, sided, parts
}

// sortRefs puts header references before footer ones (the schema's
// order: all the headerReferences first).
func sortRefs(refs string) string {
	var h, f strings.Builder
	for _, r := range strings.SplitAfter(refs, "/>") {
		if strings.HasPrefix(r, "<w:footerReference") {
			f.WriteString(r)
		} else {
			h.WriteString(r)
		}
	}
	return h.String() + f.String()
}
