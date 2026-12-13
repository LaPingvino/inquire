package check

import (
	"os"
	"strings"
	"testing"
)

// docs/CHECKS.md's table of InqWire's codes (behind diagram.) is the
// code list's, row for row: InqWire's severity and meaning, and
// InQuire's own fit note. UPDATE_CHECKS=1 writes it.
func TestDiagramCodesTable(t *testing.T) {
	data, err := readDoc()
	if err != nil {
		t.Fatal(err)
	}
	var want []string
	for _, c := range CodeList() {
		if strings.HasPrefix(c.Code, DiagramPrefix) {
			want = append(want, "| `"+c.Code+"` | "+c.Severity+" | "+c.Means+" |")
		}
	}
	lines := strings.Split(data, "\n")
	first, last := -1, -1
	for i, l := range lines {
		if strings.HasPrefix(l, "| `"+DiagramPrefix) {
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	if first < 0 {
		t.Fatal("docs/CHECKS.md has no table of diagram. codes")
	}
	got := lines[first : last+1]
	if strings.Join(got, "\n") == strings.Join(want, "\n") {
		return
	}
	if os.Getenv("UPDATE_CHECKS") != "" {
		out := append(append(append([]string{}, lines[:first]...), want...), lines[last+1:]...)
		if err := os.WriteFile("../docs/CHECKS.md", []byte(strings.Join(out, "\n")), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	for i := 0; i < max(len(got), len(want)); i++ {
		g, w := "", ""
		if i < len(got) {
			g = got[i]
		}
		if i < len(want) {
			w = want[i]
		}
		if g != w {
			t.Errorf("row %d:\n got %s\nwant %s", i, g, w)
		}
	}
	t.Log("UPDATE_CHECKS=1 go test -run TestDiagramCodesTable ./check writes it")
}
