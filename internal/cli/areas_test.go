package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// An area map's GeoJSON from the command line: check says a missing one
// as missing_asset (once, not as an unreadable spec); a document that has
// it goes to ODT and back with it (the drawing's SVG keeps it); inquire
// test asks about areas, groups, values and connections, and says a
// legend's heading as one.
func TestDiagramAreaData(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, data []byte) {
		t.Helper()
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	read := func(name string) []byte {
		t.Helper()
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	spec, geo := read("../../diagram/testdata/tiny.toml"), read("../../diagram/testdata/tiny.geojson")
	write("maps/tiny.toml", spec)
	write("doc.dj", []byte("::: diagram {#tiny spec=maps/tiny.toml}\n:::\n"))
	doc := filepath.Join(dir, "doc.dj")

	out, _, code := run(t, "", "check", doc)
	if code != 1 || strings.Count(out, "missing_asset #tiny: diagram data file maps/tiny.geojson is not in the bundle") != 1 ||
		strings.Contains(out, "diagram_unreadable") {
		t.Errorf("code %d: the missing GeoJSON not said once as missing_asset:\n%s", code, out)
	}

	write("maps/tiny.geojson", geo)
	out, _, code = run(t, "", "check", doc)
	if strings.Contains(out, "missing_asset") || strings.Contains(out, "assert_failed") {
		t.Errorf("code %d:\n%s", code, out)
	}
	odt := filepath.Join(dir, "doc.odt")
	if _, e, code := run(t, "", "convert", doc, odt); code != 0 {
		t.Fatal(e)
	}
	back := filepath.Join(t.TempDir(), "back.dj")
	if _, e, code := run(t, "", "convert", odt, back); code != 0 {
		t.Fatal(e)
	}
	if got, err := os.ReadFile(filepath.Join(filepath.Dir(back), "maps", "tiny.geojson")); err != nil || string(got) != string(geo) {
		t.Errorf("the GeoJSON not back beside the document from its ODT: %v", err)
	}
	if got := string(read(back)); !strings.Contains(got, "spec=maps/tiny.toml") {
		t.Errorf("read back from ODT:\n%s", got)
	}

	write("s.toml", []byte(`[[diagram]]
block = "#tiny"
legend = ["Zones", "Z1", "Z2", "Z3", "Z2–Z3"]

  [[diagram.area]]
  id = "Alpha"
  kind = "region"
  group = "South"

  [[diagram.area]]
  id = "north"
  members = ["Gamma"]
  value = [2, 3]
  placed = true

  [[diagram.connection]]
  id = "link"
  from = "South"
  to = "north"
  label = "bus"
`))
	specFile := filepath.Join(dir, "s.toml")
	out, _, code = run(t, "", "test", "--spec", specFile, doc)
	if code != 0 || !strings.Contains(out, " 0 failed") {
		t.Errorf("code %d\n%s", code, out)
	}
	write("s.toml", []byte(`[[diagram]]
block = "#tiny"
legend = ["Z1"]

  [[diagram.area]]
  id = "Alpha"
  group = "north"
  value = 4

  [[diagram.area]]
  id = "nowhere"

  [[diagram.connection]]
  id = "link"
  to = "south"
  label = "tram"
`))
	out, _, code = run(t, "", "test", "--spec", specFile, doc)
	if code != 1 {
		t.Errorf("code %d", code)
	}
	for _, want := range []string{
		"FAIL diagram #tiny: legend Z1: legend: Zones (heading), Z1, Z2, Z3, Z2–Z3",
		"FAIL diagram #tiny: area Alpha: in group south; without a value",
		"FAIL diagram #tiny: area nowhere: no such area",
		"FAIL diagram #tiny: connection link: to north; label \"bus\"",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
}
