package slots

import (
	"bytes"
	"fmt"
	"image"
	_ "image/gif"  // pictures poured into a picture control
	_ "image/jpeg" // pictures poured into a picture control
	_ "image/png"  // pictures poured into a picture control
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/odf"
)

// partEdit is the edits to one part of a package: elements replaced.
type partEdit struct {
	src  []byte
	root *office.Node
	at   map[int]*office.Node
	repl map[*office.Node]string
}

func newPartEdit(src []byte) (*partEdit, error) {
	root, err := office.Parse(src)
	if err != nil {
		return nil, err
	}
	pe := &partEdit{src: src, root: root, at: map[int]*office.Node{}, repl: map[*office.Node]string{}}
	var walk func(*office.Node)
	walk = func(n *office.Node) {
		for _, k := range n.Elements() {
			if _, ok := pe.at[k.Start]; !ok {
				pe.at[k.Start] = k
			}
			walk(k)
		}
	}
	walk(root)
	return pe, nil
}

func (pe *partEdit) bytes() []byte {
	if len(pe.repl) == 0 {
		return pe.src
	}
	return []byte(office.Splice(pe.src, pe.root, pe.repl))
}

func (pe *partEdit) text(n *office.Node) string { return string(pe.src[n.Start:n.End]) }

// pkgEdit is the edits to a package: parts changed, parts added.
type pkgEdit struct {
	pkg   *office.Package
	parts map[string]*partEdit
	added []office.Part
	raw   map[string][]byte // parts rewritten whole (relationships, content types)
}

func (e *pkgEdit) part(name string) (*partEdit, error) {
	if pe, ok := e.parts[name]; ok {
		return pe, nil
	}
	d, err := e.read(name)
	if err != nil {
		return nil, err
	}
	pe, err := newPartEdit(d)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	e.parts[name] = pe
	return pe, nil
}

func (e *pkgEdit) read(name string) ([]byte, error) {
	if d, ok := e.raw[name]; ok {
		return d, nil
	}
	return e.pkg.Read(name)
}

func (e *pkgEdit) has(name string) bool {
	if e.pkg.Has(name) {
		return true
	}
	for _, a := range e.added {
		if a.Name == name {
			return true
		}
	}
	return false
}

func (e *pkgEdit) write() ([]byte, error) {
	changed := map[string][]byte{}
	for name, pe := range e.parts {
		if len(pe.repl) > 0 {
			changed[name] = pe.bytes()
		}
	}
	for name, d := range e.raw {
		changed[name] = d
	}
	if len(changed) == 0 && len(e.added) == 0 {
		return nil, nil
	}
	for name, d := range changed {
		if err := office.WellFormed(d); err != nil {
			return nil, fmt.Errorf("merge: %s came out malformed: %w", name, err)
		}
	}
	var buf bytes.Buffer
	if err := e.pkg.Rewrite(&buf, changed, e.added); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// phase2 fills the slots that live in the package's XML.
func (m *merger) phase2(data []byte, content *bundle.Bundle) ([]byte, error) {
	if len(m.xml) == 0 {
		return data, nil
	}
	pkg, err := office.OpenPackage(data)
	if err != nil {
		return nil, err
	}
	e := &pkgEdit{pkg: pkg, parts: map[string]*partEdit{}, raw: map[string][]byte{}}
	for i := range m.s.Slots {
		sl := &m.s.Slots[i]
		us := m.xml[sl.ID]
		if len(us) == 0 {
			continue
		}
		if why := m.fillXML(e, sl, us, content); why != "" {
			m.unplace(sl.ID, why)
		}
	}
	out, err := e.write()
	if err != nil || out == nil {
		return data, err
	}
	return out, nil
}

// unplace takes a slot's placement back: its content had nowhere to go
// after all.
func (m *merger) unplace(id, why string) {
	for i, p := range m.rep.Placed {
		if p.Slot == id {
			m.rep.Homeless = append(m.rep.Homeless, p.From...)
			m.rep.Placed = append(m.rep.Placed[:i], m.rep.Placed[i+1:]...)
			break
		}
	}
	if sl := m.s.Slot(id); sl != nil {
		m.rep.Left = append(m.rep.Left, fmt.Sprintf("%s (%s, %s: %q)", sl.ID, sl.Role, sl.Filler, preview(sl.Text)))
	}
	m.rep.note("%s: not filled: %s", id, why)
}

// fillXML fills one slot in the package's XML; a reason when it cannot.
func (m *merger) fillXML(e *pkgEdit, sl *Slot, us []Unit, content *bundle.Bundle) string {
	if sl.at.Kind == "" {
		return "InQuire does not write into this part yet (" + sl.Part + ")"
	}
	pe, err := e.part(sl.Part)
	if err != nil {
		return err.Error()
	}
	n := pe.at[sl.at.Pos]
	if n == nil {
		return "its element was not found again"
	}
	lost := func(what string) { m.rep.note("%s: %s cannot stand here: left out", sl.ID, what) }
	switch sl.at.Kind {
	case "sdt":
		if n.Path(w, "sdtPr", "picture") != nil {
			return m.fillPicture(e, pe, sl, n, us, content)
		}
		pe.repl[n] = fillControl(pe, n, allParas(us), m.values, lost)
	case "cell":
		if n.Is(odf.Table, "table-cell") {
			pe.repl[n] = fillODFCell(pe, n, allParas(us))
			return ""
		}
		pe.repl[n] = fillCell(pe, n, allParas(us), m.values, lost)
	case "para":
		pe.repl[n] = fillPara(pe, n, joined(allParas(us)), m.values, lost)
	case "label":
		pe.repl[n] = fillLabel(pe, n, joined(allParas(us)), m.values, lost)
	case "odfph":
		pe.repl[n] = odfText(allParas(us))
	case "sp":
		if sl.Filler == Picture {
			return m.fillShapePicture(e, pe, sl, n, us, content)
		}
		pe.repl[n] = fillShape(pe, n, allParas(us))
	default:
		return "no way to fill a " + sl.at.Kind
	}
	return ""
}

// controlStart is a content control's start, its sdtPr without
// showingPlcHdr (it shows its content now), up to its sdtContent.
func controlStart(pe *partEdit, sdt *office.Node) (head, tail string, content *office.Node) {
	content = sdt.Child(w, "sdtContent")
	if content == nil {
		return "", "", nil
	}
	pr := sdt.Child(w, "sdtPr")
	var b strings.Builder
	b.Write(pe.src[sdt.Start:content.Start])
	h := b.String()
	if pr != nil {
		if sp := pr.Child(w, "showingPlcHdr"); sp != nil {
			h = string(pe.src[sdt.Start:sp.Start]) + string(pe.src[sp.End:content.Start])
		}
	}
	return h, string(pe.src[content.End:sdt.End]), content
}

// fillControl is a content control filled: its runs (an inline control)
// or its paragraphs (a block one) the new text's, in the look of its
// first run with the placeholder's look taken off.
func fillControl(pe *partEdit, sdt *office.Node, paras [][]model.Inline, values map[string]string, lost func(string)) string {
	head, tail, content := controlStart(pe, sdt)
	if content == nil {
		return pe.text(sdt)
	}
	inner := ""
	if p := content.Child(w, "p"); p != nil { // a block control: paragraphs
		pPr := ""
		if pp := p.Child(w, "pPr"); pp != nil {
			pPr = pe.text(pp)
		}
		t := templateOf(pe.src, p.Find(w, "r"))
		for _, ins := range paras {
			inner += "<w:p>" + pPr + runsXML(ins, t, values, lost) + "</w:p>"
		}
	} else if tc := content.Child(w, "tc"); tc != nil { // a cell's control
		inner = fillCell(pe, tc, paras, values, lost)
	} else {
		inner = runsXML(joined(paras), templateOf(pe.src, content.Find(w, "r")), values, lost)
	}
	return head + "<w:sdtContent>" + inner + "</w:sdtContent>" + tail
}

// fillCell is a table cell with new paragraphs (its properties kept, its
// first paragraph's and first run's look).
func fillCell(pe *partEdit, tc *office.Node, paras [][]model.Inline, values map[string]string, lost func(string)) string {
	var b strings.Builder
	b.Write(pe.src[tc.Start : tc.Start+strings.Index(pe.text(tc), ">")+1])
	if pr := tc.Child(w, "tcPr"); pr != nil {
		b.WriteString(pe.text(pr))
	}
	p := tc.Child(w, "p")
	pPr := ""
	var tmpl rprTemplate
	if p != nil {
		if pp := p.Child(w, "pPr"); pp != nil {
			pPr = pe.text(pp)
		}
		tmpl = templateOf(pe.src, p.Find(w, "r"))
	}
	if len(paras) == 0 {
		paras = [][]model.Inline{nil}
	}
	for _, ins := range paras {
		b.WriteString("<w:p>" + pPr + runsXML(ins, tmpl, values, lost) + "</w:p>")
	}
	b.WriteString("</w:tc>")
	return b.String()
}

// textRuns are the runs of a paragraph that hold text (not a field's,
// not a picture or a tab alone): those new text replaces.
func textRuns(p *office.Node) []*office.Node {
	var out []*office.Node
	depth := 0
	for _, k := range p.Elements() {
		if !k.Is(w, "r") {
			if k.Is(w, "hyperlink") || k.Is(w, "smartTag") || k.Is(w, "sdt") {
				if depth == 0 && k.Find(w, "t") != nil {
					out = append(out, k)
				}
			}
			continue
		}
		if fc := k.Child(w, "fldChar"); fc != nil {
			switch fc.Get(w, "fldCharType") {
			case "begin":
				depth++
			case "end":
				depth--
			}
			continue
		}
		if depth == 0 && k.Child(w, "t") != nil && k.Child(w, "drawing") == nil && k.Find(odf.Draw, "frame") == nil {
			out = append(out, k)
		}
	}
	return out
}

// fillPara is a paragraph (a header's, a footer's) with new text in
// place of its text runs: its pictures, fields and tabs kept.
func fillPara(pe *partEdit, p *office.Node, ins []model.Inline, values map[string]string, lost func(string)) string {
	runs := textRuns(p)
	if len(runs) == 0 {
		end := strings.LastIndex(pe.text(p), "</")
		if end < 0 { // <w:p/>
			return strings.TrimSuffix(pe.text(p), "/>") + ">" + runsXML(ins, nil, values, lost) + "</w:p>"
		}
		return pe.text(p)[:end] + runsXML(ins, nil, values, lost) + pe.text(p)[end:]
	}
	tmpl := templateOf(pe.src, runs[0])
	if !runs[0].Is(w, "r") {
		tmpl = templateOf(pe.src, runs[0].Find(w, "r"))
	}
	repl := map[*office.Node]string{}
	for i, r := range runs {
		repl[r] = ""
		if i == 0 {
			repl[r] = runsXML(ins, tmpl, values, lost)
		}
	}
	return office.Splice(pe.src, p, repl)
}

// fillLabel is a fill-in line's paragraph with a new label before its
// last tab (the line to write on kept).
func fillLabel(pe *partEdit, p *office.Node, ins []model.Inline, values map[string]string, lost func(string)) string {
	// the label is the text runs before the last tab run
	var label []*office.Node
	lastTab := -1
	for _, k := range p.Elements() {
		if k.Is(w, "r") && k.Child(w, "tab") != nil {
			lastTab = k.Start
		}
	}
	for _, k := range p.Elements() {
		if k.Is(w, "r") && k.Child(w, "t") != nil && k.Start < lastTab {
			label = append(label, k)
		}
	}
	if len(label) == 0 {
		return fillPara(pe, p, ins, values, lost)
	}
	repl := map[*office.Node]string{}
	for i, r := range label {
		repl[r] = ""
		if i == 0 {
			repl[r] = runsXML(ins, templateOf(pe.src, r), values, lost)
		}
	}
	return office.Splice(pe.src, p, repl)
}

// odfText is text for an ODF paragraph: lines broken by text:line-break.
func odfText(paras [][]model.Inline) string {
	var parts []string
	for _, p := range paras {
		parts = append(parts, office.Esc(model.PlainText(p)))
	}
	return strings.Join(parts, "<text:line-break/>")
}

// fillODFCell is an ODF table cell with new paragraphs in its first
// paragraph's style.
func fillODFCell(pe *partEdit, cell *office.Node, paras [][]model.Inline) string {
	src := pe.text(cell)
	open := src[:strings.Index(src, ">")+1]
	popen := "<text:p>"
	if p := cell.Find(odf.Text, "p"); p != nil {
		t := pe.text(p)
		popen = strings.TrimSuffix(t[:strings.Index(t, ">")+1], "/>")
		if !strings.HasSuffix(popen, ">") {
			popen += ">"
		}
	}
	var b strings.Builder
	b.WriteString(open)
	for _, ins := range paras {
		b.WriteString(popen + office.Esc(model.PlainText(ins)) + "</text:p>")
	}
	b.WriteString("</table:table-cell>")
	return b.String()
}

// fillShape is a slide's placeholder shape with new paragraphs: its
// first paragraph's properties and first run's look kept.
func fillShape(pe *partEdit, sp *office.Node, paras [][]model.Inline) string {
	a := nsA
	body := sp.Child(nsP, "txBody")
	pPr, rPr := "", ""
	if body != nil {
		if ap := body.Child(a, "p"); ap != nil {
			if pp := ap.Child(a, "pPr"); pp != nil {
				pPr = pe.text(pp)
			}
			if r := ap.Find(a, "rPr"); r != nil {
				rPr = pe.text(r)
			} else if r := ap.Child(a, "endParaRPr"); r != nil {
				rPr = "<a:rPr" + strings.TrimPrefix(pe.text(r), "<a:endParaRPr")
				rPr = strings.Replace(rPr, "</a:endParaRPr>", "</a:rPr>", 1)
			}
		}
	}
	var b strings.Builder
	for _, ins := range paras {
		b.WriteString("<a:p>" + pPr + "<a:r>" + rPr + "<a:t>" + office.Esc(model.PlainText(ins)) + "</a:t></a:r></a:p>")
	}
	if body == nil {
		t := pe.text(sp)
		end := strings.LastIndex(t, "</")
		return t[:end] + "<p:txBody><a:bodyPr/><a:lstStyle/>" + b.String() + "</p:txBody>" + t[end:]
	}
	repl := map[*office.Node]string{}
	first := true
	for _, k := range body.Elements() {
		if k.Is(a, "p") {
			repl[k] = ""
			if first {
				repl[k], first = b.String(), false
			}
		}
	}
	if first { // a body with no paragraph
		t := pe.text(body)
		end := strings.LastIndex(t, "</")
		return strings.Replace(pe.text(sp), t, t[:end]+b.String()+t[end:], 1)
	}
	return office.Splice(pe.src, sp, repl)
}

var (
	embedRE  = regexp.MustCompile(`r:embed="[^"]*"`)
	cxcyRE   = regexp.MustCompile(`\bcx="\d+" cy="\d+"`)
	relIDRE  = regexp.MustCompile(`Id="([^"]+)"`)
	extentRE = regexp.MustCompile(`<wp:extent cx="(\d+)" cy="(\d+)"`)
)

// picture is the picture a slot's units give it, its size and kind.
type picture struct {
	img  *model.Inline
	data []byte
	cfg  image.Config
	ext  string
}

func contentPicture(us []Unit, content *bundle.Bundle) (picture, string) {
	var p picture
	for _, u := range us {
		for _, b := range u.Blocks {
			if p.img == nil {
				p.img = pictureOnly(b)
			}
		}
	}
	if p.img == nil || content == nil {
		return p, "no picture in what was given to it"
	}
	var ok bool
	if p.data, ok = content.Files[p.img.URL]; !ok {
		return p, "the picture " + p.img.URL + " is not in the content's files"
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(p.data))
	if err != nil || cfg.Width == 0 || cfg.Height == 0 {
		return p, "the picture " + p.img.URL + " is not a PNG, JPEG or GIF InQuire can size"
	}
	p.cfg, p.ext = cfg, map[string]string{"jpeg": "jpeg", "png": "png", "gif": "gif"}[format]
	return p, ""
}

// addPicture adds a picture to the package for a part: a media part
// beside the package's others (word/media, ppt/media), a relationship
// from the part to it, a content type for its kind. It is the
// relationship's id.
func (e *pkgEdit) addPicture(part string, p picture) (string, string) {
	dir := path.Dir(part)
	top, _, _ := strings.Cut(part, "/")
	mediaDir := top + "/media"
	media := ""
	for i := 1; media == "" || e.has(media); i++ {
		media = fmt.Sprintf("%s/inquire%d.%s", mediaDir, i, p.ext)
	}
	target := strings.TrimPrefix(media, dir+"/")
	if dir != top {
		target = "../media/" + path.Base(media)
	}
	rels := path.Join(dir, "_rels", path.Base(part)+".rels")
	rd, err := e.read(rels)
	if err != nil {
		return "", "the part has no relationships to add the picture to"
	}
	used := map[string]bool{}
	for _, mm := range relIDRE.FindAllStringSubmatch(string(rd), -1) {
		used[mm[1]] = true
	}
	id := ""
	for i := 1; id == "" || used[id]; i++ {
		id = fmt.Sprintf("rIdInq%d", i)
	}
	rel := `<Relationship Id="` + id + `" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="` +
		target + `"/>`
	e.raw[rels] = []byte(strings.Replace(string(rd), "</Relationships>", rel+"</Relationships>", 1))
	if err := e.contentType(p.ext); err != nil {
		return "", err.Error()
	}
	e.added = append(e.added, office.Part{Name: media, Data: p.data})
	return id, ""
}

// fillPicture puts a content's picture in a picture control: the
// picture's size fitted into the control's box (its proportions kept).
func (m *merger) fillPicture(e *pkgEdit, pe *partEdit, sl *Slot, sdt *office.Node, us []Unit, content *bundle.Bundle) string {
	p, why := contentPicture(us, content)
	if why != "" {
		return why
	}
	head, tail, c := controlStart(pe, sdt)
	if c == nil {
		return "the control has no content"
	}
	inner := string(pe.src[c.Start:c.End])
	if !embedRE.MatchString(inner) {
		return "the control holds no picture to replace"
	}
	id, why := e.addPicture(sl.Part, p)
	if why != "" {
		return why
	}
	if mm := extentRE.FindStringSubmatch(inner); mm != nil {
		var bw, bh float64
		_, _ = fmt.Sscan(mm[1], &bw)
		_, _ = fmt.Sscan(mm[2], &bh)
		scale := min(bw/float64(p.cfg.Width), bh/float64(p.cfg.Height))
		cx, cy := int(float64(p.cfg.Width)*scale), int(float64(p.cfg.Height)*scale)
		inner = cxcyRE.ReplaceAllString(inner, fmt.Sprintf(`cx="%d" cy="%d"`, cx, cy))
	}
	inner = embedRE.ReplaceAllString(inner, `r:embed="`+id+`"`)
	if p.img.Text != "" {
		inner = descrRE.ReplaceAllString(inner, "$1")
		inner = strings.Replace(inner, "<wp:docPr ", `<wp:docPr descr="`+office.Attr(p.img.Text)+`" `, 1)
	}
	pe.repl[sdt] = head + inner + tail
	return ""
}

var descrRE = regexp.MustCompile(`(<(?:wp|p):cNvPr [^>]*?|<wp:docPr [^>]*?)\s*descr="[^"]*"`)

// fillShapePicture puts a content's picture in a slide's picture
// placeholder: the shape becomes a picture holding the placeholder's
// place, the picture cropped to the placeholder's box (as PowerPoint
// fills one).
func (m *merger) fillShapePicture(e *pkgEdit, pe *partEdit, sl *Slot, sp *office.Node, us []Unit, content *bundle.Bundle) string {
	p, why := contentPicture(us, content)
	if why != "" {
		return why
	}
	nv := sp.Child(nsP, "nvSpPr")
	if nv == nil || nv.Child(nsP, "cNvPr") == nil || nv.Child(nsP, "nvPr") == nil {
		return "the shape has no properties to keep"
	}
	id, why := e.addPicture(sl.Part, p)
	if why != "" {
		return why
	}
	cNvPr := pe.text(nv.Child(nsP, "cNvPr"))
	if p.img.Text != "" {
		cNvPr = descrRE.ReplaceAllString(cNvPr, "$1")
		cNvPr = strings.Replace(cNvPr, "<p:cNvPr ", `<p:cNvPr descr="`+office.Attr(p.img.Text)+`" `, 1)
	}
	crop := ""
	if bw, bh := sl.Capacity.W, sl.Capacity.H; bw > 0 && bh > 0 {
		ia, ba := float64(p.cfg.Width)/float64(p.cfg.Height), bw/bh
		switch {
		case ia > ba*1.001:
			cut := int((1 - ba/ia) / 2 * 100000)
			crop = fmt.Sprintf(`<a:srcRect l="%d" r="%d"/>`, cut, cut)
		case ba > ia*1.001:
			cut := int((1 - ia/ba) / 2 * 100000)
			crop = fmt.Sprintf(`<a:srcRect t="%d" b="%d"/>`, cut, cut)
		}
	}
	spPr := "<p:spPr/>"
	if x := sp.Child(nsP, "spPr"); x != nil {
		spPr = pe.text(x)
	}
	pe.repl[sp] = "<p:pic><p:nvPicPr>" + cNvPr + `<p:cNvPicPr><a:picLocks noGrp="1" noChangeAspect="1"/></p:cNvPicPr>` +
		pe.text(nv.Child(nsP, "nvPr")) + `</p:nvPicPr><p:blipFill><a:blip r:embed="` + id + `"/>` + crop +
		"<a:stretch><a:fillRect/></a:stretch></p:blipFill>" + spPr + "</p:pic>"
	return ""
}

// contentType makes sure [Content_Types].xml has a default for ext.
func (e *pkgEdit) contentType(ext string) error {
	const name = "[Content_Types].xml"
	d, err := e.read(name)
	if err != nil {
		return err
	}
	if regexp.MustCompile(`(?i)Extension="` + ext + `"`).Match(d) {
		return nil
	}
	s := string(d)
	i := strings.Index(s, "<Types")
	if i < 0 {
		return fmt.Errorf("%s has no <Types>", name)
	}
	j := strings.Index(s[i:], ">") + i + 1
	s = s[:j] + `<Default Extension="` + ext + `" ContentType="image/` + ext + `"/>` + s[j:]
	e.raw[name] = []byte(s)
	return nil
}

// sortedKeys are a map's keys in order.
func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
