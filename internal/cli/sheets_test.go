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
	write("deps.gv", "digraph { style=\"styles/filegone.toml\"; a -> b }\n")
	doc := filepath.Join(dir, "guide.dj")
	write("guide.dj", "+++\n[meta]\ndiagram-style = \"styles/house.toml\"\n+++\n\n"+
		"::: diagram {#harbour spec=maps/harbour.toml}\n:::\n\n"+
		"``` dot {#flow style=technical}\ndigraph { a -> b }\n```\n\n"+
		"``` dot {#gone style=styles/none.toml}\ndigraph { a -> b }\n```\n\n"+
		"``` dot {#odd style=pocket}\ndigraph { a -> b }\n```\n\n"+
		"``` dot {#strict style=styles/strict.toml}\ndigraph { a -> b }\n```\n\n"+
		"``` dot {#dotown}\ndigraph { style=\"styles/gone.toml\"; a -> b }\n```\n\n"+
		"::: diagram {#dotfile spec=deps.gv}\n:::\n")
	out, _, _ := run(t, "", "check", doc)
	for _, want := range []string{
		"style: styles/house.toml (the document's)",
		"style: technical (style=)",
		"error missing_asset #gone: diagram style sheet styles/none.toml is not in the bundle",
		"error diagram_style #odd: style pocket (style=), drawn without it: unknown style sheet \"pocket\" (shipped: ",
		"error diagram.assert_failed #strict: ", // a sheet's assertion, with its places
		"error missing_asset #dotown: diagram style sheet styles/gone.toml is not in the bundle",
		"error missing_asset #dotfile: diagram style sheet styles/filegone.toml is not in the bundle",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
	if strings.Contains(out, "diagram_style #gone") || strings.Contains(out, "meta diagram-style") {
		t.Errorf("a missing sheet said twice, or the house sheet's said:\n%s", out)
	}
	// a DOT spec's own sheet file the bundle follows (inline or a file;
	// dot.NamedSheet, no Graphviz): said once, by the bundle's check (its fit note names
	// the sheet it was not drawn in)
	for _, id := range []string{"#dotown", "#dotfile"} {
		said := 0
		for _, l := range strings.Split(out, "\n") {
			if strings.Contains(l, id+":") && strings.Contains(l, "gone.toml") && !strings.Contains(l, "diagram.fit") {
				said++
			}
		}
		if said != 1 {
			t.Errorf("%s: the DOT spec's missing sheet said %d times:\n%s", id, said, out)
		}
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

	// a map spec's own sheet that does not read: InqWire's
	// style_unresolved, said once with its place; [[diagram]] style
	// counts the sheet's own outcomes (Origin), not the spec's of the
	// same text
	own := strings.Replace(string(harbour), "[map]\n", "[map]\nstyle = \"styles/odd.toml\"\n", 1)
	write("maps/own.toml", own)
	write("styles/odd.toml", "[style]\nname = \"odd\"\n\n[rule.station]\nmarker = \"star\"\n")
	write("maps/twice.toml", strings.Replace(string(harbour), "assert = [\n", "assert = [\"labels:horizontal\",\n", 1))
	write("styles/twice.toml", "[style]\nname = \"twice\"\n[style.asserts]\nall = [\"labels:horizontal\", \"legend-clear\"]\n")
	write("guide2.dj", "::: diagram {#own spec=maps/own.toml}\n:::\n\n::: diagram {#twice spec=maps/twice.toml style=styles/twice.toml}\n:::\n")
	doc2 := filepath.Join(dir, "guide2.dj")
	out, _, _ = run(t, "", "check", doc2)
	want := "error diagram.style_unresolved #own: style styles/odd.toml (its spec's), drawn without it: the sheet does not read: styles/odd.toml, line 5, column 1, at rule.station.marker: "
	if strings.Count(out, "#own: style styles/odd.toml") != 1 || !strings.Contains(out, want) || strings.Contains(out, "diagram_style #own") {
		t.Errorf("the spec's broken sheet not said once as %q:\n%s", want, out)
	}
	write("s.toml", "[[diagram]]\nblock = \"#twice\"\nstyle = \"twice\"\n")
	out, _, code = run(t, "", "test", "--spec", spec, doc2)
	if !strings.Contains(out, "ok   diagram #twice: style twice: 2 of its assertions held") {
		t.Errorf("code %d:\n%s", code, out)
	}
}
