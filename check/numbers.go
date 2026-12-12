package check

import (
	"fmt"
	"sort"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/model"
)

// numbering finds doubtful named lists and counters (docs/DESIGN.md
// §3.9): a list name used once (nothing goes on from it: a later list's
// name misspelt?), a counter used once that styles.toml does not define
// (a misspelt counter?), and a continued list whose written numbers are
// not the ones it goes on with.
func numbering(b *bundle.Bundle, addrs []string) []Problem {
	n := b.Numbers()
	at := map[*model.Block]string{} // each block's top-level address
	for i, top := range b.Doc.Blocks {
		model.Walk([]*model.Block{top}, func(x, _ *model.Block) bool {
			at[x] = addrs[i]
			return true
		})
	}
	first := map[string]*model.Block{}
	order := map[*model.Block]int{}
	model.Walk(b.Doc.Blocks, func(x, _ *model.Block) bool {
		order[x] = len(order)
		if name := model.ListName(x); x.Kind == model.List && name != "" && first["l:"+name] == nil {
			first["l:"+name] = x
		}
		if name, ok := n.Counter[x]; ok && first["c:"+name] == nil {
			first["c:"+name] = x
		}
		return true
	})
	var ps []Problem
	for _, name := range namesOf(n.ListUses) {
		if n.ListUses[name] == 1 {
			ps = append(ps, Problem{Severity: Warning, Code: "list_name_once", Address: at[first["l:"+name]], Message: fmt.Sprintf(
				"the list name %q is used once: no list goes on from it (a later list's name misspelt?)", name)})
		}
	}
	for _, name := range namesOf(n.CounterUses) {
		if _, defined := b.Styles.Numbering[name]; n.CounterUses[name] == 1 && !defined {
			ps = append(ps, Problem{Severity: Warning, Code: "counter_once", Address: at[first["c:"+name]], Message: fmt.Sprintf(
				"the counter %q is used once and styles.toml does not define it (a misspelt counter?)", name)})
		}
	}
	var conts []*model.Block
	for l := range n.Continues {
		conts = append(conts, l)
	}
	sort.Slice(conts, func(i, j int) bool { return order[conts[i]] < order[conts[j]] })
	for _, l := range conts {
		if want := n.Expected[l]; l.Ordered && l.Start != want {
			ps = append(ps, Problem{Severity: Warning, Code: "list_continues", Address: at[l], Message: fmt.Sprintf(
				"the list %q goes on from the one before it at %s, but is written from %s",
				model.ListName(l), model.ListMark(l, want), model.ListMark(l, l.Start))})
		}
	}
	return ps
}

func namesOf(m map[string]int) []string {
	var ks []string
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}
