// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Core embeds no font: font files live in hostfonts (the host that
// chose them embeds them) and testdata (fixtures), nowhere else;
// and no core package imports hostfonts — only the command line
// (internal/cli, the host) and tests do. A browser host therefore
// carries no font weight it did not fetch itself.
func TestCoreEmbedsNoFont(t *testing.T) {
	err := filepath.Walk(".", func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			switch info.Name() {
			case ".git", "hostfonts", "testdata":
				return filepath.SkipDir
			}
			return nil
		}
		switch strings.ToLower(filepath.Ext(path)) {
		case ".ttf", ".otf", ".woff", ".woff2":
			t.Errorf("font file in core: %s (hostfonts is where faces live)", path)
		}
		if strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, "_test.go") &&
			!isHostCLI(path) {
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if strings.Contains(string(data), `"github.com/LaPingvino/inquire/hostfonts`) {
				t.Errorf("core package imports hostfonts: %s", path)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// isHostCLI reports whether a walked path is in internal/cli, the
// host allowed to import hostfonts. Walk paths use the OS
// separator — backslashes on Windows — so normalise before the
// prefix check, or the exemption misses there and CI fails on a
// legitimate import.
func isHostCLI(path string) bool {
	return strings.HasPrefix(strings.ReplaceAll(path, `\`, "/"), "internal/cli/")
}

func TestIsHostCLISeparators(t *testing.T) {
	for _, path := range []string{"internal/cli/cli.go", `internal\cli\cli.go`} {
		if !isHostCLI(path) {
			t.Errorf("isHostCLI(%q) = false, want true", path)
		}
	}
	for _, path := range []string{"internal/cli.go", `internal\cli.go`, "typeset/typeset.go"} {
		if isHostCLI(path) {
			t.Errorf("isHostCLI(%q) = true, want false", path)
		}
	}
}
