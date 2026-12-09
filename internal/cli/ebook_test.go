package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var ebookExts = []string{".html", ".epub", ".fb2"}

func TestConvertEbooks(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "d.dj")
	text := "+++\n[meta]\ntitle = \"T\"\n+++\n# One\n\nSome _text_.[^n]\n\n[^n]: A note.\n"
	if err := os.WriteFile(src, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, ext := range ebookExts {
		out := filepath.Join(dir, "d"+ext)
		if _, e, code := run(t, "", "convert", src, out); code != 0 {
			t.Fatalf("convert to %s: %s", ext, e)
		}
		back := filepath.Join(dir, "back"+strings.TrimPrefix(ext, ".")+".dj")
		if _, e, code := run(t, "", "convert", out, back); code != 0 {
			t.Fatalf("convert from %s: %s", ext, e)
		}
		got, _ := os.ReadFile(back)
		for _, want := range []string{"# One", "Some _text_.[^n]", "[^n]: A note.", `title = "T"`} {
			if !strings.Contains(string(got), want) {
				t.Errorf("%s: lacks %q:\n%s", ext, want, got)
			}
		}
	}
}
