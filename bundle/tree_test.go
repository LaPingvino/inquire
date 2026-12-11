package bundle

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/sexpr"
)

// exactInqs holds what Djot cannot say: a line break in a heading,
// spaces at a paragraph's edges, an empty paragraph, an empty list, two
// text runs side by side, a code block without its last line end, a
// tab at a line's start (the one Djot loses even after Normalize).
const exactInqs = `(inqs
  (doc
    (heading :level 1 "One" (hard-break) "line")
    (para "  edged  ")
    (para)
    (list :ordered true :start 1 :marker ".")
    (para "a" "b")
    (code :text "x")
    (para "Change me.")
    (para "\ttab")
    (para "Last" (soft-break))))
`

// A .inqs is the model exactly: read, it is the tree it says, with no
// normalising; written back, the same text. Djot is where it is lost.
func TestInqsIsExact(t *testing.T) {
	b, err := ParseInqs(exactInqs)
	if err != nil {
		t.Fatal(err)
	}
	n, err := sexpr.ParseOne(exactInqs)
	if err != nil {
		t.Fatal(err)
	}
	want, err := sexpr.ReadBlocks(n.Items[1].Items[1:])
	if err != nil {
		t.Fatal(err)
	}
	if d := sexpr.Diff(sexpr.DocNode(want), sexpr.DocNode(b.Doc.Blocks)); d != "" {
		t.Errorf("the document is not the tree: %s", d)
	}
	if len(b.Notes) > 0 {
		t.Errorf("an exact read notes a loss: %v", b.Notes)
	}
	back, err := ParseInqs(b.Inqs(Embedded))
	if err != nil {
		t.Fatal(err)
	}
	if d := sexpr.Diff(b.Node(Hashed), back.Node(Hashed)); d != "" {
		t.Errorf(".inqs → .inqs: %s", d)
	}
	if b.TextLoss() == "" {
		t.Error("writing the tree as Djot reports no loss")
	}
	if b.Doc.Blocks[0].AutoID == "" {
		t.Error("the heading has no automatic id")
	}

	// an edit of one block leaves the others the tree's own
	b.Content = strings.Replace(b.Content, "Change me.", "Changed.", 1)
	b.Reparse()
	var got []*model.Block
	for _, bl := range b.Doc.Blocks {
		if model.PlainText(bl.Inlines) != "Changed." {
			got = append(got, bl)
		}
	}
	var rest []*model.Block
	for _, bl := range want {
		if model.PlainText(bl.Inlines) != "Change me." {
			rest = append(rest, bl)
		}
	}
	if d := sexpr.Diff(sexpr.DocNode(rest), sexpr.DocNode(got)); d != "" {
		t.Errorf("an edit elsewhere changed the tree: %s", d)
	}
	if !strings.Contains(b.Inqs(Embedded), `"Changed."`) {
		t.Error("the edit is not in the .inqs")
	}
}
