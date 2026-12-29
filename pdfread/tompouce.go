package pdfread

import (
	"context"
	"image"

	"github.com/LaPingvino/tompouce"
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
// fallback where no tesseract program is installed (the browser
// included — this file has no build tags). The Tesseract CLI stays
// preferred where installed; see PreferredOCR and docs/OCR.md for
// what still has to be true before that changes.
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
	return &BuiltinOCR{engine: &tompouce.OCR{Language: language, TrainingData: trainingData}, Alternatives: 2}
}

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

// PreferredOCR is the OCR to read language with: the installed
// tesseract program where there is one that has the language's data,
// else tompouce with the supplied model, else tesseract anyway (its
// English default reads more than nothing), else none. language is
// a tag ("he", "zh-Hans") or Tesseract's code ("heb"); "" names no
// language. trainingData is the tompouce model's .traineddata for
// language, nil for no built-in fallback: the caller decides which
// models to carry, the library embeds none.
//
// The result is a ResolutionOCR either way, and a StructuredOCR when
// it is the built-in engine.
func PreferredOCR(trainingData []byte, language string) (OCR, bool) {
	return preferredOCR(InstalledTesseract, trainingData, language)
}

func preferredOCR(installed func() (*Tesseract, bool), trainingData []byte, language string) (OCR, bool) {
	t, ok := installed()
	if ok && (language == "" || t.UseLanguage(language)) {
		return t, true
	}
	if len(trainingData) > 0 {
		return NewBuiltinOCR(trainingData, language), true
	}
	if ok {
		return t, true
	}
	return nil, false
}
