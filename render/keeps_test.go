package render

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

// keepDoc renders a small page (216pt of text) with a spacer gap pushing
// what follows toward its foot.
func keepDoc(t *testing.T, styles string, gap int, body string) *Result {
	t.Helper()
	src := fmt.Sprintf(`+++
[layout.page]
paper = "288pt×288pt"
margins = "36pt"
page-numbers = false
[styles.paragraph.Gap]
based-on = "Body"
space-after = "%dpt"
%s
+++
{.Gap}
Spacer.

%s`, gap, styles, body)
	b, err := bundle.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	res, err := PDF(b, &bytes.Buffer{}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

const longPara = "Lorem ipsum dolor sit amet, consectetur adipiscing elit, sed do eiusmod tempor incididunt ut labore et dolore " +
	"magna aliqua. Ut enim ad minim veniam, quis nostrud exercitation ullamco laboris nisi ut aliquip ex ea commodo " +
	"consequat. Duis aute irure dolor in reprehenderit in voluptate velit esse cillum dolore eu fugiat nulla pariatur."

// The pieces of a paragraph split over pages have no fewer lines than
// its widows and orphans (2 by default, settable; 1 lets a line alone).
func TestWidowsOrphans(t *testing.T) {
	for _, c := range []struct {
		styles string
		least  int
	}{
		{"", 2},
		{"[styles.paragraph.Body]\nbased-on = \"Normal\"\nwidows = 3\norphans = 3\n", 3},
		{"[styles.paragraph.Body]\nbased-on = \"Normal\"\nwidows = 1\norphans = 1\n", 1},
	} {
		split, fewest := 0, 99
		for gap := 100; gap < 220; gap += 2 {
			res := keepDoc(t, c.styles, gap, "{#p}\n"+longPara+"\n")
			bs := res.BoxesOf("p")
			if len(bs) < 2 {
				continue
			}
			split++
			for _, b := range bs {
				fewest = min(fewest, int(b.H/res.BodyLine+0.5))
			}
		}
		if split == 0 {
			t.Errorf("%d: no case splits the paragraph: the test tests nothing", c.least)
		}
		if fewest < c.least || c.least == 1 && fewest != 1 {
			t.Errorf("widows and orphans %d: a piece of %d lines", c.least, fewest)
		}
	}
}

// A heading is kept with the first lines of what follows; a block kept
// together goes whole to the next page; a div kept together too, and a
// heading over it goes with it (the glossary's letter and its entry).
func TestKeeps(t *testing.T) {
	styles := "[styles.paragraph.Entry]\nbased-on = \"Body\"\nkeep-together = true\n"
	cases := []struct{ name, body, head, kept string }{
		{"heading", "# Letter {#h}\n\n{#k}\n" + longPara + "\n", "h", ""},
		{"entry", "{.Entry #k}\n" + longPara + "\n", "", "k"},
		{"heading over entry", "# A {#h}\n\n{.Entry #k}\n" + longPara + "\n", "h", "k"},
		{"div", "::: {#k keep-together=true}\nOne line.\n\nTwo lines of the entry here.\n\n" + longPara + "\n:::\n", "", "k"},
		{"heading over div", "# B {#h}\n\n::: {#k keep-together=true}\nOne line.\n\n" + longPara + "\n:::\n", "h", "k"},
	}
	for _, c := range cases {
		moved := 0
		for gap := 60; gap < 220; gap += 3 {
			res := keepDoc(t, styles, gap, c.body)
			ks := res.BoxesOf("k")
			if len(ks) == 0 {
				t.Fatalf("%s: no box", c.name)
			}
			if c.kept != "" && len(ks) > 1 {
				t.Errorf("%s, gap %d: the kept block is split over pages %d and %d", c.name, gap, ks[0].Page, ks[1].Page)
			}
			if ks[0].Page > 1 {
				moved++
			}
			if c.head != "" {
				hs := res.BoxesOf(c.head)
				if len(hs) == 0 || hs[0].Page != ks[0].Page {
					t.Errorf("%s, gap %d: the heading is on page %v, what follows starts on %d", c.name, gap, hs, ks[0].Page)
				}
				if c.kept == "" && len(ks) > 1 && ks[0].H < 1.5*res.BodyLine {
					t.Errorf("%s, gap %d: the heading has one line of what follows", c.name, gap)
				}
			}
		}
		if moved == 0 {
			t.Errorf("%s: nothing ever moved to the next page: the test tests nothing", c.name)
		}
	}
}

// keep-with-next = false lets a heading stand at a page's foot; a block
// kept together that is taller than a page is split, and said.
func TestKeepOffAndTooTall(t *testing.T) {
	off := "[styles.paragraph.Heading1]\nbased-on = \"Normal\"\nsize = 20\nkeep-with-next = false\n"
	stranded := false
	for gap := 120; gap < 200; gap += 2 {
		res := keepDoc(t, off, gap, "# Free {#h}\n\n{#k}\n"+longPara+"\n")
		if hs, ks := res.BoxesOf("h"), res.BoxesOf("k"); hs[0].Page != ks[len(ks)-1].Page && hs[0].Page < ks[0].Page {
			stranded = true
		}
	}
	if !stranded {
		t.Error("a heading not kept with the next never stood alone at a page's foot")
	}
	res := keepDoc(t, "[styles.paragraph.Entry]\nbased-on = \"Body\"\nkeep-together = true\n", 10,
		"{.Entry #k}\n"+strings.Repeat(longPara+" ", 4)+"\n")
	if len(res.BoxesOf("k")) < 2 {
		t.Error("a block taller than a page is not split")
	}
	said := false
	for _, w := range res.Warnings {
		if w.Code == "keep_too_tall" && strings.Contains(w.Message, "Lorem ipsum") {
			said = true
		}
	}
	if !said {
		t.Errorf("no keep_too_tall: %v", res.Warnings)
	}
}
