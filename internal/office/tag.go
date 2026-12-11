package office

import (
	"regexp"
	"strings"
)

// The start tags of an element patched in place (a style's properties
// changed, docs/DESIGN.md §7): its attributes as written, some set,
// some dropped, the rest as they were.

// TagAttr is an attribute of a start tag as written: its qualified name
// and its value (escaped, without quotes).
type TagAttr struct{ Name, Value string }

var tagAttrRE = regexp.MustCompile(`([\w:.-]+)\s*=\s*("[^"]*"|'[^']*')`)

// StartTag is the start tag at the start of x (up to its ">", quotes
// heeded).
func StartTag(x string) string {
	q := byte(0)
	for i := 0; i < len(x); i++ {
		switch c := x[i]; {
		case q != 0:
			if c == q {
				q = 0
			}
		case c == '"' || c == '\'':
			q = c
		case c == '>':
			return x[:i+1]
		}
	}
	return x
}

// TagName is a start tag's element name ("w:spacing").
func TagName(tag string) string {
	tag = strings.TrimPrefix(tag, "<")
	if i := strings.IndexAny(tag, " \t\r\n/>"); i >= 0 {
		return tag[:i]
	}
	return tag
}

// TagAttrs are a start tag's attributes, in order.
func TagAttrs(tag string) []TagAttr {
	rest := strings.TrimPrefix(tag, "<"+TagName(tag))
	var out []TagAttr
	for _, m := range tagAttrRE.FindAllStringSubmatch(rest, -1) {
		out = append(out, TagAttr{m[1], m[2][1 : len(m[2])-1]})
	}
	return out
}

// Attrs are attributes as written in a start tag (` a="1" b="2"`), in
// order.
func Attrs(s string) []TagAttr { return TagAttrs("<x" + s + ">") }

// SetTagAttrs is a start tag with the attributes drop names left out and
// add set (where one of the same name stands, else after the others),
// its name and its closing ("/>" or ">") as they were.
func SetTagAttrs(tag string, drop func(name string) bool, add []TagAttr) string {
	var b strings.Builder
	b.WriteString("<" + TagName(tag))
	set := map[string]string{}
	for _, a := range add {
		set[a.Name] = a.Value
	}
	put := func(name, value string) {
		b.WriteString(` ` + name + `="` + strings.ReplaceAll(value, `"`, "&quot;") + `"`)
	}
	done := map[string]bool{}
	for _, a := range TagAttrs(tag) {
		if v, ok := set[a.Name]; ok {
			put(a.Name, v)
			done[a.Name] = true
		} else if drop == nil || !drop(a.Name) {
			put(a.Name, a.Value)
		}
	}
	for _, a := range add {
		if !done[a.Name] {
			put(a.Name, a.Value)
		}
	}
	end := strings.TrimSuffix(tag, ">")
	closing := ">"
	if strings.HasSuffix(end, "/") {
		end, closing = strings.TrimSuffix(end, "/"), "/>"
	}
	b.WriteString(end[len(strings.TrimRight(end, " \t\r\n")):] + closing) // its closing as written
	return b.String()
}

// Warner is warn, or one that says nothing when nil.
func Warner(warn func(string)) func(string) {
	if warn == nil {
		return func(string) {}
	}
	return warn
}

// StyleRewritten is the loss of a style a patch writes anew, as what of
// it cannot change in place (lost) has it: what InQuire does not model
// in it goes.
func StyleRewritten(name string, lost []string) string {
	return "style " + name + " is written anew (" + strings.Join(lost, ", ") +
		" cannot change in place): what InQuire does not model in it is dropped"
}
