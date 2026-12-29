# OCR engines

Scanned pages are read through `pdfread.OCR` (hOCR out), with
`pdfread.ResolutionOCR` for engines that can be told the scan's dpi.
Two engines implement them:

- **Tesseract CLI** (`pdfread.Tesseract`, `InstalledTesseract`): the
  `tesseract` program, where installed. Preferred. Not available in
  the browser build.
- **tompouce** (`pdfread.BuiltinOCR`): the pure-Go engine
  (github.com/LaPingvino/tompouce, Apache-2.0, credited in NOTICE),
  compiled in, browser included. The fallback where no tesseract
  program is installed, or where it lacks the language's data and a
  model is supplied. `pdfread.PreferredOCR(model, language)` picks.

`BuiltinOCR` also implements `pdfread.StructuredOCR`
(`ReadPage` → `*tompouce.Page`: boxes, grouping, style, ink, rise,
confidence, alternatives — the evidence `HOCRLines` drops from hOCR),
and the reading path consumes it: `pdfread.StructuredLines` converts
a Page to Lines with that evidence kept (word confidence and
alternatives on spans, bold/italic/small-caps and ink on runs, rise
on spans, the region on the line), regions in reading order, and
header/footer-region lines marked `Artifact` so the furniture
machinery promotes them to running heads on the engine's evidence —
repeated text across pages still proves furniture for engines that
only give hOCR, and frees the body either way. A word that is
probably a spot seen as characters (unsure, no word shape) is marked
`Suspect`, kept in the text, and counted in the bundle's notes; the
engine's per-page warnings surface through `Options.Warn` and
`Document.Warnings` / `Layout.Warnings` / bundle notes, each once.
Evidence tompouce does not compute yet (style, ink, rise, region
kinds beyond text, table cells, graphics — zero means unknown in its
contract) needs no shape change here when it lands; the guesses just
improve. The hOCR border stays for other engines and consumers.

## Models are the caller's

InQuire embeds no trained model. The English tessdata_fast model
alone is 4.11 MB (gzip 1.98 MB); which languages a program carries —
embedded, fetched on first OCR and cached, read from disk — is that
program's call, and a library default would tax every consumer,
browser downloads included, for languages most never read. The
caller passes the `.traineddata` bytes and language to
`NewBuiltinOCR` / `PreferredOCR`; a nil model is never offered as an
engine (tompouce's model-less baseline says in its warnings that it
read nothing real). Models from tessdata_fast are Apache-2.0; whoever
ships one carries its credit (see NOTICE).

The test suite likewise carries no model fixture:
`TestBuiltinOCRRealModel` runs only where `INQUIRE_OCR_TRAINEDDATA`
and `INQUIRE_OCR_PAGE` name a model and a page (proven 2026-12-28
with tompouce's own `testdata/eng.traineddata` + `testdata/page.png`).

## Before the Tesseract CLI can go

Joop, 2026-12-28: replace the Tesseract dependency "when the rest is
there". tompouce v0.12.0 (pinned) closed some of it: beam decoding
with the model's own dictionary by default, alternatives/bias/
lexicon applied, deskew (projection-variance shear, local strips),
junk-line suppression counted in warnings, ar/fa RTL, and the
structured path is wired into the reading path (above), so
low-confidence and suspect words reach the guesser and the notes
instead of being dropped. What remains, and what evidence closes
each:

1. **Multi-language model supply.** Tesseract reads every language
   whose data is installed (`Tesseract.Languages`); tompouce reads
   the one model it is handed, and nothing yet supplies models per
   language. Closing evidence: a model-supply mechanism (fetch/cache
   or embed-per-language) covering the languages consumers actually
   pick, with each model's licence credited, and `PreferredOCR`
   choosing by language from it — demonstrated on at least one
   non-English, non-Latin-script language end to end.
2. **Layout and evidence on real scans.** Regions are paragraph-gap
   groups of one kind (`text`): header/footer/caption/table kinds,
   style, ink, rise, baseline, cell width and graphics are in the
   API but not computed yet, so heading-by-bold and region-driven
   furniture wait on tompouce, not on the adapter. Closing evidence:
   a real-scan corpus — skewed, speckled, multi-column, tables,
   headers/footers, mixed sizes — scored against Tesseract CLI
   output on the same pages, at parity or better on the cases
   InQuire's guesser depends on.
3. **Speed.** Closing evidence: a repeatable per-page timing on
   representative scans, within a small factor of the CLI, or a
   stated budget consumers accept — browser included.
4. **Confidence calibration.** tompouce's word confidence is mean
   char peak softmax, explicitly not Tesseract's `x_wconf`
   statistic; the suspect thresholds here are tuned to that scale.
   Closing evidence: confidence-vs-correctness measured on the
   corpus from (2).

Until then: CLI preferred where installed, tompouce the fallback,
and no consumer should drop its tesseract install on InQuire's say-so.
