package slots

import (
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode"

	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/odf"
)

// fieldParts are the parts of a package placeholders are filled in.
func fieldParts(format string, pkg *office.Package) []string {
	var re *regexp.Regexp
	switch format {
	case "odt":
		re = regexp.MustCompile(`^(content|styles)\.xml$`)
	case "pptx":
		re = regexp.MustCompile(`^ppt/slides/slide\d+\.xml$`)
	default:
		re = regexp.MustCompile(`^word/(document|header\d*|footer\d*)\.xml$`)
	}
	var out []string
	for _, n := range pkg.Names() {
		if re.MatchString(n) {
			out = append(out, n)
		}
	}
	sort.Strings(out)
	return out
}

// fillFields fills a package's placeholders, in rounds (each on the
// last's result): {{#if}} spanning paragraphs; content controls bound
// to a field by their tag; Word fields (MERGEFIELD, TITLE, AUTHOR) and
// ODF ones (user fields, title, author); {{name}} and {{#if}} in a
// paragraph's text, across its runs.
func fillFields(format string, data []byte, values map[string]string, rep *Report) ([]byte, error) {
	f := &filler{format: format, values: values, rep: rep}
	for _, round := range []func(*partEdit){f.blockIfs, f.controls, f.fields, f.texts} {
		pkg, err := office.OpenPackage(data)
		if err != nil {
			return nil, err
		}
		e := &pkgEdit{pkg: pkg, parts: map[string]*partEdit{}, raw: map[string][]byte{}}
		for _, part := range fieldParts(format, pkg) {
			pe, perr := e.part(part)
			if perr != nil {
				return nil, perr
			}
			f.part = part
			round(pe)
		}
		out, err := e.write()
		if err != nil {
			return nil, err
		}
		if out != nil {
			data = out
		}
	}
	return data, nil
}

type filler struct {
	format string
	values map[string]string
	rep    *Report
	part   string
}

func (f *filler) use(kind, name, value string, ok bool) {
	f.rep.Fields = append(f.rep.Fields, FieldUse{Name: name, Kind: kind, Part: f.part, Value: value, Filled: ok})
}

// value is a field's value; ok false when it has none.
func (f *filler) value(name string) (string, bool) {
	v, ok := f.values[FieldName(name)]
	return v, ok
}

// truthy is whether {{#if name}} keeps its text: a value, not empty,
// not "false" or "0".
func (f *filler) truthy(name string) bool {
	v, ok := f.value(name)
	v = strings.TrimSpace(strings.ToLower(v))
	return ok && v != "" && v != "false" && v != "0" && v != "no"
}

// paraNames are a format's paragraph elements.
func (f *filler) isPara(n *office.Node) bool {
	switch f.format {
	case "odt":
		return n.Is(odf.Text, "p") || n.Is(odf.Text, "h")
	case "pptx":
		return n.Is(nsA, "p")
	}
	return n.Is(w, "p")
}

// leaves are a paragraph's text pieces in order (not those of a
// paragraph in it: a text box's).
type leaf struct {
	n    *office.Node
	text string
}

func (f *filler) leaves(p *office.Node) []leaf {
	var out []leaf
	var walk func(*office.Node)
	walk = func(n *office.Node) {
		for _, k := range n.Kids {
			switch {
			case k.IsText():
				if f.format == "odt" {
					out = append(out, leaf{k, k.Text})
				}
			case f.isPara(k), k.Is(odf.Draw, "frame"), k.Is(odf.Text, "note"), k.Is(w, "instrText"), k.Is(w, "delText"):
			case f.format == "docx" && k.Is(w, "t"), f.format == "pptx" && k.Is(nsA, "t"):
				out = append(out, leaf{k, k.InnerText()})
			default:
				walk(k)
			}
		}
	}
	walk(p)
	return out
}

func (f *filler) leafXML(l leaf, text string) string {
	switch f.format {
	case "odt":
		return office.Esc(text)
	case "pptx":
		return "<a:t>" + office.Esc(text) + "</a:t>"
	}
	return `<w:t xml:space="preserve">` + office.Esc(text) + "</w:t>"
}

func (f *filler) paras(root *office.Node) []*office.Node {
	var out []*office.Node
	var walk func(*office.Node)
	walk = func(n *office.Node) {
		for _, k := range n.Elements() {
			if f.isPara(k) {
				out = append(out, k)
			}
			walk(k)
		}
	}
	walk(root)
	return out
}

func (f *filler) paraText(p *office.Node) string {
	var b strings.Builder
	for _, l := range f.leaves(p) {
		b.WriteString(l.text)
	}
	return b.String()
}

var (
	ifOpenRE  = regexp.MustCompile(`^\{\{\s*#if\s+([\w.]+)\s*\}\}$`)
	ifCloseRE = regexp.MustCompile(`^\{\{\s*/if\s*\}\}$`)
)

// blockIfs are {{#if x}} and {{/if}} each a paragraph of its own: the
// two taken out, and what is between them too when x has no value.
func (f *filler) blockIfs(pe *partEdit) {
	parent := map[*office.Node]*office.Node{}
	var walk func(*office.Node)
	walk = func(n *office.Node) {
		for _, k := range n.Elements() {
			parent[k] = n
			walk(k)
		}
	}
	walk(pe.root)
	ps := f.paras(pe.root)
	for i := 0; i < len(ps); i++ {
		m := ifOpenRE.FindStringSubmatch(strings.TrimSpace(f.paraText(ps[i])))
		if m == nil {
			continue
		}
		open := ps[i]
		for j := i + 1; j < len(ps); j++ {
			if !ifCloseRE.MatchString(strings.TrimSpace(f.paraText(ps[j]))) || parent[ps[j]] != parent[open] {
				continue
			}
			keep := f.truthy(m[1])
			f.use("if", FieldName(m[1]), "", keep)
			pe.repl[open], pe.repl[ps[j]] = "", ""
			if !keep {
				in := false
				for _, k := range parent[open].Elements() {
					switch k {
					case open:
						in = true
					case ps[j]:
						in = false
					default:
						if in {
							pe.repl[k] = ""
						}
					}
				}
			}
			for i < j { // past the block
				i++
			}
			break
		}
	}
}

// controls fills content controls bound to a field by their tag.
func (f *filler) controls(pe *partEdit) {
	if f.format != "docx" {
		return
	}
	var walk func(*office.Node)
	walk = func(n *office.Node) {
		for _, k := range n.Elements() {
			if k.Is(w, "sdt") {
				ctl := controlOf(k)
				if name := boundName(ctl.tag); name != "" && name != "content" && !ctl.picture {
					if v, ok := f.value(name); ok {
						f.use("control", FieldName(name), v, true)
						pe.repl[k] = fillControl(pe, k, textParas(v), nil, func(string) {})
						continue
					}
					f.use("control", FieldName(name), "", false)
				}
			}
			walk(k)
		}
	}
	walk(pe.root)
}

// fields fills Word's MERGEFIELD, TITLE and AUTHOR fields (simple and
// complex) and ODF's user fields, title and author with their values;
// one with no value is kept as it is (a mail merge's, for Word).
func (f *filler) fields(pe *partEdit) {
	switch f.format {
	case "odt":
		f.odfFields(pe)
	case "docx":
		for _, p := range f.paras(pe.root) {
			f.paraFields(pe, p)
		}
	}
}

// fldType is a run's field character's type ("" if it has none).
func fldType(r *office.Node) string {
	if fc := r.Child(w, "fldChar"); fc != nil {
		return fc.Get(w, "fldCharType")
	}
	return ""
}

// valueRun is a run holding a field's value, in look's look; ok false
// when the field has no value.
func (f *filler) valueRun(pe *partEdit, look *office.Node, name string) (string, bool) {
	v, ok := f.value(name)
	f.use("field", FieldName(name), v, ok)
	if !ok {
		return "", false
	}
	return "<w:r>" + templateOf(pe.src, look).rPr(nil) + `<w:t xml:space="preserve">` + office.Esc(v) + "</w:t></w:r>", true
}

// paraFields fills a paragraph's fields: a simple field is replaced by
// its value's run, a complex one (begin, instruction, separate, result,
// end) by one run.
func (f *filler) paraFields(pe *partEdit, p *office.Node) {
	var fld []*office.Node // the complex field being read, from its begin
	var instr strings.Builder
	var result *office.Node
	for _, k := range p.Elements() {
		switch {
		case k.Is(w, "fldSimple"):
			if name := wordField(k.Get(w, "instr")); name != "" {
				if r, ok := f.valueRun(pe, k.Find(w, "r"), name); ok {
					pe.repl[k] = r
				}
			}
		case fldType(k) == "begin":
			fld, result = []*office.Node{k}, nil
			instr.Reset()
		case fld == nil:
		case fldType(k) == "end":
			fld = append(fld, k)
			if name := wordField(instr.String()); name != "" {
				look := result
				if look == nil {
					look = fld[0]
				}
				if r, ok := f.valueRun(pe, look, name); ok {
					for i, n := range fld {
						pe.repl[n] = ""
						if i == 0 {
							pe.repl[n] = r
						}
					}
				}
			}
			fld = nil
		default:
			fld = append(fld, k)
			if it := k.Child(w, "instrText"); it != nil {
				instr.WriteString(it.InnerText())
			}
			if result == nil && k.Child(w, "t") != nil {
				result = k
			}
		}
	}
}

// wordField is the field a Word field instruction fills from ("" for
// one InQuire leaves to Word: PAGE, DATE, REF…).
func wordField(instr string) string {
	if m := mergeFieldRE.FindStringSubmatch(instr); m != nil {
		return FieldName(m[1] + m[2])
	}
	switch fs := strings.Fields(instr); {
	case len(fs) > 0 && strings.EqualFold(fs[0], "TITLE"):
		return "title"
	case len(fs) > 0 && strings.EqualFold(fs[0], "AUTHOR"):
		return "author"
	}
	return ""
}

// odfFields fills ODF user fields, the title and the author.
func (f *filler) odfFields(pe *partEdit) {
	var walk func(*office.Node)
	walk = func(n *office.Node) {
		for _, k := range n.Elements() {
			name := ""
			switch {
			case k.Is(odf.Text, "user-field-get"), k.Is(odf.Text, "user-defined"):
				name = k.Get(odf.Text, "name")
			case k.Is(odf.Text, "title"):
				name = "title"
			case k.Is(odf.Text, "author-name"), k.Is(odf.Text, "initial-creator"):
				name = "author"
			default:
				walk(k)
				continue
			}
			v, ok := f.value(name)
			f.use("field", FieldName(name), v, ok)
			if ok {
				t := pe.text(k)
				if strings.HasSuffix(t, "/>") {
					pe.repl[k] = t[:len(t)-2] + ">" + office.Esc(v) + "</text:" + k.Name.Local + ">"
				} else {
					pe.repl[k] = t[:strings.Index(t, ">")+1] + office.Esc(v) + "</text:" + k.Name.Local + ">"
				}
			}
		}
	}
	walk(pe.root)
}

// textRE finds {{#if x}}…{{/if}} (shortest) and {{name}} in text.
var (
	inlineIfRE = regexp.MustCompile(`\{\{\s*#if\s+([\w.]+)\s*\}\}(.*?)\{\{\s*/if\s*\}\}`)
	nameRE     = regexp.MustCompile(`\{\{\s*([\w.]+)\s*\}\}`)
)

// edit is text [start, end) of a paragraph replaced.
type edit struct {
	start, end int
	with       string
}

// texts fills {{name}} and {{#if x}}…{{/if}} in each paragraph's text,
// wherever the paragraph's runs split it.
func (f *filler) texts(pe *partEdit) {
	for _, p := range f.paras(pe.root) {
		ls := f.leaves(p)
		var b strings.Builder
		for _, l := range ls {
			b.WriteString(l.text)
		}
		full := b.String()
		if !strings.Contains(full, "{{") && !strings.Contains(full, "[") {
			continue
		}
		if eds := f.edits(full); len(eds) > 0 {
			f.apply(pe, ls, full, eds)
		}
	}
}

// edits are a paragraph's text's placeholders filled: an {{#if}} kept
// or taken out with its text, a {{name}} with a value replaced by it.
func (f *filler) edits(full string) []edit {
	var eds []edit
	var removed [][2]int
	for _, m := range inlineIfRE.FindAllStringSubmatchIndex(full, -1) {
		name := full[m[2]:m[3]]
		keep := f.truthy(name)
		f.use("if", FieldName(name), "", keep)
		if keep {
			eds = append(eds, edit{m[0], m[4], ""}, edit{m[5], m[1], ""})
		} else {
			eds = append(eds, edit{m[0], m[1], ""})
			removed = append(removed, [2]int{m[0], m[1]})
		}
	}
	for _, m := range nameRE.FindAllStringSubmatchIndex(full, -1) {
		name := full[m[2]:m[3]]
		if name == "content" || slices.ContainsFunc(removed, func(r [2]int) bool { return m[0] >= r[0] && m[1] <= r[1] }) {
			continue
		}
		v, ok := f.value(name)
		f.use("text", FieldName(name), v, ok)
		if ok {
			eds = append(eds, edit{m[0], m[1], v})
		}
	}
	if !IsPrompt(full) { // a paragraph of placeholders only is a slot
		for _, br := range Brackets(full) {
			if br.Name == "" || slices.ContainsFunc(removed, func(r [2]int) bool { return br.Start >= r[0] && br.End <= r[1] }) {
				continue
			}
			v, ok := f.bracketValue(br.Name)
			f.rep.Fields = append(f.rep.Fields, FieldUse{Name: br.Name, Kind: "bracket", Part: f.part, Value: v, Filled: ok, Text: br.Text})
			if ok {
				eds = append(eds, edit{br.Start, br.End, v})
			}
		}
	}
	sort.Slice(eds, func(i, j int) bool { return eds[i].start < eds[j].start })
	return eds
}

// bracketValue is a bracket's field's value: its name's, or a value's
// whose name is the same but for case and spacing ("First Name" in a
// CSV's header is data.first_name).
func (f *filler) bracketValue(name string) (string, bool) {
	if v, ok := f.values[name]; ok {
		return v, true
	}
	key := func(s string) string {
		return strings.Map(func(r rune) rune {
			if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '.' {
				return unicode.ToLower(r)
			}
			return -1
		}, s)
	}
	want := key(name)
	for _, k := range sortedKeys(f.values) {
		if key(k) == want {
			return f.values[k], true
		}
	}
	return "", false
}

// apply makes the edits to a paragraph's text pieces: what an edit
// replaces goes from every piece it spans, its new text into the piece
// it starts in.
func (f *filler) apply(pe *partEdit, ls []leaf, full string, eds []edit) {
	at := 0
	for _, l := range ls {
		lo, hi := at, at+len(l.text)
		at = hi
		var nb strings.Builder
		changed := false
		for i := lo; i < hi; i++ {
			skip := false
			for _, e := range eds {
				if i == e.start {
					nb.WriteString(e.with)
					changed = true
				}
				skip = skip || (i >= e.start && i < e.end)
			}
			if skip {
				changed = true
				continue
			}
			nb.WriteByte(full[i])
		}
		if changed {
			pe.repl[l.n] = f.leafXML(l, nb.String())
		}
	}
}

// textParas are a value's lines as paragraphs.
func textParas(v string) [][]model.Inline {
	var out [][]model.Inline
	for _, line := range strings.Split(v, "\n") {
		out = append(out, []model.Inline{model.T(line)})
	}
	return out
}
