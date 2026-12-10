package office

import "strings"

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
