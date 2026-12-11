package scripts

import (
	"strings"
	"testing"
)

func TestSegments(t *testing.T) {
	var fams []string
	for _, s := range Segments("Hello مرحبا, 你好 world") {
		fams = append(fams, s.Family)
	}
	want := []string{"", "Noto Sans Arabic", "Noto Sans CJK SC", ""}
	if strings.Join(fams, "|") != strings.Join(want, "|") {
		t.Errorf("segments %q", fams)
	}
	if got := Families("a 你 م"); strings.Join(got, "|") != "Noto Sans Arabic|Noto Sans CJK SC" {
		t.Errorf("families %q", got)
	}
}
