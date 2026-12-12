package check

import (
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/internal/tomlkeys"
	"github.com/LaPingvino/inquire/model"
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
			ps = append(ps, Problem{Severity: Warning, Code: CodeUnknownProperty, Address: styleWhere(k),
				Message: unknownMsg(k, "style property")})
		}
		for _, fam := range []string{style.Paragraph, style.Character} {
			for _, n := range b.Styles.Names(fam) {
				if !b.Styles.Own[fam][n] {
					continue
				}
				if p := b.Styles.Get(fam, n); fam == style.Paragraph && (p.Padding != nil || p.Radius != nil) {
					ps = append(ps, Problem{Severity: Warning, Code: CodeUnknownProperty, Address: "styles " + fam + "." + n,
						Message: "padding and radius are a character style's (its background box: a pill) and a table style's " +
							"(padding: its cells'); on a paragraph style they do nothing: a paragraph's room is " +
							"space-before/after and indent-left/right, a box is a frame ([[layout.frames]] padding)"})
				}
				for _, prop := range style.TableOnly(b.Styles.Get(fam, n)) {
					ps = append(ps, Problem{Severity: Warning, Code: CodeTableOnlyProperty, Address: "styles " + fam + "." + n,
						Message: prop + " is drawn by table styles only: on a " + fam + " style it does nothing in the PDF, ODT or DOCX " +
							"(HTML draws a border); a bordered box is a frame with border ([[layout.frames]])"})
				}
			}
		}
	}
	if b.Layout != nil {
		for _, k := range b.Layout.Unknown {
			ps = append(ps, Problem{Severity: Warning, Code: CodeUnknownLayoutKey, Address: "layout " + k.Table,
				Message: unknownMsg(k, "layout key")})
		}
		for _, v := range b.Layout.BadValues() {
			ps = append(ps, Problem{Severity: Warning, Code: CodeLayoutValue, Address: "layout", Message: v})
		}
	}
	if b.Doc != nil {
		model.Walk(b.Doc.Blocks, func(bl, _ *model.Block) bool {
			if name := bl.Attr.Get("part"); name != "" && (b.Layout == nil || b.Layout.Parts[name] == nil) {
				ps = append(ps, Problem{Severity: Warning, Code: CodeUnknownPart, Address: "part " + name,
					Message: "{part=" + name + "}: layout.toml has no [parts." + name + "]: it starts where the text is, its numbers going on"})
			}
			return true
		})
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
