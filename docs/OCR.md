# OCR engines

Scanned pages are read through `pdfread.OCR` (hOCR out), with
`pdfread.ResolutionOCR` for engines that can be told the scan's dpi.
Two engines implement them:

- **Tesseract CLI** (`pdfread.Tesseract`, `InstalledTesseract`): the
  `tesseract` program, where installed. Preferred. Not available in
  the browser build.
- **tompouce** (`pdfread.BuiltinOCR`, pinned v0.14.0): the pure-Go
  engine (github.com/LaPingvino/tompouce, Apache-2.0, credited in
  NOTICE), compiled in, browser included. The fallback where no
  tesseract program is installed, or where it lacks the language's
  data and a model is supplied. `pdfread.PreferredOCR(model,
  language)` picks.

`BuiltinOCR` also implements `pdfread.StructuredOCR`
(`ReadPage` → `*tompouce.Page`), and the reading path consumes the
structured evidence instead of flattening it to hOCR.
`pdfread.StructuredLines` converts a Page to Lines keeping what
hOCR drops: word confidence and alternatives, rise, ink, and the
primary style evidence (Weight, page-relative stroke width; Shear)
on spans; bold/italic on runs, thresholded in InQuire from that
evidence (Weight ≥ 1.45, Shear ≥ 0.55 over the page median — not the engine's named
Style call, whose convenience thresholds sit lower; small-caps,
which has no primary field, is taken from the named call where
measured); a line's region, role and role score, structure block,
column, table cell, monospace cell width and x/cap height; its
baseline as Y and its x-height-derived size (Latin proportions
assumed) as run size.

Since v0.13.0 tompouce runs a structure stage first — blocks with
roles (body/heading/dialogue/header/footer/caption/table/figure/
music), columns, table cells, spot-classified ink — and InQuire
consumes it as evidence, never as verdicts. The role score is an
uncalibrated heuristic, the suggested order a suggestion, and
"dialogue" a narrow indented measure a block quote shares. The
thresholds that act are stated in `pdfread/structured.go` and
`pdfread/prose.go`: a header/footer block scored ≥ 0.5 is
`Artifact`, so furniture promotion runs on the engine's evidence
(grouped by role and place, since OCR reads a running head a
little differently each page; a group on half the pages or more
promotes, frame text the reading most pages agree on) as well as
on repetition, which still proves furniture for hOCR engines. A
heading block counts only when called by size (≥ 0.8; a
weight-only call measured on screenplays is mostly character
names in capitals) and under the usual shortness guards;
heading-by-weight goes through Weight. A dialogue measure is its
own prose block, marked `Block.Role` for a consumer that
classifies further, never merged into the action around it and
never a heading. Table cells become table blocks (prose `Rows`,
a model table, Markdown pipes); a caption attaches to the picture
beside it as its title, or stands as a caption paragraph. A word
mostly covered by spot-classified ink (≥ 0.7) is `Suspect`, kept
and counted in the bundle's notes, as is a word with no word shape
at low confidence; punctuation inside a line band is not made
suspect by ink. Two or more text columns of six lines or more
read in the structure blocks' suggested column-major order;
anything narrower keeps found order and the gutter heuristic.

Decoding policy is InQuire's, through tompouce `RegionHints`:
header/footer blocks are read without the dictionary (a page
number and a running head are not dictionary prose, and edge junk
forced into dictionary words makes furniture text that varies
page to page), or not recognised at all where the caller sets
`BuiltinOCR.SkipFurniture` and wants no furniture text — the
default keeps it, because a running head skipped is a frame that
cannot be promoted, and the body is already freed of it either
way. No other block is hinted: no other hint measured a clear
win. The engine's warnings surface through `Options.Warn` and
`Document.Warnings` / `Layout.Warnings` / bundle notes, each
once, filtered by structured kind: `info` narration (which
engine ran, how many blocks it found) is dropped, caveats with
their own kinds (junk suppressed, deskew, dictionary) stay.

What is still not consumed or not computed: `Page.Graphics`
boxes (picture/rule/staff) are not surfaced on the layout — a
caption pairs with a PDF picture, not yet with a graphic the
engine found in a scan; `Page.Quality` is not carried; char-level
alternatives are not computed upstream; formula regions are not
detected upstream and say so in warnings. Zero still means
unknown in tompouce's contract, so each of these lands without a
shape change here. The hOCR border stays for other engines and
consumers.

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
there". tompouce v0.14.0 (pinned) closed more of it: beam decoding
with the model's own dictionary by default, alternatives/bias/
lexicon applied, deskew, junk-line suppression counted in
warnings, ar/fa RTL, the structure stage above (roles, columns,
table cells, spot ink, per-block decoding hints), and the
typographic evidence (Weight/Shear, ink, rise, baseline,
x-height size, cell width) — all consumed by the reading path, so
a scan now feeds the guesser the same kinds of evidence a text
layer does. What remains, and what evidence closes each:

1. **Multi-language model supply.** Tesseract reads every language
   whose data is installed (`Tesseract.Languages`); tompouce reads
   the one model it is handed, and nothing yet supplies models per
   language. Closing evidence: a model-supply mechanism (fetch/cache
   or embed-per-language) covering the languages consumers actually
   pick, with each model's licence credited, and `PreferredOCR`
   choosing by language from it — demonstrated on at least one
   non-English, non-Latin-script language end to end.
2. **Layout and evidence on real scans, scored.** The structure
   and typographic evidence now exists and is consumed, but its
   thresholds here are calibrated on a handful of screenplay pages
   and synthetic fixtures. Closing evidence: a real-scan corpus —
   skewed, speckled, multi-column, tables, headers/footers, mixed
   sizes, bold/italic — scored against Tesseract CLI output on the
   same pages, at parity or better on the cases InQuire's guesser
   depends on, with the role/weight/shear thresholds checked
   against it.
3. **Speed.** Closing evidence: a repeatable per-page timing on
   representative scans, within a small factor of the CLI, or a
   stated budget consumers accept — browser included.
4. **Confidence calibration.** tompouce's word confidence is mean
   char peak softmax, explicitly not Tesseract's `x_wconf`
   statistic, and its role scores are uncalibrated heuristics; the
   suspect and role thresholds here are tuned to those scales.
   Closing evidence: confidence-vs-correctness measured on the
   corpus from (2).

Until then: CLI preferred where installed, tompouce the fallback,
and no consumer should drop its tesseract install on InQuire's say-so.
