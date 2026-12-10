package office

import (
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
)

// PropPrefix starts the names of the custom document properties (DOCX
// docProps/custom.xml, ODT meta:user-defined) that carry the meta a
// package has no element of its own for (docs/DESIGN.md §1.7: the
// native equivalent first, else kept beside it).
const PropPrefix = "inquire:"

// Prop is one custom document property.
type Prop struct{ Name, Value string }

// Props are the custom properties a document's meta gives, in a fixed
// order.
func Props(b *bundle.Bundle) []Prop {
	var ps []Prop
	add := func(k, v string) {
		if v != "" {
			ps = append(ps, Prop{PropPrefix + k, v})
		}
	}
	m := b.Meta
	add("kind", m.Kind)
	add("paper", m.Paper)
	if m.SlideLevel != 0 {
		add("slide-level", strconv.Itoa(m.SlideLevel))
	}
	add("bibliography", m.Bibliography)
	add("csl", m.CSL)
	return ps
}

// SetProp takes one custom property into the bundle; false when it is
// not one of InQuire's.
func SetProp(b *bundle.Bundle, name, value string) bool {
	k, ok := strings.CutPrefix(name, PropPrefix)
	if !ok {
		return false
	}
	value = strings.TrimSpace(value)
	m := &b.Meta
	switch k {
	case "kind":
		m.Kind = value
	case "paper":
		m.Paper = value
	case "slide-level":
		m.SlideLevel, _ = strconv.Atoi(value)
	case "bibliography":
		m.Bibliography = value
	case "csl":
		m.CSL = value
	default:
		return false
	}
	return true
}

// LangTag splits a language tag ("pt-BR", "sr-Latn-RS") into its
// language, script and country, as ODF's fo:language, fo:script and
// fo:country have them.
func LangTag(tag string) (lang, script, country string) {
	parts := strings.Split(tag, "-")
	lang = strings.ToLower(parts[0])
	for _, p := range parts[1:] {
		switch {
		case len(p) == 2 || len(p) == 3 && p[0] >= '0' && p[0] <= '9':
			country = strings.ToUpper(p)
		case len(p) == 4:
			script = p
		}
	}
	return lang, script, country
}

// JoinLang is LangTag's reverse ("" for no language, or ODF's "none"
// and "zxx").
func JoinLang(lang, script, country string) string {
	if lang == "" || lang == "none" || lang == "zxx" {
		return ""
	}
	tag := lang
	if script != "" {
		tag += "-" + script
	}
	if country != "" && country != "none" {
		tag += "-" + country
	}
	return tag
}
