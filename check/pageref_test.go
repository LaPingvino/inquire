package check

import (
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

// A page reference ({{pageref:id}}) to no block of the document is a
// broken link, like a link to one; to a block there is, it is fine
// (and no unknown-field warning: the reference is built in).
func TestPagerefTargetChecked(t *testing.T) {
	b, err := bundle.Parse("See page {{pageref:gone}} for it.\n")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, p := range Run(b) {
		if p.Code == "broken_link" {
			found = true
		}
		if p.Code == "unknown_field" {
			t.Errorf("a page reference was called an unknown field: %s", p.Message)
		}
	}
	if !found {
		t.Error("a page reference to no block was not a broken link")
	}

	b, err = bundle.Parse("See page {{pageref:here}} for it.\n\n{#here}\n# Here\n")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range Run(b) {
		if p.Code == "broken_link" || p.Code == "unknown_field" {
			t.Errorf("a page reference to a block there is was faulted: %s (%s)", p.Message, p.Code)
		}
	}
}
