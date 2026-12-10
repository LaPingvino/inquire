package rtf

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

func read(t *testing.T, src string) *bundle.Bundle {
	t.Helper()
	b, err := Read(strings.NewReader(src), int64(len(src)))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func write(t *testing.T, b *bundle.Bundle, opt Options) string {
	t.Helper()
	var buf bytes.Buffer
	if err := Write(b, &buf, opt); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

// doc has every kind of block and inline RTF carries.
const doc = `# Heading one

Some _emph_, *strong*, {-struck-}, ` + "`code`" + `, H~2~O, x^2^, [under]{.underline}, a [link](https://example.org) and a note.[^1]

## Second: Unicode ĉ € 𝄞 “quoted”

- one
- two
  - nested
- three

3. third
4. fourth

> A quote.

{.Remark}
A paragraph in a style of its own, with [a span]{.Term}.

` + "```" + `
code line 1

code line 3
` + "```" + `

| A | B |
|---|---|
| 1 | 2 |
| ü | € |

* * *

[^1]: The note text.
`

func TestRoundTrip(t *testing.T) {
	b, err := bundle.Parse(doc)
	if err != nil {
		t.Fatal(err)
	}
	src := write(t, b, Options{})
	back := read(t, src)
	if back.Content != b.Content {
		t.Errorf("round trip:\n--- in\n%s\n--- out\n%s\n--- rtf\n%s", b.Content, back.Content, src)
	}
	for _, want := range []string{"[paragraph.Remark]", "[character.Term]"} {
		if !strings.Contains(back.StylesTOML, want) {
			t.Errorf("styles lack %s:\n%s", want, back.StylesTOML)
		}
	}
}
