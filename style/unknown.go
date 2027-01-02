package style

import (
	"reflect"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/LaPingvino/inquire/internal/tomlkeys"
)

// Aliases are other programs' names for styles.toml's properties (CSS,
// Word, ODF, plain typos of habit), for the key a warning suggests.
var Aliases = map[string]string{
	"colour": "color", "font-color": "color", "text-color": "color", "foreground": "color",
	"background-color": "background", "background-colour": "background", "shading": "background", "highlight": "background",
	"break-before": "page-break-before", "page-break": "page-break-before", "pagebreak": "page-break-before",
	"break": "page-break-before", "new-page": "page-break-before",
	"font-family": "font", "family": "font", "typeface": "font", "face": "font",
	"font-size": "size", "fontsize": "size",
	"font-weight": "weight", "fontweight": "weight",
	"font-style": "italic", "oblique": "italic", "emphasis": "italic",
	"strong": "bold", "heavy": "bold",
	"text-align": "align", "alignment": "align", "justify": "align", "justification": "align",
	"margin-top": "space-before", "spacing-before": "space-before", "space-above": "space-before",
	"margin-bottom": "space-after", "spacing-after": "space-after", "space-below": "space-after",
	"margin-left": "indent-left", "left-indent": "indent-left", "indent": "indent-left",
	"margin-right": "indent-right", "right-indent": "indent-right",
	"border-radius": "radius", "corner-radius": "radius", "rounded": "radius",
	"border-color": "border", "border-width": "border", "icon": "badge", "badge-colour": "badge-color",
	"badge-background": "badge-fill", "icon-image": "badge-image",
	"text-indent": "indent-first", "first-line-indent": "indent-first", "first-indent": "indent-first",
	"line-spacing": "line-height", "linespacing": "line-height",
	"tracking": "letter-spacing", "kerning": "letter-spacing", "char-spacing": "letter-spacing",
	"character-spacing": "letter-spacing", "letterspacing": "letter-spacing", "spacing": "letter-spacing",
	"keep-next": "keep-with-next", "keepnext": "keep-with-next", "keep-lines": "keep-together", "keeplines": "keep-together",
	"no-break": "keep-together", "unbreakable": "keep-together", "page-break-inside": "keep-together",
	"widow-control": "widows", "widowcontrol": "widows", "widow": "widows", "orphan-control": "orphans", "orphan": "orphans",
	"underlined": "underline", "text-decoration": "underline",
	"strikethrough": "strike", "strike-through": "strike", "line-through": "strike",
	"monospace": "mono", "code": "mono",
	"basedon": "based-on", "parent": "based-on", "inherits": "based-on", "extends": "based-on",
	"next-style": "next", "outline": "outline-level", "level": "outline-level",
	"tab-stops": "tabs", "tabstops": "tabs",
	"hyphenate": "hyphenation", "hyphens": "hyphenation", "auto-hyphenation": "hyphenation", "autohyphenation": "hyphenation",
	"language": "lang", "locale": "lang",
	"object-fit": "fit", "object-position": "focal", "focal-point": "focal",
	"dropcap": "drop-cap", "initial-letter": "drop-cap", "header-background-color": "header-background",
}

// hints say where a property styles.toml lacks lives instead.
var hints = map[string]string{
	"margin":         "a paragraph's room is space-before/after and indent-left/right; a frame's margin is layout.toml's",
	"opacity":        "no style property sets opacity",
	"mirror-margins": "mirrored margins are layout.toml's [page]",
	"margin-note": "a margin note is a paragraph's attribute ({margin-note=\"12\"}); its look is the MarginNote style, " +
		"its side layout.toml's [page] margin-notes",
	"side-number": "a number in the margin is a paragraph's margin note ({margin-note=\"12\"}); " +
		"its side is layout.toml's [page] margin-notes",
	"widow-control":  "widow control is on by default: widows = 2 is the fewest lines alone at a page's top (1: none)",
	"orphan-control": "orphan control is on by default: orphans = 2 is the fewest lines alone at a page's foot (1: none)",
}

// Hint is what to use instead of a key styles.toml does not have, when
// it names something kept elsewhere ("" if nothing).
func Hint(key string) string { return hints[strings.ToLower(key)] }

// pageKeys are the keys styles.toml's [page] is read for (layout.toml's
// [page] holds the page InQuire lays out).
var pageKeys = []string{"paper", "margins", "first-number"}

// unknownKeys are the keys of a styles.toml that are not read.
func unknownKeys(md toml.MetaData, own *Sheet) []tomlkeys.Key {
	ks := tomlkeys.Unknown(md, reflect.TypeFor[Sheet](), Aliases)
	for k := range own.Page {
		if !slices.Contains(pageKeys, k) {
			ks = append(ks, tomlkeys.Key{Table: "page", Key: k, Suggest: tomlkeys.Suggest(k, pageKeys, nil)})
		}
	}
	slices.SortFunc(ks, func(a, b tomlkeys.Key) int { return strings.Compare(a.Where(), b.Where()) })
	return ks
}

// TableOnly are the properties a style of the family fam has that only
// other families draw: header-bold only a table style's; a box's border,
// its sides' padding and its badge (a paragraph style's, a border a
// table style's too) on a character style, whose box is its background,
// padding and radius (a pill).
func TableOnly(fam string, p *Props) []string {
	var out []string
	if fam == Table { // its cells' box: background, border, padding
		for k, v := range map[string]bool{"border-top": p.BorderTop != nil, "border-right": p.BorderRight != nil,
			"border-bottom": p.BorderBottom != nil, "border-left": p.BorderLeft != nil, "padding-top": p.PaddingTop != nil,
			"padding-right": p.PaddingRight != nil, "padding-bottom": p.PaddingBottom != nil, "padding-left": p.PaddingLeft != nil,
			"radius": p.Radius != nil, "badge": p.Badge != nil, "badge-image": p.BadgeImage != nil,
			"fit": p.Fit != nil, "focal": p.Focal != nil, "drop-cap": p.DropCap != nil} {
			if v {
				out = append(out, k)
			}
		}
		slices.Sort(out)
		return out
	}
	if fam == Character {
		for k, v := range map[string]bool{"border": p.Border != nil, "border-top": p.BorderTop != nil,
			"border-right": p.BorderRight != nil, "border-bottom": p.BorderBottom != nil, "border-left": p.BorderLeft != nil,
			"padding-top": p.PaddingTop != nil, "padding-right": p.PaddingRight != nil, "padding-bottom": p.PaddingBottom != nil,
			"padding-left": p.PaddingLeft != nil, "badge": p.Badge != nil, "badge-image": p.BadgeImage != nil,
			"fit": p.Fit != nil, "focal": p.Focal != nil, "drop-cap": p.DropCap != nil,
			"header-background": p.HeaderBackground != nil, "header-color": p.HeaderColor != nil} {
			if v {
				out = append(out, k)
			}
		}
		slices.Sort(out)
	}
	if p.HeaderBold != nil {
		out = append(out, "header-bold")
	}
	if fam == Paragraph && p.HeaderBackground != nil {
		out = append(out, "header-background")
	}
	if fam == Paragraph && p.HeaderColor != nil {
		out = append(out, "header-color")
	}
	return out
}
