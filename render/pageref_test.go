package render

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/canvas"
)

// A page reference ({{pageref:id}}) prints the page its block is on,
// settled over layings out like a table of contents' numbers, and
// the result records what it printed and where the block is.
func TestPagerefPrintsTargetsPage(t *testing.T) {
	src := `# Start

See the later chapter on page {{pageref:later}}.

{.PageBreak}
{#later}
# Later

The later chapter's words.
`
	b, err := bundle.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	res, err := PDF(b, &bytes.Buffer{}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if got := res.RefPages["later"]; got != "2" {
		t.Errorf("the later chapter's page is recorded as %q, want \"2\"", got)
	}
	if len(res.Refs) != 1 || res.Refs[0].Target != "later" || res.Refs[0].Printed != "2" {
		t.Errorf("the printed references are %+v, want one to later printing 2", res.Refs)
	}
	var text strings.Builder
	for _, m := range res.Drawing.Pages[0].Marks {
		if tx, ok := m.(canvas.Text); ok {
			text.WriteString(tx.Text)
		}
	}
	if !strings.Contains(text.String(), "page 2") {
		t.Errorf("page 1 does not print \"page 2\": %q", text.String())
	}
}

// A note whose place at the foot is taken by an earlier note's rest
// is set on the next page: the result records each note's call page
// and set page. The first note is long enough that its rest is
// carried; the second, called later on the same page, follows it.
func TestNotePagesRecorded(t *testing.T) {
	long := strings.TrimSpace(strings.Repeat("lorem ipsum dolor sit amet ", 150))
	src := "A first paragraph with a note.[^1]\n\nA second paragraph with another.[^2]\n\n[^1]: " + long + "\n\n[^2]: Short.\n"
	b, err := bundle.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	res, err := PDF(b, &bytes.Buffer{}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !res.NotesPlaced {
		t.Fatal("the document's notes are not at pages' feet: the test would prove nothing")
	}
	byLabel := map[string]NotePage{}
	for _, n := range res.Notes {
		byLabel[n.Label] = n
	}
	if n := byLabel["1"]; n.Call != 1 || n.Page != 1 {
		t.Errorf("note 1: called on %d, set on %d, want 1 and 1", n.Call, n.Page)
	}
	if n := byLabel["2"]; n.Call != 1 || n.Page != 2 {
		t.Errorf("note 2: called on %d, set on %d, want 1 and 2 (carried behind note 1's rest)", n.Call, n.Page)
	}
}
