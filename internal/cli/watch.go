//go:build !js

package cli

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/LaPingvino/inquire/check"
	"github.com/LaPingvino/inquire/formats"
	"github.com/LaPingvino/inquire/render"
)

// watch and preview: the CLI side of "any text editor plus InQuire".
// Both poll the file (no cgo, the same on Windows): a change counts once
// the file holds still for one more poll, so a save in several writes
// renders once.

func init() {
	commands = append(commands,
		command{"watch", "DOC [-o out.pdf|out.html] [--png N] [--every 300ms]",
			"render again on every save, a line of report each time (Ctrl+C stops)", cmdWatch},
		command{"preview", "DOC [--addr 127.0.0.1:0]",
			"serve an HTML preview on localhost that reloads itself on save (Ctrl+C stops)", cmdPreview})
}

// stopped is the context a long-running command runs in: until Ctrl+C
// (tests replace it).
var stopped = func() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), os.Interrupt)
}

// pollWait waits for the next poll; false once ctx is done (tests
// replace it, so they do not sleep).
var pollWait = func(ctx context.Context, every time.Duration) bool {
	t := time.NewTimer(every)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

// signature is what a poll compares: the file's size and time, or every
// file's in a bundle folder ("" when it cannot be read).
func signature(path string) string {
	st, err := os.Stat(path)
	if err != nil {
		return ""
	}
	if !st.IsDir() {
		return strconv.FormatInt(st.Size(), 10) + "@" + st.ModTime().String()
	}
	var b strings.Builder
	_ = filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() && strings.HasPrefix(d.Name(), ".") && p != path {
			return filepath.SkipDir
		}
		if info, ierr := d.Info(); ierr == nil && !d.IsDir() {
			fmt.Fprintf(&b, "%s:%d@%s;", p, info.Size(), info.ModTime())
		}
		return nil
	})
	return b.String()
}

// watchLoop polls sig and calls fire after each change, once it holds
// still for a poll; it returns when wait says stop.
func watchLoop(ctx context.Context, sig func() string, wait func(context.Context) bool, fire func()) {
	last := sig()
	pending := ""
	for wait(ctx) {
		s := sig()
		switch {
		case s == last:
		case s != pending:
			pending = s // changed: wait for it to hold still
		default:
			last, pending = s, ""
			fire()
		}
	}
}

// watchReport renders the document to out and is its line of report.
func watchReport(path, out string, png int) string {
	at := time.Now().Format("15:04:05")
	b, err := load(path)
	if err != nil {
		return at + "  " + err.Error()
	}
	var res *render.Result
	var data []byte
	switch {
	case png > 0:
		// resident: a PNG is drawn from the marks
		res, err = render.PDF(b, io.Discard, render.Options{Resident: true})
		if err != nil {
			return at + "  render: " + err.Error()
		}
		n := png
		if len(res.Slides) > 0 && n <= len(res.Slides) {
			n = res.Slides[n-1]
		}
		var buf bytes.Buffer
		if err := render.PNG(res, n, 0, &buf); err != nil {
			return at + "  png: " + err.Error()
		}
		data = buf.Bytes()
	case strings.EqualFold(filepath.Ext(out), ".html"):
		res, err = render.PDF(b, io.Discard, render.Options{})
		if err != nil {
			return at + "  render: " + err.Error()
		}
		if err := formats.WriteFile(b, out, formats.Options{}); err != nil {
			return at + "  " + err.Error()
		}
	default:
		// the PDF streams to a file beside the output, renamed over
		// it once made (cmdRender)
		tmp, terr := os.CreateTemp(filepath.Dir(out), ".inquire-*")
		if terr != nil {
			return at + "  " + terr.Error()
		}
		defer os.Remove(tmp.Name())
		res, err = render.PDF(b, tmp, render.Options{})
		if cerr := tmp.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return at + "  render: " + err.Error()
		}
		if err := os.Chmod(tmp.Name(), 0o644); err != nil {
			return at + "  " + err.Error()
		}
		if err := os.Rename(tmp.Name(), out); err != nil {
			return at + "  " + err.Error()
		}
	}
	if data != nil {
		if err := os.WriteFile(out, data, 0o644); err != nil {
			return at + "  " + err.Error()
		}
	}
	ps := append(check.Run(b), layoutProblems(res)...)
	count := map[string]int{}
	for _, p := range ps {
		count[p.Severity]++
	}
	what := fmt.Sprintf("%d pages", len(res.Drawing.Pages))
	if len(res.Slides) > 0 {
		what = fmt.Sprintf("%d slides", len(res.Slides))
	}
	line := fmt.Sprintf("%s  %s  %s, %d words", at, out, what, res.Words)
	switch {
	case len(ps) == 0:
		line += ", ok"
	default:
		var parts []string
		for _, sev := range []string{check.Error, check.Warning, check.Info} {
			if n := count[sev]; n > 0 {
				parts = append(parts, fmt.Sprintf("%d %s", n, plural(sev, n)))
			}
		}
		line += ", " + strings.Join(parts, " ") + " (first: " + ps[0].String() + ")"
	}
	return line
}

func cmdWatch(e *Env, c *ctx) error {
	png := c.flags.Int("png", 0, "write page (or slide) N as a PNG instead of the PDF")
	every := c.flags.Duration("every", 300*time.Millisecond, "how often to look at the file")
	if err := c.parse(1, 1); err != nil {
		return err
	}
	path := c.args[0]
	if _, err := os.Stat(path); err != nil {
		return err
	}
	out := c.out
	base := strings.TrimSuffix(filepath.Clean(path), filepath.Ext(path))
	switch {
	case out != "" && *png > 0 && !strings.EqualFold(filepath.Ext(out), ".png"):
		return usage("-o %s: --png writes a PNG; name it .png", out)
	case out == "" && *png > 0:
		out = base + "-" + strconv.Itoa(*png) + ".png"
	case out == "":
		out = base + ".pdf"
	}
	ctx, stop := stopped()
	defer stop()
	fmt.Fprintln(e.Stdout, watchReport(path, out, *png))
	watchLoop(ctx, func() string { return signature(path) },
		func(ctx context.Context) bool { return pollWait(ctx, *every) },
		func() { fmt.Fprintln(e.Stdout, watchReport(path, out, *png)) })
	return nil
}
