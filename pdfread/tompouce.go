package pdfread

import (
	"context"
	"image"
	"sort"
	"strings"

	"github.com/LaPingvino/tompouce"
	"golang.org/x/text/language"
)

// StructuredOCR is an OCR that returns structured evidence, not only
// hOCR: boxes, grouping, style, ink, rise, confidence and
// alternatives, for the structure guessing to work from (the shape
// tompouce's docs/inquire.md recommends). It is asserted like
// ResolutionOCR, so engines without it keep working through hOCR.
type StructuredOCR interface {
	OCR
	ReadPage(ctx context.Context, img image.Image, dpi float64) (*tompouce.Page, error)
}

// BuiltinOCR is tompouce, the pure-Go OCR engine, as OCR: the
// preferred engine (the browser included — this file has no build
// tags), reading installed .traineddata models discovered on disk
// or a model the caller supplies. The Tesseract CLI type remains
// for consumers that ask for it by name; PreferredOCR no longer
// picks it (docs/OCR.md).
//
// No model is embedded: the English tessdata_fast model alone is
// 4.11 MB, and which languages to carry is the consuming program's
// call, not the library's. The caller supplies the model's
// .traineddata bytes (embedded, fetched and cached, read from disk)
// and its language. A nil model reads nothing real: tompouce's
// model-less baseline says so in the page's warnings rather than
// guessing, so a BuiltinOCR without a model is a wiring placeholder,
// not an engine — PreferredOCR only offers one when a model is
// supplied.
type BuiltinOCR struct {
	engine *tompouce.OCR
	// Alternatives is how many alternative readings per word ReadPage
	// asks for (they land on Span.Alternatives). NewBuiltinOCR sets 2:
	// a correction flow needs the runner-up, and beam decoding is
	// already engaged by the model's own dictionary. 0 asks for none.
	Alternatives int
	// SkipFurniture does not recognise header/footer blocks at all
	// (tompouce RegionHints Skip): the body is freed of their junk
	// and the read is a little cheaper, but no running head or page
	// number text is kept, so no furniture frame can be promoted
	// from it. The default keeps them — read without the dictionary,
	// so edge junk is not forced into dictionary words — and the
	// furniture machinery promotes them to frames (or says them
	// lost). Set it where furniture text is worth nothing.
	SkipFurniture bool
}

// NewBuiltinOCR is a BuiltinOCR reading language (a BCP 47 tag, or
// Tesseract's code for it: "en", "pt-BR", "eng"; "" is
// language-agnostic best effort) with trainingData, the model's
// .traineddata. The bytes are kept, not copied; the caller must not
// mutate them while the reader lives.
func NewBuiltinOCR(trainingData []byte, language string) *BuiltinOCR {
	return builtinFrom(&tompouce.OCR{Language: language, TrainingData: trainingData})
}

func builtinFrom(engine *tompouce.OCR) *BuiltinOCR {
	return &BuiltinOCR{engine: engine, Alternatives: 2}
}

// ModelCode and ModelPath name the installed model a discovered
// reader loaded ("fas", "/usr/share/tesseract-ocr/5/tessdata/
// fas.traineddata") — which may be a fallback (a script model)
// rather than the language's own. Both are "" for a caller-supplied
// model.
func (b *BuiltinOCR) ModelCode() string { return b.engine.ModelCode }
func (b *BuiltinOCR) ModelPath() string { return b.engine.ModelPath }

// HOCR is the image's text as hOCR, as the OCR interface asks.
func (b *BuiltinOCR) HOCR(ctx context.Context, img image.Image) (string, error) {
	return b.engine.HOCR(ctx, img)
}

// HOCRAt is HOCR of an image of dpi pixels per inch (0: not known).
func (b *BuiltinOCR) HOCRAt(ctx context.Context, img image.Image, dpi float64) (string, error) {
	return b.engine.HOCRAt(ctx, img, dpi)
}

// ReadPage is the structured read behind the hOCR: the evidence
// HOCRLines drops (confidence, alternatives, grouping, style, ink,
// rise) kept. The reading path consumes it (ocrPage →
// StructuredLines); callers asserting StructuredOCR get the Page
// itself, regions and warnings included.
func (b *BuiltinOCR) ReadPage(ctx context.Context, img image.Image, dpi float64) (*tompouce.Page, error) {
	return b.engine.Read(ctx, img, &tompouce.Options{DPI: dpi, Alternatives: b.Alternatives,
		RegionHints: regionHints(b.SkipFurniture)})
}

// regionHints is InQuire's per-block decoding policy on the
// structure stage's evidence. Header/footer blocks at 0.5 or more
// are furniture: skipped outright when the caller wants no
// furniture text (SkipFurniture), else read without the dictionary
// — a page number and a running head are not dictionary prose, and
// edge junk forced into dictionary words makes furniture text that
// varies page to page and cannot be promoted. Every other block
// reads at page defaults: no other hint measured a clear win (a
// heading charset would break mixed-case headings, table cells hold
// ordinary words as often as numbers), and no hints is the
// engine's previous text exactly.
func regionHints(skipFurniture bool) func(tompouce.StructureBlock) *tompouce.RegionOptions {
	return func(b tompouce.StructureBlock) *tompouce.RegionOptions {
		if (b.Role == tompouce.BlockHeader || b.Role == tompouce.BlockFooter) && b.Confidence >= 0.5 {
			if skipFurniture {
				return &tompouce.RegionOptions{Skip: true}
			}
			return &tompouce.RegionOptions{NoDictionary: true}
		}
		return nil
	}
}

// Info describes the engine and model, for cache keys and about
// boxes: name, version, language, model hash. An OCR cache must key
// on it (or on the model bytes) or a model change serves stale hOCR.
func (b *BuiltinOCR) Info() tompouce.Info { return b.engine.Info() }

// Close frees the reader's resources; it reopens on next use.
func (b *BuiltinOCR) Close(ctx context.Context) error { return b.engine.Close(ctx) }

var (
	_ OCR           = (*BuiltinOCR)(nil)
	_ ResolutionOCR = (*BuiltinOCR)(nil)
	_ StructuredOCR = (*BuiltinOCR)(nil)
)

// PreferredOCR is the OCR to read language with: tompouce with the
// installed .traineddata model discovered for the language
// (tompouce.ForLanguage over the standard tessdata directories —
// the same files a tesseract install carries, read without the
// program), else tompouce with the supplied model, else none.
// language is a tag ("he", "zh-Hans") or the model's code ("heb");
// "" names no language and reads as English, the old tesseract
// default, stated rather than silent. trainingData is the caller's
// own .traineddata for language (embedded, fetched and cached),
// nil for none: the library embeds no model, and a supplied model
// is the fallback where no installed model matches — a caller that
// must use its own model asks NewBuiltinOCR directly. No engine is
// ever offered in a language other than the one asked for: where
// neither source has it, the answer is none, not English.
//
// The result is a ResolutionOCR and a StructuredOCR; ModelCode and
// ModelPath on it name the installed model actually loaded, which
// for a language without its own model may be a script fallback.
func PreferredOCR(trainingData []byte, language string) (OCR, bool) {
	return preferredOCR(func(tag string) (*tompouce.OCR, error) {
		return tompouce.ForLanguage(tag, nil)
	}, trainingData, language)
}

func preferredOCR(find func(string) (*tompouce.OCR, error), trainingData []byte, language string) (OCR, bool) {
	tag := language
	if tag == "" {
		tag = "en"
	}
	if engine, err := find(tag); err == nil {
		return builtinFrom(engine), true
	}
	// ErrModelNotFound (or an unreadable model): the supplied model
	// is the fallback, and no model at all is an honest none.
	if len(trainingData) > 0 {
		return NewBuiltinOCR(trainingData, language), true
	}
	return nil, false
}

// DiscoveredLanguages are the languages with an installed
// .traineddata model tompouce can read, as language tags ("fa",
// "zh-Hans", "sr-Latn"), for a language picker. Data that is no
// language to pick (osd, equ, script models, vertical and
// historical variants) is left out. In the browser there is no
// filesystem to discover in, and the list is empty.
func DiscoveredLanguages() []string {
	seen := map[string]bool{}
	var langs []string
	for _, code := range tompouce.DiscoverModels(nil).Codes() {
		if tag := modelTag(code); tag != "" && !seen[tag] {
			seen[tag] = true
			langs = append(langs, tag)
		}
	}
	sort.Strings(langs)
	return langs
}

// modelTag is the language tag of a traineddata model's code:
// "heb" he, "chi_sim" zh-Hans, "srp_latn" sr-Latn, "deu_latf"
// de-Latf; "" for data that is no language to pick (osd, equ,
// script/…, vertical and historical variants).
func modelTag(code string) string {
	switch code {
	case "chi_sim":
		return "zh-Hans"
	case "chi_tra":
		return "zh-Hant"
	case "osd", "equ":
		return ""
	}
	if strings.Contains(code, "/") || strings.HasSuffix(code, "_vert") || strings.HasSuffix(code, "_old") {
		return ""
	}
	base, script, _ := strings.Cut(code, "_")
	b, err := language.ParseBase(base)
	if err != nil {
		return ""
	}
	tag := b.String()
	if script != "" {
		s, err := language.ParseScript(script)
		if err != nil {
			return ""
		}
		tag += "-" + s.String()
	}
	// canonical: he, not the deprecated iw
	return language.Make(tag).String()
}
