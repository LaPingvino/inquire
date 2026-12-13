package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const example = "../../testdata/diagrams/diagrams.dj"

// inquire check says what InqWire finds in each diagram block at its
// address, with stable codes behind diagram., and how each was fitted
// (diagram.fit), success included.
func TestCheckDiagrams(t *testing.T) {
	out, _, code := run(t, "", "check", example)
	if code != 0 {
		t.Errorf("code %d\n%s", code, out)
	}
	for _, want := range []string{
		"info diagram.fit #harbour: page, ",
		"; frame: ",
		"info diagram.fit #flow: ",
		"held at its max-type",
		"placed: fitted exactly (page ",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
	if out, _, _ := run(t, "", "check", "--ignore", "diagram.fit,diagram.line_loops_back", example); strings.Contains(out, "diagram.fit") ||
		strings.Contains(out, "unknown_check_code") {
		t.Errorf("--ignore with diagram codes:\n%s", out)
	}
	// a spec that does not read, a spec that is missing, an assertion
	// that fails
	dir := t.TempDir()
	doc := filepath.Join(dir, "d.dj")
	src := "``` dot {#bad}\ndigraph { a -> \n```\n\n::: diagram {#gone spec=maps/none.toml}\n:::\n\n" +
		"``` dot {#flow}\ndigraph { assert=\"exists:nowhere\"; a -> b }\n```\n"
	if err := os.WriteFile(doc, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	out, _, code = run(t, "", "check", doc)
	if code != 1 {
		t.Errorf("code %d", code)
	}
	for _, want := range []string{
		"error diagram_unreadable #bad: not drawn: ",
		"error missing_asset #gone: diagram spec maps/none.toml is not in the bundle",
		"error diagram.assert_failed #flow: exists:nowhere: ",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
}

// inquire test holds each [[diagram]] table: its own and extra
// assertions, labels, size, legend, nodes, edges, groups, lines.
func TestInquireTestDiagrams(t *testing.T) {
	out, _, code := run(t, "", "test", example)
	if code != 0 || !strings.Contains(out, " 0 failed") {
		t.Errorf("code %d\n%s", code, out)
	}
	for _, want := range []string{
		"ok   diagram #harbour: assert terminus:red:Docks",
		"ok   diagram #harbour: legend Red line, Blue line, Tram, Ferry, Night service",
		"ok   diagram #harbour: line red",
		"ok   diagram #flow: edge check → report",
		"ok   diagram #flow: group cluster_front",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
	dir := t.TempDir()
	spec := filepath.Join(dir, "s.toml")
	failing := "[[diagram]]\nblock = \"#harbour\"\nasserts = [\"terminus:red:Hill Park\"]\nsize = \"poster\"\n" +
		"[[diagram.node]]\nid = \"docks\"\nlines = [\"tram\"]\n[[diagram.label]]\ntext = \"Nowhere\"\n"
	if err := os.WriteFile(spec, []byte(failing), 0o644); err != nil {
		t.Fatal(err)
	}
	out, _, code = run(t, "", "test", "--spec", spec, example)
	if code != 1 {
		t.Errorf("code %d\n%s", code, out)
	}
	for _, want := range []string{
		"FAIL diagram #harbour: assert terminus:red:Hill Park",
		"FAIL diagram #harbour: size poster: drawn for \"page\"",
		"FAIL diagram #harbour: node docks: not on line tram",
		"FAIL diagram #harbour: label \"Nowhere\": no such label",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
}
