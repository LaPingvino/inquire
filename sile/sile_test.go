package sile

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"unicode"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/model"
)

func write(t *testing.T, b *bundle.Bundle) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := Write(b, &buf, Options{}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func words(s string) map[string]int {
	m := map[string]int{}
	for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		m[w]++
	}
	return m
}

// text is a document's text: its inlines' and its code's.
func text(b *bundle.Bundle) string {
	var s strings.Builder
	model.Walk(b.Doc.Blocks, func(bl, _ *model.Block) bool {
		if bl.Kind == model.Code && !strings.HasPrefix(bl.Lang, "=") {
			s.WriteString(bl.Text + " ")
		}
		return true
	})
	model.WalkInlines(b.Doc.Blocks, func(in *model.Inline) {
		switch in.Kind {
		case model.Text, model.CodeSpan, model.Image:
			s.WriteString(in.Text + " ")
		}
	})
	return s.String()
}

func corpus(t *testing.T) []string {
	paths, _ := filepath.Glob("../testdata/corpus/dj/stress-*.dj")
	if len(paths) == 0 {
		t.Skip("no corpus")
	}
	return paths
}

// The corpus's documents come back from SIL with their words, their
// blocks' kinds, their styles and their layout.
func TestRoundTrip(t *testing.T) {
	for _, p := range corpus(t) {
		b, err := bundle.Load(p)
		if err != nil {
			t.Fatal(err)
		}
		if b.Meta.Slides() { // the registry sets slides in one flow first
			continue
		}
		got, err := Read(write(t, b), ReadOptions{})
		if err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		name := filepath.Base(p)
		want, have := words(text(b)), words(text(got))
		for w, n := range want {
			if have[w] < n {
				t.Errorf("%s: %q %d times, read back %d", name, w, n, have[w])
			}
		}
		kinds := func(b *bundle.Bundle) map[model.Kind]int {
			m := map[model.Kind]int{}
			model.Walk(b.Doc.Blocks, func(bl, _ *model.Block) bool { m[bl.Kind]++; return true })
			return m
		}
		wk, hk := kinds(b), kinds(got)
		for _, k := range []model.Kind{model.Heading, model.List, model.Item, model.Quote, model.Code, model.Table,
			model.Footnote} {
			if wk[k] != hk[k] {
				t.Errorf("%s: %d %s blocks, read back %d", name, wk[k], k, hk[k])
			}
		}
		if b.Styles != nil && got.Styles != nil {
			for _, fam := range []string{"paragraph", "character", "table"} {
				for _, n := range b.Styles.Names(fam) {
					if !b.Styles.Own[fam][n] {
						continue
					}
					if got.Styles.Get(fam, n) == nil {
						t.Errorf("%s: style %s %s not read back", name, fam, n)
					}
				}
			}
		}
		if b.Layout != nil && b.Layout.Encode() != "" {
			if got.Layout == nil {
				t.Errorf("%s: layout not read back", name)
				continue
			}
			for m := range b.Layout.Masters {
				if len(got.Layout.Frames(m)) != len(b.Layout.Frames(m)) {
					t.Errorf("%s: master %s has %d frames, read back %d", name, m, len(b.Layout.Frames(m)),
						len(got.Layout.Frames(m)))
				}
			}
			if len(got.Layout.Sequence) != len(b.Layout.Sequence) {
				t.Errorf("%s: sequence %v, read back %v", name, b.Layout.Sequence, got.Layout.Sequence)
			}
		}
	}
}

// What InQuire has no model for is kept as SILE source and written back
// as it was.
func TestUnknownKept(t *testing.T) {
	src := "\\begin[class=plain]{document}\n\\define[command=shout]{\\font[weight=800]{\\process}}\n\n" +
		"Some \\shout{loud} words and \\hbox{boxed}.\n\n\\vfill\n\\end{document}\n"
	b, err := Read([]byte(src), ReadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	out := string(write(t, b))
	for _, want := range []string{`\define[command=shout]{\font[weight=800]{\process}}`, `\shout{loud}`, `\hbox{boxed}`,
		`\vfill`} {
		if !strings.Contains(out, want) {
			t.Errorf("%s not written back", want)
		}
	}
}

func TestParse(t *testing.T) {
	src := `\begin[papersize=a5]{document}
% a comment
\font[family="Noto Serif",size=11pt]{a \\ b \{c\} 50\%}
\begin{itemize}
\item{one}
\end{itemize}
\lua{local t = { a = "}" == "}" and 1 }}
\begin[type=verbatim]{raw}
\em{not a command}
\end{raw}
\end{document}`
	nodes, err := parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	doc := findDocument(nodes)
	if doc == nil || doc.opt("papersize") != "a5" {
		t.Fatalf("document: %+v", doc)
	}
	var cmds []string
	for _, k := range doc.kids {
		if k.cmd != "" {
			cmds = append(cmds, k.cmd)
		}
	}
	if strings.Join(cmds, " ") != "font itemize lua raw" {
		t.Errorf("commands %v", cmds)
	}
	f := doc.kids[1]
	if f.opt("family") != "Noto Serif" || f.kids[0].text != `a \ b {c} 50%` {
		t.Errorf("font %+v %q", f.opts, f.kids[0].text)
	}
	for _, k := range doc.kids {
		if k.cmd == "raw" && !strings.Contains(k.text, `\em{not a command}`) {
			t.Errorf("raw %q", k.text)
		}
	}
	x, err := parse([]byte(`<sile><font family="Gentium">Hi <em>there</em></font></sile>`))
	if err != nil || len(x) != 1 || x[0].kids[0].cmd != "font" {
		t.Fatalf("xml: %v %+v", err, x)
	}
}

// A document written typesets with sile, its words in the PDF.
func TestSILE(t *testing.T) {
	if testing.Short() {
		t.Skip("short")
	}
	if _, err := exec.LookPath("sile"); err != nil {
		t.Skip("no sile")
	}
	if _, err := exec.LookPath("pdftotext"); err != nil {
		t.Skip("no pdftotext")
	}
	b, err := bundle.Load("../testdata/corpus/dj/stress-blocks.dj")
	if err != nil {
		t.Skip(err)
	}
	dir := t.TempDir()
	for name, data := range b.Files {
		if strings.HasPrefix(name, "assets/") {
			_ = os.MkdirAll(filepath.Join(dir, filepath.Dir(name)), 0o755)
			_ = os.WriteFile(filepath.Join(dir, name), data, 0o644)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "doc.sil"), write(t, b), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("sile", "-q", "-o", "doc.pdf", "doc.sil")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("sile: %v\n%s", err, out)
	}
	out, err := exec.Command("pdftotext", filepath.Join(dir, "doc.pdf"), "-").Output()
	if err != nil {
		t.Fatal(err)
	}
	pdf := words(strings.NewReplacer("ﬁ", "fi", "ﬂ", "fl", "ﬀ", "ff", "ﬃ", "ffi").Replace(string(out)))
	missing := 0
	for w, n := range words(text(b)) {
		if pdf[w] < n {
			missing += n - pdf[w]
		}
	}
	if total := len(strings.Fields(text(b))); missing > total/50 {
		t.Errorf("%d of %d words missing from the PDF", missing, total)
	}
}

// An option SIL cannot say (a key with a dot, a value ending in a
// backslash) is written in hex and read back as it was.
func TestOptionsInHex(t *testing.T) {
	src := `\inquire:div` + params("data.x", "1", "path", `C:\dir\`, "q", `a\"b`) + "{}"
	nodes, err := parse([]byte(src))
	if err != nil || len(nodes) != 1 {
		t.Fatalf("%v %+v", err, nodes)
	}
	want := []kv{{"data.x", "1"}, {"path", `C:\dir\`}, {"q", `a\"b`}}
	for i, w := range want {
		if i >= len(nodes[0].opts) || nodes[0].opts[i] != w {
			t.Errorf("option %d: %+v, want %+v", i, nodes[0].opts, w)
		}
	}
	if !IsXML([]byte(`<?xml version="1.0"?><sile>x</sile>`)) || IsXML([]byte(`<html></html>`)) {
		t.Error("IsXML")
	}
}

// Esperanto set for the whole document beside a CJK font (in the
// styles, with Latin text only) or CJK text: SILE 0.15 cannot write
// that PDF, so the language is not set for SILE, kept for InQuire, and
// the file typesets.
func TestEsperantoBesideCJK(t *testing.T) {
	cases := map[string]string{
		"font": "+++\n[meta]\nlang = \"eo\"\n\n[styles.paragraph.Normal]\nfont = \"Noto Sans CJK JP\"\n+++\n\nĈi tio estas teksto en Esperanto.\n",
		"text": "+++\n[meta]\nlang = \"eo\"\n+++\n\nĈi tio estas teksto en Esperanto. 日本語のテキスト。\n",
	}
	for name, src := range cases {
		dir := t.TempDir()
		in := filepath.Join(dir, "doc.dj")
		if err := os.WriteFile(in, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		b, err := bundle.Load(in)
		if err != nil {
			t.Fatal(err)
		}
		sil := write(t, b)
		if bytes.Contains(sil, []byte(`\language[main=eo]`)) || !bytes.Contains(sil, []byte("skipLanguage.eo = true")) {
			t.Errorf("%s: Esperanto still set for SILE", name)
		}
		back, err := Read(sil, ReadOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if back.Meta.Lang != "eo" {
			t.Errorf("%s: the language read back is %q", name, back.Meta.Lang)
		}
		if testing.Short() {
			continue
		}
		if _, err := exec.LookPath("sile"); err != nil {
			continue
		}
		if err := os.WriteFile(filepath.Join(dir, "doc.sil"), sil, 0o644); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("sile", "-q", "-o", "doc.pdf", "doc.sil")
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Errorf("%s: sile: %v\n%s", name, err, out)
		}
	}
}
