package biblio

import (
	"fmt"
	"sort"
	"strings"
	"unicode"

	"github.com/LaPingvino/inquire/cite"
)

// Consolidation aids for a hand-collected bibliography (handover 116:
// 322 references gathered by hand): works that look like the same work
// twice, cited works too incomplete to set, works nothing cites, and
// a near key for one nothing has. All advisory: merging is the
// author's call, and an uncited work may be there on purpose.

// nearKey is the library key an unknown key most likely meant: the
// same letters ignoring case and punctuation, else within two edits.
func nearKey(lib *cite.Library, key string) string {
	if lib == nil {
		return ""
	}
	norm := func(s string) string {
		var b strings.Builder
		for _, r := range strings.ToLower(s) {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				b.WriteRune(r)
			}
		}
		return b.String()
	}
	best, bestD := "", 3
	for _, e := range lib.Entries {
		if norm(e.Key) == norm(key) {
			return e.Key
		}
		if d := editDistance(strings.ToLower(e.Key), strings.ToLower(key)); d < bestD {
			best, bestD = e.Key, d
		}
	}
	return best
}

func editDistance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur := []int{i}
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur = append(cur, min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost))
		}
		prev = cur
	}
	return prev[len(rb)]
}

// normTitle is a title for telling duplicates apart: lowercased,
// accents and punctuation dropped, spaces single.
func normTitle(s string) string {
	var b strings.Builder
	space := false
	for _, r := range strings.ToLower(s) {
		r = foldAccent(r)
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if space && b.Len() > 0 {
				b.WriteByte(' ')
			}
			space = false
			b.WriteRune(r)
		} else {
			space = true
		}
	}
	return b.String()
}

func foldAccent(r rune) rune {
	switch r {
	case 'à', 'á', 'â', 'ã', 'ä', 'å':
		return 'a'
	case 'è', 'é', 'ê', 'ë':
		return 'e'
	case 'ì', 'í', 'î', 'ï':
		return 'i'
	case 'ò', 'ó', 'ô', 'õ', 'ö':
		return 'o'
	case 'ù', 'ú', 'û', 'ü':
		return 'u'
	case 'ç':
		return 'c'
	case 'ñ':
		return 'n'
	}
	return r
}

// consolidate is Problems' consolidation pass: cited is the keys the
// text cites, nocite meta's (a "*" lists every work).
//
//nolint:gocyclo // three passes, one check after another
func consolidate(lib *cite.Library, cited map[string]bool, nocite []string) []Problem {
	if lib == nil {
		return nil
	}
	var ps []Problem
	// the same work twice: one normalized title (and year, when both
	// have one) under two keys; keys differing only in case
	byTitle := map[string]*cite.Entry{}
	byFoldKey := map[string]*cite.Entry{}
	for _, e := range lib.Entries {
		if prev := byFoldKey[strings.ToLower(e.Key)]; prev != nil && prev.Key != e.Key {
			ps = append(ps, Problem{false, "duplicate_reference", "",
				fmt.Sprintf("@%s and @%s differ only in case: citations take the first", prev.Key, e.Key)})
		} else {
			byFoldKey[strings.ToLower(e.Key)] = e
		}
		t := normTitle(e.Title)
		if t == "" {
			continue
		}
		if prev := byTitle[t]; prev != nil && (prev.Year == "" || e.Year == "" || prev.Year == e.Year) {
			ps = append(ps, Problem{false, "duplicate_reference", "",
				fmt.Sprintf("@%s and @%s look like the same work (%q): merge them and cite one key", prev.Key, e.Key, e.Title)})
		} else if prev == nil {
			byTitle[t] = e
		}
	}
	listed := map[string]bool{}
	all := false
	for _, k := range nocite {
		if k == "*" {
			all = true
		}
		listed[k] = true
	}
	var unused []string
	for _, e := range lib.Entries {
		used := all || listed[e.Key]
		for k := range cited {
			if lib.Get(k) == e {
				used = true
			}
		}
		if !used {
			unused = append(unused, e.Key)
			continue
		}
		// a listed work too incomplete to set well; a statute, a code
		// or a court decision is cited by its siglum and needs no
		// author or publisher (handover 116)
		if legalWork(e) {
			continue
		}
		var missing []string
		if strings.TrimSpace(e.Title) == "" {
			missing = append(missing, "title")
		}
		if len(e.Creators()) == 0 && e.Publisher == "" && e.Container == "" {
			missing = append(missing, "author/publisher")
		}
		if e.Year == "" && e.URL == "" {
			missing = append(missing, "year")
		}
		if len(missing) > 0 {
			ps = append(ps, Problem{false, "incomplete_reference", "",
				fmt.Sprintf("@%s is cited but has no %s", e.Key, strings.Join(missing, ", "))})
		}
	}
	if len(unused) > 0 && len(cited) > 0 {
		sort.Strings(unused)
		few := unused[:min(len(unused), 5)]
		more := ""
		if len(unused) > len(few) {
			more = ", …"
		}
		ps = append(ps, Problem{false, "unused_reference", "",
			fmt.Sprintf("%d work(s) in the bibliography are never cited (@%s%s): cite them, list them in nocite, or drop them",
				len(unused), strings.Join(few, ", @"), more)})
	}
	return ps
}

// legalWork is a work cited by its siglum: one of CSL's legal types, or
// an entry naming its authority or a short title (the siglum).
func legalWork(e *cite.Entry) bool {
	switch e.Type {
	case "legislation", "legal_case", "bill", "regulation", "treaty", "hearing":
		return true
	}
	return e.More["authority"] != "" || e.More["title-short"] != ""
}
