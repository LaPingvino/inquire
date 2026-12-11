package model

import "testing"

// Counters number headings by level, captions and appendices, each in
// its formats; lists of one name go on from each other.
func TestNumber(t *testing.T) {
	h := func(level int, counter string) *Block {
		b := &Block{Kind: Heading, Level: level}
		if counter != "" {
			b.Attr.Set("numbering", counter)
		}
		return b
	}
	cap := &Block{Kind: Para, Attr: Attr{KV: []KV{{"numbering", "figure"}}}}
	cap2 := &Block{Kind: Para, Attr: Attr{KV: []KV{{"numbering", "figure"}}}}
	l1 := &Block{Kind: List, Ordered: true, Start: 1, Attr: Attr{KV: []KV{{"list", "steps"}}}, Children: []*Block{{Kind: Item}, {Kind: Item}}}
	l2 := &Block{Kind: List, Ordered: true, Start: 3, Attr: Attr{KV: []KV{{"list", "steps"}}}, Children: []*Block{{Kind: Item}}}
	bs := []*Block{h(1, ""), h(2, ""), cap, l1, h(1, ""), h(3, ""), cap2, l2, h(1, "appendix"), h(1, "appendix"), h(1, "none")}
	defs := map[string]Counter{"chapters": {Format: []string{"%1.", "%1.%2"}, Headings: true}}
	n := Number(bs, defs)
	want := []string{"1.", "1.1", "Figure 1", "", "2.", "2.0.1", "Figure 2", "", "Appendix A", "Appendix B", ""}
	for i, b := range bs {
		if got := n.Labels[b]; got != want[i] {
			t.Errorf("block %d: %q, want %q", i, got, want[i])
		}
	}
	if n.Continues[l2] != l1 || n.Expected[l2] != 3 || n.ListUses["steps"] != 2 || n.CounterUses["figure"] != 2 {
		t.Errorf("lists: %v %v %v", n.Continues[l2] == l1, n.Expected[l2], n.ListUses)
	}
	if got := (Counter{Format: []string{"%1", "%1-%2"}, Style: []string{"I", "a"}}).Label([]int{4, 2}); got != "IV-b" {
		t.Errorf("styled label %q", got)
	}
}
