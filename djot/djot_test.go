package djot

import (
	"os"
	"testing"

	"github.com/LaPingvino/inquire/model"
)

func TestSampleStructure(t *testing.T) {
	src, err := os.ReadFile("testdata/sample.dj")
	if err != nil {
		t.Fatal(err)
	}
	d := Parse(string(src))
	var kinds []string
	for _, b := range d.Blocks {
		kinds = append(kinds, b.Kind.String())
	}
	want := []string{"heading", "para", "heading", "para", "list", "list", "quote", "table", "div", "code", "raw", "break", "pause", "footnote"}
	if len(kinds) != len(want) {
		t.Fatalf("kinds %v, want %v", kinds, want)
	}
	for i := range want {
		if kinds[i] != want[i] {
			t.Fatalf("kinds %v, want %v", kinds, want)
		}
	}
	if d.Blocks[0].ID() != "title" || d.Blocks[2].ID() != "summary" {
		t.Errorf("ids %q %q", d.Blocks[0].ID(), d.Blocks[2].ID())
	}
	if d.Blocks[1].Attr.Style() != "Subtitle" {
		t.Errorf("style %q", d.Blocks[1].Attr.Style())
	}
	p := d.Blocks[3]
	if p.Attr.ID != "summary-text" {
		t.Errorf("para id %q", p.Attr.ID)
	}
	if got := string(src[p.Src.Start:p.Src.End]); got[:16] != "{#summary-text}\n" {
		t.Errorf("para source %q", got)
	}
	var kindsIn []model.InlineKind
	for _, in := range p.Inlines {
		kindsIn = append(kindsIn, in.Kind)
	}
	has := func(k model.InlineKind) bool {
		for _, x := range kindsIn {
			if x == k {
				return true
			}
		}
		return false
	}
	for _, k := range []model.InlineKind{model.Emph, model.Strong, model.NoteRef, model.Delete, model.Insert, model.Comment, model.SoftBreak} {
		if !has(k) {
			t.Errorf("para lacks inline kind %d: %v", k, kindsIn)
		}
	}
	if l := d.Blocks[4]; len(l.Children) != 3 || len(l.Children[1].Children) != 2 || l.Children[1].Children[1].Kind != model.List {
		t.Errorf("nested list wrong: %s", WriteBlock(l))
	}
	if tb := d.Blocks[7]; !tb.Header || len(tb.Rows) != 3 || tb.Align[1] != "right" {
		t.Errorf("table %+v", tb)
	}
	div := d.Blocks[8]
	if div.Attr.Style() != "Warning" || div.Attr.ID != "warn" || len(div.Children) != 2 {
		t.Errorf("div %+v", div.Attr)
	}
	raw := d.Blocks[10]
	if raw.Lang != "raw" || raw.Attr.ID != "p13" || raw.Text != "Table of contents" || raw.Attr.Get("kind") != "w:sdt" {
		t.Errorf("raw %+v", raw)
	}
	if fn := d.Blocks[13]; fn.Label != "cost" || model.BlockText(fn) != "Costs are in the appendix." {
		t.Errorf("footnote %+v", fn)
	}
}

// The canonical form reads back to itself.
func TestWriteIdempotent(t *testing.T) {
	src, _ := os.ReadFile("testdata/sample.dj")
	once := Write(Parse(string(src)).Blocks)
	twice := Write(Parse(once).Blocks)
	if once != twice {
		t.Errorf("not idempotent:\n--- once\n%s\n--- twice\n%s", once, twice)
	}
	if once != string(src) {
		t.Logf("canonical differs from sample (fine, but noted):\n%s", once)
	}
}

func TestInlines(t *testing.T) {
	cases := map[string]string{
		"snake_case_name stays":        "snake\\_case\\_name stays",
		"**bold** markdown":            "*bold* markdown",
		"a `co*de` b":                  "a `co*de` b",
		"x^2^ and H~2~O":               "x^2^ and H~2~O",
		"[a]{.Term} [b](u)":            "[a]{.Term} [b](u)",
		"{++in++}{author=M date=2026}": "{++in++}{author=M date=2026}",
		"~~gone~~":                     "{-gone-}",
		"`\\LaTeX`{=latex}":            "`\\LaTeX`{=latex}",
		"5 * 3 * 2":                    "5 \\* 3 \\* 2",
		"[^n] ref":                     "[^n] ref",
	}
	for in, want := range cases {
		if got := WriteInlines(ParseInlines(in)); got != want {
			t.Errorf("%q: got %q want %q", in, got, want)
		}
	}
}

func TestEscapeStart(t *testing.T) {
	for _, text := range []string{"# not a heading", "- not a list", "1. not a list", "> no quote", "{.no attr}", "| no table |"} {
		b := &model.Block{Kind: model.Para, Inlines: []model.Inline{model.T(text)}}
		d := Parse(Write([]*model.Block{b}))
		if len(d.Blocks) != 1 || d.Blocks[0].Kind != model.Para || model.PlainText(d.Blocks[0].Inlines) != text {
			t.Errorf("%q did not survive: %q", text, Write([]*model.Block{b}))
		}
	}
}

// A pipe in a table cell's code span needs no escape, and gets none: the
// table is a fixed point.
func TestTablePipeInCode(t *testing.T) {
	src := "| `x | y` | a \\| b |\n"
	d := Parse(src)
	if got := Write(d.Blocks); got != src {
		t.Errorf("%q", got)
	}
	if c := d.Blocks[0].Rows[0][0]; len(c) != 1 || c[0].Text != "x | y" {
		t.Errorf("%+v", c)
	}
}

// A span or link that starts with a superscript is no footnote
// reference: [^x^]{.Style} round-trips.
func TestSpanStartingWithSup(t *testing.T) {
	ins := []model.Inline{
		{Kind: model.Span, Attr: model.Attr{Classes: []string{"Style"}}, Children: []model.Inline{{Kind: model.Sup, Children: []model.Inline{model.T("x")}}, model.T(" y")}},
		model.T(" and "),
		{Kind: model.Link, URL: "u", Children: []model.Inline{{Kind: model.Sup, Children: []model.Inline{model.T("3")}}}},
		model.T(" and "),
		{Kind: model.NoteRef, Text: "n1"},
	}
	src := WriteInlines(ins)
	back := ParseInlines(src)
	if again := WriteInlines(back); again != src || len(back) != len(ins) || back[0].Kind != model.Span || back[2].Kind != model.Link || back[4].Kind != model.NoteRef {
		t.Errorf("%q read back as %+v (%q)", src, back, again)
	}
}
