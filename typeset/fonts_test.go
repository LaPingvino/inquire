// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package typeset

import (
	"bytes"
	"errors"
	"os"
	"testing"
)

// faceFile reads a hostfonts face file (the tests' faces are the
// host's; core embeds none).
func faceFile(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile("../hostfonts/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// With no host faces registered and none given, a PDF is refused
// honestly (ErrNoFace) rather than printed in an embedded fallback
// core no longer carries.
func TestNoFaceNoHost(t *testing.T) {
	hostMu.Lock()
	saved, savedSet := hostFonts, hostSet
	hostFonts, hostSet = PDFFonts{}, false
	hostMu.Unlock()
	defer func() {
		hostMu.Lock()
		hostFonts, hostSet = saved, savedSet
		hostMu.Unlock()
	}()
	doc := &Doc{Blocks: []*Block{{Kind: Para, Spans: []Span{{Text: "Hello"}}}}}
	if _, err := doc.WritePDF(&bytes.Buffer{}, PDFFonts{}); !errors.Is(err, ErrNoFace) {
		t.Errorf("WritePDF with no face: err %v, want ErrNoFace", err)
	}
}

// A per-script face (FaceForScript) is what Arabic prints in when
// the host gives one: a mixed Latin+Arabic document in a Latin text
// face with an Arab script face reports nothing missing and prints
// without a glyph_missing warning.
func TestFaceForScriptArabic(t *testing.T) {
	serif := faceFile(t, "NotoSans-Regular.ttf")
	naskh := faceFile(t, "courierbadi/CourierBadi-Regular.ttf")
	asked := map[string]bool{}
	f := PDFFonts{
		Regular: serif,
		FaceForScript: func(script, lang string, weight int, italic bool) (FaceFound, bool) {
			asked[script] = true
			if script == "Arab" {
				return FaceFound{Data: naskh, Family: "Courier Badi", Weight: weight}, true
			}
			return FaceFound{}, false
		},
	}
	text := "Peace سلام upon you"
	if m := Missing(text, "fa", f); m != "" {
		t.Errorf("Missing with an Arab face: %q", m)
	}
	var warnings []string
	doc := &Doc{Lang: "fa", Warn: func(code, msg string) { warnings = append(warnings, code) },
		Blocks: []*Block{{Kind: Para, Spans: []Span{{Text: text}}}}}
	if _, err := doc.WritePDF(&bytes.Buffer{}, f); err != nil {
		t.Fatal(err)
	}
	if !asked["Arab"] {
		t.Error("FaceForScript was not asked for Arab")
	}
	for _, code := range warnings {
		if code == "glyph_missing" {
			t.Errorf("glyph_missing with an Arab face given: %v", warnings)
		}
	}
}

// A script face asked for by script (Devanagari here) joins the
// script faces the document prints in, regular and bold.
func TestFaceForScriptOtherScript(t *testing.T) {
	serif := faceFile(t, "NotoSans-Regular.ttf")
	deva := faceFile(t, "NotoSansDevanagari-Regular.ttf")
	devaBold := faceFile(t, "NotoSansDevanagari-Bold.ttf")
	f := PDFFonts{
		Regular: serif,
		FaceForScript: func(script, lang string, weight int, italic bool) (FaceFound, bool) {
			if script != "Deva" {
				return FaceFound{}, false
			}
			if weight >= 600 {
				return FaceFound{Data: devaBold, Weight: weight}, true
			}
			return FaceFound{Data: deva, Weight: weight}, true
		},
	}
	doc := &Doc{Lang: "hi", Blocks: []*Block{{Kind: Para, Spans: []Span{{Text: "नमस्ते दुनिया"}}}}}
	if _, err := doc.WritePDF(&bytes.Buffer{}, f); err != nil {
		t.Fatal(err)
	}
	if m := Missing("नमस्ते", "hi", f); m != "" {
		t.Errorf("Missing with a Deva face: %q", m)
	}
}
