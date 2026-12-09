package canvas

// A program laying out its own text prints right-to-left text through
// Shaper: composed (Arabic joined, Hebrew's forms), its lines in visual
// order (VisualRuns), each right-to-left run turned around with its marks
// PlacedMark (CellRTL); pdftotext reads it back as written.
