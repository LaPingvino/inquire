package render

import (
	"os"
	"runtime"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/model"
)

// Streaming or resident, chosen before laying out: a resident render
// keeps every page's content and every mark drawn (Result.Drawing),
// so its memory grows with the document's words; a streaming render
// flushes each page as it is finished and records no marks, so its
// memory is bounded by the model and lowered trees, the structure
// index, the fonts and pictures, the notes, and one page (typeset's
// PDFOptions.Stream). The PDF is the same bytes either way.
//
// The estimator is deliberately crude and says so: a process
// baseline, a calibrated cost a word, and an allowance a picture,
// against a budget from the memory available. It only has to tell a
// book that fits from one that would be killed; the report (Result.
// Memory) carries the estimate, the budget, the mode and the process's
// peak RSS after, so the constant can be recalibrated from real runs.

// residentBaseline is a render process's memory before the document's
// words: the binary, the embedded fonts, the system fonts read, the
// model tree of a small document.
const residentBaseline = 96 << 20

// residentBytesPerWord is what a word of the document costs a
// resident render at its peak, over the baseline: the lowered spans,
// the line breaking, the page content, the recorded marks, the
// structure index and the lines and boxes kept, with the garbage
// collector's headroom over them.
//
// Calibrated 2026-12-29 on this machine, whole-process peak RSS of
// `inquire render --resident` on books of short prayers: 3 words
// 83 MB, 15,675 words (85 pages) 144 MB, 62,328 words (336 pages)
// 189 MB (195 MB in the run before). No line fits all three — the
// fixed costs land early — so the constant is the compromise that
// errs towards streaming at book scale, where the choice matters:
// baseline + words × 1,600 predicts 121 MB at the quarter book
// (under its 144), 196 MB at the whole one (its 189–195), and about
// 0.9 GB for a 502,000-word volume. Erring towards streaming costs
// only the recorded marks; erring the other way costs the render.
// The report line (Result.Memory) carries estimate against peak, so
// this can be recalibrated from real runs.
const residentBytesPerWord = 1600

// residentBytesPerPicture is a picture's allowance over its file's
// bytes twice over (the decoded picture a resident drawing keeps and
// the samples the PDF holds): a picture's pixels are not known until
// it is read, so the file is the proxy.
const residentBytesPerPicture = 2 << 20

// MemoryReport is how a render was written and what it was expected
// to cost: the mode chosen ("resident" or "streaming"), the estimated
// resident size and the budget it was weighed against (bytes), the
// words and pictures counted, and the process's peak RSS after the
// render (bytes, the whole process's peak so far, not the render's
// alone: a long-lived caller reads it as a ceiling).
type MemoryReport struct {
	Mode      string `json:"mode"`
	Estimated int64  `json:"estimated_bytes"`
	Budget    int64  `json:"budget_bytes"`
	Words     int    `json:"words"`
	Pictures  int    `json:"pictures"`
	Peak      int64  `json:"peak_rss_bytes"`
}

// estimate is the document counted for the estimator: its words (as
// printed, near enough: every text inline's fields), its pictures,
// and the resident size they predict.
type estimate struct {
	words, pictures int
	bytes           int64
}

func estimateOf(b *bundle.Bundle) estimate {
	var e estimate
	e.bytes = residentBaseline
	model.WalkInlines(b.Doc.Blocks, func(in *model.Inline) {
		switch in.Kind {
		case model.Image:
			e.pictures++
			e.bytes += residentBytesPerPicture + 2*int64(len(b.Files[in.URL]))
		default:
			e.words += countWords(in.Text)
		}
	})
	// a code block's text and a table's are words too (WalkInlines
	// has the cells; code is a block's Text)
	model.Walk(b.Doc.Blocks, func(bl, _ *model.Block) bool {
		if bl.Kind == model.Code {
			e.words += countWords(bl.Text)
		}
		return true
	})
	e.bytes += int64(e.words) * residentBytesPerWord
	return e
}

// countWords is the fields of s, counted without making them.
func countWords(s string) int {
	n, in := 0, false
	for _, r := range s {
		if r == ' ' || r == '\t' || r == '\n' || r == '\r' {
			in = false
		} else if !in {
			in, n = true, n+1
		}
	}
	return n
}

// defaultBudget is the resident budget when Options.Memory does not
// say: half the memory available, at least 256 MB (a small document
// is never streamed for want of a reading) and at most 2 GB (past
// that the recorded marks are not worth the risk to the machine).
// Where the available memory cannot be read, 512 MB.
func defaultBudget() int64 {
	avail := memAvailable()
	if avail <= 0 {
		return 512 << 20
	}
	return min(max(avail/2, 256<<20), 2<<30)
}

// memAvailable is the memory available to start new work in, from
// /proc/meminfo (Linux); 0 where it cannot be read.
func memAvailable() int64 {
	data, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0
	}
	for _, line := range strings.Split(string(data), "\n") {
		if rest, ok := strings.CutPrefix(line, "MemAvailable:"); ok {
			fields := strings.Fields(rest)
			if len(fields) > 0 {
				kb, err := strconv.ParseInt(fields[0], 10, 64)
				if err == nil {
					return kb << 10
				}
			}
		}
	}
	return 0
}

// peakRSS is the process's peak resident set size so far, from
// /proc/self/status (Linux); elsewhere the memory the Go runtime has
// taken from the system, a ceiling of the same kind.
func peakRSS() int64 {
	if data, err := os.ReadFile("/proc/self/status"); err == nil {
		for _, line := range strings.Split(string(data), "\n") {
			if rest, ok := strings.CutPrefix(line, "VmHWM:"); ok {
				fields := strings.Fields(rest)
				if len(fields) > 0 {
					if kb, err := strconv.ParseInt(fields[0], 10, 64); err == nil {
						return kb << 10
					}
				}
			}
		}
	}
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return int64(m.Sys)
}
