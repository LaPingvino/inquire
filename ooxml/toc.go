package ooxml

import (
	"cmp"
	"fmt"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/render"
	"github.com/LaPingvino/inquire/style"
)

// A table of contents (model.TOC) is Word's: a content control of the
// "Table of Contents" gallery holding its blocks, its title (TOCHeading,
// Word's "TOC Heading") and a TOC field (\o "from-to" the levels, \h
// its entries linked) whose result is the entries as InQuire laid them
// out (render.TOCEntries: TOC1–TOC6, Word's "toc 1"…, the pages the PDF
// prints), which Word and LibreOffice update. A heading left out
// (toc=false) and an entry's subtitle ride along as custom properties
// (office.TOCProps); the subtitle is a paragraph of the field's result.

// tocXML writes a table of contents.
func (w *writer) tocXML(b *model.Block) string {
	t := model.TOCOf(b)
	if w.tocPages == nil {
		w.tocPages = render.TOCPages(w.b)
	}
	var s strings.Builder
	s.WriteString(`<w:sdt><w:sdtPr><w:docPartObj><w:docPartGallery w:val="Table of Contents"/><w:docPartUnique/>` +
		`</w:docPartObj></w:sdtPr><w:sdtContent>`)
	for _, c := range b.Children {
		for _, u := range unitsOf(c) {
			s.WriteString(w.unitXML(u, nil))
		}
	}
	if t.Title != "" {
		w.useStyle(style.Paragraph, "TOCHeading")
		s.WriteString(`<w:p><w:pPr><w:pStyle w:val="TOCHeading"/></w:pPr>` + w.inlines([]model.Inline{model.T(t.Title)}) + `</w:p>`)
	}
	if sep := render.TOCTitleSeparator(b); sep != nil { // (before the field: Word keeps it when it updates the entries)
		for _, u := range unitsOf(sep) {
			s.WriteString(w.unitXML(u, nil))
		}
	}
	begin := `<w:r><w:fldChar w:fldCharType="begin"/></w:r><w:r><w:instrText xml:space="preserve"> TOC \o "` +
		strconv.Itoa(t.From) + "-" + strconv.Itoa(t.To) + `" \h \z \u </w:instrText></w:r><w:r><w:fldChar w:fldCharType="separate"/></w:r>`
	end := `<w:r><w:fldChar w:fldCharType="end"/></w:r>`
	entries := render.TOCEntries(w.b, b, w.tocPages, false)
	if len(entries) == 0 {
		s.WriteString(`<w:p>` + begin + end + `</w:p>`)
	}
	w.plainLinks = true
	defer func() { w.plainLinks = false }()
	for i, e := range entries {
		u := unit{b: e, top: e, level: -1}
		lead := ""
		if i == 0 {
			lead = begin
		}
		x := w.para(u, w.freshPPr(u), lead)
		if i == len(entries)-1 {
			x = strings.TrimSuffix(x, "</w:p>") + end + "</w:p>"
		}
		s.WriteString(x)
	}
	s.WriteString(`</w:sdtContent></w:sdt>`)
	return s.String()
}

// tocBlock reads Word's table of contents (a content control of its
// gallery) as a toc block: the levels and title its field and TOC
// Heading paragraph give, the leader of its first entry's right tab
// (none: no leader), with what InQuire kept of it in a custom property
// (office.TOCMerged); its other paragraphs before the field are its
// blocks. Its entries are not read: they are made again from the
// headings.
func (r *reader) tocBlock(sdt *office.Node) *model.Block {
	r.tocs++
	b := &model.Block{Kind: model.Div, Attr: model.Attr{Classes: []string{model.TOCClass}}}
	content := sdt.Child(W, "sdtContent")
	if content == nil {
		return b
	}
	from, to, title, leader, inField, titled := 0, 0, "", "", false, false
	for _, p := range content.Elements() {
		instr := ""
		for _, it := range findAll(p, "instrText") {
			instr += it.InnerText()
		}
		if f, t := office.TOCLevels(instr); t > 0 {
			from, to = f, t
		}
		if strings.Contains(instr, "TOC") || len(findAll(p, "fldChar")) > 0 {
			inField = true
		}
		st := ""
		if ps := p.Path(W, "pPr", "pStyle"); ps != nil {
			st = r.styleRef(ps.Get(W, "val"))
		}
		switch {
		case inField:
			if leader == "" {
				leader = rightLeader(p)
			}
		case st == "TOCHeading" && title == "":
			title, titled = strings.TrimSpace(wText(p)), true
		case p.Is(W, "p"):
			if it := r.paragraph(p); it.block != nil && (!titled || !tocOrnament(it.block)) {
				b.Children = append(b.Children, it.block)
			}
		}
	}
	setTOCAttrs(&b.Attr, from, to, title, leader)
	b.Attr = office.TOCMerged(b.Attr, r.props, r.tocs)
	return b
}

// setTOCAttrs says a table of contents' levels (none: 1–3), title and
// leader (w:tab's; "none", "" the default dots) as its attributes.
func setTOCAttrs(a *model.Attr, from, to int, title, leader string) {
	if to > 0 && (from != 1 || to != 3) {
		a.Set("levels", fmt.Sprintf("%d-%d", from, to))
	}
	if title != "" {
		a.Set("title", title)
	}
	if l := leaderIn[leader]; l != "." && leader != "" {
		a.Set("leaders", model.LeaderName(l))
		if l == "" {
			a.Set("leaders", "none")
		}
	}
}

// rightLeader is the leader of a paragraph's first right tab stop ("none"
// when it has none; "" when it has no right tab stop).
func rightLeader(p *office.Node) string {
	for _, tab := range findAll(p, "tab") {
		if tab.Get(W, "val") == "right" || tab.Get(W, "val") == "end" {
			return cmp.Or(tab.Get(W, "leader"), "none")
		}
	}
	return ""
}

// findAll are the elements under n (n too) of a name, in document order.
func findAll(n *office.Node, local string) []*office.Node {
	var out []*office.Node
	var walk func(n *office.Node)
	walk = func(n *office.Node) {
		if n.Is(W, local) {
			out = append(out, n)
		}
		for _, c := range n.Elements() {
			walk(c)
		}
	}
	walk(n)
	return out
}

// tocOrnament reports whether a block under a table of contents' title
// is its separator (a paragraph in TOCSeparator, a rule): made again
// from its separator= attribute, not read.
func tocOrnament(b *model.Block) bool {
	return b.Kind == model.Break || b.Kind == model.Para && b.Attr.Style() == model.TOCSeparatorStyle
}
