package odf

import (
	"regexp"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/internal/office"
)

// patchMeta writes the metadata the model changed (a merged
// translation's title and language) into the package: the title, author
// and language into meta.xml, the language as the default paragraph
// style's too (which a reader without meta.xml's goes by); each only
// where it differs from the package's own, so an unedited file keeps
// its parts. styles is styles.xml as it is to be written (nil: as it
// was); the result likewise.
func (p *patcher) patchMeta(styles []byte) []byte {
	was := bundle.New("")
	was.Meta.Lang = p.r.defLang
	p.r.readMeta(was)
	now := p.b.Meta
	set := map[string]string{}
	if now.Title != "" && now.Title != was.Meta.Title {
		set["dc:title"] = now.Title
	}
	if now.Author != "" && now.Author != was.Meta.Author {
		set["dc:creator"] = now.Author
	}
	if now.Lang != "" && now.Lang != was.Meta.Lang {
		set["dc:language"] = now.Lang
	}
	if len(set) == 0 {
		return styles
	}
	if meta, err := p.pkg.Read("meta.xml"); err == nil {
		s := string(meta)
		for _, k := range []string{"dc:title", "dc:creator", "dc:language"} {
			if v, ok := set[k]; ok {
				s = setMetaEl(s, k, v)
			}
		}
		if s != string(meta) {
			p.changed["meta.xml"] = []byte(s)
		}
	}
	if v, ok := set["dc:language"]; ok && p.r.defLang != v {
		base := styles
		if base == nil {
			base, _ = p.pkg.Read("styles.xml")
		}
		if st := setDefaultLang(string(base), v); st != string(base) {
			return []byte(st)
		}
	}
	return styles
}

// setMetaEl is meta.xml with an element's text set: written again where
// it is, or added at the end of office:meta.
func setMetaEl(meta, name, value string) string {
	re := regexp.MustCompile(`<` + name + `(\s[^>]*)?(/>|>[^<]*</` + name + `>)`)
	el := "<" + name + ">" + office.Esc(value) + "</" + name + ">"
	if loc := re.FindStringIndex(meta); loc != nil {
		return meta[:loc[0]] + el + meta[loc[1]:]
	}
	if i := strings.LastIndex(meta, "</office:meta>"); i >= 0 {
		return meta[:i] + el + meta[i:]
	}
	return meta
}

var (
	defaultParaRE = regexp.MustCompile(`<style:default-style\s[^>]*style:family="paragraph"[^>]*>[\s\S]*?</style:default-style>`)
	textPropsRE   = regexp.MustCompile(`<style:text-properties\b[^>]*?(/?)>`)
	foLangRE      = regexp.MustCompile(`\s(fo:language|fo:country|fo:script)="[^"]*"`)
)

// setDefaultLang is styles.xml with the default paragraph style's
// language set (fo:language, fo:script, fo:country); as it was when it
// has no default paragraph style.
func setDefaultLang(styles, lang string) string {
	m := defaultParaRE.FindStringIndex(styles)
	if m == nil {
		return styles
	}
	l, script, country := office.LangTag(lang)
	attrs := ` fo:language="` + office.Attr(l) + `"`
	if script != "" {
		attrs += ` fo:script="` + office.Attr(script) + `"`
	}
	if country == "" {
		country = "none"
	}
	attrs += ` fo:country="` + office.Attr(country) + `"`
	def := styles[m[0]:m[1]]
	if tp := textPropsRE.FindStringSubmatchIndex(def); tp != nil {
		el := def[tp[0]:tp[1]]
		el = foLangRE.ReplaceAllString(el, "")
		el = strings.Replace(el, "<style:text-properties", "<style:text-properties"+attrs, 1)
		def = def[:tp[0]] + el + def[tp[1]:]
	} else {
		def = strings.Replace(def, "</style:default-style>", "<style:text-properties"+attrs+"/></style:default-style>", 1)
	}
	return styles[:m[0]] + def + styles[m[1]:]
}

// withUserDefined is meta.xml with the custom properties props set (each
// replacing one of its name, else added); "" when it has no office:meta.
func withUserDefined(meta string, props []office.Prop) string {
	for _, pr := range props {
		x := `<meta:user-defined meta:name="` + office.Attr(pr.Name) + `">` + office.Esc(pr.Value) + "</meta:user-defined>"
		re := regexp.MustCompile(`<meta:user-defined meta:name="` + regexp.QuoteMeta(office.Attr(pr.Name)) +
			`"[^>]*?(/>|>[^<]*</meta:user-defined>)`)
		switch {
		case re.MatchString(meta):
			meta = re.ReplaceAllLiteralString(meta, x)
		case strings.Contains(meta, "</office:meta>"):
			meta = strings.Replace(meta, "</office:meta>", x+"</office:meta>", 1)
		case strings.Contains(meta, "<office:meta/>"):
			meta = strings.Replace(meta, "<office:meta/>", "<office:meta>"+x+"</office:meta>", 1)
		default:
			return ""
		}
	}
	return meta
}
