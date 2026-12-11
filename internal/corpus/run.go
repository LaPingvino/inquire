package corpus

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/check"
	"github.com/LaPingvino/inquire/model"
)

// Format is one format the harness reads and writes, as the CLI's
// converters and importers provide it.
type Format struct {
	Name  string                                    // the registry's name: "docx", "markdown", "latex"
	Ext   string                                    // ".docx"
	Read  func(path string) (*bundle.Bundle, error) // nil: no reader
	Write func(b *bundle.Bundle, path string) error // nil: no writer
	// NoReadBack says why the reader does not read what the writer
	// writes: the output is checked as written only.
	NoReadBack string
}

// Status is a cell's outcome.
type Status int

// The outcomes of a cell.
const (
	NA    Status = iota // not run: no reader or writer, or the read failed
	Pass                // as expected
	Fail                // failed, and not known to
	Known               // failed, as the manifest says it does
	XPass               // the manifest says it fails, but it passes
)

var statusNames = [...]string{"n/a", "pass", "FAIL", "known", "XPASS"}

func (s Status) String() string { return statusNames[s] }

// Cell is one step of one file: "read", "check", or writing an output
// format (and reading it back, when the format has a reader).
type Cell struct {
	Name   string
	Status Status
	Detail string
}

// Row is one file's cells.
type Row struct {
	Entry *Entry
	Cells []Cell
}

// The text a round trip must keep: the share of the original's words
// found again (recall) and of the read-back words that were in the
// original (precision).
const (
	MinRecall    = 0.99
	MinPrecision = 0.95
)

// Timeout is how long one cell may take ($INQUIRE_CORPUS_TIMEOUT, a Go
// duration, overrides it).
var Timeout = 5 * time.Minute

// Strict makes an XPASS (a known failure that passes) fail the test; set
// by $INQUIRE_CORPUS_STRICT.
var Strict = os.Getenv("INQUIRE_CORPUS_STRICT") != ""

// Verbose ($INQUIRE_CORPUS_VERBOSE) logs every known gap and the whole
// table; otherwise a run says one line, and a failure only its own: the
// logs are read by people and by assistants, and a heap of lines that
// passed or were expected hides the one that matters.
var Verbose = os.Getenv("INQUIRE_CORPUS_VERBOSE") != ""

// short cuts a failure's detail to a readable length.
func short(s string) string {
	const max = 300
	if r := []rune(s); len(r) > max {
		return string(r[:max]) + "…"
	}
	return s
}

func init() {
	if d, err := time.ParseDuration(os.Getenv("INQUIRE_CORPUS_TIMEOUT")); err == nil && d > 0 {
		Timeout = d
	}
}

// guard runs f with a timeout, turning a panic into an error.
func guard(f func() error) error {
	done := make(chan error, 1)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				done <- fmt.Errorf("panic: %v\n%s", r, firstFrames(debug.Stack()))
			}
		}()
		done <- f()
	}()
	select {
	case err := <-done:
		return err
	case <-time.After(Timeout):
		return fmt.Errorf("timed out after %s", Timeout)
	}
}

// firstFrames keeps a stack's first lines inside InQuire, for a short
// report.
func firstFrames(stack []byte) string {
	var keep []string
	for _, l := range strings.Split(string(stack), "\n") {
		if strings.Contains(l, "LaPingvino/inquire/") && !strings.Contains(l, "internal/corpus") {
			keep = append(keep, strings.TrimSpace(l))
			if len(keep) == 6 {
				break
			}
		}
	}
	return strings.Join(keep, "\n")
}

// Run runs every entry through the formats, each file as a parallel
// subtest, and returns the rows in the entries' order. paths are the
// files' places, by entry.
func Run(t *testing.T, entries []*Entry, paths map[*Entry]string, formats []Format) []*Row {
	t.Helper()
	byName := map[string]Format{}
	for _, f := range formats {
		byName[f.Name] = f
	}
	rows := make([]*Row, len(entries))
	var mu sync.Mutex
	t.Run("file", func(t *testing.T) {
		for i, e := range entries {
			t.Run(e.Name, func(t *testing.T) {
				t.Parallel()
				r := runFile(t, e, paths[e], byName[FormatOf(e.Name)], formats)
				mu.Lock()
				rows[i] = r
				mu.Unlock()
			})
		}
	})
	return rows
}

func runFile(t *testing.T, e *Entry, p string, in Format, formats []Format) *Row {
	row := &Row{Entry: e}
	add := func(name string, err error) Status {
		c := judge(t, e, name, err)
		row.Cells = append(row.Cells, c)
		return c.Status
	}
	if in.Read == nil {
		row.Cells = append(row.Cells, Cell{Name: "read", Status: NA, Detail: "no reader for ." + e.Format()})
		return row
	}
	var b *bundle.Bundle
	err := guard(func() (err error) { b, err = in.Read(p); return err })
	if st := add("read", err); st != Pass && st != XPass {
		return row
	}
	add("check", guard(func() error { return structure(b) }))
	add("tree", guard(func() error { return sameTree(b) }))
	add("bundle", guard(func() error { return sameBundles(b, p, in.Name, t.TempDir()) }))
	want := Text(b)
	dir := t.TempDir()
	for _, f := range formats {
		if f.Write == nil {
			continue
		}
		out := filepath.Join(dir, "out"+f.Ext)
		add(f.Name, guard(func() error { return roundTrip(b, want, out, f) }))
	}
	return row
}

// judge turns a cell's error into its status against the manifest.
func judge(t *testing.T, e *Entry, name string, err error) Cell {
	reason, known := e.Known[name]
	switch {
	case err == nil && known:
		msg := fmt.Sprintf("XPASS %s: known to fail (%s) but passes: remove the known entry", name, reason)
		if Strict {
			t.Error(msg)
		} else {
			t.Log(msg)
		}
		return Cell{Name: name, Status: XPass, Detail: reason}
	case err == nil:
		return Cell{Name: name, Status: Pass}
	case known:
		if Verbose {
			t.Logf("known %s: %s (now: %v)", name, reason, oneLine(err))
		}
		return Cell{Name: name, Status: Known, Detail: reason}
	}
	t.Errorf("%s: %s (a known gap? manifest: known.%s = \"why\")", name, short(oneLine(err)), name)
	return Cell{Name: name, Status: Fail, Detail: oneLine(err)}
}

func oneLine(err error) string {
	s, _, _ := strings.Cut(err.Error(), "\n")
	return s
}

// structure checks a document read in: some text, and none of check's
// errors (duplicate ids, notes without text, broken links, missing
// pictures).
func structure(b *bundle.Bundle) error {
	if b == nil || b.Doc == nil {
		return errors.New("no document")
	}
	if len(b.Doc.Blocks) == 0 {
		return errors.New("no blocks: the outline is empty")
	}
	var errs []string
	for _, p := range check.Run(b) {
		if p.Severity == check.Error {
			errs = append(errs, p.String())
		}
	}
	if len(errs) > 0 {
		if len(errs) > 3 {
			errs = append(errs[:3], fmt.Sprintf("and %d more", len(errs)-3))
		}
		return fmt.Errorf("%d check errors: %s", len(errs), strings.Join(errs, "; "))
	}
	return nil
}

// roundTrip writes b as f to out and, when f has a reader, reads it back
// and compares its text with want.
func roundTrip(b *bundle.Bundle, want, out string, f Format) error {
	if err := f.Write(clone(b), out); err != nil {
		return fmt.Errorf("write: %w", err)
	}
	if f.Name == "pdf" {
		head := make([]byte, 5)
		fh, err := os.Open(out)
		if err != nil {
			return err
		}
		defer fh.Close()
		if _, err := fh.Read(head); err != nil || !bytes.Equal(head, []byte("%PDF-")) {
			return errors.New("the output is not a PDF")
		}
	}
	if st, err := os.Stat(out); err != nil || (!st.IsDir() && st.Size() == 0 && want != "") {
		return errors.New("wrote nothing")
	}
	if f.Read == nil || f.NoReadBack != "" {
		return nil
	}
	back, err := f.Read(out)
	if err != nil {
		return fmt.Errorf("read back: %w", err)
	}
	got := Text(back)
	rec, prec, lost, gained := Compare(want, got)
	if rec < MinRecall || prec < MinPrecision {
		return fmt.Errorf("text after the round trip: %.1f%% of the words kept (lost e.g. %q), %.1f%% of the result original (added e.g. %q)",
			100*rec, lost, 100*prec, gained)
	}
	if w, g := Pictures(b), Pictures(back); g < w {
		return fmt.Errorf("pictures after the round trip: %d of %d", g, w)
	}
	return nil
}

// clone copies a bundle's content so a writer cannot change the one the
// next writer gets.
func clone(b *bundle.Bundle) *bundle.Bundle {
	c := *b
	c.Files = make(map[string][]byte, len(b.Files))
	for k, v := range b.Files {
		c.Files[k] = v
	}
	c.Doc = &model.Doc{Blocks: b.Doc.Blocks}
	if b.Content != "" {
		c.Reparse()
	}
	return &c
}

// Summary is the table of the rows: a line an input format, a column a
// cell, each "pass/fail/known" counted over the format's files (n/a
// left out; "-" when nothing ran), then every failing, known and XPASS
// cell.
func Summary(rows []*Row) string {
	var cols []string
	seen := map[string]bool{}
	type key struct{ in, cell string }
	counts := map[key]*[5]int{}
	files := map[string]int{}
	for _, r := range rows {
		if r == nil {
			continue
		}
		files[r.Entry.Format()]++
		for _, c := range r.Cells {
			if !seen[c.Name] {
				seen[c.Name] = true
				cols = append(cols, c.Name)
			}
			k := key{r.Entry.Format(), c.Name}
			if counts[k] == nil {
				counts[k] = &[5]int{}
			}
			counts[k][c.Status]++
		}
	}
	var ins []string
	for in := range files {
		ins = append(ins, in)
	}
	sort.Strings(ins)
	var sb strings.Builder
	fmt.Fprintf(&sb, "%-6s %5s", "in", "files")
	for _, c := range cols {
		fmt.Fprintf(&sb, " %9s", c)
	}
	sb.WriteString("\n")
	for _, in := range ins {
		fmt.Fprintf(&sb, "%-6s %5d", in, files[in])
		for _, c := range cols {
			fmt.Fprintf(&sb, " %9s", countCell(counts[key{in, c}]))
		}
		sb.WriteString("\n")
	}
	sb.WriteString("(cells: pass/fail/known, +N an XPASS; - not run)\n")
	for _, r := range rows {
		if r == nil {
			continue
		}
		for _, c := range r.Cells {
			if c.Status == Fail || c.Status == Known || c.Status == XPass {
				fmt.Fprintf(&sb, "%-5s %s %s: %s\n", c.Status, r.Entry.Name, c.Name, c.Detail)
			}
		}
	}
	return sb.String()
}

func countCell(n *[5]int) string {
	if n == nil || n[Pass]+n[Fail]+n[Known]+n[XPass] == 0 {
		return "-"
	}
	s := fmt.Sprintf("%d/%d/%d", n[Pass], n[Fail], n[Known])
	if n[XPass] > 0 {
		s += fmt.Sprintf("+%d", n[XPass])
	}
	return s
}

// Totals is a run in one line: files, and cells passed, failed, known to
// fail and unexpectedly passing.
func Totals(rows []*Row) string {
	var n [5]int
	files := 0
	for _, r := range rows {
		if r == nil {
			continue
		}
		files++
		for _, c := range r.Cells {
			n[c.Status]++
		}
	}
	s := fmt.Sprintf("%d files: %d passed, %d failed, %d known gaps", files, n[Pass], n[Fail], n[Known])
	if n[XPass] > 0 {
		s += fmt.Sprintf(", %d known gaps now pass", n[XPass])
	}
	return s + " (INQUIRE_CORPUS_VERBOSE=1 for the table)"
}
