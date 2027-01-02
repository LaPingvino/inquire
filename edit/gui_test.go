package edit

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

// A document written the way hands write: front matter, odd spacing,
// a link definition between blocks. The GUI's promise is that what
// it does not touch stays byte-identical — these tests fail if any
// operation reserialises the document (or a neighbour) instead of
// splicing the one block it changed.
const guiDoc = `+++
[meta]
title = "Odd   spacing kept"
+++

# Title {#title}

{.Lead key="v"}
First   paragraph,
   wrapped oddly. [^n]

[ref]: https://example.org/ref

- one
- two

> quoted *words*

| A | B |
|---|---|
| 1 | 2 |

[^n]: the note
`

func guiParse(t *testing.T) *bundle.Bundle {
	t.Helper()
	b, err := bundle.Parse(guiDoc)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestGUIBlocksCarryExactSource(t *testing.T) {
	b := guiParse(t)
	bs := GUIBlocks(b)
	if len(bs) != 7 {
		t.Fatalf("%d blocks: %+v", len(bs), bs)
	}
	want := []string{"heading", "para", "para", "list", "quote", "table", "footnote"}
	for i, k := range want {
		if bs[i].Kind != k {
			t.Errorf("block %d kind %q, want %q", i, bs[i].Kind, k)
		}
		if !strings.Contains(guiDoc, bs[i].Source) {
			t.Errorf("block %d source %q is not a slice of the document", i, bs[i].Source)
		}
	}
	if bs[1].Style != "Lead" || !strings.Contains(bs[1].Source, "First   paragraph,") {
		t.Errorf("styled block: %+v", bs[1])
	}
	if bs[6].Label != "n" {
		t.Errorf("footnote label %q", bs[6].Label)
	}
	if b.Text() != guiDoc {
		t.Errorf("unedited round-trip changed bytes:\n%q\nwant:\n%q", b.Text(), guiDoc)
	}
}

func TestGUISetSplicesOnlyTheBlock(t *testing.T) {
	b := guiParse(t)
	if err := GUISet(b, 3, "- one\n- two\n- three"); err != nil {
		t.Fatal(err)
	}
	got := b.Text()
	for _, keep := range []string{
		"title = \"Odd   spacing kept\"",
		"{.Lead key=\"v\"}\nFirst   paragraph,\n   wrapped oddly. [^n]",
		"[ref]: https://example.org/ref",
		"> quoted *words*",
		"| A | B |",
		"[^n]: the note",
	} {
		if !strings.Contains(got, keep) {
			t.Errorf("untouched bytes lost %q in:\n%s", keep, got)
		}
	}
	if !strings.Contains(got, "- three") {
		t.Errorf("edit missing:\n%s", got)
	}
}

func TestGUIMoveKeepsBothBlocksBytes(t *testing.T) {
	b := guiParse(t)
	// Move the list above the lead paragraph; the link definition
	// between them stays where it was.
	if err := GUIMove(b, 3, -1); err != nil {
		t.Fatal(err)
	}
	got := b.Text()
	lead := "{.Lead key=\"v\"}\nFirst   paragraph,\n   wrapped oddly. [^n]"
	if !strings.Contains(got, lead) || !strings.Contains(got, "- one\n- two") {
		t.Errorf("moved blocks changed bytes:\n%s", got)
	}
	if strings.Index(got, "First") > strings.Index(got, "- one") ||
		strings.Index(got, "- one") > strings.Index(got, "[ref]:") {
		t.Errorf("order wrong:\n%s", got)
	}
	if err := GUIMove(b, 0, -1); err == nil {
		t.Error("moving the first block up should fail")
	}
}

func TestGUIInsertAndDelete(t *testing.T) {
	b := guiParse(t)
	if err := GUIInsert(b, 0, true, "Inserted *here*."); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.Text(), "Inserted *here*.") ||
		!strings.Contains(b.Text(), "First   paragraph,") {
		t.Fatalf("insert:\n%s", b.Text())
	}
	bs := GUIBlocks(b)
	if bs[1].Text != "Inserted here." {
		t.Errorf("inserted block at 1: %+v", bs[1])
	}
	if err := GUIDelete(b, 1); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(b.Text(), "Inserted") {
		t.Errorf("delete left text:\n%s", b.Text())
	}
	if err := GUIInsert(b, -1, true, "At the end."); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(strings.TrimSpace(b.Text()), "At the end.") {
		t.Errorf("append:\n%s", b.Text())
	}
}

func TestGUIRetypeAndStyle(t *testing.T) {
	b := guiParse(t)
	steps := []struct {
		kind  string
		level int
		want  string
	}{
		{"heading", 2, "## First"},
		{"quote", 0, "> First"},
		{"paragraph", 0, "First"},
		{"list", 0, "- First"},
		{"paragraph", 0, "First"},
	}
	for _, s := range steps {
		if err := GUIRetype(b, 1, s.kind, s.level); err != nil {
			t.Fatalf("retype to %s: %v", s.kind, err)
		}
		if got := GUIBlocks(b)[1].Source; !strings.Contains(got, s.want) {
			t.Errorf("retype to %s: source %q, want %q in it", s.kind, got, s.want)
		}
		// Neighbours never move.
		if !strings.Contains(b.Text(), "# Title {#title}") ||
			!strings.Contains(b.Text(), "[ref]: https://example.org/ref") {
			t.Fatalf("retype touched neighbours:\n%s", b.Text())
		}
	}
	// The style and key carried through every retype.
	if GUIBlocks(b)[1].Style != "Lead" {
		t.Errorf("style lost: %+v", GUIBlocks(b)[1])
	}
	if err := GUIStyle(b, 1, ""); err != nil {
		t.Fatal(err)
	}
	if GUIBlocks(b)[1].Style != "" {
		t.Errorf("style not cleared: %+v", GUIBlocks(b)[1])
	}
	if err := GUIStyle(b, 1, "Caption"); err != nil {
		t.Fatal(err)
	}
	if GUIBlocks(b)[1].Style != "Caption" {
		t.Errorf("style not set: %+v", GUIBlocks(b)[1])
	}
}

func TestGUIRetypeRefusesLossyConversion(t *testing.T) {
	b := guiParse(t)
	before := b.Text()
	if err := GUIRetype(b, 5, "paragraph", 0); err == nil {
		t.Fatal("table to paragraph should refuse")
	}
	if b.Text() != before {
		t.Error("refused retype changed the document")
	}
	if err := GUIRetype(b, 1, "table", 0); err == nil {
		t.Error("unknown target kind should refuse")
	}
}
