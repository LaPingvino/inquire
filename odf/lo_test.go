package odf

import (
	"bytes"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/internal/office/officetest"
)

// Page columns under a page frame reserving the masthead, with a picture
// frame in the column flow or first in it: in LibreOffice, as in
// InQuire, the reserve stays clear and the picture is drawn below it
// (the 0.6.0 workaround newsletter's masthead was reported covered from
// 0.8.0's ODT).
func TestReservePhotoLibreOffice(t *testing.T) {
	officetest.ReservePhotoLibreOffice(t, ".odt", func(b *bundle.Bundle) ([]byte, error) {
		var out bytes.Buffer
		err := Export(b, &out)
		return out.Bytes(), err
	})
}
