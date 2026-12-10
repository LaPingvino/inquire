package office

import "testing"

func TestOMML(t *testing.T) {
	m := `xmlns:m="` + NSMath + `"`
	for src, want := range map[string]string{
		`<m:oMath ` + m + `><m:acc><m:accPr><m:chr m:val="‾"/></m:accPr><m:e><m:r><m:t>x</m:t></m:r></m:e></m:acc><m:r><m:t>=</m:t></m:r>` +
			`<m:sSub><m:e><m:r><m:t>x</m:t></m:r></m:e><m:sub><m:r><m:t>i</m:t></m:r></m:sub></m:sSub></m:oMath>`: `\overline{x}={x}_{i}`,
		`<m:oMath ` + m + `><m:nary><m:naryPr><m:chr m:val="∑"/></m:naryPr><m:sub><m:r><m:t>i</m:t></m:r></m:sub><m:sup/><m:e><m:r><m:t>a</m:t></m:r></m:e></m:nary></m:oMath>`:                                   `\sum_{i}{a}`,
		`<m:oMath ` + m + `><m:d><m:dPr><m:begChr m:val="{"/><m:endChr m:val=""/></m:dPr><m:e><m:m><m:mr><m:e><m:r><m:t>0</m:t></m:r></m:e><m:e><m:r><m:t>1</m:t></m:r></m:e></m:mr></m:m></m:e></m:d></m:oMath>`: `\left\{\begin{matrix}0 & 1\end{matrix}\right.`,
		`<m:oMath ` + m + `><m:rad><m:radPr><m:degHide m:val="1"/></m:radPr><m:deg/><m:e><m:r><m:t>2</m:t></m:r></m:e></m:rad></m:oMath>`:                                                                         `\sqrt{2}`,
	} {
		n, err := Parse([]byte(src))
		if err != nil {
			t.Fatal(err)
		}
		if got := OMML(n.Root()); got != want {
			t.Errorf("%s:\n got %s\nwant %s", src, got, want)
		}
	}
}
