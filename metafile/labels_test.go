// SPDX-License-Identifier: MIT

package metafile

import (
	"strings"
	"testing"
)

func TestLabelFaults(t *testing.T) {
	src := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 200 100" width="200" height="100">
<rect width="200" height="100" fill="#eee"/>
<text x="10" y="30" font-size="14">Azambuja</text>
<text x="40" y="34" font-size="14">Castanheira</text>
<text x="150" y="80" font-size="14">Setúbal Sul</text>
<text x="10" y="70" font-size="14">Clear</text>
<text x="100" y="60" font-size="14" transform="rotate(-30 100 60)">Tejo</text>
</svg>`
	pic, err := DecodeSVG([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if n := len(pic.Labels()); n != 5 {
		t.Fatalf("%d labels", n)
	}
	got := strings.Join(pic.LabelFaults(), "\n")
	for _, want := range []string{`"Azambuja" overlaps "Castanheira"`, `"Setúbal Sul" runs past the picture's right edge`} {
		if !strings.Contains(got, want) {
			t.Errorf("no %s in\n%s", want, got)
		}
	}
	if strings.Contains(got, "Clear") || strings.Contains(got, "Tejo") {
		t.Errorf("a clear label said:\n%s", got)
	}
}
