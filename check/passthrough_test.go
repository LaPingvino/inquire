package check

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"

	"github.com/LaPingvino/inquire/edit"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/ooxml"
)

// An imported block with pieces InQuire could not map is flagged once
// it is edited, not before.
func TestPassthroughLoss(t *testing.T) {
	b, err := ooxml.Import("../internal/office/testdata/edge.docx")
	if err != nil {
		t.Fatal(err)
	}
	idx, err := office.ReadIndex(b.Files[office.IndexFile])
	if err != nil {
		t.Fatal(err)
	}
	id := ""
	for _, e := range idx.Blocks {
		if len(e.Opaque) > 0 && e.Source != "" {
			id = e.ID
		}
	}
	if id == "" {
		t.Skip("the fixture has no block with opaque pieces")
	}
	for _, p := range Run(b) {
		if p.Code == "passthrough_lost" {
			t.Fatalf("unedited import flagged: %v", p)
		}
	}
	if err := edit.Set(b, "#"+id, "Rewritten text."); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, p := range Run(b) {
		found = found || p.Code == "passthrough_lost" && p.Address == "#"+id
	}
	if !found {
		t.Errorf("edit of #%s not flagged: %v", id, Run(b))
	}
}

// A read that had to keep something as a passthrough block says so: a
// table it could not map is left out by every other format. An empty
// paragraph or a section's end kept that way holds nothing to lose.
func TestRawBlockWarned(t *testing.T) {
	b := bundle.New("document")
	b.Content = "{=raw #p1 kind=w:tbl text=\"Outer top left Inner A\"}\n\n{=raw #p2 kind=w:p}\n\n{=raw #p3 kind=w:sectPr}\n\nText.\n"
	b.Files["passthrough/source.docx"] = []byte("PK")
	b.Reparse()
	var got []string
	for _, p := range Run(b) {
		if p.Code == "raw_block" {
			got = append(got, p.Address+" "+p.Message)
		}
	}
	if len(got) != 1 || !strings.Contains(got[0], "#p1 ") || !strings.Contains(got[0], "w:tbl: Outer top left") {
		t.Errorf("raw blocks warned: %q", got)
	}
}
