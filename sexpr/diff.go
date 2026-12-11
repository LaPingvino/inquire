package sexpr

import (
	"fmt"
	"slices"
	"strings"
)

// Diff is the first place two nodes differ, as one line: the path from
// the root (kind[index] steps, the index a child's place among its
// parent's children), then what differs there, e.g.
//
//	doc/list[2]/item[0]/list: :number "i" ≠ "a"
//
// "" when they are the same.
func Diff(a, b Node) string {
	return diff(a, b, a.Head())
}

func diff(a, b Node, path string) string {
	if a.Kind != List || b.Kind != List {
		if a.Kind != b.Kind || a.Text != b.Text {
			return fmt.Sprintf("%s: %s ≠ %s", path, short(Flat(a)), short(Flat(b)))
		}
		return ""
	}
	if a.Head() != b.Head() {
		return fmt.Sprintf("%s: %s ≠ %s", path, short(Flat(a)), short(Flat(b)))
	}
	fa, ca := split(a)
	fb, cb := split(b)
	for _, k := range keys(fa, fb) {
		va, vb := fa[k], fb[k]
		switch {
		case len(va) == 0:
			return fmt.Sprintf("%s: :%s missing ≠ %s", path, k, short(joinFlat(vb)))
		case len(vb) == 0:
			return fmt.Sprintf("%s: :%s %s ≠ missing", path, k, short(joinFlat(va)))
		case joinFlat(va) != joinFlat(vb):
			if len(va) == 1 && len(vb) == 1 && va[0].Kind == List && vb[0].Kind == List {
				return diff(va[0], vb[0], path+"/:"+k)
			}
			return fmt.Sprintf("%s: :%s %s ≠ %s", path, k, short(joinFlat(va)), short(joinFlat(vb)))
		}
	}
	for i := 0; i < len(ca) && i < len(cb); i++ {
		if d := diff(ca[i], cb[i], step(path, ca[i], i)); d != "" {
			return d
		}
	}
	switch {
	case len(ca) > len(cb):
		return fmt.Sprintf("%s: %d children ≠ %d (first extra: %s)", path, len(ca), len(cb), short(Flat(ca[len(cb)])))
	case len(cb) > len(ca):
		return fmt.Sprintf("%s: %d children ≠ %d (first extra: %s)", path, len(ca), len(cb), short(Flat(cb[len(ca)])))
	}
	return ""
}

func step(path string, n Node, i int) string {
	h := n.Head()
	if h == "" {
		h = "#"
	}
	return fmt.Sprintf("%s/%s[%d]", path, h, i+1) // counted from 1, as a structural path is
}

// split is a list's :key value fields (a key said twice keeps both
// values, in order; the attributes (@ …) under "@") and its children,
// the head left out.
func split(n Node) (map[string][]Node, []Node) {
	fields := map[string][]Node{}
	var kids []Node
	for i := 1; i < len(n.Items); i++ {
		it := n.Items[i]
		if it.Kind == Keyword && i+1 < len(n.Items) {
			fields[it.Text] = append(fields[it.Text], n.Items[i+1])
			i++
			continue
		}
		if it.Head() == "@" { // the attributes are a field: children count as a path does
			fields["@"] = append(fields["@"], it)
			continue
		}
		kids = append(kids, it)
	}
	return fields, kids
}

func keys(a, b map[string][]Node) []string {
	var out []string
	seen := map[string]bool{}
	for _, m := range []map[string][]Node{a, b} {
		for k := range m {
			if !seen[k] {
				seen[k] = true
				out = append(out, k)
			}
		}
	}
	slices.Sort(out)
	return out
}

func joinFlat(ns []Node) string {
	var parts []string
	for _, n := range ns {
		parts = append(parts, Flat(n))
	}
	return strings.Join(parts, " ")
}

// short cuts a long value to what a one-line report can hold.
func short(s string) string {
	const max = 60
	if r := []rune(s); len(r) > max {
		return string(r[:max-1]) + "…"
	}
	return s
}
