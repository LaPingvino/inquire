package cli

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/render"
)

// memoryFlags are render's and convert's PDF writing mode: --stream
// flushes each page as it is finished (bounded memory, no marks kept),
// --resident keeps every page and mark, and neither lets the estimate
// choose against the --memory budget. The PDF is the same bytes.
type memoryFlags struct {
	stream, resident *bool
	memory           *string
}

func addMemoryFlags(c *ctx) memoryFlags {
	return memoryFlags{
		stream:   c.flags.Bool("stream", false, "PDF out: write each page as it is finished, in bounded memory (the same bytes)"),
		resident: c.flags.Bool("resident", false, "PDF out: keep every page and mark in memory (a PNG or a check needs it)"),
		memory:   c.flags.String("memory", "", "PDF out: resident budget the estimate is weighed against (512MB, 2GB, bytes; 0: half the memory available)"),
	}
}

// set reports whether any of the flags was given.
func (m memoryFlags) set() bool { return *m.stream || *m.resident || *m.memory != "" }

// options is the flags as render options (the budget parsed).
func (m memoryFlags) options() (stream, resident bool, memory int64, err error) {
	if *m.stream && *m.resident {
		return false, false, 0, usage("--stream and --resident both given")
	}
	if *m.memory != "" {
		memory, err = parseMemory(*m.memory)
		if err != nil {
			return false, false, 0, usage("--memory: %v", err)
		}
	}
	return *m.stream, *m.resident, memory, nil
}

// parseMemory is a memory size: plain bytes, or a number with KB, MB,
// GB (decimal) or KiB, MiB, GiB; 0 is the default budget.
func parseMemory(s string) (int64, error) {
	orig := s
	s = strings.TrimSpace(s)
	mult := int64(1)
	for _, u := range []struct {
		suffix string
		mult   int64
	}{
		{"KiB", 1 << 10}, {"MiB", 1 << 20}, {"GiB", 1 << 30},
		{"KB", 1000}, {"MB", 1000 * 1000}, {"GB", 1000 * 1000 * 1000},
		{"B", 1},
	} {
		if strings.HasSuffix(s, u.suffix) {
			s, mult = strings.TrimSpace(strings.TrimSuffix(s, u.suffix)), u.mult
			break
		}
	}
	n, err := strconv.ParseFloat(s, 64)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("%q is no size (512MB, 2GB, or bytes)", orig)
	}
	return int64(n * float64(mult)), nil
}

// memoryLine is the one line a PDF render says of how it was written:
// the mode chosen, the estimated resident size, the budget, and the
// process's peak RSS after (what recalibrates the estimate).
func memoryLine(m render.MemoryReport) string {
	return fmt.Sprintf("inquire: pdf %s: estimated resident %s, budget %s, peak RSS %s\n",
		m.Mode, humanBytes(m.Estimated), humanBytes(m.Budget), humanBytes(m.Peak))
}

func humanBytes(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.0f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(n)/(1<<10))
	default:
		return fmt.Sprintf("%d B", n)
	}
}
