package doc

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

var (
	bold   = sp(sprmCFBold, 1)
	italic = sp(sprmCFItalic, 1)
	under  = sp(sprmCKul, 1)
)

func p(istd uint16, runs ...tRun) tPara { return tPara{runs: runs, end: chPara, istd: istd} }
func r(text string, g ...[]byte) tRun   { return tRun{text: text, grpprl: cat(g...)} }

var styles = []tStyle{
	{istd: 0, sti: 0, stk: stkPara, base: istdNil, name: "Normal", chpx: sp(sprmCHps, 24, 0)},
	{istd: 1, sti: 1, stk: stkPara, base: 0, name: "Kop 1", chpx: cat(bold, sp(sprmCHps, 32, 0)), papx: sp(sprmPFKeepFollow, 1)},
	{istd: 2, sti: 0xFFE, stk: stkPara, base: 0, name: "Block Text,bt", papx: sp(sprmPJc, 1)},
	{istd: 10, sti: stiDefPF, stk: stkChar, base: istdNil, name: "Default Paragraph Font"},
	{istd: 11, sti: 0xFFE, stk: stkChar, base: 10, name: "Key Word", chpx: italic},
}

func sample() tDoc {
	inTable := sp(sprmPFInTable, 1)
	cell := func(text string) tPara { return tPara{runs: []tRun{r(text)}, end: chCell, grpprl: inTable} }
	rowEnd := func(header bool) tPara {
		g := cat(inTable, sp(sprmPFTtp, 1))
		if header {
			g = cat(g, sp(sprmTTableHeader, 1))
		}
		return tPara{end: chCell, grpprl: g}
	}
	item := func(ilfo int, text string) tPara {
		return tPara{runs: []tRun{r(text)}, end: chPara, grpprl: cat(sp(sprmPIlfo, byte(ilfo), 0), sp(sprmPIlvl, 0))}
	}
	return tDoc{
		split:  3,
		styles: styles,
		paras: []tPara{
			p(1, r("Caf\u00e9 title")),
			p(0, r("Plain, "), r("bold", bold), r(" and "), r("italic", italic), r(", "), r("under", under), r(".")),
			p(2, r("A quote\u00a0block\u000bnext line.")),
			p(0, r("Unicode: \u0109\u011d \u0634\u0645\u0627 \U0001F600 "), r("key", sp(sprmCIstd, 11, 0))),
			p(0, r("See \x13 HYPERLINK \"https://example.org/\" \x14the site\x15 on page \x13 PAGE \x14"), r("3"), r("\x15.")),
			p(0, r("A note\x02 here.")),
			item(1, "first"), item(1, "second"), p(0), item(1, "third"),
			item(2, "dot"),
			cell("h1"), cell("h2"), rowEnd(true),
			cell("a"), cell("b"), rowEnd(false),
			p(0, r("After.")),
		},
		notes: []tPara{p(0, r("\x02 The note text."))},
	}
}

func read(t *testing.T, data []byte) *bundle.Bundle {
	t.Helper()
	b, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestRead(t *testing.T) {
	b := read(t, sample().build())
	want := `# Café title

Plain, *bold* and _italic_, [under]{.Underline}.

{.BlockText}
A quote` + "\u00a0" + `block\
next line.

Unicode: ĉĝ شما 😀 [key]{.KeyWord}

See [the site](https://example.org/) on page {{page}}.

A note[^1] here.

1. first

2. second

3. third

- dot

| h1 | h2 |
|---|---|
| a | b |

After.

[^1]: The note text.
`
	if b.Content != want {
		t.Errorf("content:\n%s\nwant:\n%s", b.Content, want)
	}
	for _, s := range []string{"[paragraph.Heading1]", "keep-with-next = true", `size = "16pt"`, "[paragraph.BlockText]",
		`align = "center"`, "[character.KeyWord]", "italic = true", "[character.Underline]", "underline = true", `size = "12pt"`} {
		if !strings.Contains(b.StylesTOML, s) {
			t.Errorf("styles lack %q:\n%s", s, b.StylesTOML)
		}
	}
	if b.Meta.Kind != "document" {
		t.Errorf("kind %q", b.Meta.Kind)
	}
}

// Toggles: 0x81 is the opposite of the style; in a bold style that is
// not bold, so no mark; 0x80 is as the style, no mark of its own.
func TestToggle(t *testing.T) {
	d := tDoc{split: 0, styles: styles, noLists: true, paras: []tPara{
		p(0, r("x", sp(sprmCFBold, 0x81)), r(" y", sp(sprmCFBold, 0x80))),
		p(0, r("in", sp(sprmCIstd, 11, 0), sp(sprmCFItalic, 0x81))),
	}}
	b := read(t, d.build())
	if b.Content != "*x* y\n\n[in]{.KeyWord}\n" {
		t.Errorf("%q", b.Content)
	}
}

func TestErrors(t *testing.T) {
	cases := []struct {
		name string
		data []byte
		want error
		msg  string
	}{
		{"rtf", []byte(`{\rtf1\ansi hello}`), ErrRTF, ""},
		{"docx", []byte("PK\x03\x04rest of a zip"), ErrDOCX, ""},
		{"text", []byte(strings.Repeat("plain text ", 100)), nil, "not a compound file"},
		{"word95", tDoc{nFib: 0x68, styles: styles, paras: []tPara{p(0, r("x"))}}.build(), nil, "Word 6/95"},
		{"encrypted", tDoc{flags: fEncrypted, styles: styles, paras: []tPara{p(0, r("x"))}}.build(), nil, "encrypted"},
	}
	for _, c := range cases {
		_, err := Read(bytes.NewReader(c.data), int64(len(c.data)))
		switch {
		case err == nil:
			t.Errorf("%s: no error", c.name)
		case c.want != nil && !errors.Is(err, c.want):
			t.Errorf("%s: %v", c.name, err)
		case c.msg != "" && !strings.Contains(err.Error(), c.msg):
			t.Errorf("%s: %v", c.name, err)
		}
	}
}

// A cut file errs or reads what it can; it never panics.
func TestTruncated(t *testing.T) {
	data := sample().build()
	for n := 0; n < len(data); n += 97 {
		_, _ = Read(bytes.NewReader(data[:n]), int64(n))
	}
	bad := bytes.Clone(data)
	for i := 600; i < len(bad); i += 13 {
		bad[i] ^= 0x5A
	}
	_, _ = Read(bytes.NewReader(bad), int64(len(bad)))
}

func TestHyperlinkCode(t *testing.T) {
	for code, want := range map[string]string{
		` HYPERLINK "http://a.b/c" `:           "http://a.b/c",
		` HYPERLINK \l "sec2" `:                "#sec2",
		` HYPERLINK "x.html" \l "top" \o "t" `: "x.html#top",
		` PAGE `:                               "",
	} {
		if got := hyperlink(code); got != want {
			t.Errorf("%q: %q, want %q", code, got, want)
		}
	}
}
