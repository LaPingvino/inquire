package ooxml

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/style"
	"github.com/LaPingvino/inquire/units"
)

// A negative first-line indent is written as w:hanging, which Word's
// schema requires (w:firstLine is unsigned), and read back the same.
func TestHangingIndent(t *testing.T) {
	left, first := units.Length(36), units.Length(-36)
	got := putInd(&style.Props{IndentLeft: &left, IndentFirst: &first})
	if !strings.Contains(got, `w:hanging="720"`) || strings.Contains(got, "firstLine") {
		t.Errorf("hanging indent written as %s", got)
	}
}
