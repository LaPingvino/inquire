package slides

import (
	"fmt"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

func parse(t *testing.T, text string) *bundle.Bundle {
	t.Helper()
	b, err := bundle.Parse(text)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// summary is the split as one line a slide: master, title, body kinds,
// notes count.
func summary(ss []Slide) string {
	var lines []string
	for _, s := range ss {
		var kinds []string
		for _, bl := range s.Body {
			kinds = append(kinds, bl.Kind.String())
		}
		l := fmt.Sprintf("%s %q [%s]", s.Master, s.TitleText(), strings.Join(kinds, " "))
		if len(s.Notes) > 0 {
			l += fmt.Sprintf(" notes=%d", len(s.Notes))
		}
		if s.Section {
			l += " section"
		}
		lines = append(lines, l)
	}
	return strings.Join(lines, "\n")
}

// DESIGN.md §9.1's example: the title heading is followed by content, yet
// the deck splits at ##.
func TestSplitDesignExample(t *testing.T) {
	b := parse(t, `+++
[meta]
title = "Pilot plan"
kind = "slides"
+++
# Pilot plan {master=Title}

Ana Souza · December 2026

## Why a pilot {#why}

{.incremental}
- Six weeks
- Two teams
- One question

::: notes
Stress that the review is built in.
:::

## Budget {#budget}

![Cost per week](assets/cost.png)
`)
	if Level(b) != 2 {
		t.Errorf("level %d", Level(b))
	}
	got := summary(Split(b))
	want := `Title "Pilot plan" [para]
Content "Why a pilot" [list] notes=1
Content "Budget" [para]`
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	ss := Split(b)
	if strings.Join(ss[1].Source, " ") != "#why #why/1 #why/2" {
		t.Errorf("source %v", ss[1].Source)
	}
	if !IsFigure(ss[2].Body[0]) || Figure(ss[2].Body[0]).URL != "assets/cost.png" {
		t.Error("figure")
	}
	st := Steps(ss[1].Body)
	if st.Count != 3 || st.At[ss[1].Body[0].Children[2]] != 3 {
		t.Errorf("steps %+v", st)
	}
}

// The template `inquire new --slides` writes: a title without master= is
// left out of the level count when it is the only heading of its level.
func TestSplitTemplate(t *testing.T) {
	b := parse(t, "# Title\n\nSubtitle\n\n## First slide\n\n- a point\n- another\n\n::: notes\nWhat to say.\n:::\n\n## Second\n\nText.\n")
	got := summary(Split(b))
	want := `Title "Title" [para]
Content "First slide" [list] notes=1
Content "Second" [para]`
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestSplitRules(t *testing.T) {
	b := parse(t, `# Deck

Intro.

# Part one

## A

Text a.

### Detail

More.

* * *

Untitled after a break.

. . .

After a pause.

{master=Wide}
* * *

On a wide slide.

{slide=new}
Forced new slide.

{slide=skip}
Never shown.

{notes=true}
Said, not shown.[^n]

## B {slide=same}

Stays with the slide before.

::: slide
## Div slide

Inside.
:::

# Part two

## C

![Fig](assets/c.png)

[^n]: The note.
`)
	if l := Level(b); l != 1 {
		// # Deck is followed by content, so pandoc's rule gives 1 here
		t.Fatalf("level %d", l)
	}
	b.Meta.SlideLevel = 2
	got := summary(Split(b))
	want := `Title "Deck" [para]
Section "Part one" [] section
Content "A" [para heading para]
Content "" [para pause para]
Wide "" [para]
Content "" [para heading para] notes=1
Content "Div slide" [para]
Section "Part two" [] section
Content "C" [para]`
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	ss := Split(b)
	if len(ss[5].Footnotes) != 1 || ss[5].Footnotes[0].Label != "n" {
		t.Errorf("footnotes %v", ss[5].Footnotes)
	}
	if st := Steps(ss[3].Body); st.Count != 1 || st.At[ss[3].Body[2]] != 1 {
		t.Errorf("pause steps %+v", st)
	}
}

func TestSplitRawOutside(t *testing.T) {
	b := parse(t, "```=latex\n\\setbeamertemplate{x}{}\n```\n\n## One\n\nA.\n\n{outside=slide}\n```=latex\n\\appendix\n```\n\n## Two\n\nB.\n\n{outside=slide}\n```=latex\n% end\n```\n")
	ss := Split(b)
	if len(ss) != 2 || len(ss[0].Before) != 1 || len(ss[1].Before) != 1 || len(ss[1].After) != 1 {
		t.Fatalf("%s\n%+v", summary(ss), ss)
	}
	if ss[0].Master != TitleMaster || ss[0].TitleText() != "One" {
		t.Errorf("%s", summary(ss))
	}
}

func TestSplitNoHeadings(t *testing.T) {
	b := parse(t, "First.\n\n---\n\nSecond.\n\n---\n\n---\n\nThird.\n")
	got := summary(Split(b))
	if got != "Title \"\" [para]\nContent \"\" [para]\nContent \"\" [para]" {
		t.Errorf("%s", got)
	}
}

func TestStepsIncrementalDiv(t *testing.T) {
	b := parse(t, "## S\n\n::: incremental\n- a\n- b\n\n{.nonincremental}\n- c\n- d\n:::\n")
	s := Split(b)[0]
	st := Steps(s.Body)
	div := s.Body[0]
	if st.Count != 2 || st.At[div.Children[0].Children[1]] != 2 || st.At[div.Children[1]] != 2 {
		t.Errorf("%+v", st)
	}
}

func TestArrange(t *testing.T) {
	b := parse(t, "## S\n\n- one\n  1. sub\n- two\n\n![P](assets/p.png)\n\n| a | b |\n|---|---|\n| 1 | 2 |\n\n::: columns\n::: column {width=40%}\nLeft\n:::\n::: column\nRight\n:::\n:::\n")
	s := Split(b)[0]
	box := Box{0, 100, 900, 400}
	rs := Arrange(s, box, 20)
	if len(rs) != 5 {
		t.Fatalf("%d regions: %+v", len(rs), rs)
	}
	if !rs[0].Text() || len(rs[0].Paras) != 3 || rs[0].Paras[1].Level != 1 || rs[0].Paras[1].Bullet != "number" || rs[0].Paras[1].Number != 1 {
		t.Errorf("text %+v", rs[0])
	}
	if rs[1].Picture == nil || rs[2].Table == nil {
		t.Errorf("visuals %+v %+v", rs[1], rs[2])
	}
	last := rs[4].Box
	if last.Y+last.H > box.Y+box.H+0.01 || rs[3].Box.W >= rs[4].Box.W || rs[3].Box.Y != rs[4].Box.Y {
		t.Errorf("columns %+v %+v", rs[3].Box, rs[4].Box)
	}
	for i := 1; i < len(rs)-1; i++ {
		if rs[i].Box.Y < rs[i-1].Box.Y+rs[i-1].Box.H-0.01 {
			t.Errorf("region %d overlaps the one before: %+v %+v", i, rs[i-1].Box, rs[i].Box)
		}
	}
	runs := Runs(b.Doc.Blocks[0].Inlines, b)
	if len(runs) != 1 || runs[0].Text != "S" {
		t.Errorf("runs %+v", runs)
	}
}
