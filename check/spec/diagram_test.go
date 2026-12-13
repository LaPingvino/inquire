package spec

import (
	"os"
	"strings"
	"testing"
)

// The [[diagram]] example in docs/CHECKS.md reads as a spec, every key
// known.
func TestDiagramSpecDocumented(t *testing.T) {
	data, err := os.ReadFile("../../docs/CHECKS.md")
	if err != nil {
		t.Fatal(err)
	}
	doc := string(data)
	i := strings.Index(doc, "```toml\n[[diagram]]")
	if i < 0 {
		t.Fatal("no [[diagram]] example in docs/CHECKS.md")
	}
	block := doc[i+len("```toml\n"):]
	block = block[:strings.Index(block, "```")]
	s, err := Parse(block)
	if err != nil {
		t.Fatal(err)
	}
	d := s.Diagram[0]
	if d.Block != "#harbour" || len(d.Node) != 1 || len(d.Label) != 1 || len(d.Edge) != 1 || len(d.Group) != 1 || len(d.Line) != 1 {
		t.Errorf("%+v", d)
	}
	if _, err := Parse("[[diagram]]\nlabels-placed = \"most\"\n"); err == nil {
		t.Error("a diagram without block, labels-placed neither all nor a number, passes")
	}
}
