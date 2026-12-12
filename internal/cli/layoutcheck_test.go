package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

const strandedHeading = `+++
[layout.page]
paper = "288pt×288pt"
margins = "36pt"
page-numbers = false
[styles.paragraph.Gap]
based-on = "Body"
space-after = "170pt"
[styles.paragraph.Heading3]
based-on = "Normal"
bold = true
keep-with-next = false
+++
{.Gap}
Spacer.

### Single tickets

| Route | Price |
|---|---|
| Trafaria | €1.50 |
`

// check --profile layout --json gives a layout finding's page and box;
// --strict fails on it; without the profile it is not said.
func TestCheckLayoutJSON(t *testing.T) {
	doc := filepath.Join(t.TempDir(), "g.dj")
	if err := os.WriteFile(doc, []byte(strandedHeading), 0o644); err != nil {
		t.Fatal(err)
	}
	out, _, code := run(t, "", "check", "--profile", "layout", "--json", doc)
	if code != 0 {
		t.Fatalf("code %d: %s", code, out)
	}
	var got struct {
		Result []struct {
			Code string `json:"code"`
			Page int    `json:"page"`
			Box  *struct {
				X, Y, W, H float64
			} `json:"box"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err, out)
	}
	found := false
	for _, p := range got.Result {
		if p.Code == "table_apart" && p.Page == 1 && p.Box != nil && p.Box.Y > 100 && p.Box.W > 0 {
			found = true
		}
	}
	if !found {
		t.Errorf("no table_apart with page and box:\n%s", out)
	}
	if _, _, code := run(t, "", "check", "--profile", "layout", "--strict", doc); code != 1 {
		t.Errorf("--strict: code %d", code)
	}
	if out, _, _ := run(t, "", "check", doc); out != "ok\n" {
		t.Errorf("without the profile: %s", out)
	}
}
