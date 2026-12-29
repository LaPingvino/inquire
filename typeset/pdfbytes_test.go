package typeset

import (
	"bytes"
	"compress/zlib"
	"io"
	"testing"
)

// inflatedPDF is the PDF's bytes with every compressed stream's
// contents appended: dictionary objects are packed into object
// streams, so a catalog or structure entry is not in the raw bytes
// to be searched for. Tests assert on the logical document.
func inflatedPDF(t *testing.T, data []byte) []byte {
	t.Helper()
	whole := append([]byte{}, data...)
	for {
		i := bytes.Index(data, []byte("\nstream\n"))
		if i < 0 {
			return whole
		}
		data = data[i+len("\nstream\n"):]
		j := bytes.Index(data, []byte("\nendstream"))
		if j < 0 {
			return whole
		}
		if z, err := zlib.NewReader(bytes.NewReader(data[:j])); err == nil {
			if plain, err := io.ReadAll(z); err == nil {
				whole = append(whole, plain...)
			}
			z.Close()
		}
		data = data[j+len("\nendstream"):]
	}
}
