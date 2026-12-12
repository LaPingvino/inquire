package odf

import (
	"fmt"
	"strings"

	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/render"
	"github.com/LaPingvino/inquire/style"
)

// A table of contents (model.TOC) is ODF's text:table-of-content: its
// source says the levels it lists up to (text:outline-level), its title
// and, for each level, an entry template (a link to the heading, its
// text, a right tab stop with the leader, the page number) that
// LibreOffice updates it by; its body holds the entries as InQuire laid
// them out (render.TOCEntries, the pages the PDF prints). The table of
// contents' own blocks are its index title's, before its title. What
// ODF cannot say (the level it starts from, a heading left out, an
// entry's subtitle) rides along as custom properties
// (office.TOCProps).

// tocXML writes a table of contents.
func (w *writer) tocXML(b *model.Block) string {
	t := model.TOCOf(b)
	w.tocs++
	name := fmt.Sprintf("Table of Contents%d", w.tocs)
	if w.tocPages == nil {
		w.tocPages = render.TOCPages(w.b)
	}
	var s strings.Builder
	s.WriteString(`<text:table-of-content text:protected="true" text:name="` + office.Attr(name) + `">`)
	fmt.Fprintf(&s, `<text:table-of-content-source text:outline-level="%d" text:use-index-marks="false">`, t.To)
	title := w.tocStyle("TOCHeading")
	s.WriteString(`<text:index-title-template text:style-name="` + office.Attr(title) + `">` + textXML(t.Title, true) +
		`</text:index-title-template>`)
	for lv := 1; lv <= t.To; lv++ {
		para, _, page, lead := model.TOCLook(lv, w.b.Styles.Has)
		leader := ""
		if l := t.LeaderAt(lv); l != "" {
			leader = ` style:leader-char="` + office.Attr(l) + `"`
		}
		fmt.Fprintf(&s, `<text:table-of-content-entry-template text:outline-level="%d" text:style-name="%s">`+
			`<text:index-entry-link-start/><text:index-entry-chapter/><text:index-entry-text/>`+
			`<text:index-entry-tab-stop style:type="right"%s%s/><text:index-entry-page-number%s/><text:index-entry-link-end/>`+
			`</text:table-of-content-entry-template>`, lv, office.Attr(w.tocStyle(para)), leader, w.tocCharStyle(lead), w.tocCharStyle(page))
	}
	s.WriteString(`</text:table-of-content-source><text:index-body>`)
	if len(b.Children) > 0 || t.Title != "" || render.TOCTitleSeparator(b) != nil {
		s.WriteString(`<text:index-title text:name="` + office.Attr(name) + `_Head">`)
		for _, c := range b.Children {
			for _, u := range unitsOf(c) {
				s.WriteString(w.unitXML(u, nil))
			}
		}
		if t.Title != "" {
			s.WriteString(`<text:p text:style-name="` + office.Attr(title) + `">` + textXML(t.Title, true) + `</text:p>`)
		}
		if sep := render.TOCTitleSeparator(b); sep != nil {
			for _, u := range unitsOf(sep) {
				s.WriteString(w.unitXML(u, nil))
			}
		}
		s.WriteString(`</text:index-title>`)
	}
	w.tocLinks = true
	for _, e := range render.TOCEntries(w.b, b, w.tocPages, true) {
		if e.Kind != model.Para { // an ornament's rule
			for _, u := range unitsOf(e) {
				s.WriteString(w.unitXML(u, nil))
			}
			continue
		}
		s.WriteString(w.para(unit{b: e}, nil))
	}
	w.tocLinks = false
	s.WriteString(`</text:index-body></text:table-of-content>`)
	return s.String()
}

// tocStyle is a table of contents' style, marked used, by its ODF name.
func (w *writer) tocStyle(name string) string {
	w.useStyle(style.Paragraph, name)
	return w.xname(style.Paragraph, name)
}

// tocCharStyle is an entry template element's character style (a
// leader's, a page number's) as its attribute, marked used ("": none).
func (w *writer) tocCharStyle(name string) string {
	if name == "" {
		return ""
	}
	w.useStyle(style.Character, name)
	return ` text:style-name="` + office.Attr(w.xname(style.Character, name)) + `"`
}

// tocItem reads a table of contents as a toc block: the levels its
// source lists up to, its title, the leader of its first entry
// template's tab stop (none: no leader), with what InQuire kept of it in
// a custom property (office.TOCMerged); its index title's other paragraphs are its
// blocks. Its entries are not read: they are made again from the
// headings.
func (r *reader) tocItem(e *office.Node) item {
	r.tocs++
	b := &model.Block{Kind: model.Div, Attr: model.Attr{Classes: []string{model.TOCClass}}}
	title := ""
	if src := e.Child(Text, "table-of-content-source"); src != nil {
		if lv := atoi(src.Get(Text, "outline-level")); lv > 0 && lv != 3 {
			b.Attr.Set("levels", fmt.Sprintf("1-%d", min(lv, 6)))
		}
		if t := src.Child(Text, "index-title-template"); t != nil {
			title = strings.TrimSpace(t.InnerText())
		}
		leader := ""
		if tmpl := src.Child(Text, "table-of-content-entry-template"); tmpl != nil {
			if ts := tmpl.Child(Text, "index-entry-tab-stop"); ts != nil {
				leader = ts.Get(Style, "leader-char")
			}
		}
		if leader != "." {
			b.Attr.Set("leaders", model.LeaderName(leader))
			if leader == "" || leader == " " {
				b.Attr.Set("leaders", "none")
			}
		}
	}
	if title != "" {
		b.Attr.Set("title", title)
	}
	b.Attr = office.TOCMerged(b.Attr, r.props, r.tocs)
	if body := e.Child(Text, "index-body"); body != nil {
		if head := body.Child(Text, "index-title"); head != nil {
			titled := false
			for _, c := range head.Elements() {
				if c.Is(Text, "p") && strings.TrimSpace(c.InnerText()) == title && !titled {
					titled = true
					continue // its title
				}
				it := r.element(c)
				if it.block != nil && it.kind != "raw" {
					b.Children = append(b.Children, it.block)
				}
			}
			b.Children = office.TOCWithoutOrnament(b.Children, r.props, r.tocs, tocOrnament)
		}
	}
	return item{el: e, kind: "toc", block: b}
}

// tocOrnament reports whether a block read under a table of contents'
// title may be its separator (a paragraph in TOCSeparator, a rule).
func tocOrnament(b *model.Block) bool {
	return b.Kind == model.Break || b.Kind == model.Para && b.Attr.Style() == model.TOCSeparatorStyle
}
