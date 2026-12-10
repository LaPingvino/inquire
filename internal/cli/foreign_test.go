package cli

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// zipParts maps a zip's part names to their bytes.
func zipParts(t *testing.T, data []byte) map[string][]byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	parts := map[string][]byte{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		var b bytes.Buffer
		_, _ = b.ReadFrom(rc)
		_ = rc.Close()
		parts[f.Name] = b.Bytes()
	}
	return parts
}

// The commands work on a .docx or .odt as it is: outline reads it (not its
// zip bytes as text), and an edit is saved back into the same file, with
// only the edited part changed.
func TestCommandsOnOfficeFiles(t *testing.T) {
	for _, name := range []string{"client.docx", "client.odt"} {
		t.Run(name, func(t *testing.T) {
			src, err := os.ReadFile(filepath.Join("..", "office", "testdata", name))
			if err != nil {
				t.Fatal(err)
			}
			file := filepath.Join(t.TempDir(), name)
			if err := os.WriteFile(file, src, 0o644); err != nil {
				t.Fatal(err)
			}
			out, errOut, code := run(t, "", "outline", file)
			if code != 0 || strings.Contains(out, "PK") || !strings.Contains(out, "para") {
				t.Fatalf("outline (%d): %s %s", code, out, errOut)
			}
			first := strings.Fields(out)[0]
			if _, errOut, code := run(t, "Replaced text.", "set", file, first); code != 0 {
				t.Fatalf("set %s: %s", first, errOut)
			}
			got, _ := os.ReadFile(file)
			if !bytes.Contains(got, []byte("PK")) {
				t.Fatal("not a zip any more")
			}
			out, _, _ = run(t, "", "outline", file)
			if !strings.Contains(out, "Replaced text.") {
				t.Errorf("the edit is not in the file: %s", out)
			}
			before, after := zipParts(t, src), zipParts(t, got)
			changed := 0
			for part, data := range before {
				if !bytes.Equal(data, after[part]) {
					changed++
				}
			}
			if changed > 2 {
				t.Errorf("%d parts changed by one edit", changed)
			}
		})
	}
}

// An edit is not saved back into a format that would lose what InQuire
// does not model; the message says how to convert first.
func TestNoWriteBackIntoLossyFormats(t *testing.T) {
	file := filepath.Join(t.TempDir(), "notes.html")
	if err := os.WriteFile(file, []byte("<h1>Title</h1>\n<p>Text.</p>\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, _, code := run(t, "", "outline", file); code != 0 || !strings.Contains(out, "Title") {
		t.Fatalf("outline .html: %s", out)
	}
	before, _ := os.ReadFile(file)
	_, errOut, code := run(t, "New.", "set", file, "#title")
	after, _ := os.ReadFile(file)
	if code == 0 || !strings.Contains(errOut, "convert") || !bytes.Equal(before, after) {
		t.Errorf("set on .html: code %d, %q; file changed: %v", code, errOut, !bytes.Equal(before, after))
	}
}
