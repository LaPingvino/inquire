package slides

import (
	"testing"

	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/model"
)

func para(s string) *model.Block {
	return &model.Block{Kind: model.Para, Inlines: []model.Inline{model.T(s)}}
}

// TestJoinSplit: what Join writes, Split reads back as the same slides,
// including the awkward ones (untitled, empty, title-only, raw-only, a
// first slide that is not on the Title master).
func TestJoinSplit(t *testing.T) {
	cases := map[string][]Part{
		"plain": {
			{ID: "s1", Master: TitleMaster, Title: []model.Inline{model.T("Deck")}, Body: []*model.Block{para("Sub")}},
			{ID: "s2", Master: ContentMaster, Title: []model.Inline{model.T("One")}, Body: []*model.Block{para("a")},
				Notes: []*model.Block{para("say this")}},
			{ID: "s3", Master: SectionMaster, Title: []model.Inline{model.T("Part two")}},
			{ID: "s4", Master: "TwoContent", Title: []model.Inline{model.T("Two")}, Body: []*model.Block{para("b")}},
		},
		"untitled": {
			{ID: "s1", Master: ContentMaster, Body: []*model.Block{para("first, untitled, not Title")}},
			{ID: "s2", Master: ContentMaster},
			{ID: "s3", Master: ContentMaster, Body: []*model.Block{para("x")}},
			{ID: "s4", Master: "Blank", Body: []*model.Block{{Kind: model.Raw, Lang: "pptx", Attr: model.Attr{ID: "s4-x1"}}}},
			{ID: "s5", Master: ContentMaster, Title: []model.Inline{model.T("T5")}},
			{ID: "s6", Master: ContentMaster, Title: []model.Inline{model.T("T6")}},
			{ID: "s7", Master: TitleMaster, Body: []*model.Block{para("y")}, Notes: []*model.Block{para("n")}},
		},
		"empty then titled": { // an empty first slide does not take the next one's title
			{ID: "s1", Master: TitleMaster},
			{ID: "s2", Master: ContentMaster, Title: []model.Inline{model.T("MyTitle")}, Body: []*model.Block{para("z")}},
		},
		"section first": {
			{ID: "s1", Master: SectionMaster, Title: []model.Inline{model.T("Intro")}},
			{ID: "s2", Master: TitleMaster, Title: []model.Inline{model.T("Again a title")}},
		},
	}
	for name, parts := range cases {
		text := "+++\n[meta]\nkind = \"slides\"\nslide-level = 2\n+++\n" + djot.Write(Join(parts))
		b := parse(t, text)
		ss := Split(b)
		if len(ss) != len(parts) {
			t.Fatalf("%s: %d slides back for %d:\n%s\n%s", name, len(ss), len(parts), text, summary(ss))
		}
		for i, p := range parts {
			s := ss[i]
			id := ""
			if s.Heading != nil {
				id = s.Heading.ID()
			} else if s.Anchor != nil {
				id = s.Anchor.ID()
			}
			if id != p.ID || s.Master != p.Master || s.TitleText() != model.PlainText(p.Title) ||
				len(s.Body) != len(p.Body) || len(s.Notes) != len(p.Notes) {
				t.Errorf("%s: slide %d: got id %q master %s title %q body %d notes %d; want %+v\n%s", name, i+1,
					id, s.Master, s.TitleText(), len(s.Body), len(s.Notes), p, text)
			}
		}
	}
}
