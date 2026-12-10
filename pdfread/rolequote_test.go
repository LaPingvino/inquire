package pdfread

import (
	"testing"

	"github.com/LaPingvino/inquire/model"
)

// A paragraph a word processor set in its quote style, which its tagged
// PDF calls a P (LibreOffice's: role Quote, mapped to P), reads as a
// quote; two such paragraphs one after another are one quote, and a P
// of the body style stays a paragraph.
func TestQuoteRoleReadsAsQuote(t *testing.T) {
	doc := &Elem{Type: "Document"}
	tg := &tagged{lines: map[*Elem][]Line{}}
	mk := func(typ, role, text string) {
		e := &Elem{Type: typ, Role: role, Parent: doc}
		doc.Kids = append(doc.Kids, Kid{Elem: e})
		tg.lines[e] = []Line{ln(1, float64(len(doc.Kids)), at(1, text))}
	}
	mk("P", "Standard", "Before the quote.")
	mk("P", "Quote", "A quotation, its first paragraph.")
	mk("P", "Quotations", "And its second.")
	mk("P", "Text Body", "After the quote.")
	bs := tg.blocks(doc, 0)
	if len(bs) != 3 || bs[0].Kind != model.Para || bs[1].Kind != model.Quote || len(bs[1].Children) != 2 || bs[2].Kind != model.Para {
		for _, b := range bs {
			t.Logf("%v %d", b.Kind, len(b.Children))
		}
		t.Fatalf("%d blocks", len(bs))
	}
	if !bs[1].Attr.Empty() {
		t.Errorf("the quote keeps a mark: %v", bs[1].Attr)
	}
}
