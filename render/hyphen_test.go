package render

import (
	"bytes"
	"regexp"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

const hyphenSrc = `+++
[meta]
lang = "LANG"
[layout.page]
paper = "288pt×432pt"
margins = "36pt"
page-numbers = false
[styles.paragraph.Body]
size = "11pt"
align = "ALIGN"
hyphenation = HYPH
+++
La plejmulto de la homoj ne komprenas la signifon de la
profetaĵoj kaj de la malkaŝitaj versoj, kaj tial ili restas
senigitaj de la kompreno de la celo de la religio kaj de la
signifo de la vortoj de la profetoj de la pasinteco, el la Kitáb-i-Íqán.
`

func hyphenRun(t *testing.T, lang, align, hyph string) ([]string, *Result) {
	t.Helper()
	src := strings.NewReplacer("LANG", lang, "ALIGN", align, "HYPH", hyph).Replace(hyphenSrc)
	b, err := bundle.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	res, err := PDF(b, &bytes.Buffer{}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, x := range texts(res.Drawing.Pages[0]) {
		lines = append(lines, x.Text)
	}
	return lines, res
}

// hyphenation = true breaks the line's last word by the language's
// patterns, justified and ragged; off, or a word with a letter the
// patterns lack, no word is broken.
func TestHyphenation(t *testing.T) {
	for _, align := range []string{"justify", "left"} {
		lines, res := hyphenRun(t, "eo", align, "true")
		all := strings.Join(lines, " ")
		if !regexp.MustCompile(`\pL- +\pL`).MatchString(all) {
			t.Errorf("%s: not hyphenated: %q", align, all)
		}
		if strings.Contains(all, "Kitá-") || strings.Contains(all, "Íq-") {
			t.Errorf("%s: a foreign word hyphenated: %q", align, all)
		}
		for _, w := range res.Warnings {
			t.Errorf("%s: %s", align, w.Message)
		}
	}
	lines, _ := hyphenRun(t, "eo", "justify", "false")
	for _, l := range lines {
		if strings.HasSuffix(strings.TrimSpace(l), "-") && !strings.HasSuffix(strings.TrimSpace(l), "Kitáb-") {
			t.Errorf("hyphenated while off: %q", lines)
		}
	}
	_, res := hyphenRun(t, "tok", "justify", "true")
	if len(res.Warnings) != 1 || res.Warnings[0].Code != "no_hyphenation" || !strings.Contains(res.Warnings[0].Message, "tok") {
		t.Errorf("no patterns: %v", res.Warnings)
	}
}
