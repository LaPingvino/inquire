package bundle

import (
	"reflect"
	"strings"

	"github.com/BurntSushi/toml"
)

// A single file's front matter and a bundle's layer files hold the same
// TOML tables: [styles.paragraph.Lead] in the front matter is
// [paragraph.Lead] in styles.toml, [data] is data.toml's top level,
// [meta] is [meta] in data.toml. Splitting and joining move the tables'
// text and rewrite only their header lines, so comments, key order and
// formatting stay as written (docs/DESIGN.md §2). The front matter's
// tables come in the order meta, data, styles, layout; written in that
// order, a single file split into a bundle and joined again is the same
// bytes.

// chunk is a table of a TOML text: its header line (none for the keys
// before the first table) and the lines up to the next header, comments
// and blank lines included.
type chunk struct {
	header string // the header line without its newline; "" for the preamble
	path   string // the table's dotted name as written, "styles.paragraph.Lead"
	array  bool   // [[…]]
	lead   string // comment lines right before the header, which go with it
	text   string // the whole chunk: lead, header line and the lines after
}

// body is the chunk's text after its header line.
func (c chunk) body() string {
	if c.header == "" {
		return c.text
	}
	_, after, _ := strings.Cut(c.text[len(c.lead):], "\n")
	return after
}

// hasKeys reports whether a TOML text has a key line (not only comments
// and blank lines).
func hasKeys(s string) bool {
	for _, l := range strings.Split(s, "\n") {
		if t := strings.TrimSpace(l); t != "" && !strings.HasPrefix(t, "#") {
			return true
		}
	}
	return false
}

// chunks cuts a TOML text into its tables. ok is false when a line it
// cannot follow (an unclosed string or bracket) leaves the cut unsure.
func chunks(s string) ([]chunk, bool) {
	var out []chunk
	cur := chunk{}
	depth := 0  // brackets open in a value
	inStr := "" // a multi-line string's quotes, while in one
	lines := strings.SplitAfter(s, "\n")
	for _, line := range lines {
		if line == "" {
			continue
		}
		t := strings.TrimSpace(line)
		if inStr == "" && depth == 0 && strings.HasPrefix(t, "[") {
			if path, array, ok := headerPath(t); ok {
				lead := trailingComments(cur.text[len(cur.lead):])
				cur.text = cur.text[:len(cur.text)-len(lead)]
				if cur.text != "" || cur.header != "" {
					out = append(out, cur)
				}
				cur = chunk{header: strings.TrimRight(line, "\r\n"), path: path, array: array, lead: lead}
				cur.text = lead + line
				continue
			}
		}
		cur.text += line
		inStr, depth = scanValue(line, inStr, depth)
	}
	if cur.text != "" || cur.header != "" {
		out = append(out, cur)
	}
	return out, inStr == "" && depth == 0
}

// trailingComments are the comment lines at the end of s, after its
// last blank or key line.
func trailingComments(s string) string {
	lines := strings.SplitAfter(s, "\n")
	i := len(lines)
	for i > 0 && (lines[i-1] == "" || strings.HasPrefix(strings.TrimSpace(lines[i-1]), "#")) {
		i--
	}
	return strings.Join(lines[i:], "")
}

// headerPath is a table header's dotted name, spaces around the dots
// taken out.
func headerPath(t string) (string, bool, bool) {
	array := strings.HasPrefix(t, "[[")
	open, closing := "[", "]"
	if array {
		open, closing = "[[", "]]"
	}
	rest := t[len(open):]
	end := -1
	q := byte(0)
	for i := 0; i < len(rest); i++ {
		c := rest[i]
		switch {
		case q != 0:
			if c == q {
				q = 0
			}
		case c == '"' || c == '\'':
			q = c
		case strings.HasPrefix(rest[i:], closing):
			end = i
			i = len(rest)
		}
	}
	if end < 0 {
		return "", false, false
	}
	after := strings.TrimSpace(rest[end+len(closing):])
	if after != "" && !strings.HasPrefix(after, "#") {
		return "", false, false
	}
	parts := splitDotted(rest[:end])
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return strings.Join(parts, "."), array, true
}

// splitDotted splits a dotted key at the dots outside quotes.
func splitDotted(s string) []string {
	var out []string
	q := byte(0)
	start := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case q != 0:
			if c == q {
				q = 0
			}
		case c == '"' || c == '\'':
			q = c
		case c == '.':
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	return append(out, s[start:])
}

// scanValue follows a key/value line: the multi-line string it leaves
// open, the brackets and braces of an array or inline table it leaves
// open.
func scanValue(line, inStr string, depth int) (string, int) {
	for i := 0; i < len(line); i++ {
		if inStr != "" {
			if strings.HasPrefix(line[i:], inStr) {
				i += len(inStr) - 1
				inStr = ""
			} else if inStr == `"""` && line[i] == '\\' {
				i++
			}
			continue
		}
		c := line[i]
		switch {
		case c == '#':
			return inStr, depth
		case strings.HasPrefix(line[i:], `"""`), strings.HasPrefix(line[i:], `'''`):
			inStr = line[i : i+3]
			i += 2
		case c == '"' || c == '\'':
			j := i + 1
			for j < len(line) && line[j] != c {
				if c == '"' && line[j] == '\\' {
					j++
				}
				j++
			}
			i = j
		case c == '[' || c == '{':
			depth++
		case c == ']' || c == '}':
			depth--
		}
	}
	return inStr, depth
}

// layerOf is the layer a table belongs to: the first part of its name.
func layerOf(path string) string {
	first, _, _ := strings.Cut(path, ".")
	return strings.Trim(first, `"'`)
}

// rename rewrites a header line's name: the prefix taken off (from
// "styles.paragraph.Lead" to "paragraph.Lead") or put on.
func rename(header, prefix string, add bool) string {
	i := strings.IndexByte(header, '[')
	j := i + 1
	if strings.HasPrefix(header[i:], "[[") {
		j = i + 2
	}
	for j < len(header) && (header[j] == ' ' || header[j] == '\t') {
		j++
	}
	if add {
		return header[:j] + prefix + "." + header[j:]
	}
	rest := header[j:]
	k := len(prefix)
	for k < len(rest) && (rest[k] == ' ' || rest[k] == '\t') {
		k++
	}
	if k < len(rest) && rest[k] == '.' {
		k++
	}
	for k < len(rest) && (rest[k] == ' ' || rest[k] == '\t') {
		k++
	}
	return header[:j] + rest[k:]
}

// withHeader is a chunk's text with another header line.
func withHeader(c chunk, header string) string {
	return c.lead + header + c.text[len(c.lead)+len(c.header):]
}

// splitFront cuts a front matter into the layers' files: styles.toml,
// layout.toml and data.toml (data with [meta]). ok is false when it
// cannot be done by moving text (a table of no layer, keys outside any
// table, a layer's own keys after its tables); the caller then encodes
// the decoded values.
func splitFront(front string) (styles, layout, data string, ok bool) {
	cs, ok := chunks(front)
	if !ok {
		return "", "", "", false
	}
	var pre string
	if len(cs) > 0 && cs[0].header == "" {
		if hasKeys(cs[0].text) {
			return "", "", "", false
		}
		pre = cs[0].text
		cs = cs[1:]
	}
	out := map[string]*strings.Builder{"styles": {}, "layout": {}, "data": {}}
	var meta strings.Builder
	for i, c := range cs {
		lead := ""
		if i == 0 {
			lead = pre // comments before the first table go with it
		}
		layer := layerOf(c.path)
		switch layer {
		case "meta":
			meta.WriteString(lead + c.text)
			continue
		case "check": // the front matter's own [check]: layout.toml's, as written
			out["layout"].WriteString(lead + c.text)
			continue
		case "styles", "layout", "data":
		default:
			return "", "", "", false
		}
		w := out[layer]
		if c.path == layer { // the layer's own keys: the file's top level
			if c.array || w.Len() > 0 && hasKeys(c.body()) {
				return "", "", "", false
			}
			w.WriteString(lead + c.lead + c.body())
			continue
		}
		w.WriteString(lead + withHeader(c, rename(c.header, layer, false)))
	}
	return out["styles"].String(), out["layout"].String(), joinData(meta.String(), out["data"].String()), true
}

// firstChunkText is the keys before a TOML text's first table.
func firstChunkText(s string) string {
	cs, _ := chunks(s)
	if len(cs) > 0 && cs[0].header == "" {
		return cs[0].text
	}
	return ""
}

// joinLayer is a layer file's text as front-matter tables: its top-level
// keys under [name], its tables' names prefixed with name.
func joinLayer(name, text string) (string, bool) {
	cs, ok := chunks(text)
	if !ok {
		return "", false
	}
	var b strings.Builder
	for _, c := range cs {
		if c.header == "" {
			if hasKeys(c.text) {
				lead := leadingComments(c.text)
				b.WriteString(lead + "[" + name + "]\n" + c.text[len(lead):])
			} else {
				b.WriteString(c.text)
			}
			continue
		}
		b.WriteString(withHeader(c, rename(c.header, name, true)))
	}
	return b.String(), true
}

// splitData parts data.toml into its [meta] tables and the rest.
func splitData(text string) (meta, data string, ok bool) {
	cs, ok := chunks(text)
	if !ok {
		return "", "", false
	}
	var m, d strings.Builder
	for _, c := range cs {
		if c.header != "" && layerOf(c.path) == "meta" {
			m.WriteString(c.text)
		} else {
			d.WriteString(c.text)
		}
	}
	return m.String(), d.String(), true
}

// sameTOML reports whether two TOML texts decode to the same values.
func sameTOML(a, b string) bool {
	var x, y map[string]any
	if _, err := toml.Decode(a, &x); err != nil {
		return false
	}
	if _, err := toml.Decode(b, &y); err != nil {
		return false
	}
	if len(x) == 0 && len(y) == 0 {
		return true
	}
	return reflect.DeepEqual(x, y)
}

// metaOf is the [meta] a TOML text holds.
func metaOf(text string) (Meta, bool) {
	var v struct {
		Meta Meta `toml:"meta"`
	}
	_, err := toml.Decode(text, &v)
	return v.Meta, err == nil
}

// metaTable is meta encoded as a [meta] table, with a blank line after.
func metaTable(m Meta) string {
	if m == (Meta{}) {
		return ""
	}
	s, _ := encodeTOML(map[string]any{"meta": m})
	return s + "\n"
}

// dataParts are data.toml's [meta] tables and its data, each as text:
// the text as written when it still says what Meta and Data hold, else
// encoded again (that part only).
func (b *Bundle) dataParts() (meta, data string, ok bool) {
	if b.DataTOML == "" {
		meta = metaTable(b.Meta)
		if len(b.Data) > 0 {
			data, _ = encodeTOML(b.Data)
			data += "\n"
		}
		return meta, data, true
	}
	meta, data, ok = splitData(b.DataTOML)
	if !ok {
		return "", "", false
	}
	if m, mok := metaOf(meta); !mok || m != b.Meta {
		meta = metaTable(b.Meta)
	}
	var d map[string]any
	if _, err := toml.Decode(data, &d); err != nil || !reflect.DeepEqual(nonNil(d), nonNil(b.Data)) {
		data = ""
		if len(b.Data) > 0 {
			data, _ = encodeTOML(b.Data)
			data += "\n"
		}
	}
	return meta, data, true
}

func nonNil(m map[string]any) map[string]any {
	if m == nil {
		return map[string]any{}
	}
	return m
}

// joinText is the front matter of the bundle's layers, by moving their
// text (ok false: a layer's text could not be followed).
func (b *Bundle) joinText() (string, bool) {
	meta, data, ok := b.dataParts()
	if !ok {
		return "", false
	}
	dataPart, ok := joinLayer("data", data)
	if !ok {
		return "", false
	}
	stylesPart, ok1 := joinLayer("styles", b.StylesTOML)
	layoutPart, ok2 := joinLayer("layout", b.LayoutTOML)
	if !ok1 || !ok2 {
		return "", false
	}
	var out strings.Builder
	for _, p := range []string{meta, dataPart, stylesPart, layoutPart} {
		if strings.TrimSpace(p) == "" {
			continue
		}
		if s := out.String(); s != "" && !strings.HasSuffix(s, "\n") {
			out.WriteString("\n")
		}
		out.WriteString(p)
	}
	f := out.String()
	if strings.HasSuffix(f, "\n\n") && b.DataTOML == "" && strings.TrimSpace(stylesPart+layoutPart) == "" {
		f = strings.TrimRight(f, "\n") + "\n" // encoded data last: no blank line before the +++
	}
	return f, true
}

// leadingComments are the comment lines s starts with.
func leadingComments(s string) string {
	n := 0
	for _, l := range strings.SplitAfter(s, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(l), "#") {
			break
		}
		n += len(l)
	}
	return s[:n]
}

// joinData is data.toml of its [meta] tables and its data: the data's
// own keys first (TOML has them before any table), then [meta], then the
// data's tables.
func joinData(meta, data string) string {
	if keys := firstChunkText(data); keys != "" {
		return keys + meta + data[len(keys):]
	}
	return meta + data
}
