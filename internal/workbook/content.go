package workbook

import (
	"fmt"
	"strings"
)

// ContentDJ is a workbook's text as plain Djot, as a translator hands it
// in (the content a merge pours into the sample): the title in the
// metadata, the roles as classes and kinds, the picture beside it
// (river.png).
func ContentDJ(t Text) string {
	var b strings.Builder
	fmt.Fprintf(&b, "+++\n[meta]\ntitle = %q\nauthor = \"Workbook fixtures\"\n+++\n\n", t.Title)
	fmt.Fprintf(&b, "{.Subtitle}\n%s\n\n# %s\n\n", t.Subtitle, t.Heading)
	fmt.Fprintf(&b, "{.Sidebar}\n*%s*\n\n{.Sidebar}\n%s\n\n", t.SideHead, t.SideBody)
	fmt.Fprintf(&b, "%s\n\n%s\n\n![A river under a bridge](river.png)\n\n{.Caption}\n%s\n\n", t.Body1, t.Body2, t.Caption)
	fmt.Fprintf(&b, "{source=%q}\n> %s\n\n", strings.TrimPrefix(t.Source, "— "), t.Quote)
	fmt.Fprintf(&b, "## %s\n\n%s\n\n", t.Exercise, t.Instruction)
	for i, it := range t.Items {
		fmt.Fprintf(&b, "%d. %s\n", i+1, it)
	}
	b.WriteString("\n")
	for i, r := range t.Cells {
		fmt.Fprintf(&b, "| %s | %s |\n", r[0], r[1])
		if i == 0 {
			b.WriteString("|---|---|\n")
		}
	}
	fmt.Fprintf(&b, "\n## %s\n\n%s\n", t.Heading2, t.Closing)
	return b.String()
}
