package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Diagram style sheets from the command line: a document's house sheet
// (a file beside it that extends another), a block's style=, the sheet
// files read beside a single .dj and written with it; check says a
// sheet that cannot be used (diagram_style) and one that is missing
// (missing_asset), the sheet in the fit note; inquire test holds a
// [[diagram]] table's style.
func TestDiagramSheets(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) {
		t.Helper()
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	harbour, err := os.ReadFile("../../testdata/diagrams/maps/harbour.toml")
	if err != nil {
		t.Fatal(err)
	}
	write("maps/harbour.toml", string(harbour))
	write("styles/house.toml", "[style]\nname = \"house\"\nextends = \"styles/base.toml\"\n")
	write("styles/base.toml", "[style]\nname = \"base\"\n[style.fit]\nmin-type = 6\n[style.asserts]\nall = [\"labels:horizontal\"]\n")
	write("styles/strict.toml", "[style]\nname = \"strict\"\n[style.asserts]\nall = [\"min-type:40\"]\n")
	doc := filepath.Join(dir, "guide.dj")
	write("guide.dj", "+++\n[meta]\ndiagram-style = \"styles/house.toml\"\n+++\n\n"+
		"::: diagram {#harbour spec=maps/harbour.toml}\n:::\n\n"+
		"``` dot {#flow style=technical}\ndigraph { a -> b }\n```\n\n"+
		"``` dot {#gone style=styles/none.toml}\ndigraph { a -> b }\n```\n\n"+
		"``` dot {#odd style=pocket}\ndigraph { a -> b }\n```\n\n"+
		"``` dot {#strict style=styles/strict.toml}\ndigraph { a -> b }\n```\n\n"+
		"``` dot {#dotown}\ndigraph { style=\"styles/gone.toml\"; a -> b }\n```\n")
	out, _, _ := run(t, "", "check", doc)
	for _, want := range []string{
		"style: styles/house.toml (the document's)",
		"style: technical (style=)",
		"error missing_asset #gone: diagram style sheet styles/none.toml is not in the bundle",
		"error diagram_style #odd: style pocket (style=), drawn without it: unknown style sheet \"pocket\" (shipped: ",
		"error diagram.assert_failed #strict: ", // a sheet's assertion, with its places
		"error missing_asset #dotown: diagram style sheet styles/gone.toml is not in the bundle",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
	if strings.Contains(out, "diagram_style #gone") || strings.Contains(out, "meta diagram-style") {
		t.Errorf("a missing sheet said twice, or the house sheet's said:\n%s", out)
	}

	spec := filepath.Join(dir, "s.toml")
	write("s.toml", "[[diagram]]\nblock = \"#flow\"\nstyle = \"technical\"\n\n[[diagram]]\nblock = \"#harbour\"\nstyle = \"house\"\n")
	out, _, code := run(t, "", "test", "--spec", spec, doc)
	for _, want := range []string{"ok   diagram #flow: style technical", "ok   diagram #harbour: style house"} {
		if !strings.Contains(out, want) {
			t.Errorf("code %d: no %q in\n%s", code, want, out)
		}
	}
	write("s.toml", "[[diagram]]\nblock = \"#flow\"\nstyle = \"schematic\"\n\n[[diagram]]\nblock = \"#odd\"\nstyle = \"pocket\"\n")
	out, _, code = run(t, "", "test", "--spec", spec, doc)
	for _, want := range []string{"drawn in technical (style=)", "unknown style sheet"} {
		if code != 1 || !strings.Contains(out, want) {
			t.Errorf("code %d: no %q in\n%s", code, want, out)
		}
	}

	// the house sheet broken: said once, at the meta
	write("styles/base.toml", "[style]\n[rule.station]\nmarker = \"star\"\n")
	out, _, _ = run(t, "", "check", doc)
	if n := strings.Count(out, "diagram_style meta diagram-style: "); n != 1 || !strings.Contains(out, "rule.station.marker") {
		t.Errorf("the broken house sheet said %d times:\n%s", n, out)
	}
}
