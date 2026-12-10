package rtf

import (
	"errors"
	"strconv"
)

// kind is a node's kind in the parsed tree.
type kind uint8

const (
	group   kind = iota
	word         // a control word (\b0) or symbol (\~, \*, \-)
	text         // literal bytes
	hexByte      // \'hh: one byte in the current code page
	binary       // \binN's data
)

// node is a group, a control word or a run of bytes.
type node struct {
	kind     kind
	name     string // a word's name
	param    int    // a word's parameter
	hasParam bool
	data     []byte // text, the hex byte, or binary data
	kids     []*node
}

// maxDepth bounds nesting, so a hostile file cannot exhaust the stack.
const maxDepth = 512

var errNotRTF = errors.New(`rtf: not an RTF file (no {\rtf)`)

// parse reads RTF source into its group tree: the outer group.
func parse(src []byte) (*node, error) {
	i := 0
	for i < len(src) && (src[i] == ' ' || src[i] == '\r' || src[i] == '\n' || src[i] == '\t') {
		i++
	}
	if i+5 > len(src) || string(src[i:i+5]) != `{\rtf` {
		return nil, errNotRTF
	}
	p := &parser{src: src, i: i + 1}
	root := &node{kind: group}
	p.group(root, 1)
	return root, nil
}

type parser struct {
	src []byte
	i   int
}

// group reads a group's content up to its closing brace (or the end of
// the source: an unclosed group is closed there).
func (p *parser) group(g *node, depth int) {
	src := p.src
	for p.i < len(src) {
		c := src[p.i]
		switch c {
		case '{':
			p.i++
			k := &node{kind: group}
			if depth < maxDepth {
				p.group(k, depth+1)
				g.kids = append(g.kids, k)
			} else {
				p.skipGroup()
			}
		case '}':
			p.i++
			return
		case '\\':
			p.control(g)
		case '\r', '\n':
			p.i++
		default:
			start := p.i
			for p.i < len(src) && src[p.i] != '{' && src[p.i] != '}' && src[p.i] != '\\' && src[p.i] != '\r' && src[p.i] != '\n' {
				p.i++
			}
			g.add(&node{kind: text, data: src[start:p.i]})
		}
	}
}

// add appends a node, joining text to text.
func (g *node) add(n *node) {
	if n.kind == text && len(g.kids) > 0 {
		if last := g.kids[len(g.kids)-1]; last.kind == text {
			last.data = append(last.data[:len(last.data):len(last.data)], n.data...)
			return
		}
	}
	g.kids = append(g.kids, n)
}

func (p *parser) skipGroup() {
	depth := 1
	for p.i < len(p.src) && depth > 0 {
		switch p.src[p.i] {
		case '\\':
			p.i++
		case '{':
			depth++
		case '}':
			depth--
		}
		p.i++
	}
}

func isLetter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }
func isDigit(c byte) bool  { return c >= '0' && c <= '9' }

// control reads what follows a backslash.
func (p *parser) control(g *node) {
	src := p.src
	p.i++
	if p.i >= len(src) {
		return
	}
	if c := src[p.i]; !isLetter(c) {
		p.i++
		p.symbol(g, c)
		return
	}
	start := p.i
	for p.i < len(src) && isLetter(src[p.i]) && p.i-start < 32 {
		p.i++
	}
	n := &node{kind: word, name: string(src[start:p.i])}
	pstart := p.i
	if p.i < len(src) && src[p.i] == '-' && p.i+1 < len(src) && isDigit(src[p.i+1]) {
		p.i++
	}
	for p.i < len(src) && isDigit(src[p.i]) && p.i-pstart < 11 {
		p.i++
	}
	if p.i > pstart {
		v, err := strconv.Atoi(string(src[pstart:p.i]))
		if err == nil {
			n.param, n.hasParam = v, true
		}
	}
	if p.i < len(src) && src[p.i] == ' ' {
		p.i++ // the delimiter space belongs to the word
	}
	g.kids = append(g.kids, n)
	if n.name == "bin" && n.param > 0 {
		end := min(p.i+n.param, len(src))
		g.kids = append(g.kids, &node{kind: binary, data: src[p.i:end]})
		p.i = end
	}
}

// symbol reads a control symbol: \\, \{, \}, \'hh, a line end (\par)
// or another (\~, \-, \_, \*).
func (p *parser) symbol(g *node, c byte) {
	src := p.src
	switch c {
	case '\\', '{', '}':
		g.add(&node{kind: text, data: []byte{c}})
	case '\'':
		if p.i+2 <= len(src) {
			if v, err := strconv.ParseUint(string(src[p.i:p.i+2]), 16, 8); err == nil {
				g.kids = append(g.kids, &node{kind: hexByte, data: []byte{byte(v)}})
			}
			p.i += 2
		}
	case '\r', '\n':
		g.kids = append(g.kids, &node{kind: word, name: "par"})
	default:
		g.kids = append(g.kids, &node{kind: word, name: string(c)})
	}
}

// destination is a group's first control word (after \*): its name and
// whether it was starred.
func (g *node) destination() (name string, starred bool) {
	for _, k := range g.kids {
		if k.kind != word {
			if k.kind == text && len(trimSpace(k.data)) == 0 {
				continue
			}
			return "", starred
		}
		if k.name == "*" {
			starred = true
			continue
		}
		return k.name, starred
	}
	return "", starred
}

func trimSpace(b []byte) []byte {
	for len(b) > 0 && (b[0] == ' ' || b[0] == '\t') {
		b = b[1:]
	}
	for len(b) > 0 && (b[len(b)-1] == ' ' || b[len(b)-1] == '\t') {
		b = b[:len(b)-1]
	}
	return b
}
