package corpus_test

import (
	"errors"
	"flag"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/edit"
	"github.com/LaPingvino/inquire/internal/corpus"
)

// corpusDir is the committed corpus (docs/CORPUS.md).
var corpusDir = filepath.Join("..", "..", "testdata", "corpus")

func loadCorpus(t *testing.T) *corpus.Manifest {
	t.Helper()
	m, err := corpus.LoadManifest(corpusDir)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// TestCorpus runs the committed corpus through every format: read,
// structure, each writer with a read-back where there is a reader, PDF.
// Known gaps are in the manifest; go test -v prints the table.
func TestCorpus(t *testing.T) {
	m := loadCorpus(t)
	var es []*corpus.Entry
	paths := map[*corpus.Entry]string{}
	for _, e := range m.File {
		if !e.Fetch {
			p, _ := m.Path(e, "")
			es = append(es, e)
			paths[e] = p
		}
	}
	rows := corpus.Run(t, es, paths, corpus.Formats())
	report(t, "committed", rows)
}

// report logs the table, and writes it to $INQUIRE_CORPUS_REPORT-<part>.txt
// when that is set.
func report(t *testing.T, part string, rows []*corpus.Row) {
	t.Helper()
	s := corpus.Summary(rows)
	if corpus.Verbose {
		t.Log(part + " corpus:\n" + s)
	} else {
		t.Log(part + " corpus: " + corpus.Totals(rows))
	}
	if out := os.Getenv("INQUIRE_CORPUS_REPORT"); out != "" {
		if err := os.WriteFile(out+"-"+part+".txt", []byte(s), 0o644); err != nil {
			t.Error(err)
		}
	}
}

// TestCorpusFetched runs the fetched part of the corpus, when it is in
// the cache (go run ./internal/corpus/fetch).
func TestCorpusFetched(t *testing.T) {
	if testing.Short() {
		t.Skip("-short: the fetched corpus is left out")
	}
	m := loadCorpus(t)
	cache, err := corpus.CacheDir()
	if err != nil {
		t.Skip("no cache folder:", err)
	}
	var es []*corpus.Entry
	paths := map[*corpus.Entry]string{}
	missing := 0
	for _, e := range m.File {
		if !e.Fetch {
			continue
		}
		p, err := m.Path(e, cache)
		if errors.Is(err, corpus.ErrNotFetched) {
			missing++
			continue
		}
		if err := corpus.Verify(e, p); err != nil {
			t.Errorf("%v (fetch it again)", err)
			continue
		}
		es = append(es, e)
		paths[e] = p
	}
	if len(es) == 0 {
		t.Skipf("the fetched corpus (%d files) is not in %s: run go run ./internal/corpus/fetch", missing, cache)
	}
	if missing > 0 {
		t.Logf("%d fetched files are not in %s; go run ./internal/corpus/fetch gets them", missing, cache)
	}
	rows := corpus.Run(t, es, paths, corpus.Formats())
	report(t, "fetched", rows)
}

var update = flag.Bool("update", false, "rewrite the corpus golden files")

// TestCorpusGolden: each hand-made document's outline, and its text
// after a round trip through every format that reads and writes, as
// golden files (testdata/corpus/golden/<name>/). A diff there shows what
// a change to a reader or writer did; go test ./internal/corpus -run
// CorpusGolden -args -update rewrites them.
func TestCorpusGolden(t *testing.T) {
	m := loadCorpus(t)
	for _, e := range m.File {
		if corpus.FormatOf(e.Name) != "inquire" {
			continue
		}
		name := strings.TrimSuffix(path.Base(e.Name), ".dj")
		t.Run(name, func(t *testing.T) {
			p, _ := m.Path(e, "")
			b, err := bundle.Load(p)
			if err != nil {
				t.Fatal(err)
			}
			golden(t, name, "outline", edit.FormatOutline(edit.Outline(b.Doc, 8)))
			for _, f := range corpus.Formats() {
				if f.Read == nil || f.Write == nil || f.NoReadBack != "" {
					continue
				}
				out := filepath.Join(t.TempDir(), "out"+f.Ext)
				got := ""
				if err := f.Write(b, out); err != nil {
					got = "write error: " + err.Error()
				} else if back, err := f.Read(out); err != nil {
					got = "read error: " + err.Error()
				} else {
					got = corpus.Text(back)
				}
				golden(t, name, f.Name, got+"\n")
			}
		})
	}
}

func golden(t *testing.T, name, part, got string) {
	t.Helper()
	p := filepath.Join(corpusDir, "golden", name, part+".txt")
	if *update {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(p)
	if err != nil {
		// a format new to the CLI has no golden file yet: say so, do not fail
		t.Logf("%s: %v (go test ./internal/corpus -run CorpusGolden -args -update writes it)", p, err)
		return
	}
	if string(want) != got {
		t.Errorf("%s/%s differs from %s:\n%s", name, part, p, edit.Unified(string(want), got, "golden", "now"))
	}
}
