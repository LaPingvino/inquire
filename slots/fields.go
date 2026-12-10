package slots

import (
	"regexp"
	"sort"
	"strings"

	"github.com/LaPingvino/inquire/internal/office"
)

// placeholderRE finds {{name}}, {{data.x}}, {{#if x}}, {{/if}} in text.
var placeholderRE = regexp.MustCompile(`\{\{\s*(#if\s+[\w.]+|/if|[\w.]+)\s*\}\}`)

// mergeFieldRE finds a Word MERGEFIELD's name in its instruction.
var mergeFieldRE = regexp.MustCompile(`(?i)^\s*MERGEFIELD\s+(?:"([^"]+)"|([^\s\\]+))`)

// knownNames are the names a content control's tag binds it by.
func boundName(tag string) string {
	t := strings.TrimSpace(tag)
	switch strings.ToLower(t) {
	case "title", "author", "date", "content":
		return strings.ToLower(t)
	}
	if strings.HasPrefix(t, "data.") || strings.HasPrefix(t, "{{") {
		return strings.Trim(t, "{} ")
	}
	return ""
}

// FieldName is the field a placeholder's inner text names: "title",
// "data.name" (a bare name other than title, author, date and content is
// data's: MERGEFIELD name is {{data.name}}).
func FieldName(s string) string {
	s = strings.TrimSpace(s)
	switch s {
	case "title", "author", "date", "content", "page", "pages":
		return s
	}
	if strings.HasPrefix(s, "data.") || strings.HasPrefix(s, "meta.") {
		return s
	}
	return "data." + s
}

// bracketFields are the bracketed placeholders in a paragraph's text
// that stand among its own text ("Dear [Name],"): fields, filled from
// a value of their name; a paragraph of nothing but placeholders is a
// slot instead.
func bracketFields(text, part string) []Field {
	if IsPrompt(text) {
		return nil
	}
	var out []Field
	for _, b := range Brackets(text) {
		if b.Name != "" {
			out = append(out, Field{Name: b.Name, Part: part, Kind: "bracket", Text: b.Text})
		}
	}
	return out
}

// docxFields are the placeholders of a DOCX's body, headers and footers.
func docxFields(pkg *office.Package) []Field {
	var out []Field
	seen := map[string]bool{}
	add := func(f Field) {
		k := f.Name + "|" + f.Part + "|" + f.Kind
		if !seen[k] {
			seen[k] = true
			out = append(out, f)
		}
	}
	for _, part := range append([]string{"word/document.xml"}, headerParts(pkg)...) {
		d, err := pkg.Read(part)
		if err != nil {
			continue
		}
		t, err := office.Parse(d)
		if err != nil || t.Root() == nil {
			continue
		}
		var walk func(*office.Node)
		var instr strings.Builder
		walk = func(n *office.Node) {
			switch {
			case n.Is(w, "p"):
				text := sdtText(n)
				for _, f := range bracketFields(text, part) {
					add(f)
				}
				for _, m := range placeholderRE.FindAllStringSubmatch(text, -1) {
					name, kind := m[1], "text"
					if strings.HasPrefix(name, "#if") {
						name, kind = FieldName(strings.Fields(name)[1]), "if"
					} else if name == "/if" {
						continue
					} else {
						name = FieldName(name)
					}
					add(Field{Name: name, Part: part, Kind: kind})
				}
			case n.Is(w, "instrText"):
				instr.WriteString(n.InnerText())
			case n.Is(w, "fldChar"):
				if n.Get(w, "fldCharType") != "begin" {
					if m := mergeFieldRE.FindStringSubmatch(instr.String()); m != nil {
						add(Field{Name: FieldName(m[1] + m[2]), Part: part, Kind: "mergefield"})
					}
					instr.Reset()
				}
			case n.Is(w, "fldSimple"):
				if m := mergeFieldRE.FindStringSubmatch(n.Get(w, "instr")); m != nil {
					add(Field{Name: FieldName(m[1] + m[2]), Part: part, Kind: "mergefield"})
				}
			case n.Is(w, "sdt"):
				if name := boundName(controlOf(n).tag); name != "" {
					add(Field{Name: name, Part: part, Kind: "control"})
				}
			}
			for _, k := range n.Kids {
				walk(k)
			}
		}
		walk(t.Root())
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Part < out[j].Part })
	return out
}
