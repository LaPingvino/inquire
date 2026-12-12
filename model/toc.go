package model

import (
	"strconv"
	"strings"
)

// A table of contents is a div of class toc (docs/DESIGN.md §3.1):
//
//	{levels="1-2" leaders=dots title="Contents"}
//	::: toc
//	:::
//
// filled, where it is laid out, from the document's headings: each
// entry the heading's text (with its number), a leader and the page it
// starts on. A heading with toc=false is left out; toc-subtitle="…"
// puts a line under its entry.

// TOCClass is the class of a table of contents' div.
const TOCClass = "toc"

// TOC is what a table of contents asks: the heading levels it lists
// (From to To), what fills the room before a page number (Leader: ""
// none), its title.
type TOC struct {
	From, To int
	Leader   string
	Title    string
}

// Leaders are the leaders= values and the character each fills with.
var Leaders = map[string]string{"dots": ".", "none": "", "middle-dots": "·", "line": "_", "dashes": "-"}

// LeaderName is the leaders= value of a leader character ("dots" for one
// none of them is).
func LeaderName(char string) string {
	for k, v := range Leaders {
		if v == char {
			return k
		}
	}
	return "dots"
}

// IsTOC reports whether a block is a table of contents.
func IsTOC(b *Block) bool { return b.Kind == Div && b.Attr.Style() == TOCClass }

// TOCOf is what a table of contents' block asks (levels 1–3 and dots
// when it does not say).
func TOCOf(b *Block) TOC {
	t := TOC{From: 1, To: 3, Leader: ".", Title: b.Attr.Get("title")}
	if v := b.Attr.Get("levels"); v != "" {
		if from, to, ok := ParseLevels(v); ok {
			t.From, t.To = from, to
		}
	}
	if v, ok := Leaders[b.Attr.Get("leaders")]; ok {
		t.Leader = v
	}
	return t
}

// ParseLevels reads a levels= value: "1-3", "2–3", or "2" (1 to 2).
func ParseLevels(s string) (from, to int, ok bool) {
	s = strings.ReplaceAll(strings.TrimSpace(s), "–", "-")
	a, b, cut := strings.Cut(s, "-")
	x, err := strconv.Atoi(strings.TrimSpace(a))
	if err != nil {
		return 0, 0, false
	}
	if !cut {
		return 1, min(max(x, 1), 6), x >= 1 && x <= 6
	}
	y, err := strconv.Atoi(strings.TrimSpace(b))
	if err != nil || x < 1 || y < x || y > 6 {
		return 0, 0, false
	}
	return x, y, true
}

// TOCHeadings are the headings a table of contents lists, in order: of
// its levels, not in a frame, a note, speaker notes or a table of
// contents, nor marked toc=false.
func TOCHeadings(bs []*Block, t TOC) []*Block {
	var out []*Block
	Walk(bs, func(b, _ *Block) bool {
		switch {
		case b.Kind == Footnote, b.Attr.Get("frame") != "", IsTOC(b), b.Kind == Div && b.Attr.Style() == "notes":
			return false
		case b.Kind == Heading && b.Level >= t.From && b.Level <= t.To && b.Attr.Get("toc") != "false":
			out = append(out, b)
		}
		return true
	})
	return out
}

// HasTOC reports whether the document has a table of contents.
func HasTOC(bs []*Block) bool {
	found := false
	Walk(bs, func(b, _ *Block) bool {
		found = found || IsTOC(b)
		return !found
	})
	return found
}
