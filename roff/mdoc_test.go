package roff

import (
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/model"
)

func paras(d *model.Doc) []*model.Block {
	var out []*model.Block
	model.Walk(d.Blocks, func(bl, _ *model.Block) bool {
		if bl.Kind == model.Para {
			out = append(out, bl)
		}
		return true
	})
	return out
}

func lists(d *model.Doc) []*model.Block {
	var out []*model.Block
	model.Walk(d.Blocks, func(bl, _ *model.Block) bool {
		if bl.Kind == model.List {
			out = append(out, bl)
		}
		return true
	})
	return out
}

// The header and the name: .Dt is the title, .Nm/.Nd the name line.
func TestReadMdocName(t *testing.T) {
	src := ".Dd May 1, 2024\n.Dt FROB 1\n.Os\n.Sh NAME\n.Nm frob\n.Nd frobs the widget\n"
	b, err := Read(bytes.NewReader([]byte(src)), int64(len(src)))
	if err != nil {
		t.Fatal(err)
	}
	if b.Meta.Title != "FROB" {
		t.Errorf("title %q", b.Meta.Title)
	}
	d := b.Doc
	if len(d.Blocks) != 2 || d.Blocks[0].Kind != model.Heading {
		t.Fatalf("blocks: %s", blocksText(d))
	}
	name := d.Blocks[1]
	if got := model.PlainText(name.Inlines); got != "frob — frobs the widget" {
		t.Errorf("name line %q", got)
	}
	if name.Inlines[0].Kind != model.Strong {
		t.Errorf("Nm not strong: %v", name.Inlines[0].Kind)
	}
}

// A synopsis: .Op wraps, .Fl flags, .Ar arguments, .Ns joins, and the
// Op : idiom is a literal colon.
func TestReadMdocSynopsis(t *testing.T) {
	src := ".Dt FROB 1\n.Sh SYNOPSIS\n.Nm frob\n.Op Fl 4dh\n.Op Fl i Ar interval\n.Op Fl x Ar addr Ns Op : Ns Ar port\n"
	d := read(t, src)
	text := blocksText(d)
	for _, want := range []string{"frob [-4dh] [-i interval] [-x addr[:port]]"} {
		if !strings.Contains(text, want) {
			t.Errorf("synopsis %q missing %q", text, want)
		}
	}
}

// Lists: -tag terms and bodies, -bullet items, -enum a numbered list.
func TestReadMdocLists(t *testing.T) {
	src := `.Dt FROB 1
.Sh OPTIONS
.Bl -tag -width ".Fl a"
.It Fl a
all things
.It Fl b Ar name
the named thing
.El
.Bl -bullet
.It
first point
.It
second point
.El
.Bl -enum
.It
one
.It
two
.El
`
	d := read(t, src)
	ls := lists(d)
	if len(ls) != 3 {
		t.Fatalf("lists %d: %s", len(ls), blocksText(d))
	}
	tag := ls[0]
	if len(tag.Children) != 2 {
		t.Fatalf("tag items %d", len(tag.Children))
	}
	first := tag.Children[0].Children[0]
	if got := model.PlainText(first.Inlines); got != "-a all things" {
		t.Errorf("tag item %q", got)
	}
	if first.Inlines[0].Kind != model.Strong {
		t.Errorf("tag term not strong: %v", first.Inlines[0])
	}
	if got := model.PlainText(tag.Children[1].Children[0].Inlines); got != "-b name the named thing" {
		t.Errorf("tag item 2 %q", got)
	}
	if len(ls[1].Children) != 2 || ls[1].Ordered {
		t.Errorf("bullet list: %+v", ls[1])
	}
	if !ls[2].Ordered || ls[2].Start != 1 || len(ls[2].Children) != 2 {
		t.Errorf("enum list: %+v", ls[2])
	}
}

// Quotes, cross-references and functions, with -mdoc's punctuation
// standing against what it follows.
func TestReadMdocQuotesRefs(t *testing.T) {
	src := ".Dt FROB 1\n.Sh SEE ALSO\n.Xr ls 1 ,\n.Dq hello there ,\n.Pq Fl a ,\n.Fn open \"path\" \"flags\" .\n"
	d := read(t, src)
	text := blocksText(d)
	for _, want := range []string{"ls(1),", "“hello there”,", "(-a),", "open(path, flags)."} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in %q", want, text)
		}
	}
}

// .Bd -literal is code; .Bf fonts the text it holds.
func TestReadMdocBlocks(t *testing.T) {
	src := ".Dt FROB 1\n.Sh EXAMPLES\n.Bd -literal\nexample \\-x\n.Ed\n.Bf -emphasis\nheld text\n.Ef\n"
	d := read(t, src)
	var code *model.Block
	model.Walk(d.Blocks, func(bl, _ *model.Block) bool {
		if bl.Kind == model.Code {
			code = bl
		}
		return true
	})
	if code == nil || code.Text != "example -x\n" {
		t.Errorf("literal block: %+v", code)
	}
	found := false
	for _, p := range paras(d) {
		for _, in := range p.Inlines {
			if in.Kind == model.Emph && model.PlainText([]model.Inline{in}) == "held text" {
				found = true
			}
		}
	}
	if !found {
		t.Errorf("Bf emphasis lost: %s", blocksText(d))
	}
}

// A real -mdoc page: nc(1), with its sections, its synopsis and its
// forty option items.
func TestReadSystemMdocPage(t *testing.T) {
	f, err := os.Open("/usr/share/man/man1/nc.1.gz")
	if err != nil {
		t.Skip("no system nc.1")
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
	if b.Meta.Title != "NC" {
		t.Errorf("title %q", b.Meta.Title)
	}
	text := blocksText(b.Doc)
	for _, want := range []string{"NAME", "SYNOPSIS", "DESCRIPTION", "EXAMPLES", "SEE ALSO",
		"nc — arbitrary TCP and UDP connections and listens", "[:port]"} {
		if !strings.Contains(text, want) {
			t.Errorf("nc.1 lost %q", want)
		}
	}
	items := 0
	for _, l := range lists(b.Doc) {
		items = max(items, len(l.Children))
	}
	if items < 20 {
		t.Errorf("option list has %d items, want the twenty-plus of nc.1", items)
	}
}

// A link's trailing punctuation, given as .UE's argument, is text
// after the link.
func TestReadLinkTrail(t *testing.T) {
	d := read(t, ".UR https://example.org\nthe site\n.UE .\n")
	ps := paras(d)
	if len(ps) != 1 || len(ps[0].Inlines) != 2 {
		t.Fatalf("paras: %s", blocksText(d))
	}
	if ps[0].Inlines[0].Kind != model.Link {
		t.Errorf("first inline not the link: %v", ps[0].Inlines[0].Kind)
	}
	if got := model.PlainText(ps[0].Inlines); got != "the site." {
		t.Errorf("trail: %q", got)
	}
}

// A -man synopsis: .SY/.YS forms are a hanging list, the .SY line the
// item's term.
func TestReadSynopsisList(t *testing.T) {
	d := read(t, ".SH SYNOPSIS\n.SY ls\n.B \\-a\n.YS\n.SY ls\n.B \\-l\n.YS\n")
	ls := lists(d)
	found := false
	for _, l := range ls {
		if len(l.Children) == 2 {
			found = true
			if got := model.PlainText(l.Children[0].Children[0].Inlines); got != "ls -a" {
				t.Errorf("synopsis item %q", got)
			}
		}
	}
	if !found {
		t.Errorf("no two-item synopsis list: %s", blocksText(d))
	}
}

// eqn in the small subset is text with sub/superscripts; a block
// outside it stays code, whole.
func TestReadEqn(t *testing.T) {
	d := read(t, ".EQ\nx sub i = sqrt { y sup 2 + z }\n.EN\n.PP\n.EQ\nsum from { i = 1 } to n a sub i\n.EN\n")
	ps := paras(d)
	if len(ps) == 0 {
		t.Fatal("no formula paragraph")
	}
	var kinds []model.InlineKind
	for _, in := range ps[0].Inlines {
		kinds = append(kinds, in.Kind)
	}
	if got := model.PlainText(ps[0].Inlines); got != "xi = √y2 + z" {
		t.Errorf("formula %q (kinds %v)", got, kinds)
	}
	foundSub, foundSup := false, false
	for _, k := range kinds {
		foundSub = foundSub || k == model.Sub
		foundSup = foundSup || k == model.Sup
	}
	if !foundSub || !foundSup {
		t.Errorf("scripts lost: %v", kinds)
	}
	var code *model.Block
	model.Walk(d.Blocks, func(bl, _ *model.Block) bool {
		if bl.Kind == model.Code {
			code = bl
		}
		return true
	})
	if code == nil || !strings.Contains(code.Text, "sum from") {
		t.Errorf("from/to block not kept as code: %+v", code)
	}
}
