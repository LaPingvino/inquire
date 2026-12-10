package bundle

import (
	"reflect"
	"strings"

	"github.com/BurntSushi/toml"
	"gopkg.in/yaml.v3"
)

// A single file's front matter is written back as it was read, byte for
// byte, while the metadata still says what it said then. When the model's
// Meta changed (a translation's title and lang, say), only the changed
// keys' lines are written again, where they stand; a key the front matter
// did not have is added to its [meta] (or made). The rest of its bytes
// stay as written.

// metaField is a Meta field: its key and its value as text ("" unset).
type metaField struct {
	key   string
	value any // string or int
	zero  bool
}

// metaFields are a Meta's fields by their front-matter keys, in order.
func metaFields(m Meta) []metaField {
	v := reflect.ValueOf(m)
	t := v.Type()
	out := make([]metaField, 0, t.NumField())
	for i := range t.NumField() {
		k, _, _ := strings.Cut(t.Field(i).Tag.Get("toml"), ",")
		if k == "" || k == "-" {
			continue
		}
		out = append(out, metaField{key: k, value: v.Field(i).Interface(), zero: v.Field(i).IsZero()})
	}
	return out
}

// metaChanges are the fields of now that differ from was.
func metaChanges(was, now Meta) []metaField {
	a, b := metaFields(was), metaFields(now)
	var out []metaField
	for i := range b {
		if a[i].value != b[i].value {
			out = append(out, b[i])
		}
	}
	return out
}

// frontOut is the front matter to write: Front as written while Meta is
// what was read; else Front with the changed keys written again. yaml
// says it is YAML; "" with no front matter needed.
func (b *Bundle) frontOut() (front string, isYAML bool) {
	if b.Meta == b.metaRead {
		return b.Front, b.FrontYAML
	}
	if b.FrontYAML || b.Front == "" && b.Dialect == Markdown {
		return yamlWithMeta(b.Front, b.metaRead, b.Meta), true
	}
	return tomlWithMeta(b.Front, b.metaRead, b.Meta), false
}

// tomlLine is a key line of a TOML front matter.
type tomlLine struct {
	i      int  // its index in the lines
	single bool // its value ends on the line
}

// tomlFront is a TOML front matter's lines, and where its [meta] keys are.
type tomlFront struct {
	lines      []string
	keys       map[string]tomlLine // the [meta] keys' lines
	top        map[string]tomlLine // the meta keys' lines outside any table
	metaLast   int                 // [meta]'s last key line (its header without keys), -1 none
	topLast    int                 // the last key line outside any table, -1 none
	firstTable int                 // the first table's header line
}

// scanTOMLFront finds a front matter's [meta] keys.
func scanTOMLFront(front string) *tomlFront {
	lines := strings.SplitAfter(front, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	f := &tomlFront{lines: lines, keys: map[string]tomlLine{}, top: map[string]tomlLine{}, metaLast: -1, topLast: -1, firstTable: len(lines)}
	table, inStr, depth := "", "", 0
	for i, line := range lines {
		t := strings.TrimSpace(line)
		if inStr != "" || depth != 0 {
			inStr, depth = scanValue(line, inStr, depth)
			continue
		}
		if p, ok := tableOf(t); ok {
			table = p
			f.firstTable = min(f.firstTable, i)
			if p == "meta" {
				f.metaLast = i
			}
			continue
		}
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		inStr, depth = scanValue(line, inStr, depth)
		keys := f.keys
		switch table {
		case "meta":
			f.metaLast = i
		case "":
			f.topLast, keys = i, f.top
		default:
			continue
		}
		if k, _, ok := strings.Cut(t, "="); ok {
			keys[strings.Trim(strings.TrimSpace(k), `"'`)] = tomlLine{i: i, single: inStr == "" && depth == 0}
		}
	}
	return f
}

// line is where a meta key stands: in [meta], else outside any table
// (where [meta] has no value for it).
func (f *tomlFront) line(key string) (tomlLine, bool) {
	if l, ok := f.keys[key]; ok {
		return l, true
	}
	l, ok := f.top[key]
	return l, ok
}

// add puts key lines at the end of [meta]; without one, after the keys
// outside any table, or else in a [meta] made before the first table.
func (f *tomlFront) add(add string) {
	at := f.metaLast
	if at < 0 {
		at = f.topLast
	}
	if at >= 0 {
		if !strings.HasSuffix(f.lines[at], "\n") {
			f.lines[at] += "\n"
		}
		f.lines[at] += add
		return
	}
	if f.firstTable < len(f.lines) {
		add += "\n" // a blank line before the next table
	}
	if n := f.firstTable; n > 0 && !strings.HasSuffix(f.lines[n-1], "\n") {
		f.lines[n-1] += "\n"
	}
	f.lines = append(f.lines[:f.firstTable], append([]string{"[meta]\n" + add}, f.lines[f.firstTable:]...)...)
}

// tomlWithMeta is a TOML front matter with the fields that changed from
// was to now written again in its [meta] table (made when it has none);
// when that cannot be done line by line, the front matter's values
// encoded again.
func tomlWithMeta(front string, was, now Meta) string {
	f := scanTOMLFront(front)
	var adds []string
	for _, c := range metaChanges(was, now) {
		l, ok := f.line(c.key)
		switch {
		case ok && !l.single:
			return reencoded(front, now)
		case ok && c.zero:
			f.lines[l.i] = ""
		case ok:
			f.lines[l.i] = tomlKey(c) + tomlComment(f.lines[l.i]) + eol(f.lines[l.i])
		case !c.zero:
			adds = append(adds, tomlKey(c)+"\n")
		}
	}
	if len(adds) > 0 {
		f.add(strings.Join(adds, ""))
	}
	out := strings.Join(f.lines, "")
	if !sameFront(out, front, now) {
		return reencoded(front, now)
	}
	return out
}

// tomlKey is a field as a TOML key line, without its line end.
func tomlKey(f metaField) string {
	s, _ := encodeTOML(map[string]any{f.key: f.value})
	return strings.TrimRight(s, "\n")
}

// tomlComment is a key line's comment after its value (" # …"), "" none.
func tomlComment(line string) string {
	_, val, _ := strings.Cut(strings.TrimRight(line, "\r\n"), "=")
	q := byte(0)
	for i := 0; i < len(val); i++ {
		c := val[i]
		switch {
		case q != 0:
			if c == '\\' && q == '"' {
				i++
			} else if c == q {
				q = 0
			}
		case c == '"' || c == '\'':
			q = c
		case c == '#':
			j := i
			for j > 0 && (val[j-1] == ' ' || val[j-1] == '\t') {
				j--
			}
			return val[j:]
		}
	}
	return ""
}

// eol is a line's line end.
func eol(line string) string {
	switch {
	case strings.HasSuffix(line, "\r\n"):
		return "\r\n"
	case strings.HasSuffix(line, "\n"):
		return "\n"
	}
	return ""
}

// sameFront reports whether a rewritten TOML front matter holds now as
// its metadata and the old one's other values.
func sameFront(out, old string, now Meta) bool {
	c, err := Parse("+++\n" + out + "+++\n")
	if err != nil || c.Meta != now {
		return false
	}
	var a, b map[string]any
	if _, err := toml.Decode(out, &a); err != nil {
		return false
	}
	if _, err := toml.Decode(old, &b); err != nil {
		return false
	}
	for k := range MetaKeys() {
		delete(a, k)
		delete(b, k)
	}
	delete(a, "meta")
	delete(b, "meta")
	return reflect.DeepEqual(nonNil(a), nonNil(b))
}

// reencoded is a front matter's values with now as its [meta], encoded
// again (comments and order are lost, the values kept).
func reencoded(front string, now Meta) string {
	var m map[string]any
	if _, err := toml.Decode(front, &m); err != nil || m == nil {
		m = map[string]any{}
	}
	delete(m, "meta")
	for k := range MetaKeys() {
		delete(m, k)
	}
	if now != (Meta{}) {
		m["meta"] = now
	}
	s, _ := encodeTOML(m)
	return s
}

// yamlSpan is a top-level YAML key's lines: its own and its
// continuation lines.
type yamlSpan struct{ from, to int }

// yamlKeys are a YAML front matter's top-level keys (lower case) and
// where they stand.
func yamlKeys(lines []string) map[string]yamlSpan {
	keys := map[string]yamlSpan{}
	cont := func(l string) bool {
		return strings.HasPrefix(l, " ") || strings.HasPrefix(l, "\t") || strings.HasPrefix(l, "- ")
	}
	for i, l := range lines {
		if l == "" || cont(l) || l[0] == '#' || l[0] == '-' {
			continue
		}
		k, _, ok := strings.Cut(l, ":")
		if !ok {
			continue
		}
		j := i + 1
		for j < len(lines) && cont(lines[j]) {
			j++
		}
		keys[strings.ToLower(strings.Trim(strings.TrimSpace(k), `"'`))] = yamlSpan{i, j}
	}
	return keys
}

// yamlWithMeta is a YAML front matter with the fields that changed from
// was to now written again as its top-level keys, pandoc's way (a key's
// continuation lines go with it); a key it did not have is added at its
// end.
func yamlWithMeta(front string, was, now Meta) string {
	lines := strings.SplitAfter(front, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	keys := yamlKeys(lines)
	if _, ok := keys["meta"]; ok { // which of meta: and a top-level key counts is not sure
		return yamlReencoded(front, was, now)
	}
	var adds []string
	for _, f := range metaChanges(was, now) {
		line := ""
		if !f.zero {
			v, _ := yaml.Marshal(f.value)
			line = f.key + ": " + strings.TrimRight(string(v), "\n") + "\n"
		}
		s, ok := keys[f.key]
		if !ok {
			adds = append(adds, line)
			continue
		}
		lines[s.from] = line
		for j := s.from + 1; j < s.to; j++ {
			lines[j] = ""
		}
	}
	out := strings.Join(lines, "")
	if out != "" && !strings.HasSuffix(out, "\n") {
		out += "\n"
	}
	out += strings.Join(adds, "")
	if c := (&Bundle{Front: out}); c.parseYAMLFront() != nil || !onlyGuessed(c.Meta, now) {
		return yamlReencoded(front, was, now)
	}
	return out
}

// onlyGuessed reports whether a and b differ only in a kind the
// front matter does not say (guessed from the slides' conventions).
func onlyGuessed(a, b Meta) bool {
	a.Kind, a.SlideLevel = b.Kind, b.SlideLevel
	return a == b
}

// yamlReencoded is a YAML front matter's values with the changed fields
// set as top-level keys (and taken out of its meta: table), encoded
// again (comments and order are lost, the values kept).
func yamlReencoded(front string, was, now Meta) string {
	var m map[string]any
	if err := yaml.Unmarshal([]byte(front), &m); err != nil || m == nil {
		m = map[string]any{}
	}
	inner, _ := m["meta"].(map[string]any)
	for _, f := range metaChanges(was, now) {
		for k := range m {
			if strings.EqualFold(k, f.key) {
				delete(m, k)
			}
		}
		delete(inner, f.key)
		if !f.zero {
			m[f.key] = f.value
		}
	}
	s, _ := yaml.Marshal(m)
	return string(s)
}

// tableOf is a header line's table name (ok false: not a header).
func tableOf(t string) (string, bool) {
	if !strings.HasPrefix(t, "[") {
		return "", false
	}
	p, _, ok := headerPath(t)
	return p, ok
}
