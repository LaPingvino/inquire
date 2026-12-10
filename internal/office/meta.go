package office

import (
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/model"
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
	model.Walk(b.Doc.Blocks, func(bl, _ *model.Block) bool { // a frame's id is not its name
		if f := bl.Attr.Get("frame"); f != "" && bl.Attr.ID != "" && (bl.Kind == model.Div || bl.Kind == model.Para) {
			ps = append(ps, Prop{FrameIDProp(f), bl.Attr.ID})
		}
		return true
	})
	return ps
}

// FrameIDProp is the custom property that keeps the id of the block of
// the anchored frame named name.
func FrameIDProp(name string) string { return PropPrefix + "frame-id:" + name }

// PackageProps are a package's custom properties by name: DOCX
// docProps/custom.xml's, ODT meta.xml's meta:user-defined.
func PackageProps(p *Package) map[string]string {
	out := map[string]string{}
	if d, err := p.Read("docProps/custom.xml"); err == nil {
		if t, err := Parse(d); err == nil && t.Root() != nil {
			for _, k := range t.Root().Elements() {
				if v := k.Elements(); len(v) > 0 {
					out[k.Get("", "name")] = v[0].InnerText()
				}
			}
		}
	}
	if d, err := p.Read("meta.xml"); err == nil {
		if t, err := Parse(d); err == nil {
			if m := t.Find(nsOfficeODF, "meta"); m != nil {
				for _, u := range m.Children(nsMetaODF, "user-defined") {
					out[u.Get(nsMetaODF, "name")] = u.InnerText()
				}
			}
		}
	}
	return out
}

// the ODF namespaces PackageProps reads
const (
	nsOfficeODF = "urn:oasis:names:tc:opendocument:xmlns:office:1.0"
	nsMetaODF   = "urn:oasis:names:tc:opendocument:xmlns:meta:1.0"
)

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
