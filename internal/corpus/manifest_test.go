package corpus

import (
	"io/fs"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/model"
)

var dir = filepath.Join("..", "..", "testdata", "corpus")

// skipDirs hold files that belong to others in the corpus: the
// synthetic documents' pictures, the golden outputs, the licence texts.
var skipDirs = map[string]bool{"assets": true, "golden": true, "LICENSES": true}

// The manifest and the committed files agree: every committed file is
// listed and every listed one committed, hashes match, sizes and
// licences keep to the policy.
func TestManifest(t *testing.T) {
	m, err := LoadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	listed := map[string]*Entry{}
	var total int64
	for _, e := range m.File {
		listed[e.Name] = e
		checkEntry(t, e)
		if e.Fetch {
			continue
		}
		p, _ := m.Path(e, "")
		if err := Verify(e, p); err != nil {
			t.Error(err)
		}
		total += e.Size
	}
	if total > MaxCommittedTotal {
		t.Errorf("the committed corpus is %d bytes, more than %d", total, MaxCommittedTotal)
	}
	t.Logf("%d entries, %d committed bytes", len(m.File), total)
	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if skipDirs[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		rel, _ := filepath.Rel(dir, p)
		rel = filepath.ToSlash(rel)
		if rel == ManifestName {
			return nil
		}
		if e := listed[rel]; e == nil || e.Fetch {
			t.Errorf("%s is committed but not in the manifest (or marked fetch)", rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func checkEntry(t *testing.T, e *Entry) {
	t.Helper()
	if e.Source == "" || e.Licence == "" || len(e.Stresses) == 0 || e.SHA256 == "" {
		t.Errorf("%s: source, licence, stresses and sha256 are all needed", e.Name)
	}
	if e.URL == "" && e.Licence != "InQuire" {
		t.Errorf("%s: no url", e.Name)
	}
	if strings.Count(e.Name, "/") != 1 || path.Dir(e.Name) != e.Format() {
		t.Errorf("%s: name it <format>/<file>.<format>", e.Name)
	}
	switch {
	case e.Fetch && !Committable[e.Licence] && !Fetchable[e.Licence] && !AuthorOnly(e.Licence):
		t.Errorf("%s: licence %q is neither committable nor fetchable", e.Name, e.Licence)
	case !e.Fetch && !Committable[e.Licence]:
		t.Errorf("%s: licence %q may not be committed: mark it fetch = true", e.Name, e.Licence)
	case !e.Fetch && e.Size > MaxCommitted:
		t.Errorf("%s: %d bytes, more than %d: mark it fetch = true", e.Name, e.Size, MaxCommitted)
	}
	if e.Fetch && e.URL == "" {
		t.Errorf("%s: fetched but no url", e.Name)
	}
}

func TestWords(t *testing.T) {
	got := strings.Join(Words("Hello, “world” 日本語 नमस्ते مرحبا 42"), "|")
	if want := "Hello|world|日|本|語|नमस्ते|مرحبا|42"; got != want {
		t.Errorf("Words = %s, want %s", got, want)
	}
	r, p, lost, _ := Compare("a b c d", "a b c")
	if r != 0.75 || p != 1 || len(lost) != 1 || lost[0] != "d" {
		t.Errorf("Compare: %v %v %v", r, p, lost)
	}
}

// The hand-made documents between them use every kind of block and
// inline of the model, and every layer.
func TestSyntheticCoverage(t *testing.T) {
	ps, _ := filepath.Glob(filepath.Join(dir, "dj", "*.dj"))
	blocks := map[model.Kind]bool{}
	inlines := map[model.InlineKind]bool{}
	layers := map[string]bool{}
	for _, p := range ps {
		b, err := bundle.Load(p)
		if err != nil {
			t.Fatal(err)
		}
		model.Walk(b.Doc.Blocks, func(bl, _ *model.Block) bool { blocks[bl.Kind] = true; return true })
		model.WalkInlines(b.Doc.Blocks, func(in *model.Inline) { inlines[in.Kind] = true })
		layers["styles"] = layers["styles"] || b.StylesTOML != ""
		layers["layout"] = layers["layout"] || b.LayoutTOML != ""
		layers["data"] = layers["data"] || len(b.Data) > 0
		layers["slides"] = layers["slides"] || b.Meta.Slides()
		layers["assets"] = layers["assets"] || len(b.Files) > 0
	}
	for k := model.Para; k <= model.Pause; k++ {
		if !blocks[k] {
			t.Errorf("no hand-made document has a %s block", k)
		}
	}
	for k := model.Text; k <= model.Strike; k++ {
		if !inlines[k] {
			t.Errorf("no hand-made document has inline kind %d", k)
		}
	}
	for _, l := range []string{"styles", "layout", "data", "slides", "assets"} {
		if !layers[l] {
			t.Errorf("no hand-made document has %s", l)
		}
	}
}
