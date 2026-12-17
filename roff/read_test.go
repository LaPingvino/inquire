package roff

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/model"
)

func read(t *testing.T, src string) *model.Doc {
	t.Helper()
	b, err := Read(bytes.NewReader([]byte(src)), int64(len(src)))
	if err != nil {
		t.Fatal(err)
	}
	return b.Doc
}

func blocksText(d *model.Doc) string {
	var sb strings.Builder
	model.Walk(d.Blocks, func(bl, parent *model.Block) bool {
		if bl.Kind == model.Para || bl.Kind == model.Heading {
			sb.WriteString(model.PlainText(bl.Inlines) + "\n")
		}
		return true
	})
	return sb.String()
}

// Headings, paragraphs and the .TH title.
func TestReadSections(t *testing.T) {
	src := ".TH FOO 1\n.SH NAME\nfoo \\- does things\n.SS Details\nSome \\fBbold\\fR and \\fIitalic\\fR text.\n.PP\nSecond para.\n"
	b, err := Read(bytes.NewReader([]byte(src)), int64(len(src)))
	if err != nil {
		t.Fatal(err)
	}
	if b.Meta.Title != "FOO" {
		t.Errorf("title %q", b.Meta.Title)
	}
	d := b.Doc
	if len(d.Blocks) != 5 {
		t.Fatalf("blocks: %d\n%s", len(d.Blocks), blocksText(d))
	}
	if d.Blocks[0].Kind != model.Heading || d.Blocks[0].Level != 1 {
		t.Errorf("first block not a level-1 heading")
	}
	if d.Blocks[2].Level != 2 {
		t.Errorf("SS not level 2")
	}
	para := d.Blocks[3]
	var kinds []model.InlineKind
	for _, in := range para.Inlines {
		kinds = append(kinds, in.Kind)
	}
	found := map[model.InlineKind]bool{}
	for _, k := range kinds {
		found[k] = true
	}
	if !found[model.Strong] || !found[model.Emph] {
		t.Errorf("font escapes lost: %v", kinds)
	}
}

// Font macros: .B a paragraph, .BR alternating, .BI alternating.
func TestReadFontMacros(t *testing.T) {
	d := read(t, ".B bold words\n.PP\n.BR ls \\-l file\n.PP\n.BI \\-o option\n")
	var paras []*model.Block
	model.Walk(d.Blocks, func(bl, _ *model.Block) bool {
		if bl.Kind == model.Para {
			paras = append(paras, bl)
		}
		return true
	})
	if len(paras) != 3 {
		t.Fatalf("paras %d", len(paras))
	}
	if paras[0].Inlines[0].Kind != model.Strong || model.PlainText(paras[0].Inlines) != "bold words" {
		t.Errorf(".B: %q", model.PlainText(paras[0].Inlines))
	}
	if got := model.PlainText(paras[1].Inlines); got != "ls -l file" {
		t.Errorf(".BR text %q", got)
	}
	if paras[1].Inlines[0].Kind != model.Strong || paras[1].Inlines[1].Kind != model.Text {
		t.Errorf(".BR fonts: %v", paras[1].Inlines)
	}
	var fonts []model.InlineKind
	for _, in := range paras[2].Inlines {
		if in.Kind != model.Text {
			fonts = append(fonts, in.Kind)
		}
	}
	if len(fonts) != 2 || fonts[0] != model.Strong || fonts[1] != model.Emph {
		t.Errorf(".BI fonts: %v", paras[2].Inlines)
	}
}

// .TP items with .B terms and with font-escape term lines (ls.1's
// way), .IP bullets and number tags.
func TestReadLists(t *testing.T) {
	d := read(t, ".TP\n.B \\-a\nshow all\n.TP\n\\fB\\-b\\fR, \\fB\\-\\-brief\\fR\nbe brief\n.IP \\(bu 2\nbullet item\n.IP 1. 4\nfirst numbered\n.IP 2. 4\nsecond numbered\n")
	var lists []*model.Block
	model.Walk(d.Blocks, func(bl, _ *model.Block) bool {
		if bl.Kind == model.List {
			lists = append(lists, bl)
		}
		return true
	})
	if len(lists) == 0 {
		t.Fatal("no list")
	}
	first := lists[0]
	if len(first.Children) < 3 {
		t.Fatalf("items %d", len(first.Children))
	}
	term := first.Children[0].Children[0]
	if term.Inlines[0].Kind != model.Strong || model.PlainText(term.Inlines) != "-a show all" {
		t.Errorf("TP .B item: %q", model.PlainText(term.Inlines))
	}
	term2 := first.Children[1].Children[0]
	if got := model.PlainText(term2.Inlines); got != "-b, --brief be brief" {
		t.Errorf("TP escape item: %q", got)
	}
	var ordered *model.Block
	for _, l := range lists {
		if l.Ordered {
			ordered = l
		}
	}
	if ordered == nil || len(ordered.Children) != 2 || ordered.Start != 1 {
		t.Errorf("numbered list not read as ordered: %+v", ordered)
	}
}

// .nf code, .RS groups, .UR links, tbl tables.
func TestReadBlocks(t *testing.T) {
	src := ".SH EXAMPLES\n.nf\nfoo \\-x\n  indented\n.fi\n.RS\ninside\n.RE\n.UR https://example.org\nthe site\n.UE\n" +
		".TS\nallbox;\nc r .\nName\tCount\n_\ngear\t3\n.TE\n"
	d := read(t, src)
	var code, div, table *model.Block
	var link *model.Inline
	model.Walk(d.Blocks, func(bl, _ *model.Block) bool {
		switch bl.Kind {
		case model.Code:
			code = bl
		case model.Div:
			div = bl
		case model.Table:
			table = bl
		}
		return true
	})
	model.WalkInlines(d.Blocks, func(in *model.Inline) {
		if in.Kind == model.Link {
			link = in
		}
	})
	if code == nil || code.Text != "foo -x\n  indented\n" {
		t.Errorf("code: %+v", code)
	}
	if div == nil || len(div.Children) == 0 {
		t.Errorf("RS div: %+v", div)
	}
	if link == nil || link.URL != "https://example.org" || model.PlainText(link.Children) != "the site" {
		t.Errorf("link: %+v", link)
	}
	if table == nil || len(table.Rows) != 2 || !table.Header || table.Align[0] != "center" || table.Align[1] != "right" {
		t.Errorf("table: %+v", table)
	}
}

// Escapes: named characters, \-, \e, strings and registers left out.
func TestReadEscapes(t *testing.T) {
	d := read(t, "a \\- b \\(en c \\[em] d \\e e \\*X f \\n[xx] g \\f(CRcode\\fR h\n")
	text := blocksText(d)
	for _, want := range []string{"a - b – c — d \\ e", "f  g"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in %q", want, text)
		}
	}
	found := false
	model.WalkInlines(d.Blocks, func(in *model.Inline) {
		if in.Kind == model.CodeSpan && in.Text == "code" {
			found = true
		}
	})
	if !found {
		t.Errorf("no code span in %q", text)
	}
}

// A full page of the shape a real command's page has — .TH, the
// standard sections, a long .TP option list — generated here so the
// exact sections, name line and option count are pinned against a
// page every machine reads identically. (A distro's own ls.1 is not
// that page: CI's has no AUTHOR or SEE ALSO and a shorter option
// list than this VM's, which is how the system test below stays a
// smoke test only.)
func TestReadFullPage(t *testing.T) {
	var sb strings.Builder
	sb.WriteString(".TH WIDGET 1 \"December 2026\" \"widget 1.0\" \"User Commands\"\n")
	sb.WriteString(".SH NAME\nwidget \\- frobnicate widgets\n")
	sb.WriteString(".SH SYNOPSIS\n.B widget\n[\\fIOPTION\\fR]... \\fIFILE\\fR...\n")
	sb.WriteString(".SH DESCRIPTION\nFrobnicate each \\fIFILE\\fR, or standard input when none is given.\n")
	sb.WriteString(".SH OPTIONS\n")
	const numbered = 54
	sb.WriteString(".TP\n\\fB\\-a\\fR, \\fB\\-\\-all\\fR\ndo not ignore entries starting with .\n")
	for i := 1; i <= numbered; i++ {
		fmt.Fprintf(&sb, ".TP\n\\fB\\-\\-option\\-%02d\\fR\nperform operation %d on each widget\n", i, i)
	}
	sb.WriteString(".TP\n\\fB\\-\\-help\\fR\ndisplay this help and exit\n")
	sb.WriteString(".SH AUTHOR\nWritten by A. U. Thor.\n")
	sb.WriteString(".SH \"SEE ALSO\"\n.BR gadget (1),\n.BR sprocket (1)\n")
	src := sb.String()
	b, err := Read(bytes.NewReader([]byte(src)), int64(len(src)))
	if err != nil {
		t.Fatal(err)
	}
	if b.Meta.Title != "WIDGET" {
		t.Errorf("title %q", b.Meta.Title)
	}
	var sections []string
	model.Walk(b.Doc.Blocks, func(bl, _ *model.Block) bool {
		if bl.Kind == model.Heading && bl.Level == 1 {
			sections = append(sections, model.PlainText(bl.Inlines))
		}
		return true
	})
	want := []string{"NAME", "SYNOPSIS", "DESCRIPTION", "OPTIONS", "AUTHOR", "SEE ALSO"}
	if fmt.Sprint(sections) != fmt.Sprint(want) {
		t.Errorf("sections %v, want %v", sections, want)
	}
	text := blocksText(b.Doc)
	for _, w := range []string{
		"widget - frobnicate widgets",
		"--all", "do not ignore entries",
		"--option-01", "--option-54", "perform operation 54",
		"--help", "Written by A. U. Thor.", "gadget (1)",
	} {
		if !strings.Contains(text, w) {
			t.Errorf("page lost %q", w)
		}
	}
	items := 0
	model.Walk(b.Doc.Blocks, func(bl, _ *model.Block) bool {
		if bl.Kind == model.List {
			items = max(items, len(bl.Children))
		}
		return true
	})
	if items != numbered+2 {
		t.Errorf("option list has %d items, want exactly %d", items, numbered+2)
	}
}

// A real system page: ls(1) as a smoke test only. What a distro's
// ls.1 contains is the distro's business (sections and option count
// differ between this VM and CI); the exact-shape assertions live in
// TestReadFullPage above.
func TestReadSystemPage(t *testing.T) {
	f, err := os.Open("/usr/share/man/man1/ls.1.gz")
	if err != nil {
		t.Skip("no system ls.1")
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	if b.Meta.Title != "LS" {
		t.Errorf("title %q", b.Meta.Title)
	}
	text := blocksText(b.Doc)
	for _, want := range []string{"NAME", "DESCRIPTION", "--all"} {
		if !strings.Contains(text, want) {
			t.Errorf("ls.1 lost %q", want)
		}
	}
	items := 0
	model.Walk(b.Doc.Blocks, func(bl, _ *model.Block) bool {
		if bl.Kind == model.List {
			items = max(items, len(bl.Children))
		}
		return true
	})
	if items < 10 {
		t.Errorf("option list has %d items, want a real list of ls options", items)
	}
}
