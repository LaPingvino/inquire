package pdfread

import (
	"context"
	"html"
	"image"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// OCR recognises the text of a scanned page: an image in, hOCR out (the
// HTML with each word's box that Tesseract writes).
type OCR interface {
	HOCR(ctx context.Context, img image.Image) (string, error)
}

// ResolutionOCR is an OCR that can be told a scan's resolution, in pixels
// per inch. Tesseract guesses it otherwise, from the letters, and a guess
// too high takes small words for specks: a scene number alone in the
// margin is lost.
type ResolutionOCR interface {
	OCR
	HOCRAt(ctx context.Context, img image.Image, dpi float64) (string, error)
}

// hocrOf is img's hOCR, read at dpi if ocr can be told it.
func hocrOf(ctx context.Context, ocr OCR, img image.Image, dpi float64) (string, error) {
	if r, ok := ocr.(ResolutionOCR); ok && dpi > 0 {
		return r.HOCRAt(ctx, img, dpi)
	}
	return ocr.HOCR(ctx, img)
}

var (
	hocrLine = regexp.MustCompile(`class=['"]ocr_(?:line|caption|header|textfloat)['"][^>]*title=['"]bbox (\d+) (\d+) (\d+) (\d+)([^'"]*)`)
	hocrSize = regexp.MustCompile(`x_size ([0-9.]+)`)
	hocrWord = regexp.MustCompile(`(?s)class=['"]ocrx_word['"][^>]*title=['"]bbox (\d+) (\d+) (\d+) (\d+)[^'"]*['"][^>]*>(.*?)</span>`)
	hocrTags = regexp.MustCompile(`<[^>]*>`)
)

type box struct {
	x0, y0, x1, y1 float64
	text           string
}

// HOCRLines are the lines of an OCRed page, as if printed: each word's
// position in inches, words close together in one run. dpi is the
// image's pixels per inch.
//
//nolint:gocyclo,funlen // long-standing (Lexington's pdfin)
func HOCRLines(page int, hocr string, dpi float64) []Line {
	// the words, each in the line whose box comes before it
	lineAt := hocrLine.FindAllStringSubmatchIndex(hocr, -1)
	// each line's font size, in points: Tesseract's x_size, the line's
	// height (the words' own boxes vary with their letters, too much)
	sizes := make([]float64, len(lineAt)+1)
	tops, bottoms := make([]float64, len(lineAt)), make([]float64, len(lineAt))
	for i, m := range lineAt {
		if sm := hocrSize.FindStringSubmatch(hocr[m[10]:m[11]]); sm != nil {
			v, _ := strconv.ParseFloat(sm[1], 64)
			sizes[i] = v / dpi * 72
		}
		y0, _ := strconv.Atoi(hocr[m[4]:m[5]])
		y1, _ := strconv.Atoi(hocr[m[8]:m[9]])
		tops[i], bottoms[i] = float64(y0)/dpi, float64(y1)/dpi
	}
	var lines [][]box
	var lineSizes []float64
	var apart [][]box // words of a line that stand elsewhere on the page
	var apartSizes []float64
	for _, m := range hocrWord.FindAllStringSubmatchIndex(hocr, -1) {
		n := 0
		for n < len(lineAt) && lineAt[n][0] < m[0] {
			n++
		}
		for len(lines) < n {
			lines = append(lines, nil)
			lineSizes = append(lineSizes, sizes[len(lines)-1])
		}
		text := strings.TrimSpace(html.UnescapeString(hocrTags.ReplaceAllString(hocr[m[10]:m[11]], "")))
		if text == "" {
			continue
		}
		num := func(i int) float64 { v, _ := strconv.Atoi(hocr[m[i]:m[i+1]]); return float64(v) / dpi }
		b := box{num(2), num(4), num(6), num(8), text}
		if n == 0 {
			lines = append(lines, nil)
			lineSizes = append(lineSizes, 0)
			n = 1
		}
		// Tesseract puts what stands in a column of its own in one line,
		// however far apart (the scene numbers in a margin, a page
		// apart): a word off its line's height is a line of its own
		if n <= len(lineAt) {
			top, bottom := tops[n-1], bottoms[n-1]
			if mid := (b.y0 + b.y1) / 2; mid < top || mid > bottom {
				apart = append(apart, []box{b})
				apartSizes = append(apartSizes, sizes[n-1])
				continue
			}
		}
		lines[n-1] = append(lines[n-1], b)
	}
	lines = append(lines, apart...)
	lineSizes = append(lineSizes, apartSizes...)
	var out []Line
	for li, ws := range lines {
		if len(ws) == 0 {
			continue
		}
		sort.Slice(ws, func(i, j int) bool { return ws[i].x0 < ws[j].x0 })
		// a character's width, from the words: a gap of several is
		// another run (a scene number, the second column)
		chars, width := 0, 0.0
		for _, w := range ws {
			chars += len([]rune(w.text))
			width += w.x1 - w.x0
		}
		cw := width / float64(max(chars, 1))
		var runs []Run
		bottom := 0.0
		for _, w := range ws {
			bottom = max(bottom, w.y1)
			if n := len(runs); n > 0 && w.x0-runs[n-1].End < 3*cw {
				runs[n-1].Text += " " + w.text
				runs[n-1].End = w.x1
				continue
			}
			runs = append(runs, Run{X: w.x0, End: w.x1, Text: w.text, Size: lineSizes[li]})
		}
		out = append(out, Line{Page: page, Y: bottom, Runs: runs, OCR: true})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Y < out[j].Y })
	// Tesseract makes lines of their own of what stands apart on one
	// line (scene numbers in the margins, dual dialogue's columns)
	var merged []Line
	for _, l := range out {
		// (a margin's scene number can sit a little off the line)
		if n := len(merged); n > 0 && l.Y-merged[n-1].Y < 0.1 {
			m := &merged[n-1]
			m.Runs = append(m.Runs, l.Runs...)
			sort.SliceStable(m.Runs, func(i, j int) bool { return m.Runs[i].X < m.Runs[j].X })
			m.Y = max(m.Y, l.Y)
			continue
		}
		merged = append(merged, l)
	}
	return merged
}
