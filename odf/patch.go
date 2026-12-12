package odf

import (
	"fmt"
	"io"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/style"
)

// patcher is an export over the imported package (docs/DESIGN.md §7).
type patcher struct {
	*writer
	warn    func(loss string) // hears what the patch loses (a style written anew)
	marks   []office.Prop     // the custom properties the edit needs (office.PatchLeading)
	pkg     *office.Package
	r       *reader
	idx     *office.Index
	els     []*office.Node
	changed map[string][]byte
	added   []office.Part
	// hostXML are the frames each host element holds, as they now are;
	// hostDone the hosts written again with them
	hostXML  map[int]string
	hostDone map[int]bool
}

//nolint:gocyclo // one step of the patch after another
func patch(b *bundle.Bundle, src []byte, idx *office.Index, out io.Writer, warn func(string)) error {
	pkg, err := office.OpenPackage(src)
	if err != nil {
		return fmt.Errorf("odt passthrough: %w", err)
	}
	r := newReader(pkg, Options{Passthrough: true})
	text, err := r.load()
	if err != nil {
		return err
	}
	els := majors(text)
	if len(els) != idx.Elements {
		return fresh(b, out) // not the package the index was made for
	}
	b, colorProps := office.ColorsOut(b)
	p := &patcher{marks: colorProps, warn: office.Warner(warn), writer: newWriter(b), pkg: pkg,
		r: r, idx: idx, els: els, changed: map[string][]byte{},
		hostXML: map[int]string{}, hostDone: map[int]bool{}}
	p.picOf = r.pictureOf
	p.keepRegions = true
	if r.stdNormal {
		p.stdNormal = true
	}
	if len(idx.Frames) > 0 {
		r.opt.Passthrough = true
		r.body(text) // which frames the import read, where
		p.hostedNames = map[string]bool{}
		for _, fe := range idx.Frames {
			if fe.Host >= 0 {
				p.hostedNames[fe.Name] = true
			}
		}
		for _, name := range r.unpatched {
			p.hostedNames[name] = true
		}
		p.frameOver = p.frameXML
	}
	styles, _ := pkg.Read("styles.xml")
	p.prefix = office.FreshPrefix(r.content, styles)
	p.fieldN = office.MaxNum(office.FieldNumRE, r.content)
	for _, e := range idx.Blocks {
		if e.Made {
			p.quietIDs[e.ID] = true
		}
	}
	for _, n := range pkg.Names() {
		p.existing[n] = true
	}
	cut := office.CutBody(r.content, els)
	p.hostedFramesXML(&cut, b.Doc.Blocks)
	content := office.Reassemble(cut, idx.Sub("", idx.Elements), b.Doc.Blocks, unitsOf,
		func(u unit) string { return key(u, b, p.notes) },
		func(u unit, slot int) string {
			if slot < 0 {
				return p.unitXML(u, nil)
			}
			return p.withHosted(p.unitXML(u, p.tmplFor(els[slot])), slot)
		})
	if _, err := office.Parse([]byte(content)); err != nil {
		return fresh(b, out) // an edit took a section's start or end tag with it
	}
	content = plainZ(p.withAutoStyles(content))
	content = p.withChanges(content)
	if content != string(r.content) {
		p.changed["content.xml"] = []byte(content)
	}
	if st := p.patchMeta(p.patchStyles()); st != nil {
		p.changed["styles.xml"] = st
	}
	if len(p.marks) > 0 {
		meta, ok := p.changed["meta.xml"]
		if !ok {
			meta, _ = pkg.Read("meta.xml")
		}
		if m := withUserDefined(string(meta), p.marks); m != "" {
			p.changed["meta.xml"] = []byte(m)
		}
	}
	if len(p.newMedia) > 0 {
		p.added = append(p.added, p.newMedia...)
		m, _ := pkg.Read("META-INF/manifest.xml")
		var add strings.Builder
		for _, part := range p.newMedia {
			add.WriteString(manifestEntry(part.Name))
		}
		p.changed["META-INF/manifest.xml"] = []byte(insertString(string(m), "</manifest:manifest>", add.String()))
	}
	return pkg.Rewrite(out, p.changed, p.added)
}

// tmplFor is an original element as a template, with what the import
// made of it.
func (p *patcher) tmplFor(e *office.Node) *tmpl {
	t := &tmpl{n: e, src: p.r.content}
	switch {
	case e.Is(Text, "p"), e.Is(Text, "h"):
		it := p.r.paragraph(e)
		t.kind, t.level, t.class, t.direct = it.block.Kind, it.block.Level, it.block.Attr.Style(), directKey(it.block.Attr)
	case e.Is(Text, "list"):
		t.kind = model.List
		t.paras = listParas(e)
	case e.Is(Table, "table"):
		rows, _, _ := rowsOf(e)
		t.kind, t.rows = model.Table, rows
		for _, tr := range rows {
			var cells []string
			for _, tc := range tr.Elements() {
				if ps, ok := p.r.cell(tc); ok {
					cells = append(cells, djot.WriteInlines(ps.inlines()))
				}
			}
			t.cells = append(t.cells, cells)
		}
	}
	return t
}

// listParas are a list's paragraphs in document order.
func listParas(l *office.Node) []*office.Node {
	var out []*office.Node
	for _, li := range l.Elements() {
		for _, c := range li.Elements() {
			switch {
			case c.Is(Text, "p"), c.Is(Text, "h"):
				out = append(out, c)
			case c.Is(Text, "list"):
				out = append(out, listParas(c)...)
			}
		}
	}
	return out
}

// insertString puts add before the closing tag "before" of the root
// element ("" when it is not there).
func insertString(s, before, add string) string {
	if add == "" {
		return s
	}
	i := strings.LastIndex(s, before)
	if i < 0 {
		return s
	}
	return s[:i] + add + s[i:]
}

// withAutoStyles adds the automatic styles new content uses.
func (p *patcher) withAutoStyles(s string) string {
	if len(p.autoXML) == 0 {
		return s
	}
	add := strings.Join(p.autoXML, "")
	if i := strings.Index(s, "</office:automatic-styles>"); i >= 0 {
		return s[:i] + add + s[i:]
	}
	if i := strings.Index(s, "<office:automatic-styles/>"); i >= 0 {
		return s[:i] + "<office:automatic-styles>" + add + "</office:automatic-styles>" + s[i+len("<office:automatic-styles/>"):]
	}
	if i := strings.Index(s, "<office:body"); i >= 0 {
		return s[:i] + "<office:automatic-styles>" + add + "</office:automatic-styles>" + s[i:]
	}
	return s
}

// withChanges adds the tracked changes new content makes.
func (p *patcher) withChanges(s string) string {
	if len(p.changes) == 0 {
		return s
	}
	add := strings.Join(p.changes, "")
	if i := strings.Index(s, "</text:tracked-changes>"); i >= 0 {
		return s[:i] + add + s[i:]
	}
	i := strings.Index(s, "<office:text")
	if i < 0 {
		return s
	}
	j := i + strings.IndexByte(s[i:], '>') + 1
	return s[:j] + "<text:tracked-changes>" + add + "</text:tracked-changes>" + s[j:]
}

// patchStyles rewrites the styles styles.toml changed and adds those the
// new content uses that the package lacks; nil when nothing changed.
func (p *patcher) patchStyles() []byte {
	orig, err := p.pkg.Read("styles.xml")
	if err != nil {
		return nil
	}
	t, err := office.Parse(orig)
	if err != nil || t.Root() == nil {
		return nil
	}
	p.tableStylesEdited()
	s := string(orig)
	prefixed := strings.Contains(s, `xmlns:fo="`+FO+`"`) && strings.Contains(s, `xmlns:style="`+Style+`"`)
	defined := map[string]bool{}
	for _, el := range t.Root().Path(Office, "styles").Children(Style, "style") {
		fam := map[string]string{"paragraph": style.Paragraph, "text": style.Character, "table": style.Table}[el.Get(Style, "family")]
		name := p.r.styleName(fam, el.Get(Style, "name"))
		defined[fam+"/"+name] = true
		if fam == style.Table {
			continue // (said by tableStylesEdited)
		}
		h, ok := p.idx.Styles[fam+"/"+name]
		cur := p.sheet.Get(fam, name)
		if !ok && cur != nil && fam != "" && propsHash(cur) != propsHash(p.r.sheet.Get(fam, name)) {
			p.warn("style " + name + " is edited but not written: the file's style is not one InQuire read")
			continue
		}
		if (!ok || cur == nil || propsHash(cur) == h) &&
			(fam != style.Paragraph || !office.LeadingLineChanged(p.r.sheet, p.sheet, name)) {
			continue
		}
		if fam == style.Paragraph {
			cur = office.PatchLeading(p.r.sheet, p.sheet, p.r.props, name, cur, &p.marks)
		}
		was := string(orig[el.Start:el.End])
		x, lost := patchStyle(was, fam, p.r.sheet.Get(fam, name), cur, p.xname) // in place, all else in it kept
		if !prefixed {
			lost = append(lost, "a file whose fo: and style: prefixes are not the usual ones")
		}
		if len(lost) > 0 {
			x = styleXML(fam, name, cur, el.Get(Style, "display-name"), p.xname)
			p.warn(office.StyleRewritten(name, lost))
		}
		s = strings.Replace(s, was, x, 1)
	}
	var add strings.Builder
	for _, k := range p.missingStyles(defined) {
		fam, name, _ := strings.Cut(k, "/")
		if pr := p.sheet.Get(fam, name); pr != nil {
			if fam == style.Paragraph {
				pr = office.PatchLeading(p.r.sheet, p.sheet, p.r.props, name, pr, &p.marks)
			}
			add.WriteString(styleXML(fam, name, pr, displayNames[name], p.xname))
		}
	}
	if p.used["paragraph/HorizontalLine"] && !defined["paragraph/HorizontalLine"] {
		add.WriteString(extraStyles)
	}
	for _, g := range *p.gradients { // (a frame's gradient background, named for what it is: once)
		if name := gradientNameRE.FindString(g); !strings.Contains(s, name) {
			add.WriteString(g)
		}
	}
	s = insertString(s, "</office:styles>", add.String())
	if s == string(orig) {
		return nil
	}
	return []byte(s)
}

func (p *patcher) missingStyles(defined map[string]bool) []string {
	want := map[string]bool{}
	for k := range p.used {
		want[k] = true
	}
	for fam, names := range p.sheet.Own {
		for n := range names {
			want[fam+"/"+n] = true
		}
	}
	var out []string
	seen := map[string]bool{}
	for _, k := range sortedKeys(want) {
		fam, name, _ := strings.Cut(k, "/")
		for _, n := range p.sheet.Chain(fam, name) {
			kk := fam + "/" + n
			if !defined[kk] && !seen[kk] && !plumbing[n] {
				seen[kk] = true
				out = append(out, kk)
			}
		}
	}
	return out
}

// tableStylesEdited says the table styles an edit changed: an ODT keeps
// a table style's look (its borders, its header row's bold) on each
// table, so a patch gives it only to the tables it writes anew; the
// others keep the old look.
func (p *patcher) tableStylesEdited() {
	for _, n := range p.sheet.Names(style.Table) {
		if propsHash(p.sheet.Get(style.Table, n)) != propsHash(p.r.sheet.Get(style.Table, n)) {
			p.warn("table style " + n + " is edited, but an ODT keeps a table style's look on each table: " +
				"the tables the edit did not touch keep their old look")
		}
	}
}
