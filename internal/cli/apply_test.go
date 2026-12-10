package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const applyDoc = `# Plan

Intro text.

## Budget {#budget}

{#cost}
The cost is {~~ten~>twelve~~}{#c1} units. {==Here==}{>>check<<} and {++more++}.
`

func writeDoc(t *testing.T) (string, []byte) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "d.dj")
	if err := os.WriteFile(p, []byte(applyDoc), 0o644); err != nil {
		t.Fatal(err)
	}
	return p, []byte(applyDoc)
}

func unchanged(t *testing.T, p string, want []byte) {
	t.Helper()
	if now, _ := os.ReadFile(p); !bytes.Equal(now, want) {
		t.Fatalf("file changed:\n%s", now)
	}
}

func TestApplyFailureWritesNothing(t *testing.T) {
	doc, orig := writeDoc(t)
	edits := `[{"op": "set", "at": "#plan/1", "text": "New intro."}, {"op": "delete", "at": "#missing"}]`
	out, _, code := run(t, edits, "apply", doc, "-", "--json")
	var res struct {
		OK    bool
		Error struct {
			Code string
			Step int
			Op   string
		}
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil || code != 1 || res.OK ||
		res.Error.Code != "not_found" || res.Error.Step != 2 || res.Error.Op != "delete" {
		t.Fatalf("%d %s", code, out)
	}
	unchanged(t, doc, orig)
	_, errOut, code := run(t, edits, "apply", doc, "-")
	if code != 1 || !strings.Contains(errOut, "step 2 (delete)") {
		t.Errorf("text error: %d %q", code, errOut)
	}
	unchanged(t, doc, orig)
}

func TestApplyTOMLFileDryrunAndJSON(t *testing.T) {
	doc, orig := writeDoc(t)
	edits := filepath.Join(t.TempDir(), "edits.toml")
	if err := os.WriteFile(edits, []byte(`
[[step]]
op = "set"
at = "#plan/1"
text = """
New intro.
"""

[[step]]
op = "insert"
end = true
text = "Closing words."

[[step]]
op = "accept"
ids = ["c1"]
`), 0o644); err != nil {
		t.Fatal(err)
	}
	out, _, code := run(t, "", "apply", doc, edits, "--dryrun")
	if code != 0 || !strings.Contains(out, "-Intro text.") || !strings.Contains(out, "+New intro.") ||
		!strings.Contains(out, "+Closing words.") || !strings.Contains(out, "+The cost is twelve units.") {
		t.Fatalf("dryrun: %q", out)
	}
	unchanged(t, doc, orig)
	out, _, code = run(t, "", "apply", doc, edits, "--json")
	var res struct {
		OK     bool
		Result struct {
			Written bool
			Diff    string
			Steps   []struct {
				Step int
				Op   string
				IDs  []string
			}
		}
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil || code != 0 || !res.OK || !res.Result.Written ||
		len(res.Result.Steps) != 3 || res.Result.Steps[2].Op != "accept" || res.Result.Steps[2].IDs[0] != "c1" {
		t.Fatalf("json: %d %s", code, out)
	}
	now, _ := os.ReadFile(doc)
	if !strings.Contains(string(now), "New intro.\n\n## Budget") || !strings.HasSuffix(string(now), "Closing words.\n") {
		t.Errorf("written:\n%s", now)
	}
}

func TestApplyJSONFileAndStdinTOML(t *testing.T) {
	doc, _ := writeDoc(t)
	edits := filepath.Join(t.TempDir(), "edits.json")
	if err := os.WriteFile(edits, []byte(`[{"op": "id", "at": "#plan/1", "id": "intro"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, e, code := run(t, "", "apply", doc, edits); code != 0 {
		t.Fatal(e)
	}
	if _, e, code := run(t, "[[step]]\nop = \"set\"\nat = \"#intro\"\ntext = \"Hello.\"\n", "apply", doc, "-"); code != 0 {
		t.Fatal(e)
	}
	if out, _, _ := run(t, "", "get", doc, "intro"); out != "{#intro}\nHello.\n" {
		t.Errorf("get: %q", out)
	}
	out, _, code := run(t, `[{"op": "nope"}]`, "apply", doc, "-", "--json")
	if code != 1 || !strings.Contains(out, `"invalid_edits"`) {
		t.Errorf("bad op: %d %s", code, out)
	}
}

func TestAcceptRejectCommands(t *testing.T) {
	doc, orig := writeDoc(t)
	out, _, _ := run(t, "", "outline", doc, "--json")
	var es []struct {
		Address string
		Changes []struct{ ID, Kind string }
	}
	var wrap struct{ Result json.RawMessage }
	_ = json.Unmarshal([]byte(out), &wrap)
	if err := json.Unmarshal(wrap.Result, &es); err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, e := range es {
		for _, c := range e.Changes {
			ids = append(ids, c.Kind+"="+c.ID)
		}
	}
	if len(ids) != 3 || ids[0] != "subst=c1" || !strings.HasPrefix(ids[1], "comment=com-") || !strings.HasPrefix(ids[2], "insert=ins-") {
		t.Fatalf("outline changes: %v", ids)
	}
	text, _, _ := run(t, "", "outline", doc)
	if !strings.Contains(text, "~ c1") {
		t.Errorf("outline text: %s", text)
	}
	com := strings.TrimPrefix(ids[1], "comment=")
	ins := strings.TrimPrefix(ids[2], "insert=")
	// get shows them: the block's changes on stderr, a change by its id
	out, errOut, _ := run(t, "", "get", doc, "cost")
	if !strings.Contains(out, "{~~ten") || !strings.Contains(errOut, "change #c1") {
		t.Errorf("get: %q %q", out, errOut)
	}
	if out, _, _ = run(t, "", "get", doc, ins); out != "{++more++}\n" {
		t.Errorf("get change: %q", out)
	}
	// an unknown id: nothing written
	if _, _, code := run(t, "", "accept", doc, "c1", "nope"); code != 1 {
		t.Error("want failure")
	}
	unchanged(t, doc, orig)
	out, _, _ = run(t, "", "reject", doc, "c1", com, "--dryrun")
	if !strings.Contains(out, "+The cost is ten units. Here and {++more++}.") {
		t.Errorf("dryrun: %q", out)
	}
	unchanged(t, doc, orig)
	if _, e, code := run(t, "", "accept", doc, ins); code != 0 {
		t.Fatal(e)
	}
	// the others keep their ids
	out, _, code := run(t, "", "reject", doc, "c1", com, "--json")
	if code != 0 || !strings.Contains(out, `"settled"`) {
		t.Fatalf("%d %s", code, out)
	}
	if out, _, _ = run(t, "", "get", doc, "cost"); out != "{#cost}\nThe cost is ten units. Here and more.\n" {
		t.Errorf("after: %q", out)
	}
	if _, _, code := run(t, "", "accept", doc); code != 2 {
		t.Error("no ids and no --all: usage")
	}
}

func TestAcceptAll(t *testing.T) {
	doc, _ := writeDoc(t)
	if out, _, code := run(t, "", "check", doc); code != 0 { // a substitution's {#c1} is one id, not two
		t.Errorf("check: %s", out)
	}
	if _, e, code := run(t, "", "accept", doc, "--all"); code != 0 {
		t.Fatal(e)
	}
	if out, _, _ := run(t, "", "get", doc, "cost"); out != "{#cost}\nThe cost is twelve units. Here and more.\n" {
		t.Errorf("%q", out)
	}
	if _, _, code := run(t, "", "check", doc); code != 0 {
		t.Error("check after accept --all")
	}
}
