// Package tomlkeys finds the keys a layer's TOML has that InQuire does
// not read (styles.toml's and layout.toml's), with the key meant where
// a likely one is known: a typo or another program's name for a
// property (CSS's "colour", "break-before", "letter-spacing" before
// InQuire had it) is said, never ignored silently.
package tomlkeys

import (
	"reflect"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"
)

// Key is a key InQuire does not read: the table it stands in
// ("paragraph.Wrong", "page"; "" at the top), the key, and the key
// meant ("" if none is near).
type Key struct {
	Table   string
	Key     string
	Suggest string
}

// Where is the key as a TOML path: "paragraph.Wrong.colour".
func (k Key) Where() string {
	if k.Table == "" {
		return k.Key
	}
	return k.Table + "." + k.Key
}

// Unknown are the keys md's decoding into a value of type t left
// unread: the first of a run of them (an unknown table, not each key in
// it), each with the key meant from t's keys at its place or aliases
// (another program's names: "colour" → "color").
func Unknown(md toml.MetaData, t reflect.Type, aliases map[string]string) []Key {
	seen := map[string]bool{}
	var out []Key
	for _, k := range md.Undecoded() {
		k = k[:firstUnknown(t, k)+1] // an unknown table, not each key in it
		if seen[k.String()] {
			continue
		}
		seen[k.String()] = true
		parent := []string(k[:len(k)-1])
		name := k[len(k)-1]
		out = append(out, Key{Table: strings.Join(parent, "."), Key: name,
			Suggest: Suggest(name, Known(t, parent), aliases)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Where() < out[j].Where() })
	return out
}

// firstUnknown is the index of the first part of k that t has no key
// for (a map takes any key; the last part if all are known).
func firstUnknown(t reflect.Type, k toml.Key) int {
	for i, part := range k {
		for t != nil && (t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice || t.Kind() == reflect.Array) {
			t = t.Elem()
		}
		if t == nil {
			return len(k) - 1
		}
		switch t.Kind() {
		case reflect.Map:
			t = t.Elem()
		case reflect.Struct:
			var next reflect.Type
			for j := range t.NumField() {
				if tagName(t.Field(j)) == part {
					next = t.Field(j).Type
				}
			}
			if next == nil {
				return i
			}
			t = next
		default:
			return len(k) - 1
		}
	}
	return len(k) - 1
}

// Known are the keys t has at path (a map's keys are any: none known; a
// slice's element is its table).
func Known(t reflect.Type, path []string) []string {
	for t != nil {
		switch t.Kind() {
		case reflect.Pointer, reflect.Slice, reflect.Array:
			t = t.Elem()
			continue
		}
		break
	}
	if t == nil {
		return nil
	}
	if len(path) > 0 {
		switch t.Kind() {
		case reflect.Map:
			return Known(t.Elem(), path[1:])
		case reflect.Struct:
			for i := range t.NumField() {
				if name := tagName(t.Field(i)); name == path[0] {
					return Known(t.Field(i).Type, path[1:])
				}
			}
		}
		return nil
	}
	if t.Kind() != reflect.Struct {
		return nil
	}
	var out []string
	for i := range t.NumField() {
		if name := tagName(t.Field(i)); name != "" && name != "-" {
			out = append(out, name)
		}
	}
	return out
}

func tagName(f reflect.StructField) string {
	if !f.IsExported() {
		return ""
	}
	tag, _, _ := strings.Cut(f.Tag.Get("toml"), ",")
	if tag == "" {
		return f.Name
	}
	return tag
}

// Suggest is the known key name most likely means: an alias's, one that
// contains it or that it contains ("break-before" → "page-break-before"),
// else the nearest by edit distance (at most a third of its letters
// off); "" if none is near.
func Suggest(name string, known []string, aliases map[string]string) string {
	n := strings.ToLower(strings.ReplaceAll(name, "_", "-"))
	if a, ok := aliases[n]; ok {
		return a
	}
	for _, k := range known {
		if k == n {
			return k // its case or its underscores were off
		}
	}
	best, bestD := "", len(n)/3+1
	for _, k := range known {
		if len(n) >= 4 && (strings.HasSuffix(k, "-"+n) || strings.HasPrefix(k, n+"-")) {
			return k
		}
		if d := distance(n, k); d < bestD {
			best, bestD = k, d
		}
	}
	return best
}

// distance is the Levenshtein distance between a and b.
func distance(a, b string) int {
	prev := make([]int, len(b)+1)
	cur := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			c := 1
			if a[i-1] == b[j-1] {
				c = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+c)
		}
		prev, cur = cur, prev
	}
	return prev[len(b)]
}
