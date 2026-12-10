package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/LaPingvino/inquire/beamer"
	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/markdown"
	"github.com/LaPingvino/inquire/odp"
	"github.com/LaPingvino/inquire/pptx"
	"github.com/LaPingvino/inquire/slides"
)

// convert's flags for --to slides|doc, set when convert parses its
// arguments.
var slideLevelFlag, maxWordsFlag *int

func init() {
	converters[".pptx"] = pptx.ExportFile
	importers[".pptx"] = pptx.ImportFile
	converters[".odp"] = odp.WriteFile
	converters[".tex"] = beamer.WriteFile
	importers[".md"] = markdown.ImportFile
	importers[".markdown"] = markdown.ImportFile
	importers[".tex"] = beamer.ImportFile
	regroup = regroupSlides
	for i := range commands {
		if commands[i].name != "convert" {
			continue
		}
		run := commands[i].run
		commands[i].args = "IN OUT [--to slides|doc [--slide-level N] [--max-words N]]"
		commands[i].run = func(e *Env, c *ctx) error {
			slideLevelFlag = c.flags.Int("slide-level", 0, "with --to slides: the heading level that starts a slide (0: found)")
			maxWordsFlag = c.flags.Int("max-words", 30, "with --to slides: a longer paragraph moves to the notes")
			return run(e, c)
		}
	}
}

// regroupSlides is convert --to slides|doc (DESIGN.md §10): with
// --dryrun the plan, else the re-grouped document written to out.
func regroupSlides(e *Env, c *ctx, b *bundle.Bundle, to, out string) error {
	var nb *bundle.Bundle
	var plan slides.Plan
	switch to {
	case "slides":
		o := slides.Options{}
		if slideLevelFlag != nil {
			o.SlideLevel, o.MaxWords = *slideLevelFlag, *maxWordsFlag
		}
		nb, plan = slides.ToSlides(b, o)
	case "doc", "document":
		nb, plan = slides.ToDoc(b)
	default:
		return usage("--to takes slides or doc, not %q", to)
	}
	if c.dryrun {
		return c.ok(e, plan, plan.String())
	}
	ext := strings.ToLower(filepath.Ext(out))
	if conv, ok := converters[ext]; ok {
		if err := conv(nb, out); err != nil {
			return err
		}
		return c.ok(e, map[string]any{"out": out, "written": true}, "")
	}
	switch ext {
	case ".dj", ".inq", "":
		if ext == "" {
			if st, err := os.Stat(out); err == nil && !st.IsDir() {
				return fmt.Errorf("%s is a file, not a bundle folder", out)
			}
		}
		if err := nb.SaveAs(out, bundle.FormOf(out)); err != nil {
			return err
		}
		return c.ok(e, map[string]any{"out": out, "written": true}, "")
	}
	return usage("cannot write %s files (yet)", ext)
}
