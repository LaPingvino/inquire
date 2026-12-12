package mdtext

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/model"
)

// A pipe table's dashes give its columns' widths as pandoc reads them
// (finding 093): when a line is longer than 72 and the dashes say
// something (not every column ---); written back as the same dashes, no
// attribute line; an explicit columns attribute wins.
func TestDashWidths(t *testing.T) {
	long := "| Route | Price and the long explanation of what the ferry costs at which hour of the day |\n" +
		"|----------|:------------------------------|\n" +
		"| Trafaria | €1.50 |\n"
	table := func(src string) *model.Block {
		t.Helper()
		for _, b := range Parse(src, Options{}).Blocks {
			if b.Kind == model.Table {
				return b
			}
		}
		t.Fatalf("no table in %q", src)
		return nil
	}
	if got := table(long).Attr.Get("columns"); got != "10* 31*" {
		t.Errorf("long table's columns = %q, want 10* 31*", got)
	}
	out := Write(Parse(long, Options{}).Blocks)
	if strings.Contains(out, "columns") || !strings.Contains(out, "|----------|:------------------------------|") {
		t.Errorf("written back:\n%s", out)
	}
	if got := table(out).Attr.Get("columns"); got != "10* 31*" {
		t.Errorf("read back again: %q", got)
	}
	for _, src := range []string{
		"| a | b |\n|----------|---|\n| 1 | 2 |\n", // short: as wide as their text
		strings.Replace(long, "|----------|:------------------------------|", "|---|:--|", 1), // nothing said
	} {
		if got := table(src).Attr.Get("columns"); got != "" {
			t.Errorf("%q: columns = %q", src, got)
		}
	}
	if got := table("{columns=\"3cm auto\"}\n" + long).Attr.Get("columns"); got != "3cm auto" {
		t.Errorf("an explicit columns attribute lost: %q", got)
	}
	// weights on a short table: its dashes and an attribute line (a reader takes short tables' dashes for nothing)
	short := Write([]*model.Block{{Kind: model.Table, Attr: model.Attr{KV: []model.KV{{Key: "columns", Value: "4* 8*"}}},
		Header: true, Rows: [][][]model.Inline{{{model.T("a")}, {model.T("b")}}}}})
	if !strings.Contains(short, `{columns="4* 8*"}`) || !strings.Contains(short, "|----|--------|") {
		t.Errorf("short weighted table:\n%s", short)
	}
}
