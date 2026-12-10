package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"

	"github.com/LaPingvino/inquire/layout"
)

// TestDocsTOML: every ```toml example in the README and docs/ is valid
// TOML 1.0, and the layout.toml examples read as a layout.
func TestDocsTOML(t *testing.T) {
	files, _ := filepath.Glob("docs/*.md")
	files = append(files, "README.md")
	n := 0
	for _, f := range files {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for i, block := range tomlBlocks(string(src)) {
			n++
			var v map[string]any
			if _, err := toml.Decode(block, &v); err != nil {
				t.Errorf("%s: toml example %d: %v\n%s", f, i+1, err, block)
				continue
			}
			if _, ok := v["master"]; ok {
				l, err := layout.Parse(block)
				if err != nil {
					t.Errorf("%s: layout example %d: %v", f, i+1, err)
					continue
				}
				for name := range l.Masters {
					if len(l.Frames(name)) == 0 {
						t.Errorf("%s: layout example %d: master %s has no frames", f, i+1, name)
					}
				}
			}
		}
	}
	if n == 0 {
		t.Fatal("no toml examples found")
	}
}

// tomlBlocks returns the bodies of the ```toml fences (indented ones
// too, with their indent removed).
func tomlBlocks(src string) []string {
	var out []string
	var cur []string
	indent, in := "", false
	for _, line := range strings.Split(src, "\n") {
		trimmed := strings.TrimLeft(line, " ")
		if !in {
			if trimmed == "```toml" {
				in, indent, cur = true, line[:len(line)-len(trimmed)], nil
			}
			continue
		}
		if trimmed == "```" {
			out = append(out, strings.Join(cur, "\n"))
			in = false
			continue
		}
		cur = append(cur, strings.TrimPrefix(line, indent))
	}
	return out
}
