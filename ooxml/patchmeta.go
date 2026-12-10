package ooxml

import (
	"regexp"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/internal/office"
)

// patchMeta writes the metadata the model changed (a merged
// translation's title and language) into the package: the title,
// author and language into docProps/core.xml, the language as the
// document's default too (docDefaults' w:lang, which a reader without
// core.xml goes by); each only where it differs from the package's own,
// so an unedited file keeps its parts. styles is styles.xml as it is to
// be written (nil: as it was); the result likewise.
func (p *patcher) patchMeta(styles []byte) []byte {
	was := bundle.New("")
	was.Meta.Lang = p.r.defLang
	p.r.readMeta(was)
	now := p.b.Meta
	set := map[string]string{}
	if now.Title != "" && now.Title != was.Meta.Title {
		set["title"] = now.Title
	}
	if now.Author != "" && now.Author != was.Meta.Author {
		set["creator"] = now.Author
	}
	if now.Lang != "" && now.Lang != was.Meta.Lang {
		set["language"] = now.Lang
	}
	if len(set) == 0 {
		return styles
	}
	if core := p.read("docProps/core.xml"); core != nil {
		s := string(core)
		for _, k := range []string{"title", "creator", "language"} {
			if v, ok := set[k]; ok {
				s = setDC(s, k, v)
			}
		}
		if s != string(core) {
			p.changed["docProps/core.xml"] = []byte(s)
		}
	}
	if v, ok := set["language"]; ok && p.r.defLang != v {
		base := styles
		if base == nil {
			base = p.read("word/styles.xml")
		}
		if st := setDefaultLang(string(base), v); st != string(base) {
			return []byte(st)
		}
	}
	return styles
}

// setDC is core.xml with a dc: element's text set: the element written
// again where it is, or added at the end.
func setDC(core, name, value string) string {
	re := regexp.MustCompile(`<dc:` + name + `(\s[^>]*)?(/>|>[^<]*</dc:` + name + `>)`)
	el := "<dc:" + name + ">" + office.Esc(value) + "</dc:" + name + ">"
	if loc := re.FindStringIndex(core); loc != nil {
		return core[:loc[0]] + el + core[loc[1]:]
	}
	if i := strings.LastIndex(core, "</cp:coreProperties>"); i >= 0 {
		return core[:i] + el + core[i:]
	}
	return core
}

var (
	rPrDefaultRE = regexp.MustCompile(`<w:rPrDefault>\s*<w:rPr>([\s\S]*?)</w:rPr>`)
	langValRE    = regexp.MustCompile(`(<w:lang\b[^>]*\bw:val=")[^"]*(")`)
)

// setDefaultLang is styles.xml with docDefaults' language set: its
// w:lang's w:val, or a w:lang added to the default run properties.
func setDefaultLang(styles, lang string) string {
	m := rPrDefaultRE.FindStringSubmatchIndex(styles)
	if m == nil {
		return styles
	}
	inner := styles[m[2]:m[3]]
	switch {
	case langValRE.MatchString(inner):
		inner = langValRE.ReplaceAllString(inner, "${1}"+office.Attr(lang)+"${2}")
	case strings.Contains(inner, "<w:lang"):
		return styles // a w:lang with no w:val (only east Asian or bidi): left as it is
	default:
		inner += `<w:lang w:val="` + office.Attr(lang) + `"/>`
	}
	return styles[:m[2]] + inner + styles[m[3]:]
}
