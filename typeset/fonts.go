// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package typeset

import (
	"errors"
	"strings"
	"sync"
	"unicode"
)

// The faces a PDF prints in are the host's, not InQuire's: core
// embeds no font. A host registers its faces once
// (RegisterHostFonts: the command line registers hostfonts, Noto
// Sans for text and Courier Badi for code; a browser host fetches a
// face per script and registers those), or gives them per document
// (PDFFonts, render.Options.Fonts). Font embedding belongs to the
// host that chose the face — Lexington's Courier, holywritings'
// Serif and Naskh — so a host that needs none of them carries none
// of their weight.

// ScriptFace is a face for one script: its name in the PDF, its
// files (regular and bold; bold nil: the regular), and the
// characters it is for. Text in those characters prints in it when
// the text's face has not got them, proportional as the text is
// (else they would be in the mono face, stretched beside the text).
type ScriptFace struct {
	Name          string
	Regular, Bold []byte
	Covers        func(rune) bool
}

// font is the face's file in a style ("", "B", "I", "BI"; script
// faces have no italic).
func (f ScriptFace) font(style string) []byte {
	if strings.Contains(style, "B") && f.Bold != nil {
		return f.Bold
	}
	return f.Regular
}

// DevaCovers and HebrewCovers are the character ranges the bundled
// script faces were for (hostfonts registers faces with them); a
// host registering its own Devanagari or Hebrew face can reuse
// them.
func DevaCovers(r rune) bool {
	return r >= 0x0900 && r <= 0x097F || r >= 0x1CD0 && r <= 0x1CFF || r >= 0xA8E0 && r <= 0xA8FF
}

func HebrewCovers(r rune) bool {
	return r >= 0x0590 && r <= 0x05FF || r >= 0xFB1D && r <= 0xFB4F
}

var (
	hostMu    sync.RWMutex
	hostFonts PDFFonts
	hostSet   bool
)

// RegisterHostFonts gives the faces PDFs print in when a document
// gives none of its own (PDFFonts fields left nil are filled from
// these). A host calls it once at startup; registering again
// replaces. The command line registers hostfonts; a browser host
// registers the faces it fetched.
func RegisterHostFonts(f PDFFonts) {
	hostMu.Lock()
	defer hostMu.Unlock()
	hostFonts, hostSet = f, true
}

// HostFonts are the registered host faces, and whether any are.
func HostFonts() (PDFFonts, bool) {
	hostMu.RLock()
	defer hostMu.RUnlock()
	return hostFonts, hostSet
}

// ErrNoFace is a PDF asked for with no text face: none given, none
// registered (RegisterHostFonts), and core embeds none to fall back
// on. The host must supply one.
var ErrNoFace = errors.New("typeset: no text face: register host fonts (typeset.RegisterHostFonts) or give PDFFonts.Regular")

// orHost fills f's empty fields from the registered host faces,
// then the styles from the regular. Regular still nil afterwards
// is ErrNoFace at the writing.
func (f PDFFonts) orHost() PDFFonts {
	if h, ok := HostFonts(); ok {
		if f.Regular == nil {
			f.Regular = h.Regular
		}
		if f.Bold == nil {
			f.Bold = h.Bold
		}
		if f.Italic == nil {
			f.Italic = h.Italic
		}
		if f.BoldItalic == nil {
			f.BoldItalic = h.BoldItalic
		}
		if f.Mono == nil {
			f.Mono, f.MonoBold, f.MonoItalic, f.MonoBoldItalic = h.Mono, h.MonoBold, h.MonoItalic, h.MonoBoldItalic
		}
		if f.Scripts == nil {
			f.Scripts = h.Scripts
		}
		if f.Family == nil {
			f.Family = h.Family
		}
		if f.Face == nil {
			f.Face = h.Face
		}
		if f.FaceForScript == nil {
			f.FaceForScript = h.FaceForScript
		}
		if f.arabic[0] == nil {
			f.arabic = h.arabic
		}
	}
	if f.Bold == nil {
		f.Bold = f.Regular
	}
	if f.Italic == nil {
		f.Italic = f.Regular
	}
	if f.BoldItalic == nil {
		f.BoldItalic = f.Bold
	}
	return f
}

// mono is the mono face's file in a style ("", "B", "I", "BI"): the
// host's mono face, else the text's face of that style (code then
// prints proportional, said in the warnings where it matters).
func (f PDFFonts) mono(style string) []byte {
	m := map[string][]byte{"": f.Mono, "B": f.MonoBold, "I": f.MonoItalic, "BI": f.MonoBoldItalic}[style]
	if m != nil {
		return m
	}
	if f.Mono != nil {
		return f.Mono
	}
	return map[string][]byte{"": f.Regular, "B": f.Bold, "I": f.Italic, "BI": f.BoldItalic}[style]
}

// scriptOf is a character's script as an ISO 15924 code ("Arab",
// "Deva", "Hebr", "Hans", …), "" for a character of no one script
// (digits, punctuation, symbols). It is what PDFFonts.FaceForScript
// is asked with.
func scriptOf(r rune) string {
	for _, s := range scriptTables {
		if unicode.Is(s.table, r) {
			return s.code
		}
	}
	return ""
}

// scriptTable is a script code's character table (scriptOf's list),
// nil for a code it does not know.
func scriptTable(code string) *unicode.RangeTable {
	for _, s := range scriptTables {
		if s.code == code {
			return s.table
		}
	}
	return nil
}

var scriptTables = []struct {
	code  string
	table *unicode.RangeTable
}{
	{"Arab", unicode.Arabic}, {"Deva", unicode.Devanagari},
	{"Hebr", unicode.Hebrew}, {"Hans", unicode.Han},
	{"Hira", unicode.Hiragana}, {"Kana", unicode.Katakana},
	{"Hang", unicode.Hangul}, {"Cyrl", unicode.Cyrillic},
	{"Grek", unicode.Greek}, {"Armn", unicode.Armenian},
	{"Geor", unicode.Georgian}, {"Thai", unicode.Thai},
	{"Laoo", unicode.Lao}, {"Ethi", unicode.Ethiopic},
	{"Beng", unicode.Bengali}, {"Taml", unicode.Tamil},
	{"Telu", unicode.Telugu}, {"Knda", unicode.Kannada},
	{"Mlym", unicode.Malayalam}, {"Gujr", unicode.Gujarati},
	{"Guru", unicode.Gurmukhi}, {"Khmr", unicode.Khmer},
	{"Mymr", unicode.Myanmar}, {"Sinh", unicode.Sinhala},
	{"Latn", unicode.Latin},
}
