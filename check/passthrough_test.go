package check

import (
	"testing"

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
