package slides

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/edit"
	"github.com/LaPingvino/inquire/model"
)

const report = `# Quarterly report

A short introduction.

## Market

The market grew by four percent this quarter, driven by exports to the north and a recovery of local demand after two slow years; analysts expect the trend to hold into next spring at least.

- exports up
- local demand back

### Detail

Small print *here*.

![Growth per month](assets/growth.png)

After the figure.

{#budget-text}
Budget lines were cut where the pilot showed no effect on the outcome, and the savings went to the two teams that carried the extra load during the summer months of the year.

## Costs

| Item | Cost |
|---|--:|
| Pilot | 6 |

{notes=true}
Say that the costs are estimates.

{slide=skip}
Internal remark.

## Market {#market-2}

Second section with the same title.[^n]

[^n]: A footnote.
`

func split(t *testing.T, b *bundle.Bundle) string {
	t.Helper()
	return summary(Split(b))
}

// Document → slides by the rules of DESIGN.md §10.1.
func TestToSlides(t *testing.T) {
	b := parse(t, report)
	s, plan := ToSlides(b, Options{})
	if s.Meta.Kind != "slides" || s.Meta.SlideLevel != 2 {
		t.Errorf("meta %+v", s.Meta)
	}
	if again := djot.Write(djot.Parse(s.Content).Blocks); djot.Write(s.Doc.Blocks) != again {
		t.Errorf("not a fixed point")
	}
	got := split(t, s)
	want := `Title "Quarterly report" [para]
Content "Market" [list list para para] notes=1
Content "Growth per month" [para]
Content "Market (cont.)" [para list] notes=1
Content "Costs" [table] notes=1
Content "Market" [para]`
	if got != want {
		t.Errorf("got\n%s\nwant\n%s\n\n%s", got, want, s.Content)
	}
	for _, w := range []string{
		"- {from=para}\n  The market grew by four percent this quarter, driven by exports to the north and a recovery of local demand after two slow years; analysts expect the trend to hold …",
		"::: notes\n{#para auto-id=true}\nThe market grew",
		"{#detail heading=3 auto-id=true}\n*Detail*",
		"## Growth per month {#slide-growth-per-month made=slides}",
		"## Market (cont.) {#slide-market-cont made=slides}",
		"- {from=budget-text}\n  Budget lines were cut where the pilot showed no effect on the outcome, and the savings went to the two teams that carried the extra load during the summer months …",
		"{notes=true}\nSay that the costs are estimates.",
		"{slide=skip}\nInternal remark.",
	} {
		if !strings.Contains(s.Content, w) {
			t.Errorf("missing %q in\n%s", w, s.Content)
		}
	}
	text := plan.String()
	for _, w := range []string{"document → slides, slide level 2", `slide 2 [Content] "Market"`, "#market/1  first sentence as a bullet (from=para)",
		"notes: #market/1  paragraph of 35 words", "(new) Growth per month  a slide of its own", "#detail  heading 3 as a bold paragraph"} {
		if !strings.Contains(text, w) {
			t.Errorf("plan lacks %q:\n%s", w, text)
		}
	}
}

func TestFirstSentence(t *testing.T) {
	b := parse(t, "Six weeks, _two_ teams. Then more.\n\nNo end mark here at all\n")
	if got := djot.WriteInlines(firstSentence(b.Doc.Blocks[0].Inlines, 30)); got != "Six weeks, _two_ teams." {
		t.Errorf("%q", got)
	}
	if got := djot.WriteInlines(firstSentence(b.Doc.Blocks[1].Inlines, 3)); got != "No end mark …" {
		t.Errorf("%q", got)
	}
}

// Document → slides → document: no change at all, block for block.
func TestDocSlidesDoc(t *testing.T) {
	b := parse(t, report)
	s, _ := ToSlides(b, Options{})
	back, _ := ToDoc(s)
	if cs := edit.Diff(b.Doc, back.Doc); len(cs) > 0 {
		t.Errorf("round trip changed:\n%s\n--- back\n%s", edit.FormatDiff(cs), back.Content)
	}
	if back.Meta.Kind != "document" {
		t.Errorf("kind %q", back.Meta.Kind)
	}
}

func ids(d *model.Doc) map[string]bool {
	out := map[string]bool{}
	model.Walk(d.Blocks, func(bl, _ *model.Block) bool {
		if bl.Attr.ID != "" {
			out[bl.Attr.ID] = true
		}
		return true
	})
	return out
}

const deck = `# Pilot plan {master=Title}

Ana Souza

## Why a pilot {#why}

{.incremental #points}
- Six weeks
- Two teams

. . .

{#after}
After a pause.

::: notes
{#say}
Stress that the review is built in.

Second note.
:::

## Layout {#layout}

::: columns
::: column
{#left}
Left
:::
::: column
Right
:::
:::
`

// Slides → document → slides: every id stays; what the document has no
// form for (pauses, incremental, columns) is lost, as §10.2 says.
func TestSlidesDocSlides(t *testing.T) {
	b := parse(t, deck)
	d, plan := ToDoc(b)
	for _, w := range []string{"{#points}\n- Six weeks", "{#say notes=true}\nStress that", "{notes=true}\nSecond note.", "{#left}\nLeft\n\nRight"} {
		if !strings.Contains(d.Content, w) {
			t.Errorf("doc lacks %q:\n%s", w, d.Content)
		}
	}
	if strings.Contains(d.Content, ". . .") || strings.Contains(d.Content, "incremental") || strings.Contains(d.Content, "columns") {
		t.Errorf("slide-only structure left:\n%s", d.Content)
	}
	if !strings.Contains(plan.String(), "dropped: #why/2  a pause") {
		t.Errorf("plan:\n%s", plan)
	}
	s, _ := ToSlides(d, Options{})
	a, z := ids(b.Doc), ids(s.Doc)
	for id := range a {
		if !z[id] {
			t.Errorf("id %s lost", id)
		}
	}
	for id := range z {
		if !a[id] {
			t.Errorf("id %s added", id)
		}
	}
	got := split(t, s)
	want := `Title "Pilot plan" [para]
Content "Why a pilot" [list para] notes=2
Content "Layout" [para para]`
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	var changed []string
	for _, c := range edit.Diff(b.Doc, s.Doc) {
		changed = append(changed, c.Op+" "+c.Address)
	}
	// the expected losses: the pause (#why/2), the notes div (#why/4; its
	// paragraphs are now notes=true blocks, #say and #why/4), incremental
	// on #points, the columns div (#layout/1; its paragraphs now stand
	// alone, #left and #layout/2)
	if got := strings.Join(changed, ", "); got != "removed #why/2, removed #why/4, removed #layout/1, changed #points, added #say, added #why/4, added #left, added #layout/2" {
		t.Errorf("diff: %s", got)
	}
}

// A block a deck put in a second body frame (frame=body2, a Two Content
// slide's right column) is a plain block in the document: frame= there
// names an anchored frame.
func TestToDocBodyFrame(t *testing.T) {
	b := parse(t, "## Two {#two master=TwoContent}\n\n{#l}\nLeft\n\n{#r frame=body2}\nRight\n")
	d, _ := ToDoc(b)
	if strings.Contains(d.Content, "frame=") || !strings.Contains(d.Content, "{#r}\nRight") {
		t.Errorf("doc:\n%s", d.Content)
	}
}
