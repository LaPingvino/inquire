// Package office is what the DOCX (ooxml) and ODT (odf) readers and
// writers share: an XML tree that remembers where each element is in the
// bytes it came from, zip packages copied entry by entry, the passthrough
// index (docs/DESIGN.md §7), and turning formatted runs into inlines.
package office

import (
	"bytes"
	"encoding/xml"
	"io"
	"sort"
	"strings"
)

// Node is an XML element (or, with Name.Local "", a piece of text). Start
// and End are its byte range in the source: an element's from its "<" to
// the end of its closing tag.
type Node struct {
	Name  xml.Name
	Attr  []xml.Attr
	Kids  []*Node
	Text  string // a text node's text (character data, entities decoded)
	Start int
	End   int
}

// IsText reports whether n is a piece of text.
func (n *Node) IsText() bool { return n.Name.Local == "" }

// Is reports whether n is the element space:local (space is a namespace
// URL).
func (n *Node) Is(space, local string) bool {
	return n != nil && n.Name.Space == space && n.Name.Local == local
}

// Get is the attribute space:local ("" if absent).
func (n *Node) Get(space, local string) string {
	if n == nil {
		return ""
	}
	for _, a := range n.Attr {
		if a.Name.Local == local && a.Name.Space == space {
			return a.Value
		}
	}
	return ""
}

// Has reports whether the attribute space:local is set.
func (n *Node) Has(space, local string) bool {
	if n == nil {
		return false
	}
	for _, a := range n.Attr {
		if a.Name.Local == local && a.Name.Space == space {
			return true
		}
	}
	return false
}

// Child is the first child element space:local (nil if none).
func (n *Node) Child(space, local string) *Node {
	if n == nil {
		return nil
	}
	for _, k := range n.Kids {
		if k.Is(space, local) {
			return k
		}
	}
	return nil
}

// Children are the child elements space:local.
func (n *Node) Children(space, local string) []*Node {
	if n == nil {
		return nil
	}
	var out []*Node
	for _, k := range n.Kids {
		if k.Is(space, local) {
			out = append(out, k)
		}
	}
	return out
}

// Elements are the child elements (no text).
func (n *Node) Elements() []*Node {
	var out []*Node
	for _, k := range n.Kids {
		if !k.IsText() {
			out = append(out, k)
		}
	}
	return out
}

// Path follows child elements of one namespace by their local names.
func (n *Node) Path(space string, locals ...string) *Node {
	for _, l := range locals {
		n = n.Child(space, l)
	}
	return n
}

// Find is the first element space:local at or under n, depth first.
func (n *Node) Find(space, local string) *Node {
	if n == nil {
		return nil
	}
	if n.Is(space, local) {
		return n
	}
	for _, k := range n.Kids {
		if f := k.Find(space, local); f != nil {
			return f
		}
	}
	return nil
}

// InnerText is the text under n.
func (n *Node) InnerText() string {
	if n == nil {
		return ""
	}
	var b strings.Builder
	var walk func(*Node)
	walk = func(n *Node) {
		if n.IsText() {
			b.WriteString(n.Text)
			return
		}
		for _, k := range n.Kids {
			walk(k)
		}
	}
	walk(n)
	return b.String()
}

// Parse reads an XML document into a tree; the root is a node without a
// name holding the top-level elements.
func Parse(data []byte) (*Node, error) {
	d := xml.NewDecoder(bytes.NewReader(data))
	d.Strict = true
	root := &Node{End: len(data)}
	stack := []*Node{root}
	for {
		start := int(d.InputOffset())
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		top := stack[len(stack)-1]
		switch t := tok.(type) {
		case xml.StartElement:
			n := &Node{Name: t.Name, Attr: t.Copy().Attr, Start: start}
			top.Kids = append(top.Kids, n)
			stack = append(stack, n)
		case xml.EndElement:
			top.End = int(d.InputOffset())
			stack = stack[:len(stack)-1]
		case xml.CharData:
			if len(stack) > 1 {
				top.Kids = append(top.Kids, &Node{Text: string(t), Start: start, End: int(d.InputOffset())})
			}
		}
	}
	return root, nil
}

// Root is the document's top element.
func (n *Node) Root() *Node {
	for _, k := range n.Kids {
		if !k.IsText() {
			return k
		}
	}
	return nil
}

// Esc escapes text for XML content and attribute values.
func Esc(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return strings.ReplaceAll(b.String(), "&#xA;", "\n")
}

// Attr escapes an attribute value (newlines kept as character
// references).
func Attr(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

// WellFormed reports whether data is well-formed XML.
func WellFormed(data []byte) error {
	d := xml.NewDecoder(bytes.NewReader(data))
	d.Strict = true
	for {
		_, err := d.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// WriteNode writes n back as XML, naming namespaces by prefixes
// (namespace URL → prefix; the XML namespace is xml:). It is how a
// piece of a source part that the model carries as an opaque inline
// (docs/DESIGN.md §7) is kept: compact, on one line. ok is false when
// a namespace in n has no prefix — the piece is then not carried, only
// named, as before.
func WriteNode(n *Node, prefixes map[string]string) (string, bool) {
	var sb strings.Builder
	ok := writeNode(&sb, n, prefixes)
	return sb.String(), ok
}

func writeNode(sb *strings.Builder, n *Node, prefixes map[string]string) bool {
	if n.IsText() {
		sb.WriteString(Esc(n.Text))
		return true
	}
	name, ok := prefixed(n.Name, prefixes)
	if !ok {
		return false
	}
	sb.WriteString("<" + name)
	for _, a := range n.Attr {
		if a.Name.Space == "xmlns" || a.Name.Local == "xmlns" && a.Name.Space == "" {
			continue // the part's own declarations: the writer's root names them
		}
		an, ok := prefixed(a.Name, prefixes)
		if !ok {
			return false
		}
		sb.WriteString(" " + an + `="` + Attr(a.Value) + `"`)
	}
	if len(n.Kids) == 0 {
		sb.WriteString("/>")
		return true
	}
	sb.WriteString(">")
	for _, k := range n.Kids {
		if !writeNode(sb, k, prefixes) {
			return false
		}
	}
	sb.WriteString("</" + name + ">")
	return true
}

// prefixed is a name with its namespace's prefix ("" namespace: the
// name as it is).
func prefixed(name xml.Name, prefixes map[string]string) (string, bool) {
	switch name.Space {
	case "":
		return name.Local, true
	case "http://www.w3.org/XML/1998/namespace":
		return "xml:" + name.Local, true
	}
	p, ok := prefixes[name.Space]
	if !ok {
		return "", false
	}
	return p + ":" + name.Local, true
}

// Splice is n's bytes with some of the elements under it replaced
// (ranges must not overlap).
func Splice(src []byte, n *Node, repl map[*Node]string) string {
	var parts []*Node
	for k := range repl {
		parts = append(parts, k)
	}
	sort.Slice(parts, func(i, j int) bool { return parts[i].Start < parts[j].Start })
	var b strings.Builder
	at := n.Start
	for _, k := range parts {
		b.Write(src[at:k.Start])
		b.WriteString(repl[k])
		at = k.End
	}
	b.Write(src[at:n.End])
	return b.String()
}
