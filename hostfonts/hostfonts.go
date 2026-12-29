// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

// Package hostfonts is the command line's faces, embedded by the
// host that chose them: Noto Sans for prose text (the face
// Accolade prints its Markdown documents in, Fyne's own copy
// there), Courier Badi for code (hostfonts/courierbadi, Lexington's
// face), and Noto Sans Devanagari and Hebrew subset to their
// scripts. InQuire core embeds no font (typeset.RegisterHostFonts);
// a host imports this package and calls Register, or supplies its
// own faces instead — a browser host fetches a face per script and
// registers those, carrying none of this weight.
//
// All SIL Open Font License 1.1: OFL-NotoSans.txt,
// OFL-NotoSansDevanagari.txt, OFL-NotoSansHebrew.txt,
// courierbadi/OFL.txt. The script faces are subset to their script
// (its blocks and presentation forms, the joiners, the dotted
// circle), every layout feature kept, without hinting (pyftsubset
// --layout-features='*' --no-hinting). They have no italic.
package hostfonts

import (
	_ "embed"

	"github.com/LaPingvino/inquire/hostfonts/courierbadi"
	"github.com/LaPingvino/inquire/typeset"
)

var (
	//go:embed NotoSans-Regular.ttf
	notoRegular []byte
	//go:embed NotoSans-Bold.ttf
	notoBold []byte
	//go:embed NotoSans-Italic.ttf
	notoItalic []byte
	//go:embed NotoSans-BoldItalic.ttf
	notoBoldItalic []byte
	//go:embed NotoSansDevanagari-Regular.ttf
	devaRegular []byte
	//go:embed NotoSansDevanagari-Bold.ttf
	devaBold []byte
	//go:embed NotoSansHebrew-Regular.ttf
	hebrewRegular []byte
	//go:embed NotoSansHebrew-Bold.ttf
	hebrewBold []byte
)

// Fonts are the command line's faces as typeset.PDFFonts.
func Fonts() typeset.PDFFonts {
	return typeset.PDFFonts{
		Regular: notoRegular, Bold: notoBold,
		Italic: notoItalic, BoldItalic: notoBoldItalic,
		Mono: courierbadi.CourierBadiRegular, MonoBold: courierbadi.CourierBadiBold,
		MonoItalic: courierbadi.CourierBadiItalic, MonoBoldItalic: courierbadi.CourierBadiBoldItalic,
		Scripts: []typeset.ScriptFace{
			{Name: "deva", Regular: devaRegular, Bold: devaBold, Covers: typeset.DevaCovers},
			{Name: "hebrew", Regular: hebrewRegular, Bold: hebrewBold, Covers: typeset.HebrewCovers},
		},
	}
}

// Register gives these faces to the PDF writer
// (typeset.RegisterHostFonts). The command line calls it at
// startup; so does a test that prints a PDF as the command line
// would.
func Register() { typeset.RegisterHostFonts(Fonts()) }
