// SPDX-License-Identifier: MIT

package mdtext

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/model"
)

// Literal brackets go through the twin round trip as they are, escaped
// only where they would read as markup (handover 102: Olavo's 80 labels
// "**[Decidido — 2026-12-10]:**" came back "**\[Decidido …\]:**"). Each
// case is Djot source whose brackets are text (escaped as the old writer
// escaped them); the blocks must read back the same from the .dj and
// the .md written, and where given, the text is written so.
func TestBracketsRoundTrip(t *testing.T) {
	for _, c := range []struct {
		name, src string
		dj, md    string // the written text, when it matters ("": only the round trip)
	}{
		// as they are
		{"label in strong", `- *\[Decided — 2026-12-10\]:* bold bracketed label.`,
			`- *[Decided — 2026-12-10]:* bold bracketed label.`, `- **[Decided — 2026-12-10]:** bold bracketed label.`},
		{"item start", `- \[plain bracketed\] text.`, `- [plain bracketed] text.`, `- [plain bracketed] text.`},
		{"mid text", `See \[1\] and \[a \[b\] c\], ok.`, `See [1] and [a [b] c], ok.`, `See [1] and [a [b] c], ok.`},
		{"para start", `\[Note\] text`, `[Note] text`, `[Note] text`},
		{"before a colon mid line", `A \[label\]: value`, `A [label]: value`, `A [label]: value`},
		{"in a link", `[see \[3\] here](https://x.org)`, `[see [3] here](https://x.org)`, `[see [3] here](https://x.org)`},
		{"a link's whole text", `[\[3\]](https://x.org)`, `[[3]](https://x.org)`, `[[3]](https://x.org)`},
		{"in a span", `[a \[b\] c]{.x}`, `[a [b] c]{.x}`, ""},
		{"in emphasis", `_\[x\]_ and *\[y\]*`, `_[x]_ and *[y]*`, `*[x]* and **[y]**`},
		{"in a heading", `# \[Draft\] Title`, `# [Draft] Title`, `# [Draft] Title`},
		{"in a table", "| \\[a\\] | b |\n|---|---|\n| c | \\[d\\] |", "| [a] | b |\n|---|---|\n| c | [d] |", ""},
		{"in a quote", `> \[sic\] quoted`, `> [sic] quoted`, `> [sic] quoted`},
		{"in an image's alt", `![a \[b\] c](p.png)`, `![a [b] c](p.png)`, ""},
		{"brackets of a citation kept", `A citation [@key] and \[x\].`, `A citation [@key] and [x].`, ""},

		// escaped: they would read as markup
		{"a link's form", `\[a\](b)`, `\[a\](b)`, `\[a\](b)`},
		{"a reference link's form", `\[a\]\[b\] and \[a\]\[\]`, `\[a\][b] and \[a\][]`, ""},
		{"a span's form", `\[a\]\{.c\}`, `[a]\{.c}`, ""},
		{"a note's form", `x\[^n\] y`, `x\[\^n\] y`, ""},
		{"a citation's form, inside", `\[see @key\] and \[-@k\]`, "", ""},
		{"wiki link", `\[\[Page\]\]`, `\[[Page]\]`, `\[[Page]\]`},
		{"definition form at a paragraph's start", `\[label\]: /url`, `\[label\]: /url`, `\[label\]: /url`},
		{"definition form at an item's start", `- \[label\]: /url`, `- \[label\]: /url`, `- \[label\]: /url`},
		{"note definition form", `\[^n\]: text`, "", ""},
		{"task box", "- \\[ \\] todo\n- \\[x\\] done", "- \\[ \\] todo\n- \\[x\\] done", "- \\[ \\] todo\n- \\[x\\] done"},
		{"unpaired", `a \] b \[ c`, `a \] b \[ c`, `a \] b \[ c`},
		{"pair across emphasis", `\[a _b_ c\]`, `\[a _b_ c\]`, `\[a *b* c\]`},
		{"pair across a link", `\[a [b](u) c\]`, "", ""},
		{"pair across strong closer", `*a \[b* c\]`, "", ""},
		{"before a link", `\[a\][b](u)`, `\[a\][b](u)`, ""},
		{"before a span", `\[a\][b]{.c}`, "", ""},
		{"before a note", `\[a\][^n]`, "", ""},
		{"before a field", `\[a\]{{title}}`, `\[a\]{{title}}`, ""},
		{"before an insertion", `\[a\]{++b++}`, "", ""},
		{"image form", `!\[a\](b)`, "", ""},
		{"a backslash before", `a \\\[b\] c`, `a \\[b] c`, `a \\[b] c`},
		{"across lines", "\\[a\nb\\] c", "[a\nb] c", "[a\nb] c"},
		{"pair then parenthesis on the next line", "\\[a\\]\n(b)", "", ""},
		{"strong between letters", `a*\[x\]*b`, "", ""},
		{"emphasis between letters", `a_\[x\]_b and {_\[y\]_}z`, "", ""},
		{"strong after a pair", `\[x\]*y* \[z\]`, "", ""},
		{"superscript", `x^\[1\]^ and H~\[2\]~O`, "", ""},
		{"caret before", `x\^\[1\] y`, `x\^[1] y`, ""},
		{"noncharacters in the text", "a \uFDD0 \\[b\\] \uFDD1 \uFDD2 c", "a \uFDD0 [b] \uFDD1 \uFDD2 c", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			a := djot.Parse(c.src + "\n").Blocks
			if c.name == "note definition form" || c.name == "a note's form" {
				a = append(a, djot.Parse("[^n]: The note.\n").Blocks...)
			}
			dj := djot.Write(a)
			if b := djot.Parse(dj).Blocks; norm(a) != norm(b) {
				t.Errorf("the .dj reads back otherwise %s\n--- dj\n%s", firstDiff(norm(a), norm(b)), dj)
			}
			md := Write(a)
			if b := Parse(md, Options{}).Blocks; norm(a) != norm(b) {
				t.Errorf("the .md reads back otherwise %s\n--- md\n%s", firstDiff(norm(a), norm(b)), md)
			}
			if c.dj != "" && !strings.HasPrefix(dj, c.dj+"\n") {
				t.Errorf("dj:\n%s\nwant\n%s", dj, c.dj)
			}
			if c.md != "" && !strings.HasPrefix(md, c.md+"\n") {
				t.Errorf("md:\n%s\nwant\n%s", md, c.md)
			}
		})
	}
}

// Handover 102's repro: in.md → .dj → .md is byte for byte the same.
func TestBracketsRepro102(t *testing.T) {
	in := "# Title\n\n- **[Decided — 2026-12-10]:** bold bracketed label.\n- [plain bracketed] text.\n" +
		"- A [link](https://example.com) and a citation [@key].\n"
	dj := djot.Write(Parse(in, Options{}).Blocks)
	if back := Write(djot.Parse(dj).Blocks); back != in {
		t.Errorf("md → dj → md:\n%s\n--- dj\n%s", back, dj)
	}
	if strings.Contains(dj, `\[`) {
		t.Errorf("the .dj escapes a bracket:\n%s", dj)
	}
}

// A label the Markdown defines (a reference definition written as it is,
// in raw Markdown) makes "[label]" a shortcut reference link there: it is
// escaped; another label is not.
func TestBracketsDefinedLabel(t *testing.T) {
	a := djot.Parse("``` =markdown\n[Foo  Bar]: /url\n```\n\nSee \\[foo bar\\] and \\[baz\\].\n").Blocks
	md := Write(a)
	if !strings.Contains(md, `See \[foo bar\] and [baz].`) {
		t.Errorf("md:\n%s", md)
	}
	if b := Parse(md, Options{}).Blocks; norm(a) != norm(b) {
		t.Errorf("reads back otherwise %s\n--- md\n%s", firstDiff(norm(a), norm(b)), md)
	}
}

// WriteInlines resolves its brackets too.
func TestBracketsWriteInlines(t *testing.T) {
	ins := []model.Inline{model.T("[a] and [b](c)")}
	if got := WriteInlines(ins); got != `[a] and \[b\](c)` {
		t.Errorf("md %q", got)
	}
	if got := djot.WriteInlines(ins); got != `[a] and \[b\](c)` {
		t.Errorf("dj %q", got)
	}
}

// Random text of brackets among markup reads back the same from both
// writers (a fixed seed: the same cases every run). A case that also
// fails with its literal brackets as letters is another writer's matter,
// not the brackets'.
func TestBracketsRandom(t *testing.T) {
	frags := []string{`\[`, `\]`, `\[`, `\]`, "x", "y ", " ", "(p)", ":", `\^`, "@k", "!", "\n", "- ",
		"*s*", "_e_", "[l](u)", "[sp]{.c}", "{{f}}", "`c]`", "^u^", "~d~", "{++i++}", "[^n]", "#", "> ", "1. ", `\{`}
	seed := uint32(102)
	rnd := func(n int) int {
		seed = seed*1664525 + 1013904223
		return int(seed>>8) % n
	}
	same := func(src string) (bool, string, string) {
		a := djot.Parse(src).Blocks
		dj, md := djot.Write(a), Write(a)
		return norm(a) == norm(djot.Parse(dj).Blocks) && norm(a) == norm(Parse(md, Options{}).Blocks), dj, md
	}
	failed, tried := 0, 0
	for range 4000 {
		var b, letters strings.Builder
		for range 3 + rnd(10) {
			f := frags[rnd(len(frags))]
			b.WriteString(f)
			letters.WriteString(map[string]string{`\[`: "Q", `\]`: "Q"}[f] + map[bool]string{true: f}[f != `\[` && f != `\]`])
		}
		src := strings.TrimSpace(b.String()) + "\n\n[^n]: A note.\n"
		if !strings.Contains(src, `\[`) && !strings.Contains(src, `\]`) {
			continue
		}
		if ok, _, _ := same(strings.TrimSpace(letters.String()) + "\n\n[^n]: A note.\n"); !ok {
			continue
		}
		tried++
		if ok, dj, md := same(src); !ok {
			failed++
			if failed <= 5 {
				t.Errorf("source %q\n--- dj\n%s--- md\n%s", src, dj, md)
			}
		}
	}
	if tried < 1000 {
		t.Errorf("only %d cases tried", tried)
	}
}
