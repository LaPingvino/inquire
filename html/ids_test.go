package html

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/sexpr"
)

func readContent(t *testing.T, s string) string {
	t.Helper()
	b, err := Read(strings.NewReader(s), int64(len(s)), ReadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return b.Content
}

// Ids on inline elements, table rows, cells and row groups stay, so
// links to them resolve.
func TestReadIDsKept(t *testing.T) {
	got := readContent(t, `<p>See <code id="c1">x()</code>, <abbr id="ab">Cf.</abbr> and <a href="#r2">row</a>.</p>`+
		`<table><tbody id="grp"><tr id="r1"><td>a</td><td id="cell">b</td></tr><tr id="r2"><td>c</td><td>d</td></tr></tbody></table>`)
	for _, want := range []string{"[`x()`]{#c1}", "[Cf.]{#ab}", "[[a]{#r1}]{#grp}", "[b]{#cell}", "[c]{#r2}", "[row](#r2)"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
}

// A protocol-relative picture is a remote one.
func TestReadProtocolRelative(t *testing.T) {
	got := readContent(t, `<p><img alt="logo" src="//upload.example.org/logo.png"/></p>`)
	if !strings.Contains(got, "![logo](https://upload.example.org/logo.png)") {
		t.Errorf("picture:\n%s", got)
	}
}

// An endnotes page read alone (its references are in another file) keeps
// its notes as a list; back links to the other file go.
func TestReadNotesCitedElsewhere(t *testing.T) {
	got := readContent(t, `<section epub:type="endnotes"><h2>Endnotes</h2><ol>`+
		`<li id="note-1"><p>First note. <a href="chapter.xhtml#noteref-1" epub:type="backlink">↩</a></p></li>`+
		`<li id="note-2"><p>Second note. <a href="chapter.xhtml#noteref-2" epub:type="backlink">↩</a></p></li></ol></section>`)
	for _, want := range []string{"1. {#note-1}\n   First note.", "2. {#note-2}\n   Second note."} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	if strings.Contains(got, "[^") || strings.Contains(got, "chapter.xhtml") {
		t.Errorf("notes or back links:\n%s", got)
	}
}

// Ids inside code are kept on spans around it.
func TestReadIDsInCode(t *testing.T) {
	got := readContent(t, `<p><code><span id="prop">alternate-script</span></code></p><p><a href="#prop">see</a></p>`)
	if !strings.Contains(got, "[`alternate-script`]{#prop}") || !strings.Contains(got, "[see](#prop)") {
		t.Errorf("content:\n%s", got)
	}
}

// A link to the title block the reader leaves out (it repeats the
// metadata's title) goes to the start of the content.
func TestReadLinkToDroppedTitle(t *testing.T) {
	got := readContent(t, `<html><head><title>Req</title></head><body><div class="head"><h1 class="title" id="title">Req</h1></div>`+
		`<p>First words.</p><p><a href="#title">Back to top</a></p></body></html>`)
	if strings.Contains(got, "Req\n") || !strings.Contains(got, "{#title}\nFirst words.") || !strings.Contains(got, "[Back to top](#title)") {
		t.Errorf("the link to the title:\n%s", got)
	}
}

// An <li id> is its first block's: Djot has no attributes for an item,
// so the tree read is the one its Djot reads back (docs/DESIGN.md §3.8).
func TestReadItemIDOnItsBlock(t *testing.T) {
	src := `<ol><li id="note-1"><p>One.</p></li><li id="note-2">Two.</li><li id="n3"><p lang="en" class="x">Three.</p></li><li id="n4" class="g"><div id="d4">Four.</div></li></ol>`
	b, err := Read(strings.NewReader(src), int64(len(src)), ReadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if d := sexpr.TreeDiff(b.Built, b.TextTree()); d != "" {
		t.Error(d)
	}
	if !strings.Contains(b.Content, "{#note-1}") {
		t.Errorf("the id is lost:\n%s", b.Content)
	}
}
