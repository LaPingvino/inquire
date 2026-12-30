// Package cli is the inquire command (docs/DESIGN.md §11).
package cli

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/check"
	"github.com/LaPingvino/inquire/edit"
	"github.com/LaPingvino/inquire/formats"
	"github.com/LaPingvino/inquire/hostfonts"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/sexpr"
	"github.com/LaPingvino/inquire/style"
	"github.com/LaPingvino/inquire/xliff"
)

// The command line's faces are the host's (hostfonts: Noto Sans
// text, Courier Badi code, Devanagari and Hebrew script faces);
// core embeds none, so the command registers them at startup.
func init() { hostfonts.Register() }

// Env is where a command reads and writes.
type Env struct {
	Stdin          io.Reader
	Stdout, Stderr io.Writer
}

// usageError is a command used wrongly (exit 2).
type usageError struct{ msg string }

func (e usageError) Error() string { return e.msg }

func usage(f string, a ...any) error { return usageError{fmt.Sprintf(f, a...)} }

// problemsFound is check's exit 1 without an error message.
var errProblems = errors.New("problems found")

type command struct {
	name, args, help string
	run              func(e *Env, c *ctx) error
}

var commands []command

func init() {
	commands = []command{
		{"new", "[--slides|--template] PATH", "make a fresh document (folder, .inq or .dj)", cmdNew},
		{"outline", "DOC [ADDRESS] [--inqs]", "every block with its address, kind, style and first words; --inqs: the tree", cmdOutline},
		{"get", "DOC ADDRESS [--section|--depth N|--inqs]", "a block's source text; a heading's whole section; --inqs: its tree", cmdGet},
		{"set", "DOC ADDRESS [--inqs] < text", "replace a block with stdin (its id kept); --inqs: an s-expression tree", cmdSet},
		{"insert", "DOC (--after|--before) ADDRESS [--pin] [--inqs] < text", "add blocks from stdin; --end to append", cmdInsert},
		{"delete", "DOC ADDRESS", "remove a block", cmdDelete},
		{"id", "DOC ADDRESS NEWID", "pin an explicit id on a block", cmdID},
		{"apply", "DOC EDITS", "a batch of steps from a .toml/.json file (- stdin), all or none", cmdApply},
		{"accept", "DOC (ID...|--all)", "accept tracked changes by id (outline lists them); comments go", cmdAccept},
		{"reject", "DOC (ID...|--all)", "reject tracked changes by id; comments go", cmdReject},
		{"styles", "DOC [NAME]", "the resolved styles and where they are used", cmdStyles},
		{"check", "DOC", "problems: ids, styles, assets, fields, links, notes, overflow", cmdCheck},
		{"test", "DOC [--spec spec.toml]", "golden assertions on the laid-out document: pages, text on pages, no empty pages, " +
			"margins, check's problems (docs/CHECKS.md)", cmdTest},
		{"diff", "A B", "block-level differences, keyed by id", cmdDiff},
		{"render", "DOC [-o out.pdf] [--png N] [--report] [--fit N] [--stream|--resident] [--memory 512MB]",
			"PDF (streamed in bounded memory when long), or one page as PNG; a page report; fail past N pages", cmdRender},
		{"convert", "IN [OUT] [--to slides|doc] [--like SAMPLE] [--stream|--resident] [--memory 512MB]",
			"between formats, by extension; a .md ↔ .dj twin without OUT; PDF out streams when long", cmdConvert},
		{"slots", "SAMPLE [--json]", "where a sample's filler is: slots with id, role, capacity, text around", cmdSlots},
		{"merge", "[CONTENT] --like SAMPLE [--data ROWS] [--slots MAP] [--by role|order|place] -o OUT",
			"pour content (and rows) into a sample's slots and fields, the sample's own parts kept", cmdMerge},
	}
}

// ctx is a command's parsed arguments.
type ctx struct {
	args   []string
	json   bool
	dryrun bool
	out    string
	flags  *flag.FlagSet
}

// Main runs the command line; it returns the exit status.
func Main(args []string, e *Env) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		if len(args) > 1 {
			return printTopic(e, args[1])
		}
		printUsage(e.Stdout)
		return 0
	}
	if args[0] == "version" || args[0] == "--version" {
		fmt.Fprintln(e.Stdout, "inquire", Version)
		return 0
	}
	var cmd *command
	for i := range commands {
		if commands[i].name == args[0] {
			cmd = &commands[i]
		}
	}
	if cmd == nil {
		fmt.Fprintf(e.Stderr, "inquire: unknown command %q (inquire help)\n", args[0])
		return 2
	}
	c := &ctx{flags: flag.NewFlagSet(cmd.name, flag.ContinueOnError)}
	c.flags.SetOutput(e.Stderr)
	c.flags.BoolVar(&c.json, "json", false, "machine-readable output")
	c.flags.BoolVar(&c.dryrun, "dryrun", false, "show what would change, write nothing")
	c.flags.StringVar(&c.out, "o", "", "output file")
	err := cmd.run(e, c.withArgs(args[1:]))
	if err == nil {
		return 0
	}
	if errors.Is(err, errProblems) {
		return 1
	}
	var ue usageError
	if errors.As(err, &ue) {
		fmt.Fprintf(e.Stderr, "inquire %s: %s\nusage: inquire %s %s\n", cmd.name, ue.msg, cmd.name, cmd.args)
		return 2
	}
	if c.json {
		code := "failed"
		switch {
		case errors.Is(err, edit.ErrNotFound):
			code = "not_found"
		case errors.Is(err, edit.ErrDuplicateID):
			code = "duplicate_id"
		case errors.Is(err, edit.ErrInvalid):
			code = "invalid_edits"
		}
		je := map[string]any{"code": code, "message": err.Error()}
		var se *edit.StepError
		if errors.As(err, &se) {
			je["step"], je["op"] = se.Step, se.Op
		}
		writeJSON(e.Stdout, map[string]any{"ok": false, "error": je})
	} else {
		fmt.Fprintf(e.Stderr, "inquire %s: %v\n", cmd.name, err)
	}
	return 1
}

// Version is inquire's version: set with -ldflags "-X …/cli.Version=…",
// else the module version go install recorded (v0.2.0, or a pseudo-version
// for main), else the VCS revision of a local build.
var Version = buildVersion()

func buildVersion() string {
	bi, ok := debug.ReadBuildInfo()
	if !ok {
		return "devel"
	}
	if v := bi.Main.Version; v != "" && v != "(devel)" {
		return v
	}
	rev, dirty := "", false
	for _, s := range bi.Settings {
		switch s.Key {
		case "vcs.revision":
			rev = s.Value
		case "vcs.modified":
			dirty = s.Value == "true"
		}
	}
	if rev == "" {
		return "devel"
	}
	if len(rev) > 12 {
		rev = rev[:12]
	}
	if dirty {
		rev += "-dirty"
	}
	return "devel " + rev
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "InQuire: documents and slides as plain text, for assistants.")
	fmt.Fprintln(w, "\nusage: inquire COMMAND ARGS  (DOC: a bundle folder, a .inq zip, a .inqs, .dj or .md file)")
	fmt.Fprintln(w)
	for _, c := range commands {
		fmt.Fprintf(w, "  %-8s %-38s %s\n", c.name, c.args, c.help)
	}
	fmt.Fprintln(w, "\nADDRESS: #id, #heading-id/N (Nth block after it), #/N (Nth from the top);")
	fmt.Fprintln(w, "the # may be left out (a shell takes an unquoted # for a comment). A path goes into")
	fmt.Fprintln(w, "the tree: steps/1/2, /3/1 (every index from 1, or ids; a table's row/cell); inquire help inqs.")
	fmt.Fprintln(w, "Every command takes --json; commands that write take --dryrun (a diff, nothing written).")
	fmt.Fprintln(w, "\nHelp topics: inquire help formats (what convert reads and writes; an imported")
	fmt.Fprintln(w, ".docx/.odt/.pptx/.odp is patched on export, changing only what was edited),")
	fmt.Fprintln(w, "inquire help apply (the batch file of apply, tracked-change ids for accept/reject),")
	fmt.Fprintln(w, "inquire help cite ([@key] citations, a quote's source=, lang=),")
	fmt.Fprintln(w, "inquire help inqs (the s-expression form, .inqs: the tree as a tree; structural paths).")
}

// printTopic prints a help topic.
func printTopic(e *Env, topic string) int {
	switch topic {
	case "formats", "format", "convert":
		printFormats(e.Stdout)
		return 0
	case "apply", "edits", "changes", "accept", "reject":
		fmt.Fprint(e.Stdout, strings.TrimPrefix(applyHelp, "\n"))
		return 0
	case "cite", "citations", "bibliography", "source", "lang", "quotes":
		fmt.Fprint(e.Stdout, strings.TrimPrefix(citeHelp, "\n"))
		return 0
	case "inqs", "sexpr", "tree", "path", "paths":
		fmt.Fprint(e.Stdout, strings.TrimPrefix(inqsHelp, "\n"))
		return 0
	}
	fmt.Fprintf(e.Stderr, "inquire: no help topic %q (topics: formats, apply, cite, inqs)\n", topic)
	return 2
}

// printFormats is the format registry as a table.
func printFormats(w io.Writer) {
	fmt.Fprintln(w, "inquire convert IN OUT picks the formats by extension; a folder, .inq, .inqs, .dj or .md is a bundle")
	fmt.Fprintln(w, "(a .md is the Markdown twin of a .dj: convert FILE.md or FILE.dj alone writes the twin beside it).")
	fmt.Fprintln(w)
	fmt.Fprintf(w, "  %-9s %-4s %-5s %-24s %s\n", "FORMAT", "IN", "OUT", "EXTENSIONS", "")
	for _, f := range formats.All() {
		in, out := "-", "-"
		if f.CanRead() {
			in = "yes"
		}
		if f.CanWrite() {
			out = "yes"
		}
		fmt.Fprintf(w, "  %-9s %-4s %-5s %-24s %s\n", f.Name, in, out, strings.Join(f.Extensions, " "), f.Title)
	}
	fmt.Fprintln(w, "\nconvert --show-changes shows tracked changes and comments instead of accepting them;")
	fmt.Fprintln(w, "convert --portable writes Markdown for GitHub and pandoc instead of the twin.")
}

// withArgs parses flags wherever they stand among the arguments.
func (c *ctx) withArgs(args []string) *ctx {
	c.args = args
	return c
}

// parse defines the command's own flags (by def) and parses them, flags
// anywhere among the arguments; min/max bound the positional arguments.
func (c *ctx) parse(minArgs, maxArgs int) error {
	var flags, pos []string
	for i := 0; i < len(c.args); i++ {
		a := c.args[i]
		if len(a) > 1 && a[0] == '-' && a != "--" {
			name := strings.TrimLeft(a, "-")
			name, _, hasValue := strings.Cut(name, "=")
			flags = append(flags, a)
			f := c.flags.Lookup(name)
			if f == nil {
				return usage("unknown flag %s", a)
			}
			if bf, ok := f.Value.(interface{ IsBoolFlag() bool }); !hasValue && (!ok || !bf.IsBoolFlag()) && i+1 < len(c.args) {
				i++
				flags = append(flags, c.args[i])
			}
			continue
		}
		pos = append(pos, a)
	}
	if err := c.flags.Parse(flags); err != nil {
		return usageError{err.Error()}
	}
	if len(pos) < minArgs || maxArgs >= 0 && len(pos) > maxArgs {
		return usage("want %d to %d arguments, got %d", minArgs, maxArgs, len(pos))
	}
	c.args = pos
	return nil
}

func writeJSON(w io.Writer, v any) {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func (c *ctx) ok(e *Env, result any, text string) error {
	if c.json {
		writeJSON(e.Stdout, map[string]any{"ok": true, "result": result})
		return nil
	}
	fmt.Fprint(e.Stdout, text)
	return nil
}

// save writes an edited bundle, or with --dryrun shows the change.
func (c *ctx) save(e *Env, b *bundle.Bundle) error { return c.saveWith(e, b, nil) }

// saveWith is save with more to say in the JSON result.
func (c *ctx) saveWith(e *Env, b *bundle.Bundle, extra map[string]any) error {
	diff := edit.Unified(b.Original(), b.Content, b.ContentName(), b.ContentName()+" (edited)")
	result := map[string]any{"diff": diff, "written": false}
	for k, v := range extra {
		result[k] = v
	}
	if c.dryrun {
		return c.ok(e, result, diff)
	}
	if err := saveDoc(b); err != nil {
		return err
	}
	result["written"] = true
	if c.json {
		writeJSON(e.Stdout, map[string]any{"ok": true, "result": result})
	} else if ef, ok := extra["effect"].(edit.Effect); ok {
		fmt.Fprint(e.Stdout, ef.String())
	}
	// a new problem the edit made (a duplicate id) is said at once
	for _, p := range check.Run(b) {
		if p.Severity == check.Error && !c.json {
			fmt.Fprintln(e.Stderr, "inquire: after the edit:", p)
		}
	}
	return nil
}

// foreign remembers the documents load read from another format (a .docx,
// an .odt…), by the path they came from, so save writes them back there.
var foreign = map[*bundle.Bundle]formats.Format{}

// writesBack are the formats an edit is saved back into: their writers patch
// the source package (passthrough), so all but the edited parts stay as they
// were. Others (HTML, Markdown, RTF…) would lose what InQuire does not model.
var writesBack = map[string]bool{"docx": true, "odt": true, "pptx": true, "odp": true, "sla": true}

// load opens a document: an InQuire bundle (folder, .inq, .dj or .md), or any
// format the registry reads (outline, get, check… work on a .docx as is).
func load(path string) (*bundle.Bundle, error) {
	if st, err := os.Stat(path); err == nil && !st.IsDir() {
		switch strings.ToLower(filepath.Ext(path)) {
		case "", ".dj", ".inq", ".inqs", ".md", ".markdown": // .md: Djot's Markdown twin, edited in place
		default:
			if f, ok := formats.ForPath(path); ok && f.CanRead() {
				b, err := formats.ReadFile(path, formats.Options{Passthrough: true})
				if err != nil {
					return nil, err
				}
				b.Path = path
				foreign[b] = f
				return b, nil
			}
		}
	}
	return bundle.Load(path)
}

// saveDoc writes a document back where it came from.
func saveDoc(b *bundle.Bundle) error {
	f, ok := foreign[b]
	if !ok {
		return b.Save()
	}
	if !writesBack[f.Name] {
		return fmt.Errorf("%s: an edit cannot be saved back into %s without losing what InQuire does not model; "+
			"convert it first (inquire convert %s %s)",
			b.Path, f.Title, b.Path, strings.TrimSuffix(b.Path, filepath.Ext(b.Path))+".dj")
	}
	return formats.WriteFile(b, b.Path, formats.Options{Passthrough: true})
}

func cmdNew(e *Env, c *ctx) error {
	slides := c.flags.Bool("slides", false, "a presentation")
	template := c.flags.Bool("template", false, "a richer starter: a lead paragraph, a footnote, a field, a quote with its source")
	if err := c.parse(1, 1); err != nil {
		return err
	}
	if *slides && *template {
		return usage("--template is for documents")
	}
	path := c.args[0]
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("%s exists", path)
	}
	kind := "document"
	content := "# Title\n\nText.\n"
	if *slides {
		kind = "slides"
		content = "# Title {master=Title}\n\nSubtitle\n\n## First slide\n\n- a point\n- another\n\n::: notes\nWhat to say.\n:::\n"
	}
	b := bundle.New(kind)
	b.Meta.Title = "Title"
	form := bundle.FormOf(path)
	if form != bundle.Single { // a single file starts bare; its front matter can take [styles.…] tables
		b.StylesTOML = starterStyles
	}
	if *template {
		content = templateContent
		b.StylesTOML = templateStyles
		b.Data = map[string]any{"audience": "the team"}
	}
	b.Content = content
	b.Reparse()
	if err := b.SaveAs(path, form); err != nil {
		return err
	}
	return c.ok(e, map[string]string{"path": path}, "")
}

// starterStyles is a new bundle's styles.toml: nothing set, the common
// changes shown commented.
const starterStyles = `# Styles: InQuire's defaults apply (inquire styles DOC --all lists them);
# a table here overrides one or adds a new style. A block takes a
# paragraph style with {.Name} on the line above it, a span with
# [text]{.Name}. Lengths: pt, cm, mm, in; colours #rrggbb.

# [page]
# paper = "a4"
# margins = "2.5cm"

# [paragraph.Body]
# size = 11
# leading = 1.3
# space-after = "6pt"

# [paragraph.Lead]
# based-on = "Body"
# size = 13
# italic = true

# [paragraph.Quote]
# indent-left = "1cm"
# italic = true

# [character.Term]
# italic = true
# color = "#225588"
`

// templateStyles go with --template's content.
const templateStyles = `# Styles: InQuire's defaults apply (inquire styles DOC --all lists them);
# a table here overrides one or adds a new style.

[paragraph.Lead]
based-on = "Body"
size = 13
italic = true
color = "#334455"
`

// templateContent is --template's starter text.
const templateContent = `# Title {#title}

{.Lead}
A lead paragraph: a sentence or two that says what this document is
about and who it is for.

## First section {#first}

Body text. A footnote is marked like this,[^note] and a field takes its
value from the data: this copy is for {{data.audience}}.

{#first-quote source="A. Writer, An Example Book, p. 12"}
> A quotation, with its source kept beside it.

[^note]: The footnote's text, printed at the foot of the page.
`

func cmdOutline(e *Env, c *ctx) error {
	words := c.flags.Int("words", 10, "words of text shown per block (0: all)")
	inqs := c.flags.Bool("inqs", false, "the document (or the block ADDRESS names) as an s-expression tree")
	if err := c.parse(1, 2); err != nil {
		return err
	}
	b, err := load(c.args[0])
	if err != nil {
		return err
	}
	if *inqs {
		return printInqs(e, c, b)
	}
	es := edit.OutlineOf(b, *words)
	if len(c.args) == 2 { // one section: the heading and what is under it
		t, err := edit.Resolve(b.Doc, c.args[1])
		if err != nil {
			return err
		}
		end := len(es)
		if t.Top.Kind == model.Heading { // a heading: until the next of its level or higher
			for i := t.Index + 1; i < len(b.Doc.Blocks); i++ {
				if bl := b.Doc.Blocks[i]; bl.Kind == t.Top.Kind && bl.Level <= t.Top.Level {
					end = i
					break
				}
			}
		} else {
			end = t.Index + 1
		}
		es = es[t.Index:end]
	}
	return c.ok(e, es, edit.FormatOutline(es))
}

func cmdGet(e *Env, c *ctx) error {
	section := c.flags.Bool("section", false, "a heading with everything under it, in one piece")
	depth := c.flags.Int("depth", -1, "a heading with its section, sub-sections down to N levels deeper (0: its own text only)")
	inqs := c.flags.Bool("inqs", false, "the block as an s-expression tree (.inqs form)")
	if err := c.parse(2, 2); err != nil {
		return err
	}
	b, err := load(c.args[0])
	if err != nil {
		return err
	}
	if *inqs {
		return printInqs(e, c, b)
	}
	if *section || *depth >= 0 {
		sec, serr := edit.GetSection(b, c.args[1], *depth)
		if serr != nil {
			return serr
		}
		if !c.json && len(sec.Omitted) > 0 {
			fmt.Fprintf(e.Stderr, "left out (deeper than --depth): %s\n", strings.Join(sec.Omitted, " "))
		}
		return c.ok(e, sec, sec.Source+"\n")
	}
	src, err := edit.Get(b, c.args[1])
	if errors.Is(err, edit.ErrNotFound) { // a tracked change's id: its markup
		if ch, cerr := edit.FindChange(b, c.args[1]); cerr == nil {
			return c.ok(e, map[string]any{"address": c.args[1], "source": ch.Source, "change": ch}, ch.Source+"\n")
		}
	}
	if err != nil {
		return err
	}
	t, _ := edit.Resolve(b.Doc, c.args[1])
	var changes []edit.TrackedChange
	if t.Block == t.Top {
		addr := edit.Addresses(b.Doc)[t.Index]
		for _, ch := range edit.Changes(b) {
			if ch.Block == addr {
				changes = append(changes, ch)
			}
		}
	}
	if !c.json { // stdout stays the block's source, to edit and set back
		for _, ch := range changes {
			fmt.Fprintf(e.Stderr, "change #%s  %s\n", ch.ID, ch.Summary(8))
		}
	}
	return c.ok(e, map[string]any{"address": c.args[1], "source": src, "changes": changes}, src+"\n")
}

// edited saves an edit made by addresses: what it wrote, removed and
// moved (addresses after the edit) is printed, and an address that named
// its block by place is warned of on stderr ("warnings" in --json).
func (c *ctx) edited(e *Env, b *bundle.Bundle, oldContent string, old *model.Doc, pin bool, addrs ...string) error {
	ef := edit.Affected(oldContent, old, b)
	if pin {
		var err error
		if ef, err = edit.PinWritten(b, oldContent, old); err != nil {
			return err
		}
	}
	extra := map[string]any{"effect": ef}
	var warns []string
	for _, a := range addrs {
		if edit.Positional(a) {
			warns = append(warns, fmt.Sprintf("%s is a positional address: it names another block once blocks before it move;"+
				" pin an id (inquire id DOC %s NAME) to keep it", a, a))
		}
	}
	if len(warns) > 0 {
		extra["warnings"] = warns
		if !c.json {
			for _, w := range warns {
				fmt.Fprintln(e.Stderr, "inquire: warning:", w)
			}
		}
	}
	if c.dryrun && !c.json {
		fmt.Fprint(e.Stderr, ef.String())
	}
	return c.saveWith(e, b, extra)
}

func readStdin(e *Env) (string, error) {
	data, err := io.ReadAll(e.Stdin)
	return string(data), err
}

// printInqs prints the document, or the block c.args[1] names, as an
// s-expression tree.
func printInqs(e *Env, c *ctx, b *bundle.Bundle) error {
	if len(c.args) < 2 {
		text := sexpr.WriteDoc(b.Doc.Blocks)
		return c.ok(e, map[string]any{"inqs": text}, text)
	}
	text, err := edit.GetInqs(b.Doc, c.args[1])
	if err != nil {
		return err
	}
	return c.ok(e, map[string]any{"address": c.args[1], "inqs": text}, text+"\n")
}

// stdinText is stdin's text; with inqs an s-expression tree, given as
// the bundle's text for it.
func stdinText(e *Env, b *bundle.Bundle, inqs bool) (string, error) {
	text, err := readStdin(e)
	if err != nil || !inqs {
		return text, err
	}
	return edit.ReadInqs(b, text)
}

func cmdSet(e *Env, c *ctx) error {
	inqs := c.flags.Bool("inqs", false, "stdin is an s-expression tree (.inqs forms): a whole list, table or frame replaced as a tree")
	if err := c.parse(2, 2); err != nil {
		return err
	}
	b, err := load(c.args[0])
	if err != nil {
		return err
	}
	text, err := stdinText(e, b, *inqs)
	if err != nil {
		return err
	}
	oldC, old := b.Content, b.Doc
	if err := edit.Set(b, c.args[1], text); err != nil {
		return err
	}
	return c.edited(e, b, oldC, old, false, c.args[1])
}

func cmdInsert(e *Env, c *ctx) error {
	after := c.flags.String("after", "", "insert after this address")
	before := c.flags.String("before", "", "insert before this address")
	end := c.flags.Bool("end", false, "append at the end")
	pin := c.flags.Bool("pin", false, "give each new block without an id one made from its text (kind-hash)")
	inqs := c.flags.Bool("inqs", false, "stdin is an s-expression tree (.inqs forms)")
	if err := c.parse(1, 1); err != nil {
		return err
	}
	if (*after == "") == (*before == "") && !*end {
		return usage("give one of --after ADDRESS, --before ADDRESS or --end")
	}
	b, err := load(c.args[0])
	if err != nil {
		return err
	}
	text, err := stdinText(e, b, *inqs)
	if err != nil {
		return err
	}
	oldC, old := b.Content, b.Doc
	at := *after
	switch {
	case *end:
		edit.Append(b, text)
		at = ""
	case *after != "":
		err = edit.Insert(b, *after, text, true)
	default:
		at = *before
		err = edit.Insert(b, *before, text, false)
	}
	if err != nil {
		return err
	}
	return c.edited(e, b, oldC, old, *pin, at)
}

func cmdDelete(e *Env, c *ctx) error {
	if err := c.parse(2, 2); err != nil {
		return err
	}
	b, err := load(c.args[0])
	if err != nil {
		return err
	}
	oldC, old := b.Content, b.Doc
	if err := edit.Delete(b, c.args[1]); err != nil {
		return err
	}
	return c.edited(e, b, oldC, old, false, c.args[1])
}

func cmdID(e *Env, c *ctx) error {
	if err := c.parse(3, 3); err != nil {
		return err
	}
	b, err := load(c.args[0])
	if err != nil {
		return err
	}
	if err := edit.Pin(b, c.args[1], strings.TrimPrefix(c.args[2], "#")); err != nil {
		return err
	}
	return c.save(e, b)
}

func cmdStyles(e *Env, c *ctx) error {
	all := c.flags.Bool("all", false, "list the default styles too, used or not")
	if err := c.parse(1, 2); err != nil {
		return err
	}
	b, err := load(c.args[0])
	if err != nil {
		return err
	}
	used := usedStyles(b)
	type entry struct {
		Family   string      `json:"family"`
		Name     string      `json:"name"`
		Own      bool        `json:"own"`
		Chain    []string    `json:"based_on_chain"`
		Resolved style.Props `json:"resolved"`
		UsedBy   []string    `json:"used_by,omitempty"`
	}
	var out []entry
	var text strings.Builder
	for _, fam := range []string{style.Paragraph, style.Character, style.Table} {
		for _, n := range b.Styles.Names(fam) {
			if len(c.args) == 2 && n != c.args[1] {
				continue
			}
			own := b.Styles.Own[fam][n]
			u := used[fam+"/"+n]
			if !*all && !own && len(u) == 0 && len(c.args) < 2 {
				continue
			}
			en := entry{fam, n, own, b.Styles.Chain(fam, n), b.Styles.Resolve(fam, n), u}
			out = append(out, en)
			fmt.Fprintf(&text, "%s %s", fam, n)
			if len(en.Chain) > 1 {
				fmt.Fprintf(&text, " (based on %s)", strings.Join(en.Chain[1:], " < "))
			}
			if !own {
				text.WriteString(" [default]")
			}
			text.WriteString("\n  " + describe(en.Resolved) + "\n")
			if len(u) > 0 {
				fmt.Fprintf(&text, "  used by: %s\n", strings.Join(u, " "))
			}
		}
	}
	return c.ok(e, out, text.String())
}

func cmdCheck(e *Env, c *ctx) error {
	glossary := c.flags.String("glossary", "", "a translation's terms (TOML: [lang] \"source term\" = \"target term\" or a list): "+
		"warn where it does not use them")
	source := c.flags.String("source", "", "with --glossary: the document DOC is a translation of (an .xlf has both)")
	lang := c.flags.String("lang", "", "with --glossary: the translation's language (default: the file's)")
	strict := c.flags.Bool("strict", false, "warnings fail too (exit 1); over layout.toml's [check] strict")
	raise := c.flags.String("error", "", "codes (comma-separated) that are errors; over [check] error")
	ignore := c.flags.String("ignore", "", "codes (comma-separated) to leave out; over [check] ignore")
	profile := c.flags.String("profile", "", "heavier checks: layout, print, fogra39, fogra47, kdp, ingram, lulu, pt-academic, pt-editora (docs/CHECKS.md); over [check] profile")
	if err := c.parse(1, 1); err != nil {
		return err
	}
	b, err := load(c.args[0])
	if err != nil {
		return err
	}
	set := check.SettingsOf(b)
	c.flags.Visit(func(f *flag.Flag) { // a flag given is over the document's setting
		switch f.Name {
		case "strict":
			set.Strict = *strict
		case "error":
			set.Error = check.SplitCodes(*raise)
		case "ignore":
			set.Ignore = check.SplitCodes(*ignore)
		case "profile":
			set.Profile = *profile
		}
	})
	ps := check.SettingProblems(set)
	ps = append(ps, check.Run(b)...)
	ps = append(ps, renderProblems(b, set)...)
	if *glossary != "" {
		gps, err := glossaryProblems(c.args[0], b, *glossary, *source, *lang)
		if err != nil {
			return err
		}
		ps = append(ps, gps...)
	}
	ps = check.Raise(ps, set)
	ps, bad := check.Apply(ps, set)
	var text strings.Builder
	for _, p := range ps {
		text.WriteString(p.String() + "\n")
	}
	if len(ps) == 0 {
		text.WriteString("ok\n")
	}
	if err := c.ok(e, ps, text.String()); err != nil {
		return err
	}
	if bad {
		return errProblems
	}
	return nil
}

func cmdDiff(e *Env, c *ctx) error {
	textDiff := c.flags.Bool("text", false, "a unified diff of the content text instead")
	if err := c.parse(2, 2); err != nil {
		return err
	}
	a, err := load(c.args[0])
	if err != nil {
		return err
	}
	b, err := load(c.args[1])
	if err != nil {
		return err
	}
	if *textDiff {
		d := edit.Unified(a.Content, b.Content, c.args[0], c.args[1])
		return c.ok(e, d, d)
	}
	cs := edit.Diff(a.Doc, b.Doc)
	return c.ok(e, cs, edit.FormatDiff(cs))
}

const citeHelp = `
Citations are pandoc's: [@key], [@key, p. 12], [see @a; @b], [-@key], and
@key in the text when the bibliography has the key. The works:

  [meta]
  bibliography = "refs.bib"   # BibTeX .bib or CSL-JSON .json beside the document
  csl = "apa"                 # optional: a style by name (apa, ieee, …) or a .csl file

  [data.references.reis1950]  # works written in the document, BibTeX's field names
  type = "book"
  author = ["Reis, Tomas", "Lopes, Ana"]
  title = "Sayings of the Harbour"
  year = 1950

PDF, DOCX, ODT, HTML, EPUB (and FB2, RTF, PPTX, ODP) set them in the style
and add the bibliography (in a ::: {#refs} div, else at the end); Markdown
and LaTeX keep [@key] / \cite and add it too. check warns of unknown keys.

A quote's source goes with it, set under it ("— source", style Attribution,
kept on the page with the quote's last lines):

  {source="Ines Varela, The Lamp and the Road, ch. 2" lang=en}
  > Let every house keep one lamp burning toward the road.

lang= (a BCP 47 tag) on a block or a container is its language: the
PDF's /Lang for screen readers, DOCX w:lang, ODT fo:language, HTML lang.
The source is in the document's language unless source-lang= says another.
`

const applyHelp = `
apply EDITS: steps run in order on the document in memory; if one fails
nothing is written and the error names the step (from 1). TOML:

  [[step]]
  op = "set"                 # set: at + text (the block's new source)
  at = "#intro"
  text = """
  The new first paragraph.
  """

  [[step]]
  op = "insert"              # insert: text + one of after, before, end = true
  after = "#intro"
  text = "Another paragraph."
  pin = true                 # optional: new blocks get an id from their text
  # inqs = true              # optional (set, insert): text is an s-expression tree

  [[step]]
  op = "delete"              # delete: at
  at = "#costs/2"

  [[step]]
  op = "id"                  # id: at + id (pin an explicit id)
  at = "#costs/1"
  id = "cost-note"

  [[step]]
  op = "accept"              # accept, reject: ids = [...] or all = true
  ids = ["c3", "ins-3fa91b"]

JSON: the same steps as a list, or {"steps": [...]}:
  [{"op": "set", "at": "#intro", "text": "New."}, {"op": "delete", "at": "#old"}]

Tracked changes ({++ins++} {--del--} {~~old~>new~~} {>>comment<<}) have ids:
an explicit {#id} right after the change, else kind-hash of its own text
(ins-3fa91b), which other edits leave alone; outline and get show them.

Addresses: each step's result names the blocks it wrote as they were
right after it; a step whose address was positional (#heading/N, #/N,
or a path with an index, steps/1/2) is flagged and warned of, since
blocks inserted before it move it.
`

const inqsHelp = `
The s-expression form (.inqs): the document as a tree, every layer and
file with it, written the same way every time (docs/DESIGN.md §3.8).

  (inqs
    (meta :title "Pilot" :lang "en")
    (doc
      (heading :level 1 (@ :id "top") "Pilot")
      (list :ordered true :start 1 :marker "."
        (item
          (para "Mix " (emph "well") ".")
          (list :ordered true :start 1 :marker "." :number "a"
            (item (para "flour")))))
      (table :align ("" "right") :header true
        (row (cell "Item") (cell "Cost"))))
    (styles :paragraph (map :Lead (map :based-on "Body" :size 13)))
    (assets (asset "assets/logo.png" :type "image/png" (base64 "…"))))

(kind :key value child…): fields first, then (@ :id "x" :class "c"
"key" "value"), then the inlines and child blocks; plain text is a
string; ; starts a comment. A .inqs holds the whole bundle, files
embedded; a .inq is content.inqs and the files; both are the model exactly. A
folder is Djot, and convert says what Djot could not hold.

Paths reach into the tree, as it nests, every index counted from 1:
steps/1/2 (the block #steps, its first child, that one's second), /3/1
(the third top-level block's first child), prices/2/1 (a table's row
and cell). One number after a heading is the Nth block after it
(#intro/2), after the top the Nth block (#/5).

  inquire get DOC steps/1/2 --inqs          the block as a tree
  inquire outline DOC --inqs                the document as a tree
  inquire set DOC steps/1/2 --inqs < tree   replace it as a tree
  inquire convert in.docx out.inqs          the whole bundle in one text
`

func cmdApply(e *Env, c *ctx) error {
	if err := c.parse(2, 2); err != nil {
		return err
	}
	b, err := load(c.args[0])
	if err != nil {
		return err
	}
	var data []byte
	format := ""
	if c.args[1] == "-" {
		data, err = io.ReadAll(e.Stdin)
	} else {
		data, err = os.ReadFile(c.args[1])
		switch strings.ToLower(filepath.Ext(c.args[1])) {
		case ".json":
			format = "json"
		case ".toml":
			format = "toml"
		}
	}
	if err != nil {
		return err
	}
	steps, err := edit.ParseSteps(data, format)
	if err != nil {
		return err
	}
	oldC, old := b.Content, b.Doc
	done, err := edit.Apply(b, steps)
	if err != nil {
		return err
	}
	extra := map[string]any{"steps": done, "effect": edit.Affected(oldC, old, b)}
	var warns []string
	for _, d := range done {
		if d.Positional {
			warns = append(warns, fmt.Sprintf("step %d: %s is a positional address (resolved at that step)", d.Step, d.At))
		}
	}
	if len(warns) > 0 {
		extra["warnings"] = warns
		if !c.json {
			for _, w := range warns {
				fmt.Fprintln(e.Stderr, "inquire: warning:", w)
			}
		}
	}
	return c.saveWith(e, b, extra)
}

func cmdAccept(e *Env, c *ctx) error { return settle(e, c, true) }
func cmdReject(e *Env, c *ctx) error { return settle(e, c, false) }

func settle(e *Env, c *ctx, accept bool) error {
	all := c.flags.Bool("all", false, "every tracked change and comment")
	if err := c.parse(1, -1); err != nil {
		return err
	}
	if *all == (len(c.args) > 1) {
		return usage("give change ids or --all")
	}
	b, err := load(c.args[0])
	if err != nil {
		return err
	}
	var done []edit.TrackedChange
	if *all {
		done = edit.SettleAll(b, accept)
	} else if done, err = edit.Settle(b, c.args[1:], accept); err != nil {
		return err
	}
	return c.saveWith(e, b, map[string]any{"settled": done})
}

// translationLang is the language a translation is in: the one it
// declares, unless that is its source's (a translation whose metadata
// was not changed with it); then the one most of its places are marked
// in, other than the source's; else the declared one.
func translationLang(declared, source string, marked map[string]string) string {
	if declared != "" && declared != source {
		return declared
	}
	n := map[string]int{}
	best := ""
	for _, l := range marked {
		if l == source {
			continue
		}
		n[l]++
		if n[l] > n[best] || n[l] == n[best] && l < best {
			best = l
		}
	}
	if best != "" {
		return best
	}
	return declared
}

// glossaryProblems checks a translation against a glossary: an XLIFF
// file's units, or a document against its --source by place.
func glossaryProblems(path string, b *bundle.Bundle, glossary, source, lang string) ([]check.Problem, error) {
	data, err := os.ReadFile(glossary)
	if err != nil {
		return nil, err
	}
	g, err := check.ParseGlossary(data)
	if err != nil {
		return nil, err
	}
	var pairs []xliff.Pair
	switch ext := strings.ToLower(filepath.Ext(path)); {
	case ext == ".xlf" || ext == ".xliff":
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		f, err := xliff.Parse(raw)
		if err != nil {
			return nil, err
		}
		pairs = f.Pairs()
		if lang == "" {
			lang = f.TrgLang
		}
	case source != "":
		src, err := load(source)
		if err != nil {
			return nil, err
		}
		pairs = xliff.DocPairs(src.Doc, b.Doc)
		marked := xliff.PlaceLangs(b.Doc)
		if lang == "" {
			lang = translationLang(b.Meta.Lang, src.Meta.Lang, marked)
			if lang != "" && lang == src.Meta.Lang {
				return []check.Problem{{Severity: check.Warning, Code: "glossary_language", Message: fmt.Sprintf(
					"the translation says it is in %q, the language of its source: give the language it is in with --lang", lang)}}, nil
			}
		}
		for i, p := range pairs {
			if l := marked[p.ID]; l != "" && l != lang && l == src.Meta.Lang {
				pairs[i].Target = "" // left in the source language: not a translation
			}
		}
	default:
		return nil, usage("check --glossary: give the document it translates with --source (an .xlf file has both)")
	}
	if lang == "" {
		return nil, usage("check --glossary: the translation's language is not known: give --lang")
	}
	cps := make([]check.Pair, len(pairs))
	for i, p := range pairs {
		cps[i] = check.Pair(p)
	}
	return check.GlossaryProblems(g, lang, cps), nil
}
