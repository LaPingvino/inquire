package pdfread

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

// ligaturePDF is a one-page PDF whose simple font draws "fi" and "fl"
// as one code each (its ToUnicode maps the code to two characters), as
// LibreOffice's subsets do; line is a TJ array's inside, its strings
// kerned apart as LibreOffice sets them.
func ligaturePDF(line string) []byte {
	cmap := "/CIDInit /ProcSet findresource begin 12 dict begin begincmap\n" +
		"1 begincodespacerange <00> <FF> endcodespacerange\n" +
		"1 beginbfrange <20> <7E> <0020> endbfrange\n" +
		"2 beginbfchar <80> <00660069> <81> <0066006C> endbfchar\n" +
		"endcmap CMapName currentdict /CMap defineresource pop end end"
	content := "BT /F1 12 Tf 72 700 Td [" + line + "] TJ ET"
	objs := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 5 0 R >> >> /Contents 4 0 R >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content),
		"<< /Type /Font /Subtype /TrueType /BaseFont /ABCDEF+Sans /FirstChar 32 /LastChar 129 /Widths [" +
			strings.Repeat("500 ", 98) + "] /ToUnicode 6 0 R >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(cmap), cmap),
	}
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n")
	offs := make([]int, len(objs))
	for i, o := range objs {
		offs[i] = b.Len()
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objs)+1)
	for _, o := range offs {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objs)+1, xref)
	return b.Bytes()
}

// A ligature drawn as one code reads as its letters, and the word it is
// in stays whole (LibreOffice's PDFs read "justifie d", "fla t").
func TestLigatureKeepsWordWhole(t *testing.T) {
	data := ligaturePDF("(a justi\x80) 10 (ed layout, \x81) 10 (at and o\x80) 10 (ce)")
	lay, err := ReadLayout(bytes.NewReader(data), int64(len(data)), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(lay.Pages) != 1 || len(lay.Pages[0].Lines) != 1 {
		t.Fatalf("%+v", lay.Pages)
	}
	if got := lay.Pages[0].Lines[0].Text(); got != "a justified layout, flat and ofice" {
		t.Errorf("read %q", got)
	}
}
