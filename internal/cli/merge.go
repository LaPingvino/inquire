package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/formats"
	"github.com/LaPingvino/inquire/slots"
	"github.com/LaPingvino/inquire/xliff"
)

// cmdMerge is inquire merge [CONTENT] --like SAMPLE [--data ROWS]
// [--slots map.toml] [--by role|order|place] -o OUT: the content poured
// into the sample (docs/TEMPLATES.md), once, or once a row.
func cmdMerge(e *Env, c *ctx) error {
	like := c.flags.String("like", "", "the sample (a .docx, .odt or .pptx) to pour the content into")
	data := c.flags.String("data", "", "rows for a mail merge: CSV, TSV, TOML or JSON (- standard input)")
	slotMap := c.flags.String("slots", "", "a TOML file: [slots] slot = \"#block\" or text, [like] style = sample style")
	by := c.flags.String("by", "role", "how content goes to slots: role, order, place")
	if err := c.parse(0, 1); err != nil {
		return err
	}
	if *like == "" {
		return usage("merge needs --like SAMPLE")
	}
	var content string
	if len(c.args) == 1 {
		content = c.args[0]
	}
	if content == "" && *data == "" {
		return usage("merge needs CONTENT, --data ROWS, or both")
	}
	return runMerge(e, c, mergeJob{content: content, like: *like, data: *data, slots: *slotMap, by: *by, out: c.out})
}

// mergeJob is one merge's inputs.
type mergeJob struct {
	content, like, data, slots, by, out string
	b                                   *bundle.Bundle // the content already read (convert --like)
}

// mergeResult is what a merge says: per output, its report.
type mergeResult struct {
	Outputs []mergeOutput `json:"outputs"`
	Written bool          `json:"written"`
	Notes   []string      `json:"notes,omitempty"`
	// Place is what filling by place found in the PDF (--by place)
	Place *slots.PlaceReport `json:"place,omitempty"`
}

type mergeOutput struct {
	Out    string            `json:"out"`
	Row    map[string]string `json:"row,omitempty"`
	Report *slots.Report     `json:"report"`
}

func runMerge(e *Env, c *ctx, j mergeJob) error {
	switch {
	case j.out == "":
		return usage("merge needs -o OUT")
	case j.by == "place" && !isPDF(j.content):
		return usage("--by place: CONTENT is the filled PDF of the sample's layout")
	case j.by != "role" && j.by != "order" && j.by != "place":
		return usage("--by %s: role, order or place", j.by)
	}
	if isXLIFF(j.content) {
		return mergeTranslation(e, c, j)
	}
	s, err := readSample(j.like)
	if err != nil {
		return err
	}
	if slots.FormatOf(j.out) != s.Format {
		return usage("%s: a merge into a %s sample writes a %s too", filepath.Base(j.out), filepath.Ext(j.like), s.Format)
	}
	o, err := mergeOptions(j)
	if err != nil {
		return err
	}
	var place *slots.PlaceReport
	switch {
	case j.by == "place":
		ref, rerr := readReference(j.content)
		if rerr != nil {
			return rerr
		}
		j.b, place = slots.FromPDF(s, ref)
		o.By = "role" // each block names its slot
	case j.b == nil && j.content != "":
		if j.b, err = formats.ReadFile(j.content, formatOptions(j.content, j.out, false)); err != nil {
			return err
		}
	}
	rows := []slots.Row{nil}
	if j.data != "" {
		if rows, err = readRows(e, j.data); err != nil {
			return err
		}
		if len(rows) == 0 {
			return usage("%s has no rows", j.data)
		}
	}
	res, err := mergeRows(c, s, j, o, rows)
	if err != nil {
		return err
	}
	res.Place = place
	return c.ok(e, res, placeText(place)+mergeText(res, c.dryrun))
}

func mergeOptions(j mergeJob) (slots.Options, error) {
	o := slots.Options{By: j.by}
	if j.slots != "" {
		d, err := os.ReadFile(j.slots)
		if err != nil {
			return o, err
		}
		if o.Map, err = slots.ReadMap(d); err != nil {
			return o, err
		}
	}
	return o, nil
}

// mergeRows merges once a row: a file a row when the output's name
// holds a {{field}}, else one file, the rows' documents one after
// another.
func mergeRows(c *ctx, s *slots.Sample, j mergeJob, o slots.Options, rows []slots.Row) (mergeResult, error) {
	perRow := j.data != "" && strings.Contains(j.out, "{{")
	res := mergeResult{Written: !c.dryrun}
	var docs [][]byte
	names := map[string]int{}
	for i, row := range rows {
		o.Values = row.Values()
		out, rep, err := slots.Merge(s, j.b, o)
		if errors.Is(err, slots.ErrByPlace) {
			return res, usage("%s", err.Error())
		}
		if err == nil {
			out, err = asDocument(out, j.out)
		}
		if err != nil {
			return res, err
		}
		name := j.out
		if perRow {
			name = slots.OutName(j.out, row, i+1)
			if n, ok := names[name]; ok {
				return res, usage("rows %d and %d both make %s: add {{row}} to -o, or a field that differs", n, i+1, name)
			}
			names[name] = i + 1
		}
		res.Outputs = append(res.Outputs, mergeOutput{Out: name, Row: row, Report: rep})
		switch {
		case !perRow && len(rows) > 1:
			docs = append(docs, out)
		case !c.dryrun:
			if err := os.WriteFile(name, out, 0o644); err != nil {
				return res, err
			}
		}
	}
	if len(docs) == 0 {
		return res, nil
	}
	all, notes, err := slots.Combine(docs)
	if err != nil {
		return res, err
	}
	res.Notes = notes
	if !c.dryrun {
		err = os.WriteFile(j.out, all, 0o644)
	}
	return res, err
}

// asDocument is a merge's package as a document when out names one
// (from a template sample: .dotx to .docx).
func asDocument(data []byte, out string) ([]byte, error) {
	switch strings.ToLower(filepath.Ext(out)) {
	case ".dotx", ".dotm", ".ott", ".potx":
		return data, nil
	}
	return slots.AsDocument(data)
}

func readRows(e *Env, name string) ([]slots.Row, error) {
	var d []byte
	var err error
	if name == "-" {
		d, err = io.ReadAll(e.Stdin)
	} else {
		d, err = os.ReadFile(name)
	}
	if err != nil {
		return nil, err
	}
	if name == "-" {
		name = ""
	}
	return slots.ReadRows(d, name)
}

// mergeText is a merge's report as lines.
func mergeText(res mergeResult, dry bool) string {
	var b strings.Builder
	for _, o := range res.Outputs {
		verb := "wrote"
		if dry {
			verb = "would write"
		}
		fmt.Fprintf(&b, "%s %s (%s)\n", verb, o.Out, o.Report.Mode)
		reportText(&b, o.Report)
		if len(res.Outputs) > 3 {
			b.WriteString("  (the other rows: --json)\n")
			break
		}
	}
	for _, n := range res.Notes {
		fmt.Fprintf(&b, "note: %s\n", n)
	}
	return b.String()
}

func reportText(b *strings.Builder, r *slots.Report) {
	for _, w := range r.Warnings {
		fmt.Fprintf(b, "  warning: %s\n", w)
	}
	for _, p := range r.Placed {
		fmt.Fprintf(b, "  %-12s %-9s ← %s (%d words", p.Slot, p.Role, strings.Join(p.From, ", "), p.Words)
		switch {
		case p.Over:
			fmt.Fprintf(b, "; holds ~%d: too long", p.Capacity)
		case p.Capacity > 0:
			fmt.Fprintf(b, "; holds ~%d", p.Capacity)
		case p.Longer:
			fmt.Fprintf(b, "; ~%d %s where the sample's took %d: longer than the sample's", p.Lines, plural("line", p.Lines),
				p.SampleLines)
		}
		if p.Appended {
			b.WriteString("; with content that had no slot of its own")
		}
		b.WriteString(")\n")
	}
	for _, l := range r.Left {
		fmt.Fprintf(b, "  filler left: %s\n", l)
	}
	for _, h := range r.Homeless {
		fmt.Fprintf(b, "  nowhere to go: %s\n", h)
	}
	seen := map[string]bool{}
	for _, f := range r.Fields {
		k := f.Kind + f.Name + f.Part
		if seen[k] {
			continue
		}
		seen[k] = true
		switch {
		case f.Kind == "if" && f.Filled:
			fmt.Fprintf(b, "  {{#if %s}} in %s: its text kept\n", f.Name, f.Part)
		case f.Kind == "if":
			fmt.Fprintf(b, "  {{#if %s}} in %s: its text left out\n", f.Name, f.Part)
		case f.Filled:
			fmt.Fprintf(b, "  field %s%s in %s: %q\n", f.Name, written(f.Text), f.Part, f.Value)
		default:
			fmt.Fprintf(b, "  field %s%s in %s: no value: kept\n", f.Name, written(f.Text), f.Part)
		}
	}
	for _, s := range r.Styles {
		fmt.Fprintf(b, "  style %s\n", s)
	}
	fmt.Fprintf(b, "  changed: %s\n", strings.Join(r.Changed, ", "))
	for _, n := range r.Notes {
		fmt.Fprintf(b, "  note: %s\n", n)
	}
}

// mergeKind is what a translation merged into path is written as: an
// InQuire bundle in any of its shapes (the same model and package), else
// a file of path's format; kind "" none.
func mergeKind(path string) (kind, what string) {
	if formats.IsBundle(path) {
		return "bundle", "an InQuire bundle (a folder, .inq, .dj or .md)"
	}
	if f, ok := formats.ForPath(path); ok && f.CanRead() && f.CanWrite() {
		return f.Name, "a " + strings.ToLower(filepath.Ext(path)) + " file"
	}
	return "", ""
}

// plural is s for n of it: "line", "lines".
func plural(s string, n int) string {
	if n == 1 {
		return s
	}
	return s + "s"
}

// written is how a placeholder is written, when not as {{name}}.
func written(text string) string {
	if text == "" {
		return ""
	}
	return " (" + text + ")"
}

func isXLIFF(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return ext == ".xlf" || ext == ".xliff"
}

// mergeTranslation is merge book.xlf --like book.docx: the XLIFF file's
// translations put back by id into the document it was made from, read
// the same way (with its package), so everything but the translated
// text stays the sample's.
func mergeTranslation(e *Env, c *ctx, j mergeJob) error {
	if j.data != "" || j.slots != "" || j.by != "role" {
		return usage("merge FILE.xlf --like SAMPLE: --data, --slots and --by do not apply to a translation")
	}
	in, what := mergeKind(j.like)
	if in == "" {
		return usage("%s: a translation is merged into a document InQuire reads and writes back", filepath.Base(j.like))
	}
	if out, _ := mergeKind(j.out); in != out {
		return usage("%s: a translation merged into %s is written as %s too", filepath.Base(j.out), filepath.Base(j.like), what)
	}
	raw, err := os.ReadFile(j.content)
	if err != nil {
		return err
	}
	f, err := xliff.Parse(raw)
	if err != nil {
		return err
	}
	opt := formats.Options{Passthrough: true}
	b, err := formats.ReadFile(j.like, opt)
	if err != nil {
		return err
	}
	rep := xliff.Apply(b, f)
	if !c.dryrun {
		if err := formats.WriteFile(b, j.out, opt); err != nil {
			return err
		}
	}
	var t strings.Builder
	verb := "wrote"
	if c.dryrun {
		verb = "would write"
	}
	fmt.Fprintf(&t, "%s %s: %d places translated", verb, j.out, len(rep.Translated))
	if rep.TrgLang != "" {
		fmt.Fprintf(&t, " into %s", rep.TrgLang)
	}
	t.WriteString("\n")
	list := func(what string, ids []string) {
		if len(ids) > 0 {
			fmt.Fprintf(&t, "  %s (%d): %s\n", what, len(ids), strings.Join(ids, " "))
		}
	}
	list("not translated, kept in the source language", rep.Untranslated)
	list("quotations still to get their authorised translation", rep.Quotations)
	list("targets ignored: a quotation from a published source takes its authorised translation, not a new one", rep.Ignored)
	list("in the file but not in the document (another version?)", rep.Unknown)
	list("in the document but not in the file", rep.Missing)
	return c.ok(e, map[string]any{"out": j.out, "written": !c.dryrun, "report": rep}, t.String())
}

func isPDF(path string) bool { return strings.EqualFold(filepath.Ext(path), ".pdf") }

// placeText is what --by place found, as lines ("" without it).
func placeText(r *slots.PlaceReport) string {
	if r == nil {
		return ""
	}
	var b strings.Builder
	b.WriteString("from the PDF, by place:\n")
	if u, d, pics := r.Lost(); u+d+pics > 0 {
		var what []string
		if u > 0 {
			what = append(what, fmt.Sprintf("%d %s in no slot", u, plural("line", u)))
		}
		if d > 0 {
			what = append(what, fmt.Sprintf("%d %s dropped where the sample's own text stands", d, plural("line", d)))
		}
		if pics > 0 {
			what = append(what, fmt.Sprintf("%d %s in no slot", pics, plural("picture", pics)))
		}
		fmt.Fprintf(&b, "  warning: not in the result: %s (each listed below)\n", strings.Join(what, ", "))
	}
	for _, m := range r.Matched {
		fmt.Fprintf(&b, "  %-12s ← %d %s, %d words (page %s)\n", m.Slot, m.Lines, plural("line", m.Lines), m.Words, ints(m.Pages))
	}
	list := func(what string, xs []string) {
		for _, x := range xs {
			fmt.Fprintf(&b, "  %s: %s\n", what, x)
		}
	}
	list("no PDF text for slot", r.Empty)
	list("in no slot", r.Unplaced)
	list("dropped, not in the result", r.Dropped)
	list("the sample's own text", r.Own)
	list("running head or foot, not a slot", r.Running)
	list("note", r.Notes)
	return b.String()
}

func ints(xs []int) string {
	var s []string
	for _, x := range xs {
		s = append(s, fmt.Sprint(x))
	}
	return strings.Join(s, ",")
}
