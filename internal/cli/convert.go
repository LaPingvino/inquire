package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/check"
	"github.com/LaPingvino/inquire/edit"
	"github.com/LaPingvino/inquire/model"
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
	flag("bold", p.Bold)
	flag("italic", p.Italic)
	flag("underline", p.Underline)
	flag("strike", p.Strike)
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
	flag("page-break-before", p.PageBreakBefore)
	str("border", p.Border)
	return strings.Join(parts, " ")
}

// renderProblems are what laying the document out finds (slides that
// overflow); filled in by the renderer.
var renderProblems = func(*bundle.Bundle) []check.Problem { return nil }

func cmdRender(e *Env, c *ctx) error {
	return fmt.Errorf("render: not built yet")
}

// converters write a bundle in a format, by the output's extension.
var converters = map[string]func(b *bundle.Bundle, out string) error{}

// importers read a format into a bundle, by the input's extension.
var importers = map[string]func(in string) (*bundle.Bundle, error){}

func cmdConvert(e *Env, c *ctx) error {
	to := c.flags.String("to", "", "slides or doc: re-group the content (DESIGN.md §10)")
	if err := c.parse(2, 2); err != nil {
		return err
	}
	in, out := c.args[0], c.args[1]
	var b *bundle.Bundle
	var err error
	if imp, ok := importers[strings.ToLower(filepath.Ext(in))]; ok {
		b, err = imp(in)
	} else {
		b, err = load(in)
	}
	if err != nil {
		return err
	}
	if *to != "" {
		return regroup(e, c, b, *to, out)
	}
	ext := strings.ToLower(filepath.Ext(out))
	if conv, ok := converters[ext]; ok {
		if c.dryrun {
			return c.ok(e, map[string]any{"out": out, "written": false}, fmt.Sprintf("would write %s\n", out))
		}
		if err := conv(b, out); err != nil {
			return err
		}
		return c.ok(e, map[string]any{"out": out, "written": true}, "")
	}
	switch ext {
	case ".dj", ".inq", "":
		if c.dryrun {
			return c.ok(e, map[string]any{"out": out, "written": false}, fmt.Sprintf("would write %s\n", out))
		}
		if ext == "" {
			if st, err := os.Stat(out); err == nil && !st.IsDir() {
				return fmt.Errorf("%s is a file, not a bundle folder", out)
			}
		}
		if err := b.SaveAs(out, bundle.FormOf(out)); err != nil {
			return err
		}
		return c.ok(e, map[string]any{"out": out, "written": true}, "")
	}
	return usage("cannot write %s files (yet)", ext)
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
