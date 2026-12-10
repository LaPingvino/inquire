// Package djot reads and writes InQuire's content layer: Djot-style text
// with attributes, fields, footnotes, tables and CriticMarkup
// (docs/DESIGN.md §3). Parse keeps each top-level block's byte range, so
// an edit replaces those bytes only; Write is the canonical form for
// text InQuire generates (imports, conversions).
package djot

import (
	"strings"

	"github.com/LaPingvino/inquire/model"
)

// ParseAttr reads an attribute block "{…}" at the start of s: the
// attributes, the raw format of {=fmt …} ("" if none), and the bytes it
// took; ok false if s does not start with one.
//
//nolint:gocyclo,funlen // one case a kind of item
func ParseAttr(s string) (a model.Attr, format string, n int, ok bool) {
	if !strings.HasPrefix(s, "{") {
		return a, "", 0, false
	}
	i := 1
	first := true
	for i < len(s) {
		c := s[i]
		switch {
		case c == '}':
			if first && format == "" && a.Empty() {
				return a, "", 0, false // {} is text
			}
			return a, format, i + 1, true
		case c == ' ' || c == '\t' || c == '\n':
			i++
			continue
		case c == '=' && first:
			j := i + 1
			for j < len(s) && isNameByte(s[j]) {
				j++
			}
			if j == i+1 {
				return a, "", 0, false
			}
			format = s[i+1 : j]
			i = j
		case c == '.':
			j := i + 1
			for j < len(s) && isNameByte(s[j]) {
				j++
			}
			if j == i+1 {
				return a, "", 0, false
			}
			a.Classes = append(a.Classes, s[i+1:j])
			i = j
		case c == '#':
			j := i + 1
			for j < len(s) && isIDByte(s[j]) {
				j++
			}
			if j == i+1 {
				return a, "", 0, false
			}
			a.ID = s[i+1 : j]
			i = j
		case c == '%': // a comment
			j := strings.IndexByte(s[i+1:], '%')
			if j < 0 {
				return a, "", 0, false
			}
			i += j + 2
		case isNameByte(c):
			j := i
			for j < len(s) && isNameByte(s[j]) {
				j++
			}
			if j >= len(s) || s[j] != '=' {
				return a, "", 0, false
			}
			key := s[i:j]
			j++
			v, m, vok := attrValue(s[j:])
			if !vok {
				return a, "", 0, false
			}
			switch key {
			case "class": // class="x y": classes that are not names, written as a value
				a.Classes = append(a.Classes, strings.Fields(v)...)
			case "id":
				a.ID = v
			default:
				a.KV = append(a.KV, model.KV{Key: key, Value: v})
			}
			i = j + m
		default:
			return a, "", 0, false
		}
		first = false
		if i < len(s) && s[i] != ' ' && s[i] != '\t' && s[i] != '\n' && s[i] != '}' {
			return a, "", 0, false
		}
	}
	return a, "", 0, false
}

func attrValue(s string) (v string, n int, ok bool) {
	if strings.HasPrefix(s, `"`) {
		var b strings.Builder
		for i := 1; i < len(s); i++ {
			switch s[i] {
			case '\\':
				if i+1 < len(s) {
					i++
					b.WriteByte(s[i])
				}
			case '"':
				return b.String(), i + 1, true
			default:
				b.WriteByte(s[i])
			}
		}
		return "", 0, false
	}
	j := 0
	for j < len(s) && !strings.ContainsRune(" \t\n}", rune(s[j])) {
		j++
	}
	if j == 0 {
		return "", 0, false
	}
	return s[:j], j, true
}

func isNameByte(c byte) bool { return model.IsNameByte(c) }

func isIDByte(c byte) bool { return model.IsIDByte(c) }

// mergeAttr adds b's attributes to a's (b's id and values win).
func mergeAttr(a, b model.Attr) model.Attr {
	out := model.Attr{Classes: append(append([]string{}, a.Classes...), b.Classes...), ID: a.ID, KV: append([]model.KV{}, a.KV...)}
	if b.ID != "" {
		out.ID = b.ID
	}
	for _, kv := range b.KV {
		out.Set(kv.Key, kv.Value)
	}
	return out
}
