package odf

import "github.com/LaPingvino/inquire/internal/office"

// BodyElements are office:text's (or a section's, a text box's) block
// elements as passthrough counts them: the positions an index's slots
// name (docs/DESIGN.md §7).
func BodyElements(text *office.Node) []*office.Node { return majors(text) }
