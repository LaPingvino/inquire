package check

import (
	"fmt"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/BurntSushi/toml"
)

// Glossary is the terms a translation must use: for each target
// language (a BCP 47 tag), each source term with the target terms that
// may stand for it. A target term ending in * matches any word it
// begins (an inflected form: "Geestelijke Raad*").
type Glossary map[string]map[string][]string

// ParseGlossary reads a glossary file:
//
//	[nl]
//	"Spiritual Assembly" = "Geestelijke Raad"
//	"junior youth" = ["junior jongeren", "tieners"]
//
// Terms are matched as whole words, case not minded.
func ParseGlossary(data []byte) (Glossary, error) {
	var raw map[string]map[string]any
	if _, err := toml.Decode(string(data), &raw); err != nil {
		return nil, fmt.Errorf("glossary: %w", err)
	}
	g := Glossary{}
	for lang, terms := range raw {
		m := map[string][]string{}
		for src, v := range terms {
			switch t := v.(type) {
			case string:
				m[src] = []string{t}
			case []any:
				for _, x := range t {
					s, ok := x.(string)
					if !ok {
						return nil, fmt.Errorf("glossary: [%s] %q: a term is text", lang, src)
					}
					m[src] = append(m[src], s)
				}
			default:
				return nil, fmt.Errorf("glossary: [%s] %q: give a term or a list of terms", lang, src)
			}
		}
		g[strings.ToLower(lang)] = m
	}
	return g, nil
}

// For is the terms for a language: its own, else its primary
// language's ("pt" for "pt-BR").
func (g Glossary) For(lang string) map[string][]string {
	lang = strings.ToLower(lang)
	if m, ok := g[lang]; ok {
		return m
	}
	if p, _, ok := strings.Cut(lang, "-"); ok {
		return g[p]
	}
	return nil
}

// Pair is a place of a translation: its id, the source text, the
// translated text.
type Pair struct {
	ID, Source, Target string
}

// GlossaryProblems warns of each place whose source uses a glossary
// term and whose translation has none of its target terms, or fewer
// times than the source has it.
func GlossaryProblems(g Glossary, lang string, pairs []Pair) []Problem {
	terms := g.For(lang)
	var ps []Problem
	if terms == nil {
		return []Problem{{Severity: Warning, Code: "glossary_language", Message: fmt.Sprintf("the glossary has no terms for %q", lang)}}
	}
	srcs := make([]string, 0, len(terms))
	for s := range terms {
		srcs = append(srcs, s)
	}
	sort.Strings(srcs)
	for _, p := range pairs {
		if strings.TrimSpace(p.Target) == "" {
			continue
		}
		for _, s := range srcs {
			n := count(p.Source, s)
			if n == 0 {
				continue
			}
			found := 0
			for _, t := range terms[s] {
				found += count(p.Target, t)
			}
			if found >= n {
				continue
			}
			want := `"` + strings.Join(terms[s], `" or "`) + `"`
			msg := fmt.Sprintf("%q is %s here", s, want)
			if n > 1 || found > 0 {
				msg = fmt.Sprintf("%q (%d×) is %s here, found %d×", s, n, want, found)
			}
			ps = append(ps, Problem{Severity: Warning, Code: "glossary", Address: "#" + p.ID, Message: msg})
		}
	}
	return ps
}

// count is how many times term is in text as whole words, case not
// minded; a term ending in * may go on into the word.
func count(text, term string) int {
	open := strings.HasSuffix(term, "*")
	term = strings.ToLower(strings.TrimSuffix(term, "*"))
	text = strings.ToLower(text)
	if term == "" {
		return 0
	}
	n := 0
	for i := 0; ; {
		j := strings.Index(text[i:], term)
		if j < 0 {
			return n
		}
		start, end := i+j, i+j+len(term)
		before, _ := utf8.DecodeLastRuneInString(text[:start])
		after, _ := utf8.DecodeRuneInString(text[end:])
		if !isWord(before) && (open || !isWord(after)) {
			n++
		}
		i = start + 1
		for i < len(text) && text[i]&0xC0 == 0x80 { // to the next rune
			i++
		}
	}
}

// isWord reports whether r is a letter or digit (utf8.RuneError, at
// the text's ends, is not).
func isWord(r rune) bool { return r != utf8.RuneError && (unicode.IsLetter(r) || unicode.IsDigit(r)) }
