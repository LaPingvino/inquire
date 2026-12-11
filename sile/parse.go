package sile

import (
	"bytes"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"io"
	"strings"
)

// node is a piece of a SIL document: text, or a command (an environment
// too) with its options and content.
type node struct {
	cmd  string // "" for text
	text string // the text, escapes undone; a passthrough command's content as it is
	opts []kv
	kids []*node
	// raw: the content is passthrough (text holds it)
	raw bool
	// start and end are where it is in the source (XML: not known)
	start, end int
}

type kv struct{ k, v string }

func (n *node) opt(k string) string {
	for _, o := range n.opts {
		if o.k == k {
			return o.v
		}
	}
	return ""
}

func (n *node) has(k string) bool {
	for _, o := range n.opts {
		if o.k == k {
			return true
		}
	}
	return false
}

// passthrough are the commands whose content SILE does not read as SIL.
var passthrough = map[string]bool{"ftl": true, "lua": true, "math": true, "raw": true, "script": true, "sil": true,
	"use": true, "xml": true}

// ErrNotSILE is returned for data that is not a SIL document.
var ErrNotSILE = errors.New("sile: not a SILE document")

// parse reads a SIL (or SILE XML) document into its nodes.
func parse(data []byte) ([]*node, error) {
	t := bytes.TrimLeft(data, " \t\r\n\ufeff")
	if bytes.HasPrefix(t, []byte("<")) {
		return parseXML(data)
	}
	p := &parser{src: data}
	nodes := p.content(false, "")
	if p.err != nil {
		return nil, p.err
	}
	return nodes, nil
}

type parser struct {
	src []byte
	i   int
	err error
}

func isIdent(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == ':' || c == '-' || c == '_'
}

// content reads nodes up to a closing brace (inBraces) or \end{env}.
//
//nolint:gocyclo // one case a kind of token
func (p *parser) content(inBraces bool, env string) []*node {
	var out []*node
	var text strings.Builder
	start := p.i
	flush := func() {
		if text.Len() > 0 {
			out = append(out, &node{text: text.String(), start: start, end: p.i})
			text.Reset()
		}
	}
	for p.i < len(p.src) && p.err == nil {
		c := p.src[p.i]
		switch {
		case c == '}' && inBraces:
			flush()
			return out
		case c == '%':
			for p.i < len(p.src) && p.src[p.i] != '\n' {
				p.i++
			}
			p.i++ // and its line's end
		case c == '\\' && p.i+1 < len(p.src) && strings.IndexByte(`\{}%`, p.src[p.i+1]) >= 0:
			if text.Len() == 0 {
				start = p.i
			}
			text.WriteByte(p.src[p.i+1])
			p.i += 2
		case c == '\\' && p.i+1 < len(p.src) && isIdent(p.src[p.i+1]):
			at := p.i
			p.i++
			j := p.i
			for p.i < len(p.src) && isIdent(p.src[p.i]) {
				p.i++
			}
			name := string(p.src[j:p.i])
			if name == "end" && env != "" {
				if got := p.peekGroup(); got == env {
					flush()
					p.group()
					return out
				}
			}
			flush()
			n := p.command(name, at)
			out = append(out, n)
			start = p.i
		default:
			if text.Len() == 0 {
				start = p.i
			}
			text.WriteByte(c)
			p.i++
		}
	}
	if inBraces || env != "" {
		p.err = errors.New("sile: a brace or environment is not closed")
	}
	flush()
	return out
}

// command reads a command's options and content (an environment's up to
// its \end).
func (p *parser) command(name string, at int) *node {
	n := &node{cmd: name, start: at}
	if name == "begin" {
		n.opts = p.options()
		n.cmd = p.group()
		if passthrough[n.cmd] {
			end := `\end{` + n.cmd + "}"
			k := bytes.Index(p.src[p.i:], []byte(end))
			if k < 0 {
				p.err = errors.New("sile: " + n.cmd + " environment is not closed")
				return n
			}
			n.text, n.raw = string(p.src[p.i:p.i+k]), true
			p.i += k + len(end)
		} else {
			n.kids = p.content(false, n.cmd)
		}
		n.end = p.i
		return n
	}
	n.opts = p.options()
	if p.i < len(p.src) && p.src[p.i] == '{' {
		p.i++
		if passthrough[name] {
			depth, j := 1, p.i
			for ; j < len(p.src) && depth > 0; j++ {
				switch p.src[j] {
				case '{':
					depth++
				case '}':
					depth--
				}
			}
			n.text, n.raw = string(p.src[p.i:j-1]), true
			p.i = j
		} else {
			n.kids = p.content(true, "")
			p.i++ // }
		}
	}
	n.end = p.i
	return n
}

// options reads [k=v,…] if there is one.
//
//nolint:gocyclo // a scanner: one case a character that ends a part
func (p *parser) options() []kv {
	if p.i >= len(p.src) || p.src[p.i] != '[' {
		return nil
	}
	p.i++
	var out []kv
	for p.i < len(p.src) && p.src[p.i] != ']' {
		for p.i < len(p.src) && strings.IndexByte(" \t\r\n,;", p.src[p.i]) >= 0 {
			p.i++
		}
		j := p.i
		for p.i < len(p.src) && strings.IndexByte("=,;]", p.src[p.i]) < 0 {
			p.i++
		}
		k := strings.TrimSpace(string(p.src[j:p.i]))
		v := ""
		if p.i < len(p.src) && p.src[p.i] == '=' {
			p.i++
			for p.i < len(p.src) && (p.src[p.i] == ' ' || p.src[p.i] == '\t') {
				p.i++
			}
			if p.i < len(p.src) && p.src[p.i] == '"' {
				p.i++
				var b strings.Builder
				for p.i < len(p.src) && p.src[p.i] != '"' {
					if p.src[p.i] == '\\' && p.i+1 < len(p.src) && p.src[p.i+1] == '"' {
						p.i++ // SILE's one escape in a quoted value
					}
					b.WriteByte(p.src[p.i])
					p.i++
				}
				p.i++
				v = b.String()
			} else {
				j := p.i
				for p.i < len(p.src) && strings.IndexByte(",;]", p.src[p.i]) < 0 {
					p.i++
				}
				v = strings.TrimSpace(string(p.src[j:p.i]))
			}
		}
		if k != "" {
			out = append(out, unhex(k, v))
		}
	}
	p.i++ // ]
	return out
}

// group reads {name}.
func (p *parser) group() string {
	if p.i >= len(p.src) || p.src[p.i] != '{' {
		return ""
	}
	j := bytes.IndexByte(p.src[p.i:], '}')
	if j < 0 {
		p.err = errors.New("sile: a brace is not closed")
		return ""
	}
	s := string(p.src[p.i+1 : p.i+j])
	p.i += j + 1
	return strings.TrimSpace(s)
}

func (p *parser) peekGroup() string {
	i := p.i
	s := p.group()
	p.i = i
	return s
}

// parseXML reads SILE's XML form: elements are commands, attributes
// their options.
// unhex is an option written in hex (hexKey) as it was.
func unhex(k, v string) kv {
	if h, ok := strings.CutPrefix(k, hexKey); ok {
		hk, err1 := hex.DecodeString(h)
		hv, err2 := hex.DecodeString(v)
		if err1 == nil && err2 == nil {
			return kv{string(hk), string(hv)}
		}
	}
	return kv{k, v}
}

// IsXML reports whether data is a document in SILE's XML form: its root
// element <sile> or <document>.
func IsXML(data []byte) bool {
	d := xml.NewDecoder(bytes.NewReader(data))
	d.Strict = false
	for {
		tok, err := d.Token()
		if err != nil {
			return false
		}
		if t, ok := tok.(xml.StartElement); ok {
			return t.Name.Local == "sile" || t.Name.Local == "document"
		}
	}
}

func parseXML(data []byte) ([]*node, error) {
	d := xml.NewDecoder(bytes.NewReader(data))
	d.Strict = false
	root := &node{}
	stack := []*node{root}
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, ErrNotSILE
		}
		top := stack[len(stack)-1]
		switch t := tok.(type) {
		case xml.StartElement:
			n := &node{cmd: t.Name.Local}
			for _, a := range t.Attr {
				n.opts = append(n.opts, kv{a.Name.Local, a.Value})
			}
			top.kids = append(top.kids, n)
			stack = append(stack, n)
		case xml.EndElement:
			if len(stack) > 1 {
				stack = stack[:len(stack)-1]
			}
		case xml.CharData:
			if passthrough[top.cmd] {
				top.text += string(t)
				top.raw = true
				continue
			}
			top.kids = append(top.kids, &node{text: string(t)})
		}
	}
	if len(root.kids) == 0 {
		return nil, ErrNotSILE
	}
	return root.kids, nil
}
