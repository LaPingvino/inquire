package render

import (
	"bytes"
	"fmt"
	"image/color"
	"regexp"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/canvas"
)

// A table of contents long enough to push the text on lists each heading
// with the page it ends up on (two pages of entries: the numbers settle
// over layings out), in the part's number form, with leaders.
func TestTOCPages(t *testing.T) {
	var src strings.Builder
	src.WriteString("+++\n[layout.page]\npaper = \"432pt×648pt\"\nmargins = \"54pt\"\nfooter = \"{{page}}\"\n" +
		"[layout.parts.front]\nnumbering = { restart = 1, format = \"lower-roman\" }\n" +
		"[layout.parts.main]\nstart = \"page\"\nnumbering = { restart = 1, format = \"decimal\" }\n+++\n" +
		"{title=\"Contents\" part=front}\n::: toc\n:::\n\n")
	for i := 1; i <= 40; i++ {
		attr := "{.PageBreak}"
		if i == 1 {
			attr = "{part=main}"
		}
		fmt.Fprintf(&src, "%s\n# Chapter %d\n\nText %d.\n\n", attr, i, i)
	}
	src.WriteString("## Not on its own page {toc-subtitle=\"a subtitle\"}\n\nEnd.\n")
	b, err := bundle.Parse(src.String())
	if err != nil {
		t.Fatal(err)
	}
	res, err := PDF(b, &bytes.Buffer{}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range res.Warnings {
		if w.Code == "toc_unsettled" {
			t.Fatalf("unsettled: %s", w.Message)
		}
	}
	// two pages of contents (i, ii), then a chapter a page from 1
	toc := pageText(res, 0) + " " + pageText(res, 1)
	if !strings.HasPrefix(toc, "Contents Chapter 1 ....") || !strings.HasSuffix(pageText(res, 0), " i") ||
		!strings.HasSuffix(pageText(res, 1), " ii") {
		t.Fatalf("contents: %q", toc)
	}
	for i := 1; i <= 40; i++ {
		want := fmt.Sprintf("Chapter %d . %d", i, i)
		got := regexp.MustCompile(fmt.Sprintf(`Chapter %d \.+ \d+`, i)).FindString(toc)
		got = regexp.MustCompile(`\.+`).ReplaceAllString(got, ".")
		if got != want {
			t.Errorf("entry %d: %q, want %q", i, got, want)
		}
		if body := pageText(res, i+1); !strings.HasPrefix(body, fmt.Sprintf("Chapter %d Text", i)) {
			t.Errorf("page %d: %q", i+2, body)
		}
	}
	if !strings.Contains(toc, "Not on its own page") || !strings.Contains(toc, "a subtitle") {
		t.Errorf("level 2 entry or its subtitle missing: %q", toc)
	}
}

// settle stops once nothing changes, and says so when the numbers keep
// moving.
func TestTOCSettle(t *testing.T) {
	flip := 0
	lay := func(o Options) (*Result, []byte, error) {
		flip++
		return &Result{Pages: make([]Page, 3), toc: map[string]string{"a": fmt.Sprint(flip % 2)}}, nil, nil
	}
	_, _, ok, moved, err := settle(Options{}, true, lay)
	if err != nil || ok || len(moved) != 1 || moved[0] != "a" || flip != maxPasses {
		t.Errorf("flipping: settled %v moved %v after %d passes", ok, moved, flip)
	}
	n := 0
	steady := func(o Options) (*Result, []byte, error) {
		n++
		return &Result{Pages: make([]Page, 3), toc: map[string]string{"a": "1"}}, nil, nil
	}
	if _, _, ok, _, _ := settle(Options{}, true, steady); !ok || n != 2 {
		t.Errorf("steady: settled %v after %d passes, want 2", ok, n)
	}
}

// part= on a div is its first block's (finding 095: ::: {part=front}
// was taken but its headings' entries said page 0, the heading's own
// telling overwritten by the div's): the entries get their pages in the
// parts' number forms.
func TestTOCPartOnDiv(t *testing.T) {
	src := "+++\n[layout.page]\npaper = \"A5\"\nfooter = \"{{page}}\"\n" +
		"[layout.parts.front]\nnumbering = { restart = 1, format = \"lower-roman\" }\n" +
		"[layout.parts.body]\nstart = \"right\"\nnumbering = { restart = 1, format = \"decimal\" }\n+++\n" +
		"::: {part=front}\n# Preface\n\nText.\n\n::: toc {levels=\"1\" title=\"Contents\"}\n:::\n:::\n\n" +
		"::: {part=body}\n# Part One\n\nBody text.\n:::\n"
	b, err := bundle.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	res, err := PDF(b, &bytes.Buffer{}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	toc := pageText(res, 0)
	if !regexp.MustCompile(`Preface \.+ ?i Part One \.+ ?1 i$`).MatchString(toc) || len(res.Pages) != 3 {
		t.Errorf("contents with parts on divs: %q (%d pages)", toc, len(res.Pages))
	}
}

// A styled table of contents: ornaments under its title, between its
// first level's groups and at its end; a leader a level; the page
// numbers and leaders in their character styles; its entries print as
// the paragraph's text, not blue (they are still links).
func TestTOCStyled(t *testing.T) {
	src := "+++\n[styles.character.TOCPage]\ncolor = \"#8a6d1f\"\n[styles.character.TOCLeader]\ncolor = \"#999999\"\n" +
		"[styles.paragraph.TOCSubtitle1]\ncolor = \"#00aa00\"\n+++\n" +
		"::: toc {levels=\"1-2\" title=\"Contents\" leaders=\"none dots\" separator=\"* * *\" separator-at=\"title groups end\"}\n:::\n\n" +
		"# One {toc-subtitle=\"sub one\"}\n\n## Inner\n\nText.\n\n# Two\n\nText.\n"
	b, err := bundle.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	res, err := PDF(b, &bytes.Buffer{}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	got := pageText(res, 0)
	if !regexp.MustCompile(`^Contents \* \* \* One 1 sub one Inner \.+ ?1 \* \* \* Two 1 \* \* \* One`).MatchString(got) {
		t.Errorf("contents: %q", got)
	}
	if strings.Contains(got, "One .") {
		t.Errorf("a leader on level 1 (leaders=\"none dots\"): %q", got)
	}
	ts := texts(res.Drawing.Pages[0])
	colorOf := func(s string) string {
		if x := find(ts, s); x != nil {
			return fmt.Sprintf("#%02x%02x%02x", x.Color.R, x.Color.G, x.Color.B)
		}
		return "none"
	}
	if c := colorOf("One"); c != "#000000" {
		t.Errorf("an entry's text is %s, not the paragraph's black", c)
	}
	if c := colorOf("sub"); c != "#00aa00" {
		t.Errorf("the level-1 subtitle is %s, not TOCSubtitle1's", c)
	}
	if c := colorOf("..."); c != "#999999" {
		t.Errorf("the leader is %s, not TOCLeader's", c)
	}
	var page *canvas.Text
	for i := range ts {
		if ts[i].Text == "1" {
			page = &ts[i]
			break
		}
	}
	if page == nil || page.Color != (color.RGBA{0x8a, 0x6d, 0x1f, 0xff}) {
		t.Errorf("the page number: %+v", page)
	}
}
