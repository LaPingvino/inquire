package cli

import (
	"archive/zip"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

const doc = "# Report\n\nIntro.\n\n## Market\n\nThe market grew by four percent this quarter, driven by exports to the north and a recovery of local demand " +
	"after two slow years; analysts expect the trend to hold into next spring.\n\n- up\n- down\n"

func TestConvertToSlides(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "r.dj")
	if err := os.WriteFile(in, []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	deck := filepath.Join(dir, "deck.dj")
	// dry run: the plan, nothing written
	out, e, code := run(t, "", "convert", "--to", "slides", in, deck, "--dryrun", "--max-words", "20")
	if code != 0 || !strings.Contains(out, `slide 2 [Content] "Market"`) || !strings.Contains(out, "notes: #market/1  paragraph of") {
		t.Fatalf("dryrun %d: %s %s", code, out, e)
	}
	if _, err := os.Stat(deck); err == nil {
		t.Fatal("dryrun wrote")
	}
	out, _, code = run(t, "", "convert", "--to", "slides", in, deck, "--dryrun", "--json")
	var res struct {
		OK     bool
		Result struct{ Slides []struct{ Title string } }
	}
	if err := json.Unmarshal([]byte(out), &res); code != 0 || err != nil || len(res.Result.Slides) != 2 {
		t.Fatalf("json %s", out)
	}
	if _, e, code = run(t, "", "convert", "--to", "slides", in, deck, "--slide-level", "2"); code != 0 {
		t.Fatalf("convert: %s", e)
	}
	b, err := bundle.Load(deck)
	if err != nil {
		t.Fatal(err)
	}
	if b.Meta.Kind != "slides" || b.Meta.SlideLevel != 2 || !strings.Contains(b.Content, "{from=para}") {
		t.Errorf("deck %+v\n%s", b.Meta, b.Content)
	}
	back := filepath.Join(dir, "back.dj")
	if _, e, code = run(t, "", "convert", "--to", "doc", deck, back); code != 0 {
		t.Fatalf("back: %s", e)
	}
	out, _, _ = run(t, "", "diff", in, back)
	if out != "" {
		t.Errorf("round trip diff:\n%s", out)
	}
	for _, ext := range []string{".pptx", ".odp", ".tex"} {
		p := filepath.Join(dir, "deck"+ext)
		if _, e, code = run(t, "", "convert", deck, p); code != 0 {
			t.Fatalf("%s: %s", ext, e)
		}
		if ext != ".tex" {
			if z, err := zip.OpenReader(p); err != nil {
				t.Errorf("%s: %v", ext, err)
			} else {
				z.Close()
			}
		}
	}
	md := filepath.Join(dir, "m.md")
	if err := os.WriteFile(md, []byte("---\nmarp: true\n---\n\n# One\n\n---\n\n# Two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, e, code = run(t, "", "convert", md, filepath.Join(dir, "m.dj")); code != 0 {
		t.Fatalf("md: %s", e)
	}
	if _, e, code = run(t, "", "convert", filepath.Join(dir, "deck.tex"), filepath.Join(dir, "t.dj")); code != 0 {
		t.Fatalf("tex in: %s", e)
	}
	if _, _, code = run(t, "", "convert", "--to", "bogus", in, deck); code != 2 {
		t.Errorf("bogus --to: %d", code)
	}
}
