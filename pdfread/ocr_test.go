package pdfread

import (
	"strings"
	"testing"
)

func TestHOCRLines(t *testing.T) {
	// 100 dpi: a heading and the two columns of dual dialogue, which
	// Tesseract gives as separate lines on one baseline
	hocr := `<div class='ocr_page'>
<span class='ocr_line' title="bbox 150 100 400 112; baseline 0 0">
<span class='ocrx_word' title='bbox 150 100 180 112; x_wconf 95'>INT.</span>
<span class='ocrx_word' title='bbox 190 100 250 112; x_wconf 95'>HOUSE</span></span>
<span class='ocr_line' title="bbox 250 200 290 212"><span class='ocrx_word' title='bbox 250 200 290 212'>ANNA</span></span>
<span class='ocr_line' title="bbox 550 201 590 212"><span class='ocrx_word' title='bbox 550 201 590 212'>BRAM</span></span>
<span class='ocr_line' title="bbox 200 220 300 232"><span class='ocrx_word' title='bbox 200 220 230 232'>Tom &amp;</span><span class='ocrx_word' title='bbox 240 220 300 232'><strong>Jerry</strong></span></span>
</div>`
	ls := HOCRLines(1, hocr, 100)
	var got []string
	for _, l := range ls {
		var rs []string
		for _, r := range l.Runs {
			rs = append(rs, r.Text)
		}
		got = append(got, strings.Join(rs, " | "))
	}
	if strings.Join(got, "\n") != "INT. HOUSE\nANNA | BRAM\nTom & Jerry" {
		t.Errorf("lines:\n%s", strings.Join(got, "\n"))
	}
	if ls[0].Runs[0].X != 1.5 || ls[1].Runs[1].X != 5.5 {
		t.Errorf("positions: %+v", ls)
	}
}
