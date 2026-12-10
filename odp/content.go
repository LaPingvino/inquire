//nolint:lll // XML templates read best on one line each
package odp

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/slides"
)

// autoStyles are content.xml's automatic text and paragraph styles,
// made as runs and paragraphs need them.
type autoStyles struct {
	pre   string // before every name made (patching: a fresh prefix)
	names map[string]string
	xml   []string
}

func newAutoStyles() *autoStyles { return &autoStyles{names: map[string]string{}} }

func (a *autoStyles) get(prefix, family, props string) string {
	key := family + "|" + props
	if n, ok := a.names[key]; ok {
		return n
	}
	n := fmt.Sprintf("%s%s%d", a.pre, prefix, len(a.xml)+1)
	a.names[key] = n
	a.xml = append(a.xml, fmt.Sprintf(`<style:style style:name="%s" style:family="%s">%s</style:style>`, n, family, props))
	return n
}

// textStyle is the text style of a run's look ("" for plain text).
func (w *writer) textStyle(r slides.Run, size float64) string {
	var p []string
	for _, f := range []struct {
		on   bool
		prop string
	}{{r.Bold, `fo:font-weight="bold"`}, {r.Italic, `fo:font-style="italic"`},
		{r.Underline, `style:text-underline-style="solid" style:text-underline-width="auto" style:text-underline-color="font-color"`},
		{r.Strike, `style:text-line-through-style="solid"`}, {r.Sup && !r.Note, `style:text-position="super 58%"`}, {r.Note, fmt.Sprintf(`style:text-position="%d%% 58%%"`, slides.NoteRaise)}, {r.Sub, `style:text-position="sub 58%"`},
		{r.Code, `fo:font-family="'Courier New'" style:font-family-generic="modern" style:font-pitch="fixed"`}, {size > 0, fmt.Sprintf(`fo:font-size="%gpt"`, size)}} {
		if f.on {
			p = append(p, f.prop)
		}
	}
	if len(p) == 0 {
		return ""
	}
	return w.auto.get("T", "text", `<style:text-properties `+strings.Join(p, " ")+`/>`)
}

// paraStyle is a paragraph style for an alignment and a left margin.
func (w *writer) paraStyle(algn string, margin float64) string {
	var p []string
	if algn != "" {
		p = append(p, `fo:text-align="`+algn+`"`)
	}
	if margin > 0 {
		p = append(p, `fo:margin-left="`+cm(margin)+`"`)
	}
	if len(p) == 0 {
		return ""
	}
	return w.auto.get("P", "paragraph", `<style:paragraph-properties `+strings.Join(p, " ")+`/>`)
}

// indent is a list level's indent in points.
const indent = 27

// listStyles are the bullet, number and plain list styles (their names
// after pre), and the extra ones (listStyle: a numbering or a bullet of
// their own); those used only when used is not nil.
func listStyles(pre string, used func(name string) bool, extra []string) string {
	var x strings.Builder
	for _, kind := range append([]string{"L0", "L1", "L2"}, extra...) {
		if used != nil && !used(pre+kind) {
			continue
		}
		x.WriteString(`<text:list-style style:name="` + pre + kind + `">`)
		for l := 1; l <= 9; l++ {
			props := fmt.Sprintf(`<style:list-level-properties text:space-before="%s" text:min-label-width="%s"/>`, cm(indent*float64(l-1)), cm(indent))
			switch {
			case kind == "L0":
				props = fmt.Sprintf(`<style:list-level-properties text:space-before="%s" text:min-label-width="0cm"/>`, cm(indent*float64(l-1)))
				fmt.Fprintf(&x, `<text:list-level-style-number text:level="%d" style:num-format="">%s</text:list-level-style-number>`, l, props)
			case strings.HasPrefix(kind, "L1"):
				char := "•"
				if l%2 == 0 {
					char = "–"
				}
				if r, err := strconv.ParseInt(strings.TrimPrefix(kind, "L1u"), 16, 32); err == nil && kind != "L1" {
					char = string(rune(r))
				}
				fmt.Fprintf(&x, `<text:list-level-style-bullet text:level="%d" text:bullet-char="%s">%s</text:list-level-style-bullet>`, l, esc(char), props)
			default: // L2, or L2 with a numbering and a marker: L2aP is "a)"
				format, prefix, suffix := "1", "", "."
				if len(kind) == 4 {
					format = kind[2:3]
					switch kind[3] {
					case 'P':
						suffix = ")"
					case 'B':
						prefix, suffix = ` style:num-prefix="("`, ")"
					}
				}
				fmt.Fprintf(&x, `<text:list-level-style-number text:level="%d" style:num-format="%s"%s style:num-suffix="%s">%s</text:list-level-style-number>`, l, format, prefix, suffix, props)
			}
		}
		x.WriteString(`</text:list-style>`)
	}
	return x.String()
}

// content is content.xml.
func (w *writer) content(ss []slides.Slide) string {
	var pages strings.Builder
	for n, s := range ss {
		pw := &pageW{writer: w, n: n + 1}
		pages.WriteString(pw.page(s))
	}
	var x strings.Builder
	x.WriteString(xmlHead + `<office:document-content ` + ns + `>`)
	x.WriteString(`<office:font-face-decls><style:font-face style:name="` + esc(w.font) + `" svg:font-family="'` + esc(w.font) + `'"/></office:font-face-decls>`)
	x.WriteString(`<office:automatic-styles><style:style style:name="dp1" style:family="drawing-page"/>`)
	x.WriteString(`<style:style style:name="gr1" style:family="graphic"><style:graphic-properties draw:stroke="none" draw:fill="none" draw:textarea-vertical-align="top"/></style:style>`)
	x.WriteString(listStyles("", nil, w.lists))
	x.WriteString(strings.Join(w.auto.xml, ""))
	x.WriteString(`</office:automatic-styles><office:body><office:presentation>`)
	x.WriteString(pages.String())
	x.WriteString(`</office:presentation></office:body></office:document-content>`)
	return x.String()
}

// pageW writes one draw:page.
type pageW struct {
	*writer
	n      int
	ids    int
	builds map[int][]string // step → xml:ids to show
	// styleFor, when set, is the text:style-name a list at a level gets
	// ("" none: it takes its outer list's); pOpen, when set, is the start
	// tag of a paragraph that needs no attributes of its own (patching:
	// the looks of the element a block replaces)
	styleFor func(level int, pa slides.Para) string
	pOpen    string
}

func (p *pageW) id() string { p.ids++; return fmt.Sprintf("%ss%de%d", p.pre, p.n, p.ids) }

func (p *pageW) build(step int, id string) {
	if step > 0 {
		p.builds[step] = append(p.builds[step], id)
	}
}

func (p *pageW) page(s slides.Slide) string {
	p.builds = map[int][]string{}
	master := slides.MasterOf(p.l, s.Master)
	var x strings.Builder
	fmt.Fprintf(&x, `<draw:page draw:name="%s" draw:style-name="%sdp1" draw:master-page-name="%s">`, esc(p.pageName(p.n)), p.pre, p.masterName[master])
	tb, _ := slides.FrameBox(p.l, master, "title", p.w, p.h)
	bb, hasBody := slides.FrameBox(p.l, master, "body", p.w, p.h)
	if len(s.Title) > 0 {
		x.WriteString(p.titleFrame(master, tb, p.runs(s.Title, 0, slides.Para{})))
	}
	parts := slides.ByFrame(p.l, master, s)
	for i, part := range parts {
		box, has := bb, hasBody
		if part.Name != "body" {
			box, has = slides.FrameBox(p.l, master, part.Name, p.w, p.h)
		}
		p.frame(&x, master, part.Slide, box, has, i < len(parts)-1)
	}
	x.WriteString(p.animation())
	if len(s.Notes) > 0 {
		x.WriteString(p.notes(s))
	}
	x.WriteString(`</draw:page>`)
	return x.String()
}

// frame writes the part of a slide one body frame holds, arranged in
// its box: the first text in an outline placeholder (has: the master
// has the frame; a second column's is its second outline), the rest in
// frames of their own. keep: a later frame follows, so an empty
// placeholder stays to keep the outlines' order (the n-th outline is the
// n-th body frame).
func (p *pageW) frame(x *strings.Builder, master string, s slides.Slide, bb slides.Box, has, keep bool) {
	usedPh := !has
	for _, rg := range slides.Arrange(s, bb, p.bodySize) {
		switch {
		case rg.Picture != nil:
			x.WriteString(p.picture(rg))
		case rg.Table != nil:
			x.WriteString(p.table(rg))
		case !usedPh && !rg.Footnotes:
			usedPh = true
			x.WriteString(p.bodyFrame(master, rg.Box, rg.Paras))
		default:
			name := ""
			if rg.Footnotes {
				name = ` draw:name="` + slides.FootnotesName + `"`
			}
			fmt.Fprintf(x, `<draw:frame draw:style-name="%sgr1"%s %s><draw:text-box>%s</draw:text-box></draw:frame>`, p.pre, name, geom(rg.Box), p.paras(rg.Paras, true))
		}
	}
	if !usedPh && keep {
		class := "outline"
		if master == slides.TitleMaster {
			class = "subtitle"
		}
		fmt.Fprintf(x, `<draw:frame%s %s presentation:class="%s" presentation:placeholder="true"><draw:text-box/></draw:frame>`,
			p.styleAttr(master, class), geom(bb), class)
	}
}

// titleFrame is a title placeholder holding the title's runs.
func (p *pageW) titleFrame(master string, box slides.Box, runs string) string {
	return fmt.Sprintf(`<draw:frame%s %s presentation:class="title" presentation:user-transformed="true"><draw:text-box><text:p>%s</text:p></draw:text-box></draw:frame>`,
		p.styleAttr(master, "title"), geom(box), runs)
}

// bodyFrame is the master's body placeholder (outline; subtitle on the
// Title master) holding paragraphs.
func (p *pageW) bodyFrame(master string, box slides.Box, ps []slides.Para) string {
	class := "outline"
	if master == slides.TitleMaster {
		class = "subtitle"
	}
	return fmt.Sprintf(`<draw:frame%s %s presentation:class="%s" presentation:user-transformed="true"><draw:text-box>%s</draw:text-box></draw:frame>`,
		p.styleAttr(master, class), geom(box), class, p.paras(ps, class != "subtitle"))
}

// paras writes paragraphs; with lists, bullets and numbers as text:list
// nested by level, plain paragraphs in a list without labels.
func (p *pageW) paras(ps []slides.Para, lists bool) string {
	var x strings.Builder
	if !lists {
		for _, pa := range ps {
			x.WriteString(p.para(pa, ""))
		}
		return x.String()
	}
	for i := 0; i < len(ps); {
		i = p.list(&x, ps, i, 0)
	}
	return x.String()
}

// listStyle is the list style a paragraph's list takes: L0 none, L1
// bullets, L2 numbers "1.", and for a numbering or bullet of its own
// one more (L2aP "a)", L2IB "(I)", L1u27a2 "➢"), noted for listStyles.
func (p *pageW) listStyle(pa slides.Para) string {
	kind := map[string]string{"": "L0", "bullet": "L1", "number": "L2"}[pa.Bullet]
	switch {
	case pa.Bullet == "number" && (pa.Numbering != "" || pa.Marker == ")" || pa.Marker == "()"):
		kind += cmp.Or(pa.Numbering, "1") + map[string]string{")": "P", "()": "B"}[pa.Marker]
		if len(kind) == 3 {
			kind += "D"
		}
	case pa.Bullet == "bullet" && len([]rune(pa.Char)) == 1:
		kind += "u" + strconv.FormatInt(int64([]rune(pa.Char)[0]), 16)
	}
	if len(kind) > 2 && !slices.Contains(p.lists, kind) {
		p.lists = append(p.lists, kind)
	}
	return p.pre + kind
}

// list writes the paragraphs from i at level and deeper as one text:list;
// it returns where it stopped (a top-level paragraph of another kind
// starts a new list, and a plain top-level paragraph is a list of its
// own, so that every block is one element of the text box).
func (p *pageW) list(x *strings.Builder, ps []slides.Para, i, level int) int {
	style := p.listStyle(ps[i])
	switch {
	case p.styleFor == nil:
		fmt.Fprintf(x, `<text:list text:style-name="%s">`, style)
	case p.styleFor(level, ps[i]) == "":
		x.WriteString(`<text:list>`)
	default:
		fmt.Fprintf(x, `<text:list text:style-name="%s">`, esc(p.styleFor(level, ps[i])))
	}
	for first := true; i < len(ps) && ps[i].Level >= level; first = false {
		if ps[i].Level == level && (p.listStyle(ps[i]) != style || level == 0 && ps[i].Bullet == "" && !first) {
			break
		}
		x.WriteString(`<text:list-item`)
		if ps[i].Level == level && ps[i].Bullet == "number" && ps[i].Number > 1 && ps[i].Number == ps[i].Start {
			fmt.Fprintf(x, ` text:start-value="%d"`, ps[i].Number)
		}
		x.WriteString(`>`)
		if ps[i].Level == level {
			x.WriteString(p.para(ps[i], ""))
			i++
		}
		for i < len(ps) && ps[i].Level > level {
			i = p.list(x, ps, i, level+1)
		}
		x.WriteString(`</text:list-item>`)
	}
	x.WriteString(`</text:list>`)
	return i
}

// para is one text:p, with an xml:id when a build step shows it.
func (p *pageW) para(pa slides.Para, algn string) string {
	attrs := ""
	margin := 0.0
	if pa.Quote {
		margin = indent
	}
	if st := p.paraStyle(algn, margin); st != "" {
		attrs += ` text:style-name="` + st + `"`
	}
	if pa.Step > 0 {
		id := p.id()
		p.build(pa.Step, id)
		attrs += ` xml:id="` + id + `"`
	}
	size := 0.0
	switch {
	case pa.Small:
		size = p.bodySize * 0.6
	case pa.Code:
		size = p.bodySize * 0.85
	}
	open := `<text:p` + attrs + `>`
	if attrs == "" && p.pOpen != "" {
		open = p.pOpen
	}
	return open + p.runs(pa.Inlines, size, pa) + `</text:p>`
}

// runs writes inlines as spans and links.
func (p *pageW) runs(ins []model.Inline, size float64, pa slides.Para) string {
	var x strings.Builder
	space := true
	for _, r := range slides.Runs(ins, p.b) {
		if r.Break {
			x.WriteString(`<text:line-break/>`)
			space = true
			continue
		}
		r.Bold = r.Bold || pa.Heading
		r.Italic = r.Italic || pa.Quote
		r.Code = r.Code || pa.Code
		text := textRun(r.Text, &space)
		if r.Field == "page" {
			text = `<text:page-number>&lt;number&gt;</text:page-number>`
		}
		if st := p.textStyle(r, size); st != "" {
			text = `<text:span text:style-name="` + st + `">` + text + `</text:span>`
		}
		if r.URL != "" {
			text = `<text:a xlink:type="simple" xlink:href="` + esc(r.URL) + `">` + text + `</text:a>`
		}
		x.WriteString(text)
	}
	return x.String()
}

// picture fits a picture into its region, keeping its aspect: embedded
// when the bundle has it (any kind: ODF holds metafiles, SVM included),
// linked when it is named by a URL or a path the bundle lacks; a link it
// stood in wraps its frame.
func (p *pageW) picture(rg slides.Region) string {
	pic := *rg.Picture
	id := p.id()
	p.build(rg.Step, id)
	box := rg.Box
	href := ""
	if data, ext, ok := slides.PictureData(p.b, pic.URL); ok && !pic.Linked() {
		box = slides.Fit(box, data, ext)
		name, ok := p.pictures[pic.URL]
		if !ok {
			for k := len(p.pictures) + 1; name == "" || !p.freePart(name); k++ {
				name = fmt.Sprintf("Pictures/image%d.%s", k, ext)
			}
			p.pictures[pic.URL] = name
			p.picData[name] = data
		}
		href = `xlink:href="` + esc(name) + `" xlink:type="simple" xlink:show="embed" xlink:actuate="onLoad"`
	} else if pic.URL != "" {
		u := pic.URL
		if !strings.Contains(u, "://") && !strings.HasPrefix(u, "/") {
			u = "../" + u // a path beside the file: ODF names it from the package
		}
		href = `xlink:href="` + esc(u) + `" xlink:type="simple" xlink:show="embed" xlink:actuate="onLoad"`
	}
	desc := ""
	if pic.Text != "" {
		desc = `<svg:desc>` + esc(pic.Text) + `</svg:desc>`
	}
	frame := fmt.Sprintf(`<draw:frame draw:style-name="%sgr1" %s xml:id="%s"><draw:image %s><text:p/></draw:image>%s</draw:frame>`,
		p.pre, geom(box), id, href, desc)
	if rg.Link != "" {
		frame = `<draw:a xlink:type="simple" xlink:href="` + esc(rg.Link) + `">` + frame + `</draw:a>`
	}
	return frame
}

func (p *pageW) table(rg slides.Region) string {
	t := rg.Table
	cols := 0
	for _, r := range t.Rows {
		cols = max(cols, len(r))
	}
	if cols == 0 {
		return ""
	}
	id := p.id()
	p.build(rg.Step, id)
	size := min(p.bodySize, 18)
	h := min(size*1.9*float64(len(t.Rows)), rg.Box.H)
	box := rg.Box
	box.H = h
	var x strings.Builder
	fmt.Fprintf(&x, `<draw:frame draw:style-name="%sgr1" %s xml:id="%s"><table:table><table:table-column table:number-columns-repeated="%d"/>`, p.pre, geom(box), id, cols)
	for n, row := range t.Rows {
		if n == 0 && t.Header {
			x.WriteString(`<table:table-header-rows>`)
		}
		x.WriteString(`<table:table-row>`)
		for c := 0; c < cols; c++ {
			var cell []model.Inline
			if c < len(row) {
				cell = row[c]
			}
			algn := ""
			if c < len(t.Align) {
				algn = map[string]string{"left": "start", "center": "center", "right": "end"}[t.Align[c]]
			}
			attrs := ""
			if st := p.paraStyle(algn, 0); st != "" {
				attrs = ` text:style-name="` + st + `"`
			}
			fmt.Fprintf(&x, `<table:table-cell office:value-type="string"><text:p%s>%s</text:p></table:table-cell>`,
				attrs, p.runs(cell, size, slides.Para{Heading: n == 0 && t.Header}))
		}
		x.WriteString(`</table:table-row>`)
		if n == 0 && t.Header {
			x.WriteString(`</table:table-header-rows>`)
		}
	}
	x.WriteString(`</table:table></draw:frame>`)
	return x.String()
}

// animation is the page's builds: a click a step, each showing its
// paragraphs or shapes with the "appear" effect.
func (p *pageW) animation() string {
	steps := 0
	for k := range p.builds {
		steps = max(steps, k)
	}
	if steps == 0 {
		return ""
	}
	var x strings.Builder
	x.WriteString(`<anim:par presentation:node-type="timing-root"><anim:seq presentation:node-type="main-sequence">`)
	for k := 1; k <= steps; k++ {
		ids := p.builds[k]
		if len(ids) == 0 {
			continue
		}
		x.WriteString(`<anim:par smil:begin="next"><anim:par smil:begin="0s">`)
		for i, id := range ids {
			node := "on-click"
			if i > 0 {
				node = "with-previous"
			}
			fmt.Fprintf(&x, `<anim:par smil:begin="0s" smil:fill="hold" presentation:node-type="%s" presentation:preset-class="entrance" presentation:preset-id="ooo-entrance-appear">`+
				`<anim:set smil:begin="0s" smil:dur="0.001s" smil:fill="hold" smil:targetElement="%s" smil:attributeName="visibility" smil:to="visible"/></anim:par>`, node, id)
		}
		x.WriteString(`</anim:par></anim:par>`)
	}
	x.WriteString(`</anim:seq></anim:par>`)
	return x.String()
}

// notes is the page's speaker notes on a portrait notes page (A4).
func (p *pageW) notes(s slides.Slide) string {
	const pw = 595.28
	tw := pw - 2*56.7
	th := tw * p.h / p.w
	return fmt.Sprintf(`<presentation:notes draw:style-name="%sdp1"><draw:page-thumbnail draw:style-name="%sgr1" %s draw:page-number="%d" presentation:class="page"/>`+
		`<draw:frame%s %s presentation:class="notes" presentation:placeholder="false"><draw:text-box>%s</draw:text-box></draw:frame></presentation:notes>`,
		p.pre, p.pre, geom(slides.Box{X: 56.7, Y: 56.7, W: tw, H: th}), p.n, p.styleAttr(s.Master, "notes"),
		geom(slides.Box{X: 56.7, Y: 56.7 + th + 28, W: tw, H: 841.89 - th - 56.7*2 - 28}), p.notesParas(s.Notes))
}

// notesParas are the notes' paragraphs (at 12pt, without builds).
func (p *pageW) notesParas(notes []*model.Block) string {
	var paras strings.Builder
	saved := p.bodySize
	p.bodySize = 12
	for _, pa := range slides.Paras(notes) {
		pa.Step = 0
		paras.WriteString(p.para(pa, ""))
	}
	p.bodySize = saved
	return paras.String()
}
