package cli

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/check"
	"github.com/LaPingvino/inquire/check/layoutcheck"
	"github.com/LaPingvino/inquire/check/printcheck"
	"github.com/LaPingvino/inquire/render"
)

func init() {
	renderProblems = func(b *bundle.Bundle, s check.Settings) []check.Problem {
		var buf bytes.Buffer
		res, err := render.PDF(b, &buf, render.Options{})
		if err != nil {
			return []check.Problem{{Severity: check.Error, Code: "render_failed", Message: err.Error()}}
		}
		return renderedProblems(b, res, s)
	}
}

// renderedProblems are what check finds in a document as laid out (res).
func renderedProblems(b *bundle.Bundle, res *render.Result, s check.Settings) []check.Problem {
	return slices.Concat(layoutProblems(res), diagramProblems(res), layoutcheck.Run(res, s), printcheck.Run(b, res, s))
}

// diagramProblems are what InqWire found in each diagram block as it
// was laid out, and how each was fitted (docs/DIAGRAMS.md).
func diagramProblems(res *render.Result) []check.Problem {
	var ps []check.Problem
	for _, d := range res.Diagrams {
		ps = append(ps, check.DiagramProblems(d.Drawn, d.Address)...)
	}
	return ps
}

// renderWarnings are the problems render says on its own: the styles'
// and layout's keys it ignores, and what it drew otherwise than asked.
func renderWarnings(b *bundle.Bundle, res *render.Result) []check.Problem {
	ps := check.LayerKeys(b)
	for _, w := range res.Warnings {
		ps = append(ps, check.Problem{Severity: severityOf(w.Code), Code: w.Code, Message: w.Message})
	}
	return ps
}

// severityOf is a code's usual severity (a warning if not known).
func severityOf(code string) string {
	if c, ok := check.Codes[code]; ok {
		return c.Severity
	}
	return check.Warning
}

// layoutProblems are what laying the document out found: slides that
// overflow, fixed frames whose text runs past them.
func layoutProblems(res *render.Result) []check.Problem {
	var ps []check.Problem
	for _, w := range res.Warnings {
		ps = append(ps, check.Problem{Severity: severityOf(w.Code), Code: w.Code, Message: w.Message})
	}
	for _, n := range res.Overflow { // slides only: a document flows on
		ps = append(ps, check.Problem{Severity: check.Warning, Code: "overflow",
			Message: "slide " + strconv.Itoa(slideOf(res.Slides, n)) + ": the text does not fit the body frame and runs onto a page of its own"})
	}
	for _, n := range res.Cut {
		what := "page " + strconv.Itoa(n)
		if len(res.Slides) > 0 {
			what = "slide " + strconv.Itoa(slideOf(res.Slides, n))
		}
		ps = append(ps, check.Problem{Severity: check.Warning, Code: "overflow",
			Message: what + ": the text of a frame is longer than the frame and runs past its foot " +
				"(an anchored frame is cut there unless its layout says clip = false; a running head or foot is not)"})
	}
	return ps
}

// slideOf is the slide page n is part of.
func slideOf(starts []int, n int) int {
	s := 0
	for i, p := range starts {
		if p <= n {
			s = i + 1
		}
	}
	return s
}

func cmdRender(e *Env, c *ctx) error {
	pngPage := c.flags.Int("png", 0, "write page (or slide) N as a PNG instead of the PDF")
	scale := c.flags.Float64("scale", 0, "PNG pixels a point (0: about 1000 pixels wide)")
	final := c.flags.Bool("final", false, "accept tracked changes, leave comments out")
	report := c.flags.Bool("report", false, "say what each page holds: the block it starts with, how full it is")
	fit := c.flags.Int("fit", 0, "fail (exit 1) when the document takes more than N pages (slides: N slides), saying by how much")
	if err := c.parse(1, 1); err != nil {
		return err
	}
	b, err := load(c.args[0])
	if err != nil {
		return err
	}
	var pdfBuf bytes.Buffer
	res, err := render.PDF(b, &pdfBuf, render.Options{Final: *final})
	if err != nil {
		return err
	}
	var fitRes *fitResult
	if *fit > 0 {
		fitRes = fitOf(res, *fit)
	}
	result := map[string]any{"pages": len(res.Drawing.Pages), "words": res.Words}
	if len(res.Slides) > 0 {
		result["slides"] = len(res.Slides)
		result["overflow"] = res.Overflow
	} else {
		result["page_report"] = res.Pages
	}
	if len(res.Cut) > 0 {
		result["cut"] = res.Cut
	}
	if fitRes != nil {
		result["fit"] = fitRes
	}
	out, data, err := renderOutput(c, res, &pdfBuf, *pngPage, *scale)
	if err != nil {
		return err
	}
	var text strings.Builder
	if *pngPage > 0 {
		text.WriteString(out + "\n")
	} else {
		fmt.Fprintf(&text, "%s (%d pages, %d words)\n", out, len(res.Drawing.Pages), res.Words)
	}
	result["out"], result["written"] = out, false
	if c.dryrun {
		text.Reset()
		fmt.Fprintf(&text, "would write %s (%d pages, %d words)\n", out, len(res.Drawing.Pages), res.Words)
	} else {
		if err := os.WriteFile(out, data, 0o644); err != nil {
			return err
		}
		result["written"] = true
	}
	if *report {
		text.WriteString(pageReport(res))
	}
	if fitRes != nil {
		text.WriteString(fitRes.Message + "\n")
	}
	if ps, _ := check.Apply(renderWarnings(b, res), check.SettingsOf(b)); len(ps) > 0 { // [check] ignore keeps them quiet
		result["problems"] = ps
		if !c.json {
			for _, p := range ps {
				fmt.Fprintln(e.Stderr, "inquire:", p)
			}
		}
	}
	if err := c.ok(e, result, text.String()); err != nil {
		return err
	}
	if fitRes != nil && !fitRes.Fits {
		return errProblems
	}
	return nil
}

// renderOutput is where render writes and what: the PDF, or page N as a
// PNG.
func renderOutput(c *ctx, res *render.Result, pdfBuf *bytes.Buffer, pngPage int, scale float64) (string, []byte, error) {
	base := strings.TrimSuffix(filepath.Clean(c.args[0]), filepath.Ext(c.args[0]))
	out := c.out
	if pngPage > 0 {
		n := pngPage
		if len(res.Slides) > 0 { // N is a slide: its first page
			if n > len(res.Slides) {
				return "", nil, fmt.Errorf("no slide %d: the presentation has %d", n, len(res.Slides))
			}
			n = res.Slides[n-1]
		}
		if out == "" {
			out = base + "-" + strconv.Itoa(pngPage) + ".png"
		} else if ext := strings.ToLower(filepath.Ext(out)); ext != ".png" {
			return "", nil, fmt.Errorf("-o %s: --png writes a PNG; name it .png (or leave out --png for the PDF)", out)
		}
		var buf bytes.Buffer
		if err := render.PNG(res, n, scale, &buf); err != nil {
			return "", nil, err
		}
		return out, buf.Bytes(), nil
	}
	if out == "" {
		out = base + ".pdf"
	}
	return out, pdfBuf.Bytes(), nil
}

// pageReport is what each page holds, a line a page.
func pageReport(res *render.Result) string {
	var b strings.Builder
	if len(res.Slides) > 0 {
		for i, p := range res.Slides {
			fmt.Fprintf(&b, "slide %-3d page %d", i+1, p)
			for _, o := range res.Overflow {
				if slideOf(res.Slides, o) == i+1 {
					fmt.Fprintf(&b, "  overflows onto page %d", o+1)
				}
			}
			b.WriteString("\n")
		}
		return b.String()
	}
	for _, p := range res.Pages {
		fmt.Fprintf(&b, "page %-3d", p.N)
		var what []string
		if p.Continues != "" {
			what = append(what, "continues "+p.Continues)
		}
		if p.First != "" {
			what = append(what, "starts "+p.First)
		}
		b.WriteString(" " + strings.Join(what, ", "))
		fmt.Fprintf(&b, "  (text %s, free %s at the foot)\n", lines(p.Used, res.BodyLine), lines(p.Free, res.BodyLine))
	}
	return b.String()
}

// lines is a height in points and in lines of body text.
func lines(pt, line float64) string {
	return fmt.Sprintf("%.0fpt ≈ %.1f lines", pt, pt/line)
}

// fitResult is how a document measures against --fit N.
type fitResult struct {
	Want  int  `json:"want"`
	Pages int  `json:"pages"`
	Fits  bool `json:"fits"`
	// Over is the height of text on the pages past the Nth, Free the room
	// left at the feet of the first N, in points and in body lines
	Over      float64 `json:"over_pt"`
	Free      float64 `json:"free_pt"`
	OverLines float64 `json:"over_lines"`
	FreeLines float64 `json:"free_lines"`
	// CutLines: about how many body lines to cut to fit (at least, if
	// the free room can be used; at most, if it cannot)
	CutLinesMin int    `json:"cut_lines_min"`
	CutLinesMax int    `json:"cut_lines_max"`
	Message     string `json:"message"`
}

// fitOf measures a rendered document against a page budget; a
// presentation's budget is in slides.
func fitOf(res *render.Result, want int) *fitResult {
	f := &fitResult{Want: want, Pages: len(res.Drawing.Pages)}
	if len(res.Slides) > 0 {
		f.Pages = len(res.Slides)
		f.Fits = f.Pages <= want && len(res.Overflow) == 0
		switch {
		case f.Pages > want:
			f.Message = fmt.Sprintf("does not fit: %d slides, %d more than %d", f.Pages, f.Pages-want, want)
		case !f.Fits:
			f.Message = fmt.Sprintf("does not fit: %d slide(s) overflow their body frame", len(res.Overflow))
		default:
			f.Message = fmt.Sprintf("fits: %d of %d slides", f.Pages, want)
		}
		return f
	}
	line := res.BodyLine
	for _, p := range res.Pages {
		if p.N > want {
			f.Over += p.Used
		} else {
			f.Free += p.Free
		}
	}
	f.OverLines, f.FreeLines = math.Round(f.Over/line*10)/10, math.Round(f.Free/line*10)/10
	pl := func(n int, one, many string) string {
		if n == 1 {
			return one
		}
		return many
	}
	if f.Pages <= want {
		f.Fits = true
		f.Message = fmt.Sprintf("fits: %d of %d %s; %s free at the foot of the last", f.Pages, want, pl(want, "page", "pages"),
			lines(res.Pages[len(res.Pages)-1].Free, line))
		return f
	}
	f.CutLinesMax = int(math.Ceil(f.Over/line - 0.05))
	f.CutLinesMin = max(int(math.Ceil((f.Over-f.Free)/line-0.05)), 1)
	extra := f.Pages - want
	f.Message = fmt.Sprintf("does not fit on %d %s: it takes %d; the %d %s past it %s %s of text, "+
		"the first %d %s %s free; cut about %d–%d lines to fit",
		want, pl(want, "page", "pages"), f.Pages, extra, pl(extra, "page", "pages"), pl(extra, "holds", "hold"), lines(f.Over, line),
		want, pl(want, "page has", "pages have"), lines(f.Free, line), f.CutLinesMin, f.CutLinesMax)
	if f.CutLinesMin == f.CutLinesMax {
		f.Message = strings.Replace(f.Message, fmt.Sprintf("%d–%d", f.CutLinesMin, f.CutLinesMax), strconv.Itoa(f.CutLinesMax), 1)
	}
	return f
}
