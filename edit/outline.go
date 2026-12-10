package edit

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/model"
)

// Entry is one line of an outline.
type Entry struct {
	Address string `json:"address"`
	ID      string `json:"id,omitempty"`
	Kind    string `json:"kind"`
	Level   int    `json:"level,omitempty"`
	Style   string `json:"style,omitempty"`
	Text    string `json:"text"`
	// FullText is the block's whole plain text, never shortened (Text
	// is its first words, for people).
	FullText string   `json:"full_text"`
	Depth    int      `json:"depth"`
	Inside   []*Entry `json:"inside,omitempty"`
	// Changes are the tracked changes and comments in the block.
	Changes []TrackedChange `json:"changes,omitempty"`
}

// Addresses are the top-level blocks' addresses: their id, else their
// place after the last heading with an id (#heading/N), else from the top
// (#/N).
func Addresses(d *model.Doc) []string {
	out := make([]string, len(d.Blocks))
	head, n := "", 0
	for i, b := range d.Blocks {
		n++
		switch {
		case b.ID() != "":
			out[i] = "#" + b.ID()
		case head != "":
			out[i] = "#" + head + "/" + strconv.Itoa(n)
		default:
			out[i] = "#/" + strconv.Itoa(i+1)
		}
		if b.Kind == model.Heading && b.ID() != "" {
			head, n = b.ID(), 0
		}
	}
	return out
}

// Outline is every top-level block with its address, and the blocks
// inside them that have ids.
func Outline(d *model.Doc, words int) []*Entry {
	addrs := Addresses(d)
	var out []*Entry
	depth := 0
	for i, b := range d.Blocks {
		if b.Kind == model.Heading {
			depth = b.Level - 1
		}
		e := entry(b, addrs[i], words)
		e.Depth = depth
		if b.Kind != model.Heading {
			e.Depth = depth + 1
		}
		model.Walk(b.Children, func(c, _ *model.Block) bool {
			if c.ID() != "" {
				e.Inside = append(e.Inside, entry(c, "#"+c.ID(), words))
			}
			return true
		})
		out = append(out, e)
	}
	return out
}

// OutlineOf is a document's outline with each block's tracked changes.
func OutlineOf(b *bundle.Bundle, words int) []*Entry {
	es := Outline(b.Doc, words)
	addrs := Addresses(b.Doc)
	at := map[string]*Entry{}
	for i, e := range es {
		at[addrs[i]] = e
	}
	for _, c := range Changes(b) {
		if e := at[c.Block]; e != nil {
			e.Changes = append(e.Changes, c)
		}
	}
	return es
}

// Summary is a change in a few words: its kind and text.
func (c TrackedChange) Summary(words int) string {
	switch c.Kind {
	case "insert":
		return "insert: " + firstWords(c.New, words)
	case "delete":
		return "delete: " + firstWords(c.Old, words)
	case "subst":
		return "subst: " + firstWords(c.Old, words) + " → " + firstWords(c.New, words)
	}
	s := "comment: " + firstWords(c.Comment, words)
	if c.Marked != "" {
		s += " (on: " + firstWords(c.Marked, words) + ")"
	}
	return s
}

func entry(b *model.Block, addr string, words int) *Entry {
	e := &Entry{Address: addr, ID: b.ID(), Kind: b.Kind.String(), Level: b.Level, Style: b.Attr.Style(),
		Text: firstWords(model.BlockText(b), words), FullText: strings.Join(strings.Fields(model.BlockText(b)), " ")}
	switch b.Kind {
	case model.List:
		e.Text = fmt.Sprintf("%d items: %s", len(b.Children), e.Text)
	case model.Table:
		cols := 0
		if len(b.Rows) > 0 {
			cols = len(b.Rows[0])
		}
		e.Text = fmt.Sprintf("%d×%d: %s", len(b.Rows), cols, e.Text)
	case model.Code:
		e.Text = b.Lang + " " + e.Text
	case model.Raw:
		e.Text = "=" + b.Lang + " " + b.Attr.Get("kind") + " " + e.Text
	case model.Footnote:
		e.Text = "[^" + b.Label + "] " + e.Text
	}
	return e
}

func firstWords(s string, n int) string {
	f := strings.Fields(s)
	if n > 0 && len(f) > n {
		return strings.Join(f[:n], " ") + " …"
	}
	return strings.Join(f, " ")
}

// FormatOutline is an outline as text: one block a line, indented by
// heading depth.
func FormatOutline(es []*Entry) string {
	var b strings.Builder
	for _, e := range es {
		ind := strings.Repeat("  ", e.Depth)
		kind := e.Kind
		if e.Level > 0 {
			kind += strconv.Itoa(e.Level)
		}
		if e.Style != "" {
			kind += " ." + e.Style
		}
		fmt.Fprintf(&b, "%s%-24s %-18s %s\n", ind, e.Address, kind, e.Text)
		for _, c := range e.Inside {
			fmt.Fprintf(&b, "%s  %-22s %-18s %s\n", ind, c.Address, c.Kind, c.Text)
		}
		for _, c := range e.Changes {
			fmt.Fprintf(&b, "%s  ~ %-20s %s\n", ind, c.ID, c.Summary(8))
		}
	}
	return b.String()
}

// Change is one block that differs between two documents.
type Change struct {
	Op      string `json:"op"` // added, removed, changed, moved
	Address string `json:"address"`
	Old     string `json:"old,omitempty"`
	New     string `json:"new,omitempty"`
}

// Diff compares two documents block by block: blocks with the same id
// (explicit or automatic) are the same block; others are matched by
// their text.
func Diff(a, b *model.Doc) []Change {
	key := func(d *model.Doc) ([]string, map[string]string) {
		addrs := Addresses(d)
		keys := make([]string, len(d.Blocks))
		src := map[string]string{}
		seen := map[string]int{}
		for i, bl := range d.Blocks {
			k := addrs[i]
			if bl.ID() == "" {
				k = "text:" + djot.WriteBlock(bl)
				seen[k]++
				if seen[k] > 1 {
					k += "#" + strconv.Itoa(seen[k])
				}
			}
			keys[i] = k
			src[k] = djot.WriteBlock(bl)
		}
		return keys, src
	}
	ak, as := key(a)
	bk, bs := key(b)
	addrB := Addresses(b)
	addrA := Addresses(a)
	inB := map[string]int{}
	for i, k := range bk {
		inB[k] = i
	}
	var out []Change
	inA := map[string]bool{}
	for i, k := range ak {
		inA[k] = true
		if _, ok := inB[k]; !ok {
			out = append(out, Change{Op: "removed", Address: addrA[i], Old: as[k]})
		}
	}
	// the common blocks in a's order: those out of b's order moved
	var common []int
	for _, k := range ak {
		if j, ok := inB[k]; ok {
			common = append(common, j)
		}
	}
	keep := longestIncreasing(common)
	for i, k := range bk {
		switch {
		case !inA[k]:
			out = append(out, Change{Op: "added", Address: addrB[i], New: bs[k]})
		case as[k] != bs[k]:
			out = append(out, Change{Op: "changed", Address: addrB[i], Old: as[k], New: bs[k]})
		}
		if inA[k] && !keep[i] {
			out = append(out, Change{Op: "moved", Address: addrB[i]})
		}
	}
	return out
}

// longestIncreasing marks the values of a longest increasing subsequence
// of xs.
func longestIncreasing(xs []int) map[int]bool {
	n := len(xs)
	length, prev := make([]int, n), make([]int, n)
	best := -1
	for i := range xs {
		length[i], prev[i] = 1, -1
		for j := 0; j < i; j++ {
			if xs[j] < xs[i] && length[j]+1 > length[i] {
				length[i], prev[i] = length[j]+1, j
			}
		}
		if best < 0 || length[i] > length[best] {
			best = i
		}
	}
	out := map[int]bool{}
	for i := best; i >= 0; i = prev[i] {
		out[xs[i]] = true
	}
	return out
}

// FormatDiff is changes as text.
func FormatDiff(cs []Change) string {
	var b strings.Builder
	for _, c := range cs {
		fmt.Fprintf(&b, "%s %s\n", c.Op, c.Address)
		if c.Op == "changed" {
			b.WriteString(Unified(c.Old+"\n", c.New+"\n", "old", "new"))
		}
		if c.Op == "added" {
			b.WriteString(prefixLines(c.New, "+ "))
		}
		if c.Op == "removed" {
			b.WriteString(prefixLines(c.Old, "- "))
		}
	}
	return b.String()
}

func prefixLines(s, p string) string {
	var b strings.Builder
	for _, l := range strings.Split(strings.TrimRight(s, "\n"), "\n") {
		b.WriteString(p + l + "\n")
	}
	return b.String()
}

// Unified is a unified diff of two texts, three lines of context ("" if
// they are the same).
//
//nolint:gocyclo,funlen // the edit script, then its hunks
func Unified(a, b, nameA, nameB string) string {
	if a == b {
		return ""
	}
	al, bl := splitLines(a), splitLines(b)
	// common head and tail, then an LCS of the middle
	pre := 0
	for pre < len(al) && pre < len(bl) && al[pre] == bl[pre] {
		pre++
	}
	suf := 0
	for suf < len(al)-pre && suf < len(bl)-pre && al[len(al)-1-suf] == bl[len(bl)-1-suf] {
		suf++
	}
	am, bm := al[pre:len(al)-suf], bl[pre:len(bl)-suf]
	type op struct {
		kind byte
		line string
	}
	var ops []op
	for _, l := range al[:pre] {
		ops = append(ops, op{' ', l})
	}
	if len(am)*len(bm) > 4_000_000 { // too big for the table: all out, all in
		for _, l := range am {
			ops = append(ops, op{'-', l})
		}
		for _, l := range bm {
			ops = append(ops, op{'+', l})
		}
	} else {
		lcs := make([][]int, len(am)+1)
		for i := range lcs {
			lcs[i] = make([]int, len(bm)+1)
		}
		for i := len(am) - 1; i >= 0; i-- {
			for j := len(bm) - 1; j >= 0; j-- {
				if am[i] == bm[j] {
					lcs[i][j] = lcs[i+1][j+1] + 1
				} else {
					lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
				}
			}
		}
		i, j := 0, 0
		for i < len(am) || j < len(bm) {
			switch {
			case i < len(am) && j < len(bm) && am[i] == bm[j]:
				ops = append(ops, op{' ', am[i]})
				i++
				j++
			case i < len(am) && (j == len(bm) || lcs[i+1][j] >= lcs[i][j+1]):
				ops = append(ops, op{'-', am[i]})
				i++
			default:
				ops = append(ops, op{'+', bm[j]})
				j++
			}
		}
	}
	for _, l := range al[len(al)-suf:] {
		ops = append(ops, op{' ', l})
	}
	var out strings.Builder
	fmt.Fprintf(&out, "--- %s\n+++ %s\n", nameA, nameB)
	const ctx = 3
	for k := 0; k < len(ops); {
		if ops[k].kind == ' ' {
			k++
			continue
		}
		start := max(0, k-ctx)
		end := k
		for end < len(ops) {
			if ops[end].kind != ' ' {
				end++
				continue
			}
			run := end
			for run < len(ops) && ops[run].kind == ' ' {
				run++
			}
			if run-end > 2*ctx || run == len(ops) {
				end = min(end+ctx, len(ops))
				break
			}
			end = run
		}
		aStart, bStart, an, bn := 1, 1, 0, 0
		for _, o := range ops[:start] {
			if o.kind != '+' {
				aStart++
			}
			if o.kind != '-' {
				bStart++
			}
		}
		for _, o := range ops[start:end] {
			if o.kind != '+' {
				an++
			}
			if o.kind != '-' {
				bn++
			}
		}
		fmt.Fprintf(&out, "@@ -%d,%d +%d,%d @@\n", aStart, an, bStart, bn)
		for _, o := range ops[start:end] {
			l := o.line
			if !strings.HasSuffix(l, "\n") {
				l += "\n\\ No newline at end of file\n"
			}
			out.WriteString(string(o.kind) + l)
		}
		k = end
	}
	return out.String()
}

func splitLines(s string) []string {
	ls := strings.SplitAfter(s, "\n")
	if len(ls) > 0 && ls[len(ls)-1] == "" {
		ls = ls[:len(ls)-1]
	}
	return ls
}

// Section is a heading's section as GetSection gives it.
type Section struct {
	Address string `json:"address"`
	// Source is the section's text as written: the blocks' bytes, with
	// the blank lines between them; where blocks were left out, a blank
	// line joins the pieces.
	Source string `json:"source"`
	// Blocks are the addresses of the top-level blocks in it.
	Blocks []string `json:"blocks"`
	// Omitted are the headings of sub-sections left out by the depth.
	Omitted []string `json:"omitted,omitempty"`
}

// GetSection is the source of the block an address names and, for a
// heading, of everything under it up to the next heading of its level or
// higher. depth < 0 takes every sub-section; depth N takes sub-sections
// down to N levels below the heading and leaves deeper ones out whole
// (0: the heading's own text before its first sub-heading).
func GetSection(b *bundle.Bundle, addr string, depth int) (Section, error) {
	t, err := Resolve(b.Doc, addr)
	if err != nil {
		return Section{}, err
	}
	if t.Block != t.Top {
		src, err := Get(b, addr)
		return Section{Address: addr, Source: src, Blocks: []string{addr}}, err
	}
	addrs := Addresses(b.Doc)
	bs := b.Doc.Blocks
	sec := Section{Address: addr}
	type piece struct{ start, end int }
	var pieces []piece
	skipBelow := 0 // in a left-out sub-section: its level
	for i := t.Index; i < len(bs); i++ {
		bl := bs[i]
		if i > t.Index && t.Top.Kind != model.Heading {
			break
		}
		if i > t.Index && bl.Kind == model.Heading {
			if bl.Level <= t.Top.Level {
				break
			}
			if skipBelow > 0 && bl.Level > skipBelow {
				continue
			}
			skipBelow = 0
			if depth >= 0 && bl.Level > t.Top.Level+depth {
				skipBelow = bl.Level
				sec.Omitted = append(sec.Omitted, addrs[i])
				continue
			}
		} else if skipBelow > 0 {
			continue
		}
		sec.Blocks = append(sec.Blocks, addrs[i])
		if n := len(pieces); n > 0 && pieces[n-1].end == i {
			pieces[n-1].end = i + 1
		} else {
			pieces = append(pieces, piece{i, i + 1})
		}
	}
	var parts []string
	for _, p := range pieces {
		parts = append(parts, b.Content[bs[p.start].Src.Start:bs[p.end-1].Src.End])
	}
	sec.Source = strings.Join(parts, "\n\n")
	return sec, nil
}
