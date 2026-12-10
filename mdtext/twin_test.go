package mdtext

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/model"
)

// body cuts a fixture's front matter (+++ TOML or --- YAML).
func body(s string) string {
	for _, f := range []string{"+++", "---"} {
		if strings.HasPrefix(s, f+"\n") {
			if i := strings.Index(s[4:], "\n"+f+"\n"); i >= 0 {
				return s[4+i+len(f)+2:]
			}
		}
	}
	return s
}

// norm is blocks without their source ranges, adjacent text joined, as
// JSON to compare.
func norm(bs []*model.Block) string {
	bs = model.CloneBlocks(bs)
	var fix func([]*model.Block)
	join := func(ins []model.Inline) []model.Inline {
		var out []model.Inline
		for _, in := range ins {
			if in.Kind == model.Text && in.Text == "" {
				continue
			}
			if n := len(out); n > 0 && in.Kind == model.Text && out[n-1].Kind == model.Text && out[n-1].Attr.Empty() && in.Attr.Empty() {
				out[n-1].Text += in.Text
				continue
			}
			out = append(out, in)
		}
		return out
	}
	var fixIns func([]model.Inline) []model.Inline
	fixIns = func(ins []model.Inline) []model.Inline {
		for i := range ins {
			ins[i].Children = fixIns(ins[i].Children)
		}
		return join(ins)
	}
	fix = func(bs []*model.Block) {
		for _, b := range bs {
			b.Src = model.Range{}
			b.Inlines = fixIns(b.Inlines)
			for _, r := range b.Rows {
				for i := range r {
					r[i] = fixIns(r[i])
				}
			}
			fix(b.Children)
		}
	}
	fix(bs)
	j, _ := json.MarshalIndent(bs, "", " ")
	return string(j)
}

func djFixtures(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, g := range []string{"../djot/testdata/*.dj", "../testdata/corpus/dj/*.dj", "../markdown/testdata/*.dj"} {
		ps, _ := filepath.Glob(g)
		for _, p := range ps {
			data, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			out[p] = body(string(data))
		}
	}
	if len(out) < 5 {
		t.Fatalf("only %d fixtures", len(out))
	}
	return out
}

func mdFixtures(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, g := range []string{"../testdata/corpus/md/*.md", "../*/testdata/*.md", "../internal/*/testdata/*.md"} {
		ps, _ := filepath.Glob(g)
		for _, p := range ps {
			data, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			out[p] = body(string(data))
		}
	}
	return out
}

// firstDiff shows where two texts part.
func firstDiff(a, b string) string {
	la, lb := strings.Split(a, "\n"), strings.Split(b, "\n")
	for i := 0; i < len(la) && i < len(lb); i++ {
		if la[i] != lb[i] {
			lo := max(i-3, 0)
			return "at line " + itoa(i+1) + ":\n--- one\n" + strings.Join(la[lo:min(i+4, len(la))], "\n") +
				"\n--- other\n" + strings.Join(lb[lo:min(i+4, len(lb))], "\n")
		}
	}
	return "lengths differ"
}

func itoa(i int) string { return strings.TrimSpace(strings.Repeat(" ", 0) + jsonInt(i)) }

func jsonInt(i int) string { b, _ := json.Marshal(i); return string(b) }

// Djot → Markdown → Djot gives the same blocks, and the canonical Djot
// text again byte for byte.
func TestTwinFromDjot(t *testing.T) {
	for name, src := range djFixtures(t) {
		t.Run(filepath.Base(name), func(t *testing.T) {
			a := djot.Parse(src).Blocks
			md := Write(a)
			b := Parse(md, Options{}).Blocks
			if na, nb := norm(a), norm(b); na != nb {
				t.Fatalf("dj → md changes the blocks %s\n--- md\n%s", firstDiff(na, nb), md)
			}
			canon := djot.Write(a)
			if back := djot.Write(b); back != canon {
				t.Errorf("dj → md → dj not byte-equal %s", firstDiff(canon, back))
			}
			if again := Write(Parse(md, Options{}).Blocks); again != md {
				t.Errorf("md not a fixed point %s", firstDiff(md, again))
			}
		})
	}
}

// Markdown → Djot → Markdown gives the same blocks, and the canonical
// Markdown text again byte for byte.
func TestTwinFromMarkdown(t *testing.T) {
	for name, src := range mdFixtures(t) {
		t.Run(filepath.Base(name), func(t *testing.T) {
			a := Parse(src, Options{}).Blocks
			dj := djot.Write(a)
			b := djot.Parse(dj).Blocks
			if na, nb := norm(a), norm(b); na != nb {
				t.Fatalf("md → dj changes the blocks %s\n--- dj\n%s", firstDiff(na, nb), dj)
			}
			md := Write(b)
			c := Parse(md, Options{}).Blocks
			if na, nc := norm(a), norm(c); na != nc {
				t.Fatalf("md → dj → md changes the blocks %s\n--- md\n%s", firstDiff(na, nc), md)
			}
			if canon := Write(a); md != canon {
				t.Errorf("md → dj → md not byte-equal to the canonical md %s", firstDiff(canon, md))
			}
		})
	}
}

// The twin fixture: everything a .dj says, read from its .md twin the
// same; the .md is the canonical Markdown, byte for byte.
func TestTwinFixture(t *testing.T) {
	dj, err := os.ReadFile("testdata/twin.dj")
	if err != nil {
		t.Fatal(err)
	}
	a := djot.Parse(string(dj)).Blocks
	md := Write(a)
	if os.Getenv("UPDATE_TWIN") != "" {
		_ = os.WriteFile("testdata/twin.md", []byte(md), 0o644)
	}
	want, err := os.ReadFile("testdata/twin.md")
	if err != nil {
		t.Fatal(err)
	}
	if md != string(want) {
		t.Errorf("twin.md differs %s", firstDiff(string(want), md))
	}
	if back := djot.Write(Parse(md, Options{}).Blocks); back != string(dj) {
		t.Errorf("dj → md → dj %s", firstDiff(string(dj), back))
	}
}

// Top-level blocks' source ranges cover the file in order: between
// them only blank lines (and link reference definitions); each range
// read alone gives its block again.
func TestSourceRanges(t *testing.T) {
	fx := mdFixtures(t)
	dj, _ := os.ReadFile("testdata/twin.md")
	fx["twin.md"] = string(dj)
	for name, src := range fx {
		t.Run(filepath.Base(name), func(t *testing.T) {
			bs := Parse(src, Options{}).Blocks
			refs := false // reference links: a block read alone lacks their targets
			for _, l := range strings.Split(src, "\n") {
				refs = refs || refDefRE.MatchString(l)
			}
			at := 0
			for i, b := range bs {
				r := b.Src
				if r.Start < at || r.End < r.Start || r.End > len(src) {
					t.Fatalf("block %d (%s): range %v after %d", i, b.Kind, r, at)
				}
				for _, l := range strings.Split(src[at:r.Start], "\n") {
					if strings.TrimSpace(l) != "" && !refDefRE.MatchString(l) && !strings.HasPrefix(strings.TrimSpace(l), "[") {
						t.Fatalf("block %d (%s): text between blocks: %q", i, b.Kind, l)
					}
				}
				if strings.TrimSpace(src[r.Start:r.End]) == "" {
					t.Fatalf("block %d (%s): empty range", i, b.Kind)
				}
				if b.Kind != model.Footnote {
					alone := Parse(src[r.Start:r.End], Options{}).Blocks
					if len(alone) == 1 {
						alone[0].AutoID = b.AutoID // made unique in the whole document
					}
					if len(alone) != 1 || norm(alone[:1]) != norm([]*model.Block{b}) && !refs {
						t.Errorf("block %d (%s) read alone differs:\n%s", i, b.Kind, src[r.Start:r.End])
					}
				}
				at = r.End
			}
		})
	}
}

// A note nothing refers to is kept (goldmark would drop it).
func TestUnusedNote(t *testing.T) {
	src := "Text.\n\n[^x]: Unused.\n\n```\n[^y]: code\n```\n"
	bs := Parse(src, Options{}).Blocks
	if len(bs) != 3 || bs[1].Kind != model.Footnote || bs[1].Label != "x" || bs[1].Src.Start != 7 || bs[2].Kind != model.Code {
		t.Errorf("%s", norm(bs))
	}
}
