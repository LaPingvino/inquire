// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

// Package courierbadi is Courier Badi's four faces, embedded for a
// host that prints code (or screenplays) in it: Lexington's face,
// embedded by the host that chose it. InQuire core embeds no font
// (typeset.RegisterHostFonts); this package is what a host imports
// to supply Courier Badi, as the command line does through
// hostfonts.
//
// The files are Courier Badi's unhinted static TTFs (its build's
// fonts/unhinted/ttf): the installable fonts' outlines, metrics and
// OpenType tables without the TrueType hinting, which go-text
// (Accolade's editor, Lexington's shaping), poppler and pdf.js do
// not run (Ghostscript does: a PDF's glyph edges move there by a
// fraction of a pixel); the hinting was about 1.5 MB of each
// style's 4 MB. For hinted PDFs, put Courier Badi's fonts/ttf here
// instead. SIL Open Font License 1.1: OFL.txt.
package courierbadi

import (
	_ "embed"
)

// Font name constants
const (
	CourierBadiName  = "CourierBadi"
	CourierPrimeName = "CourierPrime"
	CourierName      = "Courier"
)

// Embedded font files
//
//go:embed CourierBadi-Regular.ttf
var CourierBadiRegular []byte

//go:embed CourierBadi-Italic.ttf
var CourierBadiItalic []byte

//go:embed CourierBadi-Bold.ttf
var CourierBadiBold []byte

//go:embed CourierBadi-BoldItalic.ttf
var CourierBadiBoldItalic []byte

// GetFont returns the font data for the specified font name and style
func GetFont(name, style string) []byte {
	switch name {
	case CourierBadiName, CourierPrimeName, CourierName, "":
		switch style {
		case "I", "i":
			return CourierBadiItalic
		case "B", "b":
			return CourierBadiBold
		case "BI", "bi", "IB", "ib":
			return CourierBadiBoldItalic
		default:
			return CourierBadiRegular
		}
	default:
		// Default to CourierBadi Regular for unknown fonts
		return CourierBadiRegular
	}
}

// FontExists checks if a font with the given name exists
func FontExists(name string) bool {
	switch name {
	case CourierBadiName, CourierPrimeName, CourierName, "":
		return true
	default:
		return false
	}
}

// GetFontName returns the standard font name for PDF usage
func GetFontName(configFont string) string {
	switch configFont {
	case CourierBadiName, CourierPrimeName, CourierName, "":
		return CourierPrimeName
	default:
		return CourierPrimeName // Default fallback
	}
}
