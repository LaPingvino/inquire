package cli

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/LaPingvino/inquire/check"
	"github.com/LaPingvino/inquire/check/spec"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/render"
)

// cmdTest lays a document out and tests it against a spec
// (docs/CHECKS.md, "inquire test"): exit 1 when an assertion fails.
func cmdTest(e *Env, c *ctx) error {
	specPath := c.flags.String("spec", "", "the test file (TOML; default: DOC's name with .test.toml, test.toml in a folder, "+
		"else the defaults: no empty pages, the text inside the margins, no check errors)")
	if err := c.parse(1, 1); err != nil {
		return err
	}
	b, err := load(c.args[0])
	if err != nil {
		return err
	}
	path := *specPath
	if path == "" {
		path = specFor(c.args[0])
	}
	var sp spec.Spec
	if path != "" {
		src, rerr := os.ReadFile(path)
		if rerr != nil {
			return rerr
		}
		if sp, err = spec.Parse(string(src)); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
	}
	set := check.SettingsOf(b)
	if sp.Check.Profile != "" {
		set.Profile = sp.Check.Profile
	}
	// resident: the spec reads what is drawn on each page
	res, err := render.PDF(b, io.Discard, render.Options{Resident: true})
	if err != nil {
		return err
	}
	ps := check.SettingProblems(set)
	ps = append(ps, check.Run(b)...)
	ps = append(ps, renderedProblems(b, res, set)...)
	ps, _ = check.Apply(check.Raise(ps, set), set)
	d := spec.Doc{Res: res, Problems: ps}
	_, _, d.Margins = office.Page(b, b.Styles)
	if b.Layout != nil {
		d.Mirrored, d.Gutter = b.Layout.Page.MirrorMargins, b.Layout.Page.Gutter.Pt()
	}
	outs := spec.Run(d, sp)
	var text strings.Builder
	failed := 0
	for _, o := range outs {
		mark := "ok  "
		if !o.OK {
			mark = "FAIL"
			failed++
		}
		fmt.Fprintf(&text, "%s %s", mark, o.Name)
		if o.Detail != "" {
			fmt.Fprintf(&text, ": %s", o.Detail)
		}
		text.WriteString("\n")
	}
	fmt.Fprintf(&text, "%d passed, %d failed\n", len(outs)-failed, failed)
	if err := c.ok(e, outs, text.String()); err != nil {
		return err
	}
	if failed > 0 {
		return errProblems
	}
	return nil
}

// specFor is a document's own test file, if it has one: guide.dj's
// guide.test.toml, a folder's test.toml; "" none.
func specFor(doc string) string {
	cand := strings.TrimSuffix(doc, filepath.Ext(doc)) + ".test.toml"
	if st, err := os.Stat(doc); err == nil && st.IsDir() {
		cand = filepath.Join(doc, "test.toml")
	}
	if _, err := os.Stat(cand); errors.Is(err, fs.ErrNotExist) || err != nil {
		return ""
	}
	return cand
}
