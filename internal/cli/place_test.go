package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestMergeByPlace: the filler workbook filled from the filled one's
// PDF, made by InQuire and by LibreOffice (other fonts, other line and
// page breaks, a tagged PDF with its leaders as artifacts), gives the
// filled workbook's text.
func TestMergeByPlace(t *testing.T) {
	tdir := "../../testdata/templates/"
	dir := t.TempDir()
	want := filepath.Join(dir, "want.txt")
	if _, e, code := run(t, "", "convert", tdir+"workbook-filled.docx", want); code != 0 {
		t.Fatal(e)
	}
	wantText, _ := os.ReadFile(want)
	for _, maker := range []string{"inquire", "soffice"} {
		out := filepath.Join(dir, maker+".docx")
		rep, e, code := run(t, "", "merge", tdir+"workbook-filled."+maker+".pdf", "--like", tdir+"workbook-sample.docx", "--by", "place", "-o", out)
		if code != 0 {
			t.Fatalf("%s: %s", maker, e)
		}
		got := filepath.Join(dir, maker+".txt")
		if _, e, code := run(t, "", "convert", out, got); code != 0 {
			t.Fatal(e)
		}
		gotText, _ := os.ReadFile(got)
		if string(gotText) != string(wantText) {
			t.Errorf("%s: the text filled by place:\n%s\nwant:\n%s\nreport:\n%s", maker, gotText, wantText, rep)
		}
		for _, w := range []string{"from the PDF, by place", "p4           ← 6 lines"} {
			if !strings.Contains(rep, w) {
				t.Errorf("%s: no %q in the report:\n%s", maker, w, rep)
			}
		}
	}
	// LibreOffice's PDF has the running head the header slot takes;
	// InQuire's has none (DOCX headers are not imported yet), and says so
	rep, _, _ := run(t, "", "merge", tdir+"workbook-filled.inquire.pdf", "--like", tdir+"workbook-sample.docx", "--by", "place", "-o",
		filepath.Join(dir, "x.docx"))
	if !strings.Contains(rep, "no PDF text for slot: header1/p1") {
		t.Errorf("the header without text not said:\n%s", rep)
	}
}
