// Package sexpr is InQuire's s-expression form (docs/DESIGN.md §3.8):
// an exact, convention-free dump of the content model and the bundle's
// layers, written .inqs. Djot and Markdown stay the writing surfaces;
// this form says the tree as a tree, so a nesting that a flat text
// encodes by a convention (indentation, a marker, a fence) cannot be
// read back slightly wrong.
//
// The syntax is Lisp-plain:
//
//	(kind :key value child…)
//
// a list's first item is its kind, :key value pairs are its fields, the
// rest its children. Strings are "…" with Go's escapes, numbers are bare
// (an integer, or a float with a dot or an exponent), true and false are
// symbols, and ; starts a comment that runs to the end of the line.
package sexpr

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// NodeKind is what a node is.
type NodeKind int

// The kinds of node.
const (
	List    NodeKind = iota // (…): Items
	Symbol                  // a bare word: Text
	Keyword                 // :name: Text is the name, without the colon
	String                  // "…": Text is the value, unquoted
	Int                     // 12, -3: Text is the literal
	Float                   // 1.5, 2e3: Text is the literal
)

// Node is one item of an s-expression.
type Node struct {
	Kind  NodeKind
	Text  string
	Items []Node
	Line  int // where it starts in the text read (1-based; 0 when made)
}

// Sym, Kw, Str and L make nodes.
func Sym(s string) Node { return Node{Kind: Symbol, Text: s} }

// Kw is a keyword.
func Kw(s string) Node { return Node{Kind: Keyword, Text: s} }

// Str is a string.
func Str(s string) Node { return Node{Kind: String, Text: s} }

// IntNode is an integer.
func IntNode(n int64) Node { return Node{Kind: Int, Text: strconv.FormatInt(n, 10)} }

// L is a list.
func L(items ...Node) Node { return Node{Kind: List, Items: items} }

// Bool is true or false.
func Bool(v bool) Node {
	if v {
		return Sym("true")
	}
	return Sym("false")
}

// Head is a list's kind: its first item's text when that is a symbol.
func (n Node) Head() string {
	if n.Kind == List && len(n.Items) > 0 && n.Items[0].Kind == Symbol {
		return n.Items[0].Text
	}
	return ""
}

// Parse reads every expression of a text.
func Parse(text string) ([]Node, error) {
	p := &parser{s: text, line: 1}
	var out []Node
	for {
		p.space()
		if p.i >= len(p.s) {
			return out, nil
		}
		n, err := p.node()
		if err != nil {
			return nil, err
		}
		out = append(out, n)
	}
}

// ParseOne reads a text holding one expression.
func ParseOne(text string) (Node, error) {
	ns, err := Parse(text)
	if err != nil {
		return Node{}, err
	}
	if len(ns) != 1 {
		return Node{}, fmt.Errorf("want one expression, found %d", len(ns))
	}
	return ns[0], nil
}

type parser struct {
	s    string
	i    int
	line int
}

func (p *parser) errf(format string, a ...any) error {
	return fmt.Errorf("line %d: %s", p.line, fmt.Sprintf(format, a...))
}

// space skips white space and ; comments.
func (p *parser) space() {
	for p.i < len(p.s) {
		c := p.s[p.i]
		switch {
		case c == '\n':
			p.line++
			p.i++
		case c == ' ' || c == '\t' || c == '\r':
			p.i++
		case c == ';':
			for p.i < len(p.s) && p.s[p.i] != '\n' {
				p.i++
			}
		default:
			return
		}
	}
}

func (p *parser) node() (Node, error) {
	line := p.line
	switch c := p.s[p.i]; c {
	case '(':
		p.i++
		n := Node{Kind: List, Line: line, Items: []Node{}}
		for {
			p.space()
			if p.i >= len(p.s) {
				return Node{}, fmt.Errorf("line %d: ( not closed", line)
			}
			if p.s[p.i] == ')' {
				p.i++
				return n, nil
			}
			item, err := p.node()
			if err != nil {
				return Node{}, err
			}
			n.Items = append(n.Items, item)
		}
	case ')':
		return Node{}, p.errf("unexpected )")
	case '"':
		s, err := p.str()
		return Node{Kind: String, Text: s, Line: line}, err
	case ':':
		p.i++
		if p.i < len(p.s) && p.s[p.i] == '"' {
			s, err := p.str()
			return Node{Kind: Keyword, Text: s, Line: line}, err
		}
		w := p.word()
		if w == "" {
			return Node{}, p.errf("a : without a name")
		}
		return Node{Kind: Keyword, Text: w, Line: line}, nil
	}
	w := p.word()
	if w == "" {
		r, _ := utf8.DecodeRuneInString(p.s[p.i:])
		return Node{}, p.errf("unexpected %q", r)
	}
	return Node{Kind: atomKind(w), Text: w, Line: line}, nil
}

// str reads a "…" string with Go's escapes.
func (p *parser) str() (string, error) {
	start := p.i
	p.i++
	for p.i < len(p.s) {
		switch p.s[p.i] {
		case '\\':
			p.i += 2
			continue
		case '\n':
			return "", p.errf("a string runs past the end of its line (write \\n)")
		case '"':
			p.i++
			s, err := strconv.Unquote(p.s[start:p.i])
			if err != nil {
				return "", p.errf("bad string %s: %v", p.s[start:p.i], err)
			}
			return s, nil
		}
		p.i++
	}
	return "", p.errf("string not closed")
}

func (p *parser) word() string {
	start := p.i
	for p.i < len(p.s) && !delimiter(p.s[p.i]) {
		p.i++
	}
	return p.s[start:p.i]
}

func delimiter(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '(' || c == ')' || c == '"' || c == ';'
}

func atomKind(w string) NodeKind {
	if _, err := strconv.ParseInt(w, 10, 64); err == nil {
		return Int
	}
	body := strings.TrimLeft(w, "+-")
	if body != "" && body[0] >= '0' && body[0] <= '9' {
		if _, err := strconv.ParseFloat(w, 64); err == nil {
			return Float
		}
	}
	return Symbol
}

// plainName reports whether a keyword's name needs no quotes.
func plainName(s string) bool {
	if s == "" || strings.HasPrefix(s, "\"") {
		return false
	}
	for _, r := range s {
		if r < 0x80 && delimiter(byte(r)) || unicode.IsSpace(r) || !unicode.IsPrint(r) {
			return false
		}
	}
	return true
}

// atom writes an atom.
func atom(n Node) string {
	switch n.Kind {
	case String:
		return strconv.Quote(n.Text)
	case Keyword:
		if plainName(n.Text) {
			return ":" + n.Text
		}
		return ":" + strconv.Quote(n.Text)
	}
	return n.Text
}

// Flat is a node on one line.
func Flat(n Node) string {
	var b strings.Builder
	flat(&b, n)
	return b.String()
}

func flat(b *strings.Builder, n Node) {
	if n.Kind != List {
		b.WriteString(atom(n))
		return
	}
	b.WriteByte('(')
	for i, it := range n.Items {
		if i > 0 {
			b.WriteByte(' ')
		}
		flat(b, it)
	}
	b.WriteByte(')')
}

// Width is the line length a list is kept on one line within.
const Width = 100

// Layout says how lists are broken over lines.
type Layout struct {
	// Flat: the list is written on one line, however long (a
	// paragraph: its text is one line, as a paragraph's is)
	Flat func(n Node) bool
	// Break: the list is written over lines whenever it has a list
	// child or more than one, however short (the document, a list of
	// items, a file's lines of base64)
	Break func(n Node) bool
}

// Format writes a node canonically: a list on one line when it fits
// (and Layout does not break it), else its head and leading fields on
// the first line and each child on a line of its own, two spaces in.
func Format(n Node, lay Layout) string {
	var b strings.Builder
	lay.write(&b, n, 0)
	return b.String()
}

func (lay Layout) write(b *strings.Builder, n Node, indent int) {
	if lay.flat(n, indent) {
		flat(b, n)
		return
	}
	b.WriteByte('(')
	lead := leading(n.Items, lay.Break != nil && lay.Break(n))
	for i := 0; i < lead; i++ {
		if i > 0 {
			b.WriteByte(' ')
		}
		lay.write(b, n.Items[i], indent+2)
	}
	for i := lead; i < len(n.Items); i++ {
		b.WriteString("\n")
		b.WriteString(strings.Repeat(" ", indent+2))
		it := n.Items[i]
		if it.Kind == Keyword && i+1 < len(n.Items) { // :key value on one line
			b.WriteString(atom(it))
			b.WriteByte(' ')
			i++
			it = n.Items[i]
		}
		lay.write(b, it, indent+2)
	}
	b.WriteByte(')')
}

// leading is how many items go on a broken list's first line: the head,
// and the atoms, :key value pairs and (@ …) attributes before its first
// child list.
func leading(items []Node, brk bool) int {
	i := 0
	for i < len(items) {
		it := items[i]
		switch {
		case it.Kind == Keyword && i+1 < len(items) && items[i+1].Kind == List && i > 0:
			// a :key (list) pair: on the first line when the list is
			// one of values (no list in it), else a child line of its own
			if !atomsOnly(items[i+1]) {
				return i
			}
			i += 2
		case it.Kind == Keyword && i+1 < len(items):
			i += 2
		case brk && it.Kind != List && it.Kind != Symbol:
			return i // a breaking list's strings go a line each (base64)
		case it.Kind != List || it.Head() == "@": // atoms and the attributes
			i++
		default:
			return i
		}
	}
	return i
}

func atomsOnly(n Node) bool {
	for _, it := range n.Items {
		if it.Kind == List {
			return false
		}
	}
	return true
}

func (lay Layout) flat(n Node, indent int) bool {
	if n.Kind != List {
		return true
	}
	if lay.Flat != nil && lay.Flat(n) {
		return true
	}
	hasList := false
	for _, it := range n.Items {
		if it.Kind == List {
			hasList = true
			if !lay.flat(it, indent+2) {
				return false
			}
		}
	}
	if (hasList || len(n.Items) > 2) && lay.Break != nil && lay.Break(n) {
		return false
	}
	return indent+len(Flat(n)) <= Width
}
