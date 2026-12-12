package spec

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/check"
	"github.com/LaPingvino/inquire/render"
	"github.com/LaPingvino/inquire/units"
)

func doc(t *testing.T, src string) Doc {
	t.Helper()
	b, err := bundle.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	res, err := render.PDF(b, &bytes.Buffer{}, render.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return Doc{Res: res, Margins: units.Box{72, 72, 72, 72}}
}

func failed(os []Outcome) string {
	var out []string
	for _, o := range os {
		if !o.OK {
			out = append(out, o.Name+": "+o.Detail)
		}
	}
	return strings.Join(out, "\n")
}

const guide = `+++
[layout.page]
paper = "a5"
margins = "72pt"
+++
# Lisbon by train

Lorem ipsum.

{.PageBreak}
## Single tickets

Trafaria €1.50, Cacilhas €1.40, and a phrase that runs on long enough that it has to wrap over the end of its line.
`

func TestSpec(t *testing.T) {
	d := doc(t, guide)
	sp, err := Parse(`
pages = "2"
[[text]]
page = 1
contains = ["Lisbon by train"]
lacks = ["Single tickets"]
[[text]]
page = "last"
contains = ["Cacilhas €1.40", "that it has to wrap over"]
[[text]]
contains = ["Trafaria"]
`)
	if err != nil {
		t.Fatal(err)
	}
	if f := failed(Run(d, sp)); f != "" {
		t.Errorf("failed:\n%s", f)
	}
	sp, _ = Parse(`
pages = "3-"
[[text]]
page = 1
contains = ["Single tickets", "Nowhere"]
`)
	got := failed(Run(d, sp))
	for _, want := range []string{"pages 3-: 2 pages", `"Single tickets" on page 1: it is on page 2`, `"Nowhere" on page 1: not in the document`} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
}

func TestSpecParse(t *testing.T) {
	for _, bad := range []string{`pages = "x"`, `pages = "5-3"`, `nonesuch = 1`, "[check]\nfail-on = \"loud\"", "[[text]]\npage = \"first\""} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("%s: no error", bad)
		}
	}
}

// A page with nothing in its text fails, one left blank on purpose
// passes; the text past the margins fails.
func TestEmptyAndMargins(t *testing.T) {
	d := doc(t, guide)
	d.Res.Pages = append(d.Res.Pages, render.Page{N: 3}, render.Page{N: 4})
	d.Res.Blank = []int{4}
	if got := failed(Run(d, Spec{})); !strings.Contains(got, "no empty pages: empty: page 3") || strings.Contains(got, "4") {
		t.Errorf("got\n%s", got)
	}
	d = doc(t, guide)
	for i := range d.Res.Lines { // a text area narrower than the text was laid out in
		d.Res.Lines[i].Area[2] -= 128
	}
	if got := failed(Run(d, Spec{})); !strings.Contains(got, "text inside the margins: page 1") {
		t.Errorf("got\n%s", got)
	}
	no := false
	if got := failed(Run(d, Spec{Margins: &no})); got != "" {
		t.Errorf("margins = false: %s", got)
	}
}

// Check's problems fail by severity, deny and allow.
func TestSpecProblems(t *testing.T) {
	d := doc(t, guide)
	d.Problems = []check.Problem{{Severity: check.Warning, Code: "sparse_page", Page: 1}, {Severity: check.Info, Code: "font_stand_in"}}
	if got := failed(Run(d, Spec{})); got != "" {
		t.Errorf("fail-on error: %s", got)
	}
	if got := failed(Run(d, Spec{Check: Check{FailOn: check.Warning}})); !strings.Contains(got, "sparse_page") {
		t.Errorf("fail-on warning: %s", got)
	}
	if got := failed(Run(d, Spec{Check: Check{FailOn: check.Warning, Allow: []string{"sparse_page"}}})); got != "" {
		t.Errorf("allowed: %s", got)
	}
	if got := failed(Run(d, Spec{Check: Check{Deny: []string{"font_stand_in"}}})); !strings.Contains(got, "font_stand_in") {
		t.Errorf("denied: %s", got)
	}
}
