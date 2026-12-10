// SPDX-License-Identifier: MIT

package cite

import (
	"strings"

	"github.com/LaPingvino/inquire/syntax"
)

// Ref is a work of a bibliography: its key and its entry, as Markdown
// (without EntryMark).
type Ref struct {
	Key      string
	Markdown string
}

// References are the bibliography RenderWith gives body (in style st,
// nil: Accolade's own), an entry a work with its key: for a program that
// sets the entries itself (InQuire puts them in its document model, and
// LaTeX's \bibitem needs the key).
func References(body string, lib *Library, nocite []string, st *Style) []Ref {
	if lib == nil {
		return nil
	}
	var es []*Entry
	seen := map[*Entry]bool{}
	add := func(e *Entry) {
		if e != nil && !seen[e] {
			seen[e] = true
			es = append(es, e)
		}
	}
	EachCitation(body, func(_ int, c syntax.Citation) {
		for _, k := range c.Keys {
			add(lib.Get(k.Key))
		}
	})
	for _, k := range nocite {
		if k == "*" {
			for _, e := range lib.Entries {
				add(e)
			}
			continue
		}
		add(lib.Get(k))
	}
	var out []Ref
	if st == nil {
		s := newStyler(lib, es)
		for _, w := range s.works {
			out = append(out, Ref{w.e.Key, s.entry(w)})
		}
		return out
	}
	if st.bib == nil {
		return nil
	}
	works := make([]*item, len(es))
	for i, e := range es {
		works[i] = &item{e: e}
	}
	st.order(works)
	st.disambiguate(works)
	for _, w := range works {
		s, _ := st.render(w, st.bib, false)
		out = append(out, Ref{w.e.Key, strings.TrimPrefix(s, EntryMark)})
	}
	return out
}
