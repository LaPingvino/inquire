package djot

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/sexpr"
)

// A cell's own background is written at its head, {background=…},
// and survives .dj and the s-expression form; anything else in
// braces at a cell's head is its text.
func TestCellBackground(t *testing.T) {
	src := "| Name | Value |\n|------|-------|\n| {background=#f2a541} Wide | > |\n| {note} plain | two |\n"
	doc := Parse(src)
	var tb *model.Block
	for _, b := range doc.Blocks {
		if b.Kind == model.Table {
			tb = b
		}
	}
	if tb == nil || tb.CellBackgroundAt(1, 0) != "#f2a541" {
		t.Fatalf("cell background not read: %+v", tb)
	}
	if got := model.PlainText(tb.Rows[1][0]); got != "Wide" {
		t.Errorf("cell text %q, want Wide", got)
	}
	if got := model.PlainText(tb.Rows[2][0]); got != "{note} plain" {
		t.Errorf("braces that are no background: %q", got)
	}
	out := Write(doc.Blocks)
	if !strings.Contains(out, "{background=") || !strings.Contains(out, "#f2a541") {
		t.Errorf("background not written back:\n%s", out)
	}
	back := Parse(out)
	for _, b := range back.Blocks {
		if b.Kind == model.Table && b.CellBackgroundAt(1, 0) != "#f2a541" {
			t.Errorf(".dj round trip background %q", b.CellBackgroundAt(1, 0))
		}
	}
	sx := sexpr.WriteDoc(doc.Blocks)
	if !strings.Contains(sx, `:background "#f2a541"`) {
		t.Errorf("sexpr has no :background:\n%s", sx)
	}
	bs, err := sexpr.ReadDoc(sx)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range bs {
		if b.Kind == model.Table && b.CellBackgroundAt(1, 0) != "#f2a541" {
			t.Errorf("sexpr round trip background %q", b.CellBackgroundAt(1, 0))
		}
	}
}
