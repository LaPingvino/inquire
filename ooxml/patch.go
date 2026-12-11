package ooxml

import (
	"bytes"
	"fmt"
	"io"
	"path"
	"regexp"
	"strconv"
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
	marks    []office.Prop // the custom properties the edit needs (office.PatchLeading)
	pkg      *office.Package
	r        *reader // the source read again, for templates
	idx      *office.Index
	els      []*office.Node
	cut      office.Body
	changed  map[string][]byte
	added    []office.Part
	newNotes map[string]string // footnote id → its rewritten element
	usedCom  map[int]bool
	// hostXML are the frames each host paragraph holds, as they now are;
	// hostDone the hosts written again with them
	hostXML  map[int]string
	hostDone map[int]bool
}

var (
	wIDRE     = regexp.MustCompile(`w:id="(-?\d+)"`)
	docPrIDRE = regexp.MustCompile(`<wp:docPr id="(\d+)"`)
)

func maxMatch(re *regexp.Regexp, data ...[]byte) int {
	m := 0
	for _, d := range data {
		for _, x := range re.FindAllSubmatch(d, -1) {
			if n, err := strconv.Atoi(string(x[1])); err == nil {
				m = max(m, n)
			}
		}
	}
	return m
}

func patch(b *bundle.Bundle, src []byte, idx *office.Index, out io.Writer) error {
	pkg, err := office.OpenPackage(src)
	if err != nil {
		return fmt.Errorf("docx passthrough: %w", err)
	}
	r := newReader(pkg, Options{Passthrough: true})
	if err = r.load(); err != nil {
		return err
	}
	doc, err := office.Parse(r.docData)
	if err != nil {
		return err
	}
	body := doc.Root().Child(W, "body")
	if body == nil {
		return fresh(b, out)
	}
	r.glueBookmarks(body)
	els := majors(body)
	if len(els) != idx.Elements {
		return fresh(b, out) // not the package the index was made for
	}
	p := &patcher{writer: newWriter(b), pkg: pkg, r: r, idx: idx, els: els, cut: office.CutBody(r.docData, els),
		changed: map[string][]byte{}, newNotes: map[string]string{}, usedCom: map[int]bool{},
		hostXML: map[int]string{}, hostDone: map[int]bool{}}
	p.setup()
	if len(idx.Frames) > 0 || bytes.Contains(r.docData, []byte("<v:textbox")) {
		r.body(body) // which frames the import read, where
		p.hostedNames = map[string]bool{}
		for _, fe := range idx.Frames {
			p.hostedNames[fe.Name] = true
		}
		for _, name := range r.unpatched {
			p.hostedNames[name] = true
		}
		p.hostedFramesXML()
	}
	var sect *office.Node
	if s := body.Elements(); len(s) > 0 && s[len(s)-1].Is(W, "sectPr") {
		sect = s[len(s)-1]
	}
	if hasRegions(b) {
		if p.hostedNames == nil {
			r.body(body) // the ids the import took, as it took them
		}
		p.patchRegions(sect)
	}
	text := p.body()
	if text != string(r.docData) {
		p.changed["word/document.xml"] = []byte(text)
	}
	if err := p.parts(); err != nil {
		return err
	}
	return pkg.Rewrite(out, p.changed, p.added)
}

func (p *patcher) read(part string) []byte {
	d, _ := p.pkg.Read(part)
	return d
}

// setup makes the writer add to the package's ids rather than restart
// them, and reuse its notes and comments.
func (p *patcher) setup() {
	w := p.writer
	w.docRels = readRels(p.read("word/_rels/document.xml.rels"), "rIdInq")
	w.noteRels = readRels(p.read("word/_rels/footnotes.xml.rels"), "rIdInq")
	w.cur = w.docRels
	_, next := readNumbering(p.read("word/numbering.xml"))
	w.num.next = next
	notes, comments := p.read("word/footnotes.xml"), p.read("word/comments.xml")
	w.nextID = maxMatch(wIDRE, p.r.docData, notes, comments) + 1
	w.nextNote = maxMatch(wIDRE, notes) + 1
	w.docPr = maxMatch(docPrIDRE, p.r.docData, notes) + 1
	w.fieldN = office.MaxNum(office.FieldNumRE, p.r.docData, notes, comments)
	w.quietIDs = map[string]bool{}
	for _, e := range p.idx.Blocks {
		if e.Made {
			w.quietIDs[e.ID] = true
		}
	}
	for _, name := range p.r.glueNames {
		w.quietIDs[name] = true // kept at body level, outside the paragraph
	}
	w.existing = map[string]bool{}
	for _, n := range p.pkg.Names() {
		w.existing[n] = true
	}
	w.reuseNote = p.reuseNote
	w.reuseComent = p.reuseComment
}

func (p *patcher) reuseNote(label string, bl *model.Block) (int, bool) {
	n, ok := p.idx.Notes[label]
	if !ok {
		return 0, false
	}
	id := atoi(n.ID)
	if bl != nil && noteHash(bl) != n.Hash {
		p.newNotes[n.ID] = p.footnote(id, bl)
	}
	return id, true
}

func (p *patcher) reuseComment(in *model.Inline) (int, bool) {
	h := commentHash(in)
	for _, c := range p.idx.Comments {
		id := atoi(c.ID)
		if c.Hash == h && !p.usedCom[id] {
			p.usedCom[id] = true
			return id, true
		}
	}
	return 0, false
}

// body is document.xml with the content's blocks: unchanged ones as
// their original bytes, changed ones over their original elements, new
// ones fresh.
func (p *patcher) body() string {
	return office.Reassemble(p.cut, p.idx.Sub("", p.idx.Elements), p.b.Doc.Blocks, unitsOf,
		func(u unit) string { return key(u, p.b) },
		func(u unit, slot int) string {
			if slot < 0 {
				return p.unitXML(u, nil)
			}
			return p.withHosted(p.unitXML(u, p.tmplFor(p.els[slot])), slot)
		})
}

// tmplFor is an original element as a template, with what the import
// made of it.
func (p *patcher) tmplFor(e *office.Node) *tmpl {
	t := &tmpl{n: e, src: p.r.docData}
	switch {
	case e.Is(W, "p"):
		it := p.r.paragraph(e)
		t.kind, t.level, t.depth, t.class, t.item = it.block.Kind, it.block.Level, it.level, it.block.Attr.Style(), it.kind == "li"
		t.direct = directKey(it.block.Attr)
	case e.Is(W, "tbl"):
		if it, ok := p.r.table(e); ok {
			t.kind = model.Table
			for _, row := range it.block.Rows {
				var cells []string
				for _, c := range row {
					cells = append(cells, djot.WriteInlines(c))
				}
				t.rows = append(t.rows, cells)
			}
		}
	}
	return t
}

// parts patches the parts around the body that the new content needs.
func (p *patcher) parts() error {
	ct := string(p.read("[Content_Types].xml"))
	ct0 := ct
	if len(p.num.nums) > 0 {
		ct = p.patchPart("word/numbering.xml", p.num.patch, p.num.xml, relNumbering, ct)
	}
	if len(p.noteList) > 0 || len(p.newNotes) > 0 {
		ct = p.patchPart("word/footnotes.xml", p.patchNotes, p.footnotesXML, relNotes, ct)
	}
	if len(p.comments) > 0 {
		ct = p.patchPart("word/comments.xml", func(orig []byte) []byte {
			return insertBefore(orig, "</w:comments>", strings.Join(p.comments, ""))
		}, func() []byte { return commentsXML(p.comments) }, relComments, ct)
	}
	for _, m := range p.mediaParts {
		p.added = append(p.added, m)
		ext := strings.TrimPrefix(path.Ext(m.Name), ".")
		if !strings.Contains(strings.ToLower(ct), `extension="`+strings.ToLower(ext)+`"`) {
			ct = insertString(ct, "</Types>", fmt.Sprintf(`<Default Extension="%s" ContentType="%s"/>`, ext, mediaType(ext)))
		}
	}
	if st := p.patchMeta(p.patchStyles()); st != nil {
		p.changed["word/styles.xml"] = st
	}
	if len(p.marks) > 0 {
		ct = p.patchCustom(ct)
	}
	p.patchRels("word/_rels/document.xml.rels", p.docRels)
	p.patchRels("word/_rels/footnotes.xml.rels", p.noteRels)
	if ct != ct0 {
		p.changed["[Content_Types].xml"] = []byte(ct)
	}
	return nil
}

func (p *patcher) patchRels(part string, r *rels) {
	if len(r.added) == 0 {
		return
	}
	if p.pkg.Has(part) {
		p.changed[part] = r.patch(p.read(part))
	} else {
		p.added = append(p.added, office.Part{Name: part, Data: r.xml()})
	}
}

// patchPart patches a part, or adds it (with its relationship and content
// type) when the package lacks it; it returns the content types.
func (p *patcher) patchPart(part string, patchFn func([]byte) []byte, freshFn func() []byte, relType, ct string) string {
	if p.pkg.Has(part) {
		p.changed[part] = patchFn(p.read(part))
		return ct
	}
	p.added = append(p.added, office.Part{Name: part, Data: freshFn()})
	p.docRels.id(relType, strings.TrimPrefix(part, "word/"), false)
	over := contentTypes([]string{part})
	s := string(over)
	i := strings.Index(s, "<Override")
	j := strings.Index(s, "</Types>")
	return insertString(ct, "</Types>", s[i:j])
}

// patchNotes rewrites changed notes in place and adds new ones.
func (p *patcher) patchNotes(orig []byte) []byte {
	s := string(orig)
	if len(p.newNotes) > 0 {
		t, err := office.Parse(orig)
		if err == nil && t.Root() != nil {
			for _, n := range t.Root().Children(W, "footnote") {
				if x, ok := p.newNotes[n.Get(W, "id")]; ok {
					s = strings.Replace(s, string(orig[n.Start:n.End]), x, 1)
				}
			}
		}
	}
	var add strings.Builder
	for _, l := range p.noteList {
		add.WriteString(p.noteXML[l])
	}
	return []byte(insertString(s, "</w:footnotes>", add.String()))
}

// insertString puts add before the closing tag "before" of the root
// element, opening a root written as an empty element first.
func insertString(s, before, add string) string {
	if add == "" {
		return s
	}
	i := strings.LastIndex(s, before)
	if i < 0 {
		t, err := office.Parse([]byte(s))
		if err != nil || t.Root() == nil || !strings.HasSuffix(s[:t.Root().End], "/>") {
			return s
		}
		end := t.Root().End
		return s[:end-2] + ">" + add + before + s[end:]
	}
	return s[:i] + add + s[i:]
}

func insertBefore(orig []byte, before, add string) []byte {
	return []byte(insertString(string(orig), before, add))
}

// patchStyles rewrites the styles styles.toml changed and adds those the
// new content uses that the package lacks; nil when nothing changed.
func (p *patcher) patchStyles() []byte {
	orig := p.read("word/styles.xml")
	t, err := office.Parse(orig)
	if err != nil || t.Root() == nil {
		return nil
	}
	s := string(orig)
	defined := map[string]bool{}
	for _, el := range t.Root().Children(W, "style") {
		fam := map[string]string{"paragraph": style.Paragraph, "character": style.Character, "table": style.Table}[el.Get(W, "type")]
		id := office.StyleName(el.Get(W, "styleId"))
		defined[fam+"/"+id] = true
		h, ok := p.idx.Styles[fam+"/"+id]
		cur := p.sheet.Get(fam, id)
		if (!ok || cur == nil || propsHash(cur) == h) &&
			(fam != style.Paragraph || !office.LeadingLineChanged(p.r.sheet, p.sheet, id)) {
			continue
		}
		if fam == style.Paragraph {
			lineOnly := ok && office.LineOnly(p.r.sheet.Get(fam, id), cur, h, propsHash)
			cur = office.PatchLeading(p.r.sheet, p.sheet, p.r.props, id, cur, &p.marks)
			if lineOnly { // its line only: changed in place, all else kept
				was := string(orig[el.Start:el.End])
				s = strings.Replace(s, was, docxLine(was, cur), 1)
				continue
			}
		}
		x := styleXML(fam, id, cur, el.Get(W, "default") == "1", el.Child(W, "name").Get(W, "val"))
		s = strings.Replace(s, string(orig[el.Start:el.End]), x, 1)
	}
	var add strings.Builder
	for _, k := range p.missingStyles(defined) {
		fam, name, _ := strings.Cut(k, "/")
		if pr := p.sheet.Get(fam, name); pr != nil {
			if fam == style.Paragraph {
				pr = office.PatchLeading(p.r.sheet, p.sheet, p.r.props, name, pr, &p.marks)
			}
			add.WriteString(styleXML(fam, name, pr, false, displayNames[name]))
		}
	}
	for _, n := range []string{"Hyperlink", "FootnoteReference"} {
		if p.usedStyles["character/"+n] && !defined["character/"+n] {
			add.WriteString(plumbingXML[n])
		}
	}
	s = insertString(s, "</w:styles>", add.String())
	if s == string(orig) {
		return nil
	}
	return []byte(s)
}

// missingStyles are the used (and styles.toml's own) styles the package
// does not define, with the styles they are based on.
func (p *patcher) missingStyles(defined map[string]bool) []string {
	want := map[string]bool{}
	for k := range p.usedStyles {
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

// patchCustom sets the custom properties the edit needs (p.marks) in
// docProps/custom.xml, or adds the part (with its relationship and
// content type); it returns the content types.
func (p *patcher) patchCustom(ct string) string {
	const part = "docProps/custom.xml"
	if p.pkg.Has(part) {
		p.changed[part] = []byte(withCustomProps(string(p.read(part)), p.marks))
		return ct
	}
	p.added = append(p.added, office.Part{Name: part, Data: customXML(p.marks)})
	r := readRels(p.read("_rels/.rels"), "rIdInq")
	r.id(relCustom, part, false)
	p.patchRels("_rels/.rels", r)
	s := string(contentTypes([]string{part}))
	i, j := strings.Index(s, "<Override"), strings.Index(s, "</Types>")
	return insertString(ct, "</Types>", s[i:j])
}

var pidRE = regexp.MustCompile(`\bpid="(\d+)"`)

// withCustomProps is docProps/custom.xml with the properties props set
// (each replacing one of its name, else added after the last).
func withCustomProps(s string, props []office.Prop) string {
	pid := 1
	for _, m := range pidRE.FindAllStringSubmatch(s, -1) {
		if n, err := strconv.Atoi(m[1]); err == nil {
			pid = max(pid, n)
		}
	}
	for _, pr := range props {
		re := regexp.MustCompile(`(<property\b[^>]*\bname="` + regexp.QuoteMeta(office.Attr(pr.Name)) + `"[^>]*>)[\s\S]*?</property>`)
		if re.MatchString(s) {
			s = re.ReplaceAllString(s, "${1}<vt:lpwstr>"+strings.ReplaceAll(office.Esc(pr.Value), "$", "$$")+"</vt:lpwstr></property>")
			continue
		}
		pid++
		s = insertString(s, "</Properties>", fmt.Sprintf(`<property fmtid="{D5CDD505-2E9C-101B-9397-08002B2CF9AE}" pid="%d" name="%s">`+
			`<vt:lpwstr>%s</vt:lpwstr></property>`, pid, office.Attr(pr.Name), office.Esc(pr.Value)))
	}
	return s
}

var (
	lineAttrRE = regexp.MustCompile(`\s+w:line(Rule)?="[^"]*"`)
	spacingRE  = regexp.MustCompile(`<w:spacing\b[^>]*?/>`)
	// pPrAfterSpacing are the w:pPr children that come after w:spacing
	pPrAfterSpacing = regexp.MustCompile(`<w:(ind|contextualSpacing|mirrorIndents|suppressOverlap|jc|textDirection|textAlignment|` +
		`textboxTightWrap|outlineLvl|divId|cnfStyle|rPr|sectPr|pPrChange)\b|</w:pPr>`)
	// styleAfterPPr are the w:style children that come after w:pPr
	styleAfterPPr = regexp.MustCompile(`<w:(rPr|tblPr|trPr|tcPr|tblStylePr)\b|</w:style>`)
)

// docxLine is a w:style element with its line set to p's (w:spacing's
// w:line and w:lineRule, the element made when missing), every other
// element and attribute as it was.
func docxLine(x string, p *style.Props) string {
	line := lineSpacing(p)
	if m := spacingRE.FindStringIndex(x); m != nil {
		const open = "<w:spacing"
		sp := lineAttrRE.ReplaceAllString(x[m[0]+len(open):m[1]], "")
		if line != "" {
			sp = " " + line + sp
		}
		return x[:m[0]] + open + sp + x[m[1]:]
	}
	if line == "" {
		return x
	}
	sp := "<w:spacing " + line + "/>"
	if i := strings.Index(x, "<w:pPr/>"); i >= 0 {
		return x[:i] + "<w:pPr>" + sp + "</w:pPr>" + x[i+len("<w:pPr/>"):]
	}
	if i := strings.Index(x, "<w:pPr>"); i >= 0 {
		j := i + len("<w:pPr>")
		if m := pPrAfterSpacing.FindStringIndex(x[j:]); m != nil {
			return x[:j+m[0]] + sp + x[j+m[0]:]
		}
	}
	if m := styleAfterPPr.FindStringIndex(x); m != nil {
		return x[:m[0]] + "<w:pPr>" + sp + "</w:pPr>" + x[m[0]:]
	}
	return x
}
