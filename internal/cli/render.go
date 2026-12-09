package cli

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/check"
	"github.com/LaPingvino/inquire/render"
)

func init() {
	converters[".pdf"] = func(b *bundle.Bundle, out string) error {
		var buf bytes.Buffer
		if _, err := render.PDF(b, &buf, render.Options{}); err != nil {
			return err
		}
		return os.WriteFile(out, buf.Bytes(), 0o644)
	}
	renderProblems = func(b *bundle.Bundle) []check.Problem {
		var buf bytes.Buffer
		res, err := render.PDF(b, &buf, render.Options{})
		if err != nil {
			return []check.Problem{{Severity: check.Error, Code: "render_failed", Message: err.Error()}}
		}
		var ps []check.Problem
		for _, n := range res.Overflow {
			what := "page " + strconv.Itoa(n)
			if len(res.Slides) > 0 {
				what = "slide " + strconv.Itoa(slideOf(res.Slides, n))
			}
			ps = append(ps, check.Problem{Severity: check.Warning, Code: "overflow",
				Message: what + ": the text does not fit its frames and runs onto the next page"})
		}
		return ps
	}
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
	base := strings.TrimSuffix(filepath.Clean(c.args[0]), filepath.Ext(c.args[0]))
	if *pngPage > 0 {
		n := *pngPage
		if len(res.Slides) > 0 { // N is a slide: its first page
			if n > len(res.Slides) {
				return fmt.Errorf("no slide %d: the presentation has %d", n, len(res.Slides))
			}
			n = res.Slides[n-1]
		}
		out := c.out
		if out == "" {
			out = base + "-" + strconv.Itoa(*pngPage) + ".png"
		}
		var buf bytes.Buffer
		if err := render.PNG(res, n, *scale, &buf); err != nil {
			return err
		}
		if c.dryrun {
			return c.ok(e, map[string]any{"out": out, "written": false}, "would write "+out+"\n")
		}
		if err := os.WriteFile(out, buf.Bytes(), 0o644); err != nil {
			return err
		}
		return c.ok(e, map[string]any{"out": out, "pages": len(res.Drawing.Pages)}, out+"\n")
	}
	out := c.out
	if out == "" {
		out = base + ".pdf"
	}
	if c.dryrun {
		return c.ok(e, map[string]any{"out": out, "written": false, "pages": len(res.Drawing.Pages)},
			fmt.Sprintf("would write %s (%d pages)\n", out, len(res.Drawing.Pages)))
	}
	if err := os.WriteFile(out, pdfBuf.Bytes(), 0o644); err != nil {
		return err
	}
	return c.ok(e, map[string]any{"out": out, "pages": len(res.Drawing.Pages), "overflow": res.Overflow},
		fmt.Sprintf("%s (%d pages)\n", out, len(res.Drawing.Pages)))
}
