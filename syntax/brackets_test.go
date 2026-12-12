// SPDX-License-Identifier: MIT

package syntax

import "testing"

// A text's brackets marked, then written in a document: as they are, or
// escaped where they would read as markup.
func TestBrackets(t *testing.T) {
	for _, c := range []struct{ doc, want string }{
		{"**" + MarkBrackets("[Decided]:") + "** x", "**[Decided]:** x"},
		{MarkBrackets("[a](b)"), `\[a\](b)`},
		{MarkBrackets("a ] b [ c"), `a \] b \[ c`},
		{MarkBrackets("[a [b] c]") + "{.x}", `\[a [b] c\]{.x}`},
		{"- " + MarkBrackets("[x] done"), `- \[x\] done`},
		{"- " + MarkBrackets("[label]: /u"), `- \[label\]: /u`},
		{"[Foo]: /u\n\n" + MarkBrackets("see [foo] and [bar]"), "[Foo]: /u\n\nsee \\[foo\\] and [bar]"},
		{MarkBrackets("[@key] [^n] [[w]]"), `\[@key\] \[^n\] \[[w]\]`},
		{"^" + MarkBrackets("[1]") + "^", `^\[1\]^`},
		{MarkBrackets("﷐ [a] ﷒"), "﷐ [a] ﷒"},
	} {
		if got := ResolveBrackets(c.doc); got != c.want {
			t.Errorf("%q: got %q, want %q", c.doc, got, c.want)
		}
	}
}
