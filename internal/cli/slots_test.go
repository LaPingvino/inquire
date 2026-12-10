package cli

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSlotsCommand(t *testing.T) {
	sample := "../../testdata/templates/workbook-sample.docx"
	out, e, code := run(t, "", "slots", sample)
	if code != 0 || !strings.Contains(out, "Sidebar-p1") || !strings.Contains(out, "header1/p1") {
		t.Fatalf("slots: %d %q %s", code, out, e)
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
	if err := json.Unmarshal([]byte(out), &got); err != nil || len(got.Result.Slots) != 23 {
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
