package plaintext

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/markdown"
)

const story = "# The Lighthouse Keeper\n\n## One\n\n" +
	"The wind came in from the *west*, and the rain followed it **hard and grey**.[^1] " +
	"See [the log](https://example.org/log).\n\n" +
	"- a brass compass\n- a letter\n\n> The sea gives back what it takes.\n\n| a | b |\n|---|---|\n| 1 | 2 |\n\n" +
	"[^1]: Not even the fishermen went out.\n"

func TestPlain(t *testing.T) {
	b, err := markdown.Import(story)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := Write(b, &out, Options{}); err != nil {
		t.Fatal(err)
	}
	p := out.String()
	for _, want := range []string{"The Lighthouse Keeper\n\nOne\n\n", "hard and grey.[1] See the log (https://example.org/log).",
		"- a brass compass\n", "    The sea gives back", "a\tb\n1\t2\n", "[1] Not even the fishermen went out.\n"} {
		if !strings.Contains(p, want) {
			t.Errorf("missing %q in:\n%s", want, p)
		}
	}
	if strings.ContainsAny(p, "*#|") {
		t.Errorf("markup left in:\n%s", p)
	}
	s := Shown(b.Doc)
	for _, want := range []string{"grey. See the log.\n", "\na brass compass\n", "\na\n\nb\n\n1\n\n2\n"} {
		if !strings.Contains(s, want) {
			t.Errorf("shown: missing %q in:\n%s", want, s)
		}
	}
	if strings.Contains(s, "fishermen") || strings.Contains(s, "example.org") || strings.Contains(s, "- a") {
		t.Errorf("shown: what a page does not show as text, in:\n%s", s)
	}
}
