# OCR engines

Scanned pages are read through `pdfread.OCR` (hOCR out), with
`pdfread.ResolutionOCR` for engines that can be told the scan's dpi.
One engine implements them:

- **tompouce** (`pdfread.BuiltinOCR`, pinned v0.16.0): the pure-Go
  engine (github.com/LaPingvino/tompouce, Apache-2.0, credited in
  NOTICE), compiled in, browser included. **Preferred.**
  `pdfread.PreferredOCR(model, language)` picks it with the
  installed `.traineddata` model discovered for the language
  (tompouce v0.15.0 discovery: `DiscoverModels` / `ForLanguage`
  over `$TESSDATA_PREFIX`, `~/.local/share/tessdata`,
  `/usr/share/tesseract-ocr/*/tessdata` and kin — the same files a
  tesseract install carries, read without the program), else with
  the caller-supplied model, else none. No engine is offered in a
  language other than the one asked for; `""` reads as English,
  the old tesseract default, stated rather than silent. Which
  model actually loaded — the language's own, or a script fallback
  for a language without one — is on the result as `ModelCode()` /
  `ModelPath()`, and `pdfread.DiscoveredLanguages()` lists the
  installed models as language tags for a picker. Discovery is
  filesystem-only: in the browser it finds nothing and the
  supplied model is the path.
The `tesseract` program is never run: there is no CLI engine
(`pdfread.Tesseract` / `InstalledTesseract` are deleted; see
"Removing the Tesseract CLI type" below). The hOCR border stays,
so a consumer can still pass any engine that writes hOCR.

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
browser downloads included, for languages most never read. Where
models are already installed on the machine, discovery (above)
supplies them per language with no carrying at all; the caller's
own `.traineddata` bytes, passed to `NewBuiltinOCR` /
`PreferredOCR`, are the fallback where none is installed, and the
only path in the browser. A nil model with nothing discovered is
never offered as an engine (tompouce's model-less baseline says in
its warnings that it read nothing real). Models from tessdata_fast
are Apache-2.0; whoever ships one carries its credit (see NOTICE).

The test suite likewise carries no model fixture:
`TestBuiltinOCRRealModel` runs only where `INQUIRE_OCR_TRAINEDDATA`
and `INQUIRE_OCR_PAGE` name a model and a page (proven 2026-12-28
with tompouce's own `testdata/eng.traineddata` + `testdata/page.png`).

## Removing the Tesseract CLI type

Joop, 2026-12-28: replace the Tesseract dependency "when the rest
is there"; 2026-12-31: remove it, installed tessdata via tompouce
discovery. That is now the wiring: `PreferredOCR` is
tompouce-first with discovered installed models (language-aware,
script fallback named in `ModelCode()`), the supplied model is the
fallback, and nothing falls back to the program or to another
language. A consumer no longer needs a tesseract install to read
scans in any language whose model is installed — and where no
model is installed it gets an honest none, not English.

The `Tesseract` type itself is now deleted too (2026-12-31, with
the tompouce v0.16.0 bump): nothing in InQuire depended on it, and
the recorded consumers are migrated or migrating. Lexington never
depended on this type — it has its own `pdfin.Tesseract`, and its
CLI reads scans through tompouce discovery. Accolade's mainline
still calls `pdfread.InstalledTesseract` (`ocr_other.go`) against
inquire v0.6.0; its `tompouce-ocr` branch already reads through
tompouce directly, and that wiring must land before Accolade bumps
inquire past this deletion. A consumer moving off the CLI type
asks `PreferredOCR` for the engine and `DiscoveredLanguages` for
the picker list.

Parity evidence so far: through `PreferredOCR` with discovered
models on this machine (eng/fas/osd installed), 2026-12-31, the
screenplay fixture page read word-identical to the CLI — scene
numbers kept where the CLI dropped them — at mean line confidence
0.991, and the Persian fixture line read correctly (سلام دنیا)
where the CLI garbled it; a language with no installed model
returned none. First read including model load: 4.7s English
against the CLI's 1.8s, 0.38s Persian against 0.58s. On the dirty
Alien (1979) scan, tompouce's
structured read measured mean word confidence 0.938 (2026-12-29,
the benchmark Accolade's OCR was iterated against; the clean
Aliens scan read basically perfectly). The structure and
typographic evidence is consumed by the reading path, so a scan
feeds the guesser the same kinds of evidence a text layer does.
Still open, and now quality questions rather than dependency
blockers: a scored real-scan corpus (skewed, speckled,
multi-column, tables, headers/footers, mixed sizes, bold/italic)
against the CLI on the same pages, with the role/weight/shear
thresholds checked against it; repeatable per-page timing,
browser included; confidence-vs-correctness calibration (word
confidence is mean char peak softmax, not Tesseract's `x_wconf`;
role scores are uncalibrated heuristics, and the suspect and role
thresholds here are tuned to those scales).
