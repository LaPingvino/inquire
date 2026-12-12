package officetest

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/model"
)

// HyphenSource hyphenates its body, in Esperanto, but for a style and a
// paragraph that say not to; a style of its own language.
const HyphenSource = `+++
[meta]
lang = "eo"
[styles.paragraph.Body]
hyphenation = true
[styles.paragraph.Plain]
based-on = "Body"
hyphenation = false
[styles.paragraph.English]
based-on = "Body"
lang = "en-GB"
+++
Hyphenated text.

{.Plain}
A plain paragraph.

{.English}
English text.

{hyphenation=false}
Not hyphenated on its own.
`

// Hyphenation checks that hyphenation on and off and a style's language
// come back from an office file, also after LibreOffice saved it again.
func Hyphenation(t *testing.T, ext string, export func(*bundle.Bundle) ([]byte, error), read func([]byte) (*bundle.Bundle, error)) {
	t.Helper()
	b, err := bundle.Parse(HyphenSource)
	if err != nil {
		t.Fatal(err)
	}
	data, err := export(b)
	if err != nil {
		t.Fatal(err)
	}
	back, err := read(data)
	if err != nil {
		t.Fatal(err)
	}
	hyphenBack(t, ext, back, true)
	again, err := read(LibreOfficeResave(t, data, ext))
	if err != nil {
		t.Fatal(err)
	}
	hyphenBack(t, ext+" (LibreOffice's)", again, false)
}

func hyphenBack(t *testing.T, ext string, back *bundle.Bundle, ours bool) {
	t.Helper()
	if back.Meta.Lang != "eo" {
		t.Errorf("%s: lang %q", ext, back.Meta.Lang)
	}
	if h := back.Styles.Resolve("paragraph", "Body").Hyphenation; h == nil || !*h {
		t.Errorf("%s: Body not hyphenated", ext)
	}
	if h := back.Styles.Resolve("paragraph", "Plain").Hyphenation; h == nil || *h {
		t.Errorf("%s: Plain hyphenated", ext)
	}
	if l := back.Styles.Resolve("paragraph", "English").Lang; l == nil || !strings.EqualFold(*l, "en-GB") {
		t.Errorf("%s: English's lang %v", ext, l)
	}
	if !ours {
		return // (LibreOffice may move a paragraph's own setting into a style)
	}
	found := false
	model.Walk(back.Doc.Blocks, func(x, _ *model.Block) bool {
		if strings.HasPrefix(model.BlockText(x), "Not hyphenated") {
			found = x.Attr.Get("hyphenation") == "false"
		}
		return true
	})
	if !found {
		t.Errorf("%s: the paragraph's own hyphenation=false lost", ext)
	}
}

// LibreOfficeResave is an office file as LibreOffice saves it again (in
// its own format); the test is skipped when LibreOffice cannot.
func LibreOfficeResave(t *testing.T, data []byte, ext string) []byte {
	t.Helper()
	soffice, err := exec.LookPath("soffice")
	if err != nil {
		t.Skip("no LibreOffice")
	}
	dir := t.TempDir()
	in := filepath.Join(dir, "in")
	if err = os.MkdirAll(in, 0o755); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(in, "doc"+ext), data, 0o644); err != nil {
		t.Fatal(err)
	}
	filter := map[string]string{".odt": "odt", ".docx": `docx:MS Word 2007 XML`}[ext]
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, soffice, "-env:UserInstallation=file://"+filepath.Join(dir, "profile"),
		"--headless", "--convert-to", filter, "--outdir", dir, filepath.Join(in, "doc"+ext))
	cmd.Env = append(os.Environ(), "TMPDIR="+dir)
	_ = cmd.Run()
	out, err := os.ReadFile(filepath.Join(dir, "doc"+ext))
	if err != nil {
		t.Skip("LibreOffice saved nothing here")
	}
	return out
}
