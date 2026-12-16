package check

import (
	"regexp"
	"sort"

	"github.com/LaPingvino/inquire/bundle"
)

// layoutFields warns of a {{field}} in the layout's running heads and
// feet and its frames' fixed text that nothing fills: it prints as
// written (a dictionary's {{first-headword}} did, handover 116).
// A field data has a value for is fine, as in the text.
func layoutFields(b *bundle.Bundle) []Problem {
	var ps []Problem
	seen := map[string]bool{}
	field := regexp.MustCompile(`\{\{\s*([^{}]+?)\s*\}\}`)
	check := func(where, text string) {
		for _, m := range field.FindAllStringSubmatch(text, -1) {
			name := m[1]
			if Builtin[name] || seen[where+"\x00"+name] {
				continue
			}
			if _, ok := b.Field(name); ok {
				continue
			}
			seen[where+"\x00"+name] = true
			ps = append(ps, Problem{Severity: Warning, Code: "unknown_field", Address: where,
				Message: "{{" + name + "}} has no value in data; it prints as written"})
		}
	}
	p := b.Layout.Page
	for _, h := range []struct{ where, text string }{
		{"layout [page] header", p.Header}, {"layout [page] footer", p.Footer},
		{"layout [page] header-recto", p.HeaderRecto}, {"layout [page] header-verso", p.HeaderVerso},
		{"layout [page] footer-recto", p.FooterRecto}, {"layout [page] footer-verso", p.FooterVerso},
	} {
		check(h.where, h.text)
	}
	names := make([]string, 0, len(b.Layout.Masters))
	for name := range b.Layout.Masters {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		for _, f := range b.Layout.Masters[name].Frames {
			check("layout master "+name+" frame "+f.Name, f.Text)
		}
	}
	for _, f := range b.Layout.AnchoredFrames {
		check("layout frame "+f.Name, f.Text)
	}
	return ps
}
