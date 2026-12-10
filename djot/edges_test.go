package djot

import (
	"testing"

	"github.com/LaPingvino/inquire/model"
)

// Emphasis with a space at its edge (Word bolds a word's space with it)
// is written {*x *}, {_ x_}, and reads back as it was.
func TestEmphasisWithSpaceAtEdge(t *testing.T) {
	for _, kind := range []model.InlineKind{model.Strong, model.Emph} {
		ins := []model.Inline{
			{Kind: kind, Children: []model.Inline{{Kind: model.Text, Text: "bold "}}},
			{Kind: model.Text, Text: "plain "},
			{Kind: kind, Children: []model.Inline{{Kind: model.Text, Text: " lead"}}},
		}
		src := Write([]*model.Block{{Kind: model.Para, Inlines: ins}})
		back := Parse(src).Blocks[0].Inlines
		if len(back) != 3 || back[0].Kind != kind || back[2].Kind != kind ||
			model.PlainText(back[0].Children) != "bold " || model.PlainText(back[2].Children) != " lead" {
			t.Errorf("%v: %q read back as %+v", kind, src, back)
		}
	}
	if got := Write([]*model.Block{{Kind: model.Para, Inlines: []model.Inline{
		{Kind: model.Strong, Children: []model.Inline{{Kind: model.Text, Text: "bold"}}}}}}); got != "*bold*\n" {
		t.Errorf("plain strong written %q", got)
	}
}
