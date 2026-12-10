package ooxml

import "github.com/LaPingvino/inquire/internal/office"

// BodyElements are a body's (or a text box's w:txbxContent's) block
// elements as passthrough counts them: the positions an index's slots
// name (docs/DESIGN.md §7).
func BodyElements(body *office.Node) []*office.Node { return majors(body) }

// HostedFrames are the run elements of a paragraph that an import reads
// as anchored frames, in the order the index's frames number them (Nth).
func HostedFrames(p *office.Node) []*office.Node { return hostedFrames(p) }
