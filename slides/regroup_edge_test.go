package slides

import (
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/edit"
)

// The dry run's plan is the split the saved deck gets.
func checkPlan(t *testing.T, name, src string) *bundle.Bundle {
	t.Helper()
	b := parse(t, src)
	s, plan := ToSlides(b, Options{})
	if djot.Write(djot.Parse(s.Content).Blocks) != djot.Write(s.Doc.Blocks) {
		t.Errorf("%s: not a fixed point:\n%s", name, s.Content)
	}
	dir := t.TempDir() + "/deck"
	if err := s.SaveAs(dir, bundle.FormOf(dir)); err != nil {
		t.Fatal(err)
	}
	re, err := bundle.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	got := Split(re)
	if len(got) != len(plan.Slides) {
		t.Fatalf("%s: plan %d slides, deck %d\n%s\n%s", name, len(plan.Slides), len(got), plan, re.Content)
	}
	for i, sl := range got {
		if sl.TitleText() != plan.Slides[i].Title || sl.Master != plan.Slides[i].Master {
			t.Errorf("%s: slide %d plan %q/%s deck %q/%s", name, i+1, plan.Slides[i].Title, plan.Slides[i].Master, sl.TitleText(), sl.Master)
		}
	}
	back, _ := ToDoc(re)
	if cs := edit.Diff(b.Doc, back.Doc); len(cs) > 0 {
		t.Errorf("%s: round trip changed:\n%s\n%s", name, edit.FormatDiff(cs), back.Content)
	}
	return s
}

func TestPlanIsTheDeck(t *testing.T) {
	checkPlan(t, "report", report)
	checkPlan(t, "no headings", "The market grew by four percent this quarter, driven by exports to the north and a recovery of local demand after two slow years; analysts expect more.\n\n![Growth](assets/g.png)\n\nAfter the figure.\n")
	checkPlan(t, "id clash", "# R\n\nIntro.\n\n## A\n\nText.\n\n### Market\n\nSub.\n\n## Market\n\nLater.\n")
}
