package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const keptTables = `+++
[styles.table.Fares]
padding = "2pt 5pt"
border = "0.75pt #1A2E6E"
keep-together = true
+++
# Single tickets

{.Fares columns="3cm 2cm" keep-with-next=true}
| Route | Price |
|---|--:|
| Trafaria | €1.50 |
| Cacilhas | €1.40 |

After.

{keep-together=true}
| A | B |
|---|---|
| 1 | 2 |
`

// A table's keeps, its columns' widths and its table style's padding,
// border and keeps go to DOCX (w:cantSplit rows, w:keepNext through
// them, w:tblLayout fixed widths, w:tblCellMar; the style's keeps as a
// custom property) and ODT (style:may-break-between-rows,
// fo:keep-with-next, column styles, each cell's padding; the style's
// padding and border as a custom property), and read back.
func TestTableKeepsOffice(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "t.dj")
	if err := os.WriteFile(src, []byte(keptTables), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		ext, part string
		want      []string
	}{
		{"docx", "word/document.xml", []string{"<w:cantSplit/><w:tblHeader/>", "<w:keepNext/>", `<w:tblLayout w:type="fixed"/>`,
			`<w:gridCol w:w="1701"/>`}},
		{"odt", "content.xml", []string{`style:may-break-between-rows="false"`, `fo:keep-with-next="always"`,
			`style:column-width="85.04pt"`, `fo:padding-left="5pt"`}},
	} {
		out := filepath.Join(dir, "t."+c.ext)
		if _, errs, code := run(t, "", "convert", src, out); code != 0 {
			t.Fatalf("%s: %s", c.ext, errs)
		}
		body := zipPart(t, out, c.part)
		if c.ext == "odt" {
			body += zipPart(t, out, "styles.xml")
		}
		for _, w := range c.want {
			if !strings.Contains(body, w) {
				t.Errorf("%s: no %s", c.ext, w)
			}
		}
		back := filepath.Join(dir, "back-"+c.ext+".dj")
		if _, errs, code := run(t, "", "convert", out, back); code != 0 {
			t.Fatalf("%s back: %s", c.ext, errs)
		}
		data, _ := os.ReadFile(back)
		for _, w := range []string{"keep-together = true", `padding = "2pt 5pt"`, `border = "0.75pt #1A2E6E"`,
			`{.Fares keep-with-next=true columns="3cm 2cm"}`, "{keep-together=true}\n| A | B |"} {
			if !strings.Contains(string(data), w) {
				t.Errorf("%s: %q not read back:\n%s", c.ext, w, data)
			}
		}
	}
}
