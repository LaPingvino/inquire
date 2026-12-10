package bundle

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A folder whose content.dj starts with +++ front matter (written by hand
// that way) reads it as a single file does: the tables count, the body
// has no TOML in it, and an edit writes content.dj back with its front
// matter where it was. With the tables in files as well, it says so.
func TestFrontMatterInFolderContent(t *testing.T) {
	dir := t.TempDir()
	content := "+++\n[meta]\ntitle = \"Poster\"\n\n[styles.paragraph.Big]\nsize = \"30pt\"\n+++\n\n# Hello {#hello}\n\nText.\n"
	if err := os.WriteFile(filepath.Join(dir, ContentFile), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	b, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if b.Meta.Title != "Poster" || strings.Contains(b.Content, "+++") || b.Styles == nil {
		t.Fatalf("title %q, content %q", b.Meta.Title, b.Content)
	}
	if _, ok := b.Styles.Paragraph["Big"]; !ok {
		t.Errorf("style Big not read from the front matter")
	}
	b.Content = strings.Replace(b.Content, "Text.", "More text.", 1)
	if err := b.Save(); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(filepath.Join(dir, ContentFile))
	if want := strings.Replace(content, "Text.", "More text.", 1); string(got) != want {
		t.Errorf("saved content.dj:\n%s\nwant:\n%s", got, want)
	}
	for _, f := range []string{StylesFile, LayoutFile, DataFile} {
		if _, err := os.Stat(filepath.Join(dir, f)); err == nil {
			t.Errorf("%s written beside the front matter", f)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, StylesFile), []byte("[paragraph.Small]\nsize = \"8pt\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), "one place") {
		t.Errorf("front matter and styles.toml both: err %v", err)
	}
}
