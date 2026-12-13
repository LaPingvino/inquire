package render

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

// A weight of 600 or more prints in the text's own bold face when no
// family is named or the one named is not on the computer (Jost at 700,
// missing, printed at 400 before; handover 112).
func TestOwnFaceBoldByWeight(t *testing.T) {
	b, err := bundle.Parse(`+++
[styles.paragraph.Missing]
font = "Nonesuch Sans"
weight = 700
[styles.paragraph.Unnamed]
weight = 700
+++
Plainword.

{.Missing}
Missingword.

{.Unnamed}
Unnamedword.
`)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	res, err := PDF(b, &buf, Options{})
	if err != nil {
		t.Fatal(err)
	}
	font := map[string]string{}
	for _, tx := range texts(res.Drawing.Pages[0]) {
		for _, w := range []string{"Plainword", "Missingword", "Unnamedword"} {
			if strings.Contains(tx.Text, w) {
				font[w] = tx.Font
			}
		}
	}
	for _, w := range []string{"Missingword", "Unnamedword"} {
		if font[w] == "" || font[w] == font["Plainword"] || !strings.HasSuffix(font[w], "B") {
			t.Errorf("%s at weight 700 is in %q, the plain text in %q", w, font[w], font["Plainword"])
		}
	}
}
