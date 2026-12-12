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
// none; Leaders one a level from From, the last for the levels after
// it, when leaders= names more than one), its title, and an ornament
// (Separator: a line of text, or SeparatorRule for a rule) where
// SeparatorAt says: between the groups of its first level's entries
// ("groups", the default), under its title ("title"), after its last
// entry ("end").
type TOC struct {
	From, To    int
	Leader      string
	Leaders     []string
	Title       string
	Separator   string
	SeparatorAt map[string]bool
}

// SeparatorRule is the separator= value that draws a rule;
// TOCSeparatorStyle the paragraph style of a separator of text.
const (
	SeparatorRule     = "rule"
	TOCSeparatorStyle = "TOCSeparator"
)

// LeaderAt is the leader of a level's entries.
func (t TOC) LeaderAt(level int) string {
	if len(t.Leaders) == 0 {
		return t.Leader
	}
	return t.Leaders[min(max(level-t.From, 0), len(t.Leaders)-1)]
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
	if fs := strings.Fields(b.Attr.Get("leaders")); len(fs) > 0 {
		for _, f := range fs {
			v, ok := Leaders[f]
			if !ok {
				v = "."
			}
			t.Leaders = append(t.Leaders, v)
		}
		t.Leader = t.Leaders[0]
		if len(fs) == 1 {
			t.Leaders = nil
		}
	}
	if t.Separator = b.Attr.Get("separator"); t.Separator != "" {
		t.SeparatorAt = map[string]bool{}
		for _, f := range strings.Fields(b.Attr.Get("separator-at")) {
			t.SeparatorAt[f] = true
		}
		if len(t.SeparatorAt) == 0 {
			t.SeparatorAt["groups"] = true
		}
	}
	return t
}

// TOCLook are the styles a table of contents' level-lv entry is set in:
// its paragraph's (TOC1–TOC6), its subtitle's (TOCSubtitle1–6 over
// TOCSubtitle), its page number's and its leader's character styles
// (TOCPage1–6 over TOCPage, TOCLeader1–6 over TOCLeader; "" when the
// sheet has neither: the entry's own). has says whether a style is in
// the sheet.
func TOCLook(lv int, has func(fam, name string) bool) (para, subtitle, page, leader string) {
	n := strconv.Itoa(min(max(lv, 1), 6))
	pick := func(fam, base, none string) string {
		switch {
		case has(fam, base+n):
			return base + n
		case has(fam, base):
			return base
		}
		return none
	}
	return "TOC" + n, pick("paragraph", "TOCSubtitle", "TOCSubtitle"), pick("character", "TOCPage", ""), pick("character", "TOCLeader", "")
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
