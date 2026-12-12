// Package hyphen finds where a word may be hyphenated, by Liang's
// algorithm (TeX's) over the hyph-utf8 project's patterns for its
// language (patterns/, with their licences in patterns/NOTICE).
package hyphen

import (
	"embed"
	"strings"
	"sync"
	"unicode"
)

//go:embed patterns/*.txt patterns/NOTICE
var files embed.FS

// Hyphenator hyphenates the words of one language.
type Hyphenator struct {
	// Lang is the patterns' language tag (eo, en-us, de-1996 …)
	Lang string
	// Left and Right are the fewest letters kept before and after a
	// hyphen (the patterns' hyphenmins)
	Left, Right int
	pats        map[string][]uint8
	maxLen      int
	exceptions  map[string][]int
	alphabet    map[rune]bool
}

// mins are each language's hyphenmins, as its file gives them.
var mins = map[string][2]int{"eo": {2, 2}, "en-us": {2, 3}, "en-gb": {2, 3}, "pt": {2, 3}, "es": {2, 2}, "nl": {2, 2},
	"de-1996": {2, 2}, "fr": {2, 2}, "it": {2, 2}}

// aliases are the patterns a language tag (lower case, its base or
// whole) takes.
var aliases = map[string]string{"en": "en-us", "en-us": "en-us", "en-gb": "en-gb", "en-au": "en-gb", "en-nz": "en-gb",
	"en-ie": "en-gb", "en-za": "en-gb", "en-in": "en-gb", "de": "de-1996", "de-de": "de-1996", "de-at": "de-1996",
	"de-ch": "de-1996", "eo": "eo", "pt": "pt", "es": "es", "nl": "nl", "fr": "fr", "it": "it"}

var (
	mu     sync.Mutex
	loaded = map[string]*Hyphenator{}
)

// Languages are the language tags that have patterns.
func Languages() []string {
	return []string{"de-1996", "en-gb", "en-us", "eo", "es", "fr", "it", "nl", "pt"}
}

// Has reports whether a language (a BCP 47 tag: "eo", "pt-BR", "en_GB")
// has patterns.
func Has(lang string) bool { return patternsOf(lang) != "" }

// patternsOf is the patterns' name a language tag takes ("" none).
func patternsOf(lang string) string {
	tag := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(lang), "_", "-"))
	if p, ok := aliases[tag]; ok {
		return p
	}
	base, _, _ := strings.Cut(tag, "-")
	return aliases[base]
}

// For is the hyphenator of a language (nil when it has no patterns).
func For(lang string) *Hyphenator {
	name := patternsOf(lang)
	if name == "" {
		return nil
	}
	mu.Lock()
	defer mu.Unlock()
	if h, ok := loaded[name]; ok {
		return h
	}
	h := load(name)
	loaded[name] = h
	return h
}

func load(name string) *Hyphenator {
	m := mins[name]
	h := &Hyphenator{Lang: name, Left: m[0], Right: m[1], pats: map[string][]uint8{}, exceptions: map[string][]int{},
		alphabet: map[rune]bool{}}
	pat, err := files.ReadFile("patterns/hyph-" + name + ".pat.txt")
	if err != nil {
		return nil
	}
	for _, p := range strings.Fields(string(pat)) {
		h.add(p)
	}
	if exc, err := files.ReadFile("patterns/hyph-" + name + ".hyp.txt"); err == nil {
		for _, e := range strings.Fields(string(exc)) {
			var at []int
			n := 0
			for _, r := range e {
				if r == '-' {
					at = append(at, n)
					continue
				}
				n++
			}
			h.exceptions[strings.ReplaceAll(e, "-", "")] = at
		}
	}
	return h
}

// add reads one pattern: letters with the digits between them ("a1b2c":
// abc with 0 1 2 0).
func (h *Hyphenator) add(p string) {
	var letters []rune
	var vals []uint8
	digit := uint8(0)
	for _, r := range p {
		if r >= '0' && r <= '9' {
			digit = uint8(r - '0')
			continue
		}
		vals = append(vals, digit)
		digit = 0
		letters = append(letters, r)
		if r != '.' {
			h.alphabet[r] = true
		}
	}
	vals = append(vals, digit)
	key := string(letters)
	h.pats[key] = vals
	h.maxLen = max(h.maxLen, len(letters))
}

// Knows reports whether every letter of a word is in the patterns'
// alphabet (lower case): a word of another script or with letters the
// language has not got (a transliteration's á, ʻ) is not hyphenated.
func (h *Hyphenator) Knows(word string) bool {
	if word == "" {
		return false
	}
	for _, r := range word {
		if !h.alphabet[unicode.ToLower(r)] {
			return false
		}
	}
	return true
}

// Points are where a word (its letters only) may be hyphenated: the
// number of letters before each hyphen, in order; none when the word is
// too short or has letters the patterns do not know.
func (h *Hyphenator) Points(word string) []int {
	if h == nil || !h.Knows(word) {
		return nil
	}
	lower := []rune(strings.ToLower(word))
	n := len(lower)
	if n < h.Left+h.Right {
		return nil
	}
	if at, ok := h.exceptions[string(lower)]; ok {
		var out []int
		for _, k := range at {
			if k >= h.Left && n-k >= h.Right {
				out = append(out, k)
			}
		}
		return out
	}
	w := append(append([]rune{'.'}, lower...), '.')
	vals := make([]uint8, len(w)+1)
	for i := range w {
		for j := i + 1; j <= len(w) && j-i <= h.maxLen; j++ {
			v, ok := h.pats[string(w[i:j])]
			if !ok {
				continue
			}
			for k, x := range v {
				if x > vals[i+k] {
					vals[i+k] = x
				}
			}
		}
	}
	var out []int
	for k := h.Left; k <= n-h.Right; k++ {
		if vals[k+1]%2 == 1 { // (the value between letters k-1 and k of the word, after the leading dot)
			out = append(out, k)
		}
	}
	return out
}

// Hyphenate is a word with hyphens where it may break (for tests and
// reports).
func (h *Hyphenator) Hyphenate(word string) string {
	pts := h.Points(word)
	if len(pts) == 0 {
		return word
	}
	rs := []rune(word)
	var b strings.Builder
	last := 0
	for _, p := range pts {
		b.WriteString(string(rs[last:p]) + "-")
		last = p
	}
	b.WriteString(string(rs[last:]))
	return b.String()
}

// Notice is the patterns' copyright and licence notices.
func Notice() string {
	data, _ := files.ReadFile("patterns/NOTICE")
	return string(data)
}
