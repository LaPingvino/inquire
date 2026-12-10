package doc

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestRealFiles reads every .doc under $INQUIRE_DOC_SAMPLES (a folder of
// real files kept outside the repository); with -v it shows the start
// of each.
func TestRealFiles(t *testing.T) {
	dir := os.Getenv("INQUIRE_DOC_SAMPLES")
	if dir == "" {
		t.Skip("INQUIRE_DOC_SAMPLES not set")
	}
	var files []string
	_ = filepath.WalkDir(dir, func(p string, de os.DirEntry, err error) error {
		if err == nil && !de.IsDir() && strings.EqualFold(filepath.Ext(p), ".doc") {
			files = append(files, p)
		}
		return nil
	})
	for _, p := range files {
		f, err := os.Open(p)
		if err != nil {
			t.Fatal(err)
		}
		st, _ := f.Stat()
		b, err := Read(f, st.Size())
		f.Close()
		if err != nil {
			t.Logf("%s: %v", filepath.Base(p), err)
			continue
		}
		if os.Getenv("INQUIRE_DOC_BRIEF") != "" {
			t.Logf("%s: %d bytes, %d headings, %d table rows, %d list items, %d strong, %d emph, %d notes, styles %d bytes",
				filepath.Base(p), len(b.Content), strings.Count(b.Content, "\n#"), strings.Count(b.Content, "\n| "),
				strings.Count(b.Content, "\n- ")+strings.Count(b.Content, "\n1. "), strings.Count(b.Content, "*")/2,
				strings.Count(b.Content, "_")/2, strings.Count(b.Content, "\n[^"), len(b.StylesTOML))
			continue
		}
		show := b.Content
		if n := 1500; len(show) > n {
			show = show[:n] + "…"
		}
		t.Logf("%s: title %q, %d bytes of text, styles %d bytes\n%s", filepath.Base(p), b.Meta.Title, len(b.Content), len(b.StylesTOML), show)
	}
}
