package check

import (
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/internal/tomlkeys"
	"github.com/LaPingvino/inquire/style"
)

// LayerKeys are the keys of a document's styles and layout that
// InQuire does not read, each with the key meant where one is near (a
// typo, CSS's or Word's name for a property), and the table styles'
// properties a paragraph or character style sets, where they do
// nothing. render says them too: a property that is ignored is never
// ignored silently.
func LayerKeys(b *bundle.Bundle) []Problem {
	var ps []Problem
	if b.Styles != nil {
		for _, k := range b.Styles.Unknown {
			ps = append(ps, Problem{Warning, CodeUnknownProperty, styleWhere(k), unknownMsg(k, "style property")})
		}
		for _, fam := range []string{style.Paragraph, style.Character} {
			for _, n := range b.Styles.Names(fam) {
				if !b.Styles.Own[fam][n] {
					continue
				}
				for _, prop := range style.TableOnly(b.Styles.Get(fam, n)) {
					ps = append(ps, Problem{Warning, CodeTableOnlyProperty, "styles " + fam + "." + n,
						prop + " is drawn by table styles only: on a " + fam + " style it does nothing in the PDF, ODT or DOCX " +
							"(HTML draws a border); a bordered box is a frame with border ([[layout.frames]])"})
				}
			}
		}
	}
	if b.Layout != nil {
		for _, k := range b.Layout.Unknown {
			ps = append(ps, Problem{Warning, CodeUnknownLayoutKey, "layout " + k.Table, unknownMsg(k, "layout key")})
		}
	}
	return ps
}

func styleWhere(k tomlkeys.Key) string {
	if k.Table == "" {
		return "styles"
	}
	return "styles " + k.Table
}

func unknownMsg(k tomlkeys.Key, what string) string {
	var b strings.Builder
	b.WriteString(k.Key + " is no " + what + ": it is ignored")
	if k.Suggest != "" {
		b.WriteString(" (did you mean " + k.Suggest + "?)")
	}
	if h := style.Hint(k.Key); h != "" && what == "style property" {
		b.WriteString("; " + h)
	}
	return b.String()
}
