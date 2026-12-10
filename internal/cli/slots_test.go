package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSlotsCommand(t *testing.T) {
	sample := "../../testdata/templates/workbook-sample.docx"
	out, e, code := run(t, "", "slots", sample)
	if code != 0 || !strings.Contains(out, "Sidebar-p1") || !strings.Contains(out, "header1/p1") {
		t.Fatalf("slots: %d %q %s", code, out, e)
	}
	if !strings.Contains(out, " in 1 line ") || strings.Contains(out, " 1 lines") {
		t.Errorf("the header's one line:\n%s", out)
	}
	out, e, code = run(t, "", "slots", sample, "--json")
	if code != 0 {
		t.Fatalf("slots --json: %s", e)
	}
	var got struct {
		Result struct {
			Slots []struct{ ID, Role string }
		}
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil || len(got.Result.Slots) != 24 {
		t.Fatalf("json: %v %d", err, len(got.Result.Slots))
	}
	if sl := got.Result.Slots[0]; sl.ID != "p1" || sl.Role != "title" {
		t.Errorf("first slot %+v", sl)
	}
	out, _, code = run(t, "", "slots", "../../testdata/templates/workbook-filled.docx")
	if code != 0 || !strings.Contains(out, "no filler found") {
		t.Errorf("filled: %q", out)
	}
	if _, _, code = run(t, "", "slots", "x.md"); code == 0 {
		t.Error("a .md sample was taken")
	}
}

func TestMergeCommand(t *testing.T) {
	const tdir = "../../testdata/templates/"
	dir := t.TempDir()
	out := filepath.Join(dir, "wb.docx")
	// --dryrun: the report, nothing written
	got, e, code := run(t, "", "merge", tdir+"workbook-content.dj", "--like", tdir+"workbook-sample.docx", "-o", out, "--dryrun")
	if code != 0 || !strings.Contains(got, "would write") || !strings.Contains(got, "filler left: p15") {
		t.Fatalf("dryrun: %d %q %s", code, got, e)
	}
	if _, err := os.Stat(out); err == nil {
		t.Fatal("dryrun wrote")
	}
	if _, e, code = run(t, "", "convert", tdir+"workbook-content.dj", out, "--like", tdir+"workbook-sample.docx"); code != 0 {
		t.Fatalf("convert --like: %s", e)
	}
	if got, _, _ = run(t, "", "slots", out); !strings.Contains(got, "p15") || strings.Contains(got, "p4 ") {
		t.Errorf("slots after the merge:\n%s", got)
	}
	// rows: a file a row, the report as JSON
	got, e, code = run(t, "", "merge", "--like", tdir+"certificate.docx", "--data", tdir+"certificate-rows.csv",
		"-o", filepath.Join(dir, "cert-{{name}}.docx"), "--json")
	if code != 0 {
		t.Fatalf("rows: %s", e)
	}
	var res struct {
		Result struct {
			Outputs []struct{ Out string }
		}
	}
	if err := json.Unmarshal([]byte(got), &res); err != nil || len(res.Result.Outputs) != 3 {
		t.Fatalf("json: %v %s", err, got)
	}
	for _, name := range []string{"cert-Ana.docx", "cert-Bilal.docx", "cert-Chen Wei.docx"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Error(err)
		}
	}
	// combined, rows from standard input
	csv, _ := os.ReadFile(tdir + "certificate-rows.csv")
	if _, e, code = run(t, string(csv), "merge", "--like", tdir+"certificate.docx", "--data", "-", "-o", filepath.Join(dir, "all.docx")); code != 0 {
		t.Fatalf("combined: %s", e)
	}
	if _, e, code = run(t, "", "merge", tdir+"workbook-content.dj", "--like", tdir+"workbook-sample.docx", "--by", "place", "-o", out); code != 2 ||
		!strings.Contains(e, "filled PDF") {
		t.Errorf("--by place from a .dj: %d %s", code, e)
	}
	twice := filepath.Join(dir, "twice.csv")
	if err := os.WriteFile(twice, []byte("name\nAna\nAna\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, e, code = run(t, "", "merge", "--like", tdir+"certificate.docx", "--data", twice, "-o", filepath.Join(dir, "c-{{name}}.docx")); code == 0 ||
		!strings.Contains(e, "both make") {
		t.Errorf("rows with one name: %d %s", code, e)
	}
	if _, _, code = run(t, "", "merge", tdir+"workbook-content.dj", "--like", tdir+"workbook-sample.docx", "-o", filepath.Join(dir, "x.odt")); code == 0 {
		t.Error("a .docx sample merged into an .odt")
	}
}
