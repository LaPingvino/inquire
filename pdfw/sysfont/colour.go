//go:build !js

package sysfont

import (
	"os"
	"runtime"

	gofont "github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/font/opentype/tables"
)

// Colour fonts. An emoji font of colour pictures (Noto Color Emoji's
// CBDT, Apple Color Emoji's sbix) has no outline to print; one of colour
// layers (COLR) has an empty glyph under them. Neither is taken for a
// character (outlined): the PDF prints outlines, in the text's colour.
// When no outline font has a character, ColourFonts says which colour
// font has it, so that the writer can say why it is missing.

// ColourFonts are, of runes, those a colour font on the computer has,
// each with the first such font; asked when no font's outline has them.
func ColourFonts(runes []rune) map[rune]ColourFont {
	sys.mu.Lock()
	defer sys.mu.Unlock()
	if sys.walk == nil {
		sys.walk = folderFonts(fontDirs(runtime.GOOS, "", homeDir(), os.Getenv))
	}
	return colourIn(sys.walk, runes)
}

// colourIn is ColourFonts among faces (sys.mu held).
func colourIn(faces []string, runes []rune) map[rune]ColourFont {
	out := map[rune]ColourFont{}
	for _, face := range faces {
		m, ok := metaOf(face)
		if !ok || m.colour == "" {
			continue
		}
		cmap := cmapOf(face)
		if cmap == nil {
			continue
		}
		for _, r := range runes {
			if _, done := out[r]; done {
				continue
			}
			if g, ok := cmap.Lookup(r); ok && g != 0 {
				out[r] = ColourFont{Family: m.family, Table: m.colour}
			}
		}
		if len(out) == len(runes) {
			break
		}
	}
	return out
}

// cmapOf is a face's character map, read once; nil if it cannot be
// (sys.mu held).
func cmapOf(face string) gofont.Cmap {
	if c, ok := sys.cmaps[face]; ok {
		return c
	}
	var cmap gofont.Cmap
	path, index := SplitFace(face)
	if fh, err := os.Open(path); err == nil {
		if t := tableDir(fh, index, "cmap")["cmap"]; len(t) > 0 {
			if parsed, _, err := tables.ParseCmap(t); err == nil {
				cmap, _, _ = gofont.ProcessCmap(parsed, tables.FontPage(0)) //nolint:errcheck // nil: none
			}
		}
		fh.Close()
	}
	sys.cmaps[face] = cmap
	return cmap
}
