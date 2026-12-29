package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/check"
	"github.com/LaPingvino/inquire/edit"
	"github.com/LaPingvino/inquire/formats"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/render"
	"github.com/LaPingvino/inquire/style"
)

// usedStyles are the blocks and spans that use each style, by
// "family/name".
func usedStyles(b *bundle.Bundle) map[string][]string {
	used := map[string][]string{}
	add := func(key, addr string) {
		for _, a := range used[key] {
			if a == addr {
				return
			}
		}
		used[key] = append(used[key], addr)
	}
	for i, top := range b.Doc.Blocks {
		addr := addresses(b)[i]
		model.Walk([]*model.Block{top}, func(bl, _ *model.Block) bool {
			at := addr
			if bl != top && bl.ID() != "" {
				at = "#" + bl.ID()
			}
			if s := bl.Attr.Style(); s != "" {
				fam := style.Paragraph
				if bl.Kind == model.Table {
					fam = style.Table
				}
				add(fam+"/"+s, at)
			}
			return true
		})
		model.WalkInlines([]*model.Block{top}, func(in *model.Inline) {
			if s := in.Attr.Style(); s != "" && in.Kind == model.Span {
				add(style.Character+"/"+s, addr)
			}
		})
	}
	return used
}

func describe(p style.Props) string {
	var parts []string
	str := func(k string, v *string) {
		if v != nil {
			parts = append(parts, k+"="+*v)
		}
	}
	num := func(k string, v interface{ Pt() float64 }, set bool) {
		if set {
			parts = append(parts, fmt.Sprintf("%s=%gpt", k, v.Pt()))
		}
	}
	flag := func(k string, v *bool) {
		if v != nil && *v {
			parts = append(parts, k)
		}
	}
	str("font", p.Font)
	if p.Size != nil {
		num("size", *p.Size, true)
	}
	if p.Leading != nil {
		parts = append(parts, fmt.Sprintf("leading=%g", *p.Leading))
	}
	if p.Weight != nil {
		parts = append(parts, fmt.Sprintf("weight=%d", *p.Weight))
	}
	flag("bold", p.Bold)
	flag("italic", p.Italic)
	flag("underline", p.Underline)
	flag("strike", p.Strike)
	if p.LetterSpacing != nil {
		num("letter-spacing", *p.LetterSpacing, true)
	}
	flag("mono", p.Mono)
	str("color", p.Color)
	str("background", p.Background)
	str("align", p.Align)
	if p.SpaceBefore != nil {
		num("space-before", *p.SpaceBefore, true)
	}
	if p.SpaceAfter != nil {
		num("space-after", *p.SpaceAfter, true)
	}
	if p.IndentLeft != nil {
		num("indent-left", *p.IndentLeft, true)
	}
	if p.IndentRight != nil {
		num("indent-right", *p.IndentRight, true)
	}
	if p.IndentFirst != nil {
		num("indent-first", *p.IndentFirst, true)
	}
	flag("keep-with-next", p.KeepWithNext)
	flag("keep-together", p.KeepTogether)
	if p.Widows != nil {
		parts = append(parts, fmt.Sprintf("widows=%d", *p.Widows))
	}
	if p.Orphans != nil {
		parts = append(parts, fmt.Sprintf("orphans=%d", *p.Orphans))
	}
	if p.PageBreakBefore.On() {
		parts = append(parts, "page-break-before="+p.PageBreakBefore.String())
	}
	str("border", p.Border)
	return strings.Join(parts, " ")
}

// renderProblems are what laying the document out finds (slides that
// overflow); filled in by the renderer.
var renderProblems = func(*bundle.Bundle, check.Settings) []check.Problem { return nil }

// formatOptions are the registry's options for convert: its defaults,
// with the office package kept (passthrough) only when out can use it.
func formatOptions(in, out string, show bool) formats.Options {
	return formats.Options{Passthrough: keepsPackage(in, out), ShowChanges: show}
}

// keepsPackage reports whether converting in to out should keep in's
// office package for a patched export: out is the same format (a
// .docx written back as .docx), or a bundle folder, .inq or .inqs that keeps
// it for a later export. Any other output gets the plain reading, with
// no opaque blocks standing for what only the package could write.
func keepsPackage(in, out string) bool {
	fi, okIn := formats.ForPath(in)
	if fo, ok := formats.ForPath(out); okIn && ok && fi.Name == fo.Name {
		return true
	}
	switch strings.ToLower(filepath.Ext(out)) {
	case ".inq", ".inqs", ".xlf", ".xliff": // an XLIFF file's ids are the package's, for merge --like to put it back
		return true
	case "":
		return true // a bundle folder
	}
	return false
}

func cmdConvert(e *Env, c *ctx) error {
	to := c.flags.String("to", "", "slides or doc: re-group the content (DESIGN.md §10)")
	show := c.flags.Bool("show-changes", false, "show tracked changes and comments instead of accepting them")
	portable := c.flags.Bool("portable", false, "Markdown for other tools (GitHub, pandoc), not the twin of .dj")
	like := c.flags.String("like", "", "a sample (.docx, .odt, .pptx) to pour the text into: merge without rows")
	target := c.flags.String("target-lang", "", "XLIFF out: the language it is to be translated into (trgLang)")
	drop := c.flags.String("drop-frames", "", "ODT, DOCX out: leave out the frames of these regions (header,footer,margin; all), "+
		"a running frame in a band counting as that band's: said")
	brailleLang := c.flags.String("braille-lang", "", "BRF out: table language (cs nl en eo de fr es pt ja-tenji); default the document's")
	brailleGrade := c.flags.Int("braille-grade", 1, "BRF out: grade (0/1 uncontracted; German 0 letters, 1 Vollschrift)")
	cells := c.flags.Int("cells", 40, "BRF out: cells a line")
	lines := c.flags.Int("lines", 25, "BRF out: lines a page, the page-number line among them")
	mem := addMemoryFlags(c)
	if err := c.parse(1, 2); err != nil {
		return err
	}
	in := c.args[0]
	var out string
	if len(c.args) == 2 {
		out = c.args[1]
	} else { // the twin beside it: a.md → a.dj, a.dj → a.md
		var err error
		if out, err = twinPath(in); err != nil {
			return err
		}
	}
	stream, resident, memory, err := mem.options()
	if err != nil {
		return err
	}
	if mem.set() && !strings.EqualFold(filepath.Ext(out), ".pdf") {
		return usage("--stream, --resident and --memory are PDF out's: %s is not a PDF", out)
	}
	opt := formatOptions(in, out, *show)
	opt.Stream, opt.Resident, opt.Memory = stream, resident, memory
	opt.Portable = *portable
	opt.TargetLang = *target
	opt.Braille = formats.BrailleOptions{Lang: *brailleLang, Grade: *brailleGrade, Cells: *cells, Lines: *lines}
	if *drop != "" {
		for _, r := range strings.Split(*drop, ",") {
			r = strings.TrimSpace(r)
			if !slices.Contains([]string{"header", "footer", "margin", "all"}, r) {
				return usage("--drop-frames: %q is no region (header, footer, margin, all)", r)
			}
			opt.DropFrames = append(opt.DropFrames, r)
		}
	}
	b, err := formats.ReadFile(in, opt)
	if err != nil {
		return err
	}
	if *to != "" {
		return regroup(e, c, b, *to, out)
	}
	if *like != "" {
		return runMerge(e, c, mergeJob{content: in, like: *like, out: out, b: b, by: "role"})
	}
	return writeOut(e, c, b, out, opt)
}

// writeOut writes b to out in the format of its extension (with
// --dryrun, only says so).
func writeOut(e *Env, c *ctx, b *bundle.Bundle, out string, opt formats.Options) error {
	if !formats.CanWritePath(out) {
		return usage("cannot write %s files (yet)", strings.ToLower(filepath.Ext(out)))
	}
	if c.dryrun {
		return c.ok(e, map[string]any{"out": out, "written": false}, fmt.Sprintf("would write %s\n", out))
	}
	var losses []string
	opt.Warn = func(l string) { losses = append(losses, l) }
	var mem *render.MemoryReport
	opt.MemoryReport = func(m render.MemoryReport) { mem = &m }
	if err := formats.WriteFile(b, out, opt); err != nil {
		return err
	}
	res := map[string]any{"out": out, "written": true}
	if mem != nil {
		fmt.Fprint(e.Stderr, memoryLine(*mem))
		res["memory"] = *mem
	}
	notes := append(slices.Clone(b.Notes), losses...) // what the read could not keep, and the write
	if f := bundle.FormOf(out); formats.IsBundle(out) && f != bundle.Inqs && f != bundle.Zip {
		if d := b.TextLoss(); d != "" { // the text is the source now: what it cannot hold of the tree is lost here
			notes = append(append([]string{}, notes...), "the text cannot hold the document as it is: "+d)
		}
	}
	if len(notes) > 0 { // what the read could not keep: said, never silent
		res["warnings"] = notes
		if !c.json {
			for _, n := range notes {
				fmt.Fprintln(e.Stderr, "inquire: warning:", n)
			}
		}
	}
	return c.ok(e, res, "")
}

// regroup is convert --to slides|doc; set by the slides package.
var regroup = func(e *Env, c *ctx, b *bundle.Bundle, to, out string) error {
	return fmt.Errorf("convert --to %s: not built yet", to)
}

var addressCache = map[*bundle.Bundle][]string{}

func addresses(b *bundle.Bundle) []string {
	if a, ok := addressCache[b]; ok {
		return a
	}
	a := edit.Addresses(b.Doc)
	addressCache[b] = a
	return a
}

// twinPath is the .dj beside a .md or the .md beside a .dj; a twin newer
// than the file (edited since) is not overwritten.
func twinPath(in string) (string, error) {
	ext := strings.ToLower(filepath.Ext(in))
	var to string
	switch ext {
	case ".md", ".markdown":
		to = ".dj"
	case ".dj":
		to = ".md"
	default:
		return "", usage("give OUT: only a .md or .dj has a twin")
	}
	out := strings.TrimSuffix(in, filepath.Ext(in)) + to
	si, err := os.Stat(in)
	if err != nil {
		return "", err
	}
	if so, err := os.Stat(out); err == nil && so.ModTime().After(si.ModTime()) {
		return "", fmt.Errorf("%s is newer than %s (edited since?): give it as OUT to overwrite it", out, in)
	}
	return out, nil
}
