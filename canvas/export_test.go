package canvas_test

import (
	"time"

	"github.com/LaPingvino/inquire/canvas"
)

// fixedDate is every test PDF's creation date, so that two PDFs of the
// same are the same.
var fixedDate = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// fixedDoc is canvas.NewDoc made on fixedDate.
func fixedDoc(orientation, unit, size string) *canvas.Doc {
	d := canvas.NewDoc(orientation, unit, size)
	d.SetCreationDate(fixedDate)
	return d
}
