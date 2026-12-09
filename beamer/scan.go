// Package beamer reads and writes LaTeX Beamer presentations, the common
// subset (docs/DESIGN.md §9.3): title page, sections, frames with titles
// and options, lists with overlays and pauses, inline markup, pictures,
// columns, notes, blocks, footnotes, verbatim and listings, simple
// tables. What it does not know is kept as raw LaTeX (```=latex blocks,
// `x`{=latex} inlines) and written back verbatim.
package beamer

import "strings"

// group reads a {…} group at s[i] (after spaces): its inside and the
// index after it; ok false if there is none.
func group(s string, i int) (inner string, next int, ok bool) {
	j := skipSpace(s, i, false)
	if j >= len(s) || s[j] != '{' {
		return "", i, false
	}
	depth := 0
	for k := j; k < len(s); k++ {
		switch s[k] {
		case '\\':
			k++
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return s[j+1 : k], k + 1, true
			}
		}
	}
	return "", i, false
}

// bracket reads an optional [...] (or <...> with open '<') at s[i].
func bracket(s string, i int, open byte) (inner string, next int, ok bool) {
	j := skipSpace(s, i, false)
	if j >= len(s) || s[j] != open {
		return "", i, false
	}
	closer := map[byte]byte{'[': ']', '<': '>'}[open]
	depth := 0
	for k := j + 1; k < len(s); k++ {
		switch s[k] {
		case '\\':
			k++
		case '{':
			depth++
		case '}':
			depth--
		case closer:
			if depth == 0 {
				return s[j+1 : k], k + 1, true
			}
		}
	}
	return "", i, false
}

// skipSpace skips spaces and tabs, and one newline unless that would
// cross a blank line (or newlines at all when lines is false).
func skipSpace(s string, i int, lines bool) int {
	nl := 0
	for i < len(s) {
		switch s[i] {
		case ' ', '\t':
		case '\n':
			if !lines || nl > 0 {
				return i
			}
			nl++
		default:
			return i
		}
		i++
	}
	return i
}

// command reads a control sequence at s[i] ('\\'): its name (letters,
// or one other character) and the index after it.
func command(s string, i int) (string, int) {
	j := i + 1
	for j < len(s) && (s[j] >= 'a' && s[j] <= 'z' || s[j] >= 'A' && s[j] <= 'Z' || s[j] == '@') {
		j++
	}
	if j == i+1 && j < len(s) {
		j++
	}
	name := s[i+1 : j]
	if j < len(s) && s[j] == '*' && j > i+2 {
		name += "*"
		j++
	}
	return name, j
}

// args skips a command's arguments ([…], <…>, {…}) after s[i]; the
// index after them.
func args(s string, i int) int {
	for {
		if _, n, ok := bracket(s, i, '<'); ok {
			i = n
			continue
		}
		if _, n, ok := bracket(s, i, '['); ok {
			i = n
			continue
		}
		if _, n, ok := group(s, i); ok {
			i = n
			continue
		}
		return i
	}
}

// envEnd finds the \end{name} that closes the environment whose body
// starts at s[i]: the body's end and the index after \end{name}.
func envEnd(s string, i int, name string) (end, next int, ok bool) {
	open, closeTag := `\begin{`+name+`}`, `\end{`+name+`}`
	verbatim := name == "verbatim" || name == "lstlisting" || name == "minted" || name == "comment"
	depth := 1
	for k := i; k < len(s); {
		c := strings.Index(s[k:], closeTag)
		if c < 0 {
			return 0, 0, false
		}
		o := strings.Index(s[k:], open)
		if !verbatim && o >= 0 && o < c {
			depth++
			k += o + len(open)
			continue
		}
		depth--
		if depth == 0 || verbatim {
			return k + c, k + c + len(closeTag), true
		}
		k += c + len(closeTag)
	}
	return 0, 0, false
}

// beginAt reads \begin{name} at s[i]: the name and the index after it.
func beginAt(s string, i int) (string, int, bool) {
	if !strings.HasPrefix(s[i:], `\begin`) {
		return "", i, false
	}
	name, n, ok := group(s, i+len(`\begin`))
	return strings.TrimSpace(name), n, ok
}

// lineEnd is the index of the end of the line at i (its newline or the
// end).
func lineEnd(s string, i int) int {
	if j := strings.IndexByte(s[i:], '\n'); j >= 0 {
		return i + j
	}
	return len(s)
}

// blankAt reports whether a blank line starts at s[i] ('\n' then only
// spaces up to another '\n').
func blankAt(s string, i int) bool {
	if i >= len(s) || s[i] != '\n' {
		return false
	}
	j := i + 1
	for j < len(s) && (s[j] == ' ' || s[j] == '\t') {
		j++
	}
	return j >= len(s) || s[j] == '\n'
}

// splitTop splits s at the occurrences of sep that are not inside
// groups or environments (\item in a list, & in a table row).
func splitTop(s, sep string) []string {
	var parts []string
	depth, env, last := 0, 0, 0
	for k := 0; k < len(s); k++ {
		switch {
		case s[k] == '\\' && strings.HasPrefix(s[k:], `\begin{`):
			env++
		case s[k] == '\\' && strings.HasPrefix(s[k:], `\end{`):
			env--
		case s[k] == '{':
			depth++
		case s[k] == '}':
			depth--
		}
		if depth == 0 && env == 0 && strings.HasPrefix(s[k:], sep) && (sep != "&" || k == 0 || s[k-1] != '\\') {
			if sep == `\item` && k+len(sep) < len(s) && isLetter(s[k+len(sep)]) {
				continue // \itemize, \itemsep
			}
			parts = append(parts, s[last:k])
			last = k + len(sep)
			k = last - 1
			continue
		}
		if s[k] == '\\' {
			k++
		}
	}
	return append(parts, s[last:])
}

func isLetter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }
