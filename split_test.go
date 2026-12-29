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
			!strings.HasPrefix(path, "internal/cli/") {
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
