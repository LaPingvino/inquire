package pdfread

func ln(page int, y float64, runs ...Run) Line { return Line{Page: page, Y: y, Runs: runs} }
func at(x float64, text string) Run {
	return Run{X: x, End: x + 0.1*float64(len([]rune(text))), Text: text}
}
