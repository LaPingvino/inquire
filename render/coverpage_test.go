package render

import (
	"bytes"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

// coverSrc is findings 091 §5: a first page of page-anchored frames only,
// the text starting with a page break.
const coverSrc = `+++
[styles.paragraph.Break]
page-break-before = true
[layout.page]
paper = "288pt×432pt"
page-numbers = false
[[layout.frames]]
name = "Cover"
anchor = "page"
page = 1
x = "24pt"
y = "24pt"
w = "200pt"
h = "80pt"
[[layout.frames]]
name = "Two"
anchor = "page"
page = 2
x = "24pt"
y = "24pt"
w = "200pt"
h = "80pt"
+++
::: {#Cover frame=Cover}
COVER
:::

{.Break}
Flow text.

::: {#Two frame=Two}
TWO
:::
`

// The break before the text is kept on a page that holds frames: the
// text starts on page 2, beside page 2's frame (0.9.0 set it on the
// cover). With no break, the text flows on the cover around its frame.
func TestCoverPageBreakKept(t *testing.T) {
	pageOf := func(src string) map[string]int {
		b, err := bundle.Parse(src)
		if err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		res, err := PDF(b, &buf, Options{})
		if err != nil {
			t.Fatal(err)
		}
		at := map[string]int{}
		for n, pg := range res.Drawing.Pages {
			for _, s := range []string{"COVER", "Flow", "TWO"} {
				if find(texts(pg), s) != nil {
					at[s] = n + 1
				}
			}
		}
		return at
	}
	if at := pageOf(coverSrc); at["COVER"] != 1 || at["Flow"] != 2 || at["TWO"] != 2 {
		t.Errorf("pages: %v, want COVER 1, Flow 2, TWO 2", at)
	}
	noBreak := bytes.Replace([]byte(coverSrc), []byte("{.Break}\n"), nil, 1)
	if at := pageOf(string(noBreak)); at["Flow"] != 1 {
		t.Errorf("without a break: %v, want Flow on 1", at)
	}
}
