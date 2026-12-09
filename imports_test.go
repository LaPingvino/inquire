package main

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// lexington is the screenplay module: it builds on InQuire's document
// engine, so InQuire must never import it (not even in a test).
const lexington = "github.com/LaPingvino/lexington"

// TestNoLexington: no package of InQuire, tests included, imports
// Lexington.
func TestNoLexington(t *testing.T) {
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != "." && (strings.HasPrefix(d.Name(), ".") || d.Name() == "testdata") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, im := range f.Imports {
			p, qerr := strconv.Unquote(im.Path.Value)
			if qerr != nil {
				return qerr
			}
			if p == lexington || strings.HasPrefix(p, lexington+"/") {
				t.Errorf("%s imports %s", path, p)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestNoLexingtonRequire: go.mod neither requires Lexington nor
// replaces it.
func TestNoLexingtonRequire(t *testing.T) {
	data, err := os.ReadFile("go.mod")
	if err != nil {
		t.Fatal(err)
	}
	for i, line := range strings.Split(string(data), "\n") {
		if code, _, _ := strings.Cut(line, "//"); slices.Contains(strings.Fields(code), lexington) {
			t.Errorf("go.mod:%d names %s: %s", i+1, lexington, strings.TrimSpace(line))
		}
	}
}
