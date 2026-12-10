package doc

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LaPingvino/inquire/odf"
	"github.com/LaPingvino/inquire/style"
)

// TestLibreOffice opens a written .doc in LibreOffice (when soffice is
// installed and can run; not with -short) and reads what it makes of it
// as ODT: the text, the styles with their indents, alignment and fonts,
// the page. An independent reader, unlike TestWriteRoundTrip's.
func TestLibreOffice(t *testing.T) {
	if testing.Short() {
		t.Skip("-short")
	}
	soffice, err := exec.LookPath("soffice")
	if err != nil {
		t.Skip("no soffice")
	}
	dir := t.TempDir()
	var out bytes.Buffer
	if err := Write(sampleBundle(t), &out, Options{}); err != nil {
		t.Fatal(err)
	}
	in := filepath.Join(dir, "sample.doc")
	if err := os.WriteFile(in, out.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, soffice, "-env:UserInstallation=file://"+filepath.Join(dir, "profile"),
		"--headless", "--convert-to", "odt", "--outdir", dir, in)
	if msg, err := cmd.CombinedOutput(); err != nil {
		t.Skipf("soffice did not run (a sandbox?): %v %s", err, msg)
	}
	data, err := os.ReadFile(filepath.Join(dir, "sample.odt"))
	if err != nil {
		t.Skipf("soffice wrote nothing (a sandbox?): %v", err)
	}
	b, err := odf.Read(data, odf.Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"The heading", "Some *bold* and _italic_ words", "CUT TO:", "The note's text.", "one", "inner"} {
		if !strings.Contains(b.Content, want) {
			t.Errorf("LibreOffice's text lacks %q:\n%s", want, b.Content)
		}
	}
	if p, _ := b.Styles.Page["paper"].(string); p != "letter" {
		t.Errorf("LibreOffice's page: %v", b.Styles.Page)
	}
	d := b.Styles.Resolve(style.Paragraph, "Dialogue")
	if d.IndentLeft == nil || d.IndentLeft.Pt() < 71 || d.IndentLeft.Pt() > 73 {
		t.Errorf("LibreOffice's Dialogue: %+v", d)
	}
	tr := b.Styles.Resolve(style.Paragraph, "Transition")
	if tr.Align == nil || *tr.Align != "right" || tr.Bold == nil || !*tr.Bold {
		t.Errorf("LibreOffice's Transition: %+v", tr)
	}
	// Normal is LibreOffice's Standard; the ODT reader reads Courier New as monospaced
	if n := b.Styles.Resolve(style.Paragraph, "Standard"); (n.Mono == nil || !*n.Mono) && deref(n.Font) != "Courier New" ||
		n.Size == nil || n.Size.Pt() != 12 {
		t.Errorf("LibreOffice's Normal: font %q, %+v", deref(n.Font), n)
	}
	if len(b.Files) == 0 {
		t.Error("LibreOffice found no picture")
	}
}

func deref(s *string) string {
	if s == nil {
		return "<nil>"
	}
	return *s
}
