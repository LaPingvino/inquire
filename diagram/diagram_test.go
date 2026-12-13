package diagram

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/LaPingvino/inquire/metafile"
	"github.com/LaPingvino/inquire/model"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestDrawFixtures(t *testing.T) {
	for _, c := range []struct {
		name string
		b    *model.Block
	}{
		{"map", &model.Block{Kind: model.Diagram, Attr: model.Attr{ID: "harbour", KV: []model.KV{{Key: "spec", Value: "maps/harbour.toml"}}}}},
		{"dot", &model.Block{Kind: model.Diagram, Lang: "dot", Text: string(fixture(t, "flow.dot"))}},
	} {
		t.Run(c.name, func(t *testing.T) {
			files := map[string][]byte{"maps/harbour.toml": fixture(t, "harbour.toml")}
			start := time.Now()
			d := Draw(context.Background(), c.b, files, Fonts{}, Room{W: 300, H: 600})
			if d.Err != nil {
				t.Fatal(d.Err)
			}
			t.Logf("%s in %v: %s", c.name, time.Since(start), d.FitNote())
			if d.W <= 0 || d.W > 300.01 || d.H <= 0 {
				t.Errorf("printed %v × %v", d.W, d.H)
			}
			v, err := metafile.DecodeSVG(d.SVG)
			if err != nil {
				t.Fatal(err)
			}
			if len(v.Unsupported) > 0 {
				t.Errorf("not drawn: %v", v.Unsupported)
			}
			b, file, spec, ok := Extract(d.SVG)
			if !ok || b.ID() != c.b.ID() || b.Text != c.b.Text || (file != "") != c.b.DiagramFromFile() {
				t.Errorf("kept %+v %q", b, file)
			}
			if file != "" && string(spec) != string(files[file]) {
				t.Error("the spec file is not kept whole")
			}
		})
	}
}
