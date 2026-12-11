package render

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

// A counter's labels print before their headings and captions
// (docs/DESIGN.md §3.9), and a named list goes on with its numbers.
func TestCountersPrinted(t *testing.T) {
	b, err := bundle.Parse(`+++
[styles.numbering.chapters]
format = ["%1.", "%1.%2"]
headings = true
+++
# Intro

## Scope

{numbering=figure}
A cat.

{list=steps}
1. Mix.

Between.

{list=steps}
2. Bake.

{numbering=appendix}
# Data
`)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	res, err := PDF(b, &buf, Options{})
	if err != nil {
		t.Fatal(err)
	}
	ts := texts(res.Drawing.Pages[0])
	for _, s := range []string{"1.", "1.1", "Figure", "Appendix", "2."} {
		if find(ts, s) == nil {
			t.Errorf("no %q printed", s)
		}
	}
	var all string
	for _, x := range ts {
		all += x.Text + " "
	}
	all = strings.Join(strings.Fields(all), " ") // drawn a word at a time
	for _, s := range []string{"1. Intro", "1.1 Scope", "Figure 1 A cat.", "Appendix A Data"} {
		if !strings.Contains(all, s) {
			t.Errorf("no %q in %q", s, all)
		}
	}
}
