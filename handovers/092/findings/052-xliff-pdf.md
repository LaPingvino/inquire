# XLIFF + glossary and PDF reading re-probe (InQuire v0.5.2, 2026-12-10)

Binary: `inquire v0.5.2` (`go install github.com/LaPingvino/inquire@v0.5.2`).
Repro files: `../roundtrip-052/nudge-xliff/` (`doc.dj`, `doc.docx`,
`doc.xlf`, `doc-pt.xlf`, `doc-pt.docx`, `doc-dj.xlf`, `doc-dj-pt.xlf`,
`doc-dj-pt.dj`, `doc-pt-adv.xlf`, `doc-pt-adv.docx`, `doc-top.dj`,
`doc-weird.dj`, `fb/`, `fb2/`, `hf.docx`, `hf.xlf`, `hf-pt.docx`,
`terms.toml`, `translate.py`, `translate-dj.py`) and
`../roundtrip-052/nudge-pdfread/` (`doc.dj`, `doc.pdf`, `doc-back.dj`,
`cjk.dj`, `cjk.pdf`, `cjk-back.dj`, `cjk-zh.dj`, `cjk-zh.pdf`,
`stress-scripts.dj`, `stress.pdf`, `stress-back.dj`, `doc-lo.docx`,
`lo-out/doc-lo.pdf`, `lo-back.dj`, `sublist.dj`, `sub5.dj`, `sube.dj`,
`submix1/2/3.dj`).

Re-runs the 0.5.0 probes in `050-xliff-glossary.md` and
`050-pdf-reading-cjk.md` against the 0.5.2 tag. Verdicts below are per
finding of those docs: **fixed**, **partly fixed**, or **still present**.
The documented "decided/left" items (`>` canonical for the default
Quote, canonical style order, ODT leading-as-line-height) were not
re-tested as bugs.

## XLIFF + glossary

### What works (headline flow, as designed)

- **Export:** `convert doc.docx doc.xlf --target-lang pt` — all
  translatable units, sourced quote `translate="no"` with its note,
  unsourced quote offered. Unchanged from 0.5.0.
- **Merge (`.docx` path):** `merge doc-pt.xlf --like doc.docx -o
  doc-pt.docx` — report exactly as designed (*"7 places translated
  into pt / not translated (2): p4.1 p9 / quotations still to get (1):
  p4.1"*), translations in the right places, bold/italic kept, quote
  untouched, attribution translated, only `word/document.xml` differs
  from the template.
- **Glossary:** `check doc-pt.xlf --glossary terms.toml` warns
  `warning glossary #p2: "river" (2×) is "rio" here, found 0×` (p2
  deliberately uses `ribeiro`); silent where the text is right.
- **Headers/footers in XLIFF — fixed.** A Word file with a header
  (`River Walks — field guide`) and footer exports units `Header-p1`
  and `Footer-p1`; translating the header and merging back puts
  `Passeios pelo rio — guia de campo` with `w:lang="pt"` in
  `word/header1.xml`, footer untouched. (Cut-down fixture `hf.docx`,
  built with python-docx.)

### Finding 1 (050 headline): title translation on the `.dj` path — partly fixed

The `.dj`-sourced XLIFF now has a `meta.title` unit, and `merge
doc-dj-pt.xlf --like doc.dj -o doc-dj-pt.dj` applies it — but only
halfway. The visible heading is translated:

```
# Um passeio junto ao rio {lang=pt}
```

but the front matter is still written verbatim:

```
title = "A Walk by the River"
lang = "en"
```

and converting the merged `.dj` on to `.docx` still writes the
English title and `en` into `docProps/core.xml`. The report still
counts the title ("8 places translated"). So the translator's title
translation now reaches the page but not the metadata — better than
0.5.0, still wrong in the place a catalogue, a search index, or a
glossary check looks.

### Finding 2: `srcLang="und"` — root cause fixed, knock-ons mixed

`convert doc.docx doc.xlf` now says `srcLang="en"`: the `.docx`
writer keeps the document language, so the reader has something to
recover. The three knock-ons:

- **(a) Partly fixed.** The documented `check doc-pt.docx --glossary
  terms.toml --source doc.docx` no longer fails outright (exit 0
  instead of exit 2), but it warns `warning glossary_language the
  glossary has no terms for "en"` and the `ribeiro` error goes
  unflagged. With `--lang pt` added it warns correctly on `#p2`. So
  the error is gone; the documented command still does not check the
  translation without the extra flag.
- **(b) Fixed.** The untranslated paragraph p9 and the quotation are
  marked `w:lang="en"` in the merged `.docx`; translated runs are
  `w:lang="pt"` (11 pt runs, 2 en runs).
- **(c) Still present**, as a knock-on of Finding 1's stale `lang`.
  `check doc-dj-pt.dj --glossary terms.toml --source doc.dj` warns
  *"the glossary has no terms for 'en'"* and never flags `ribeiro`.
  (Side change: `check` on a `.dj` now *requires* `--source` — exit 2
  with `check --glossary: give the document it translates with
  --source` — where 0.5.0 warned and carried on.)

### Finding 3: `translate="no"` still advisory only — still present

Adversarial probe, same as 0.5.0: a `<target>` added to the
`translate="no"` quotation unit p4.1 in `doc-pt-adv.xlf`. Merge
reports *"8 places translated into pt"*, the quotation drops out of
"still to get", and the output contains the translator's own
Portuguese quote — no warning anywhere. Unchanged.

### Finding 4: folder bundles still can't be merge targets — still present

`merge doc-dj-pt.xlf --like fb -o fb-pt` (and `-o fb-pt.inq`) fail
exactly as in 0.5.0: *"a translation merged into fb is written as a
 too"* — the error message still has a blank format name in it, too.

### Minor: top-level front-matter keys — still present

A `.dj` with `title`/`author`/`lang` as top-level keys in `+++` TOML
(`doc-top.dj`) still yields `srcLang="und"`, `check` still says `ok`
with no warning, and the title is still lost on `.docx` export
(`core.xml` empty). The *new* warnings do work for the other two
shapes Joop's 0.5.2 notes name: an unknown key inside `[meta]` gives
`warning unknown_meta … [meta] weirdkey is no metadata …`, and a
stray `meta.toml` in a folder bundle gives `warning unknown_layer …
not a layer of a bundle …`. Only the top-level-keys shape stays
silent.

### XLIFF ranking by severity

1. Title translation reaches the heading but not the front matter
   (Finding 1, half-fixed); the stale `lang="en"` still blinds the
   merged-`.dj` glossary check (Finding 2c).
2. `translate="no"` not enforced on merge (Finding 3).
3. Folder bundles can't be merge targets (Finding 4).
4. Documented glossary check needs `--lang pt` to actually check
   (Finding 2a).
5. Top-level front-matter keys silently ignored (minor).

## PDF reading + CJK

### InQuire-made PDFs — still fully recovered

`doc.dj` → `doc.pdf` → `doc-back.dj`: outline shows
`heading1/heading2/heading3`, `list` (3 items, `*bold*` kept),
`quote`, `table 4×2`; text identical modulo line-wrapping and the
added `kind = "document"` meta. Same as 0.5.0.

### CJK read-back — still exact; Mono ranking quirk still there

`cjk.dj` (Chinese / Japanese / mixed lines) renders and reads back
character-for-character. A `lang = "zh"` document still picks
`NotoSansMonoCJKsc-Regular` (and `-Bold`) — the Mono face for a
Chinese document is still a ranking quirk — but the read-back is
correct.

### The glyph-collapse bug — fixed (headline)

The 0.5.0 mechanism (a font lacking the run's glyphs draws CID 0,
`use()` keeps the first text recorded for gid 0, every missing glyph
reads back as that first character) is gone. `stress-scripts.dj` →
`stress.pdf` → `stress-back.dj`, the emoji line that came back as
`🎉 🎉 🎉` in 0.5.0 now reads back exactly:

```
Simple 😀 🎉 ✅, with skin tones 👍🏽 👋🏿, joined sequences 👩‍💻 👨‍👩‍👧‍👦 🏳️‍🌈, flags 🇧🇷 🇳🇱 🇯🇵 and keycaps 1️⃣ #️⃣.
```

`pdftotext` on the same PDF agrees. Full-document comparison:
33 paragraphs back, 33 in the source; the only differences after
normalising heading ids, `{lang=…}` spans and table separators are
that inline lang spans (`[سلام]{lang=ar}`) lose their brackets and
lang on read-back — text survives, and an untagged PDF carries no
span structure to recover, so this is a limitation, not a mis-read.

### LibreOffice-made PDF — same two flaws as 0.5.0, still present

`doc.dj` → `doc-lo.docx` → LibreOffice headless PDF →
`lo-back.dj`:

- **(a)** The blockquote is still a plain paragraph (outline shows
  `para` where the InQuire-made PDF gives `quote`).
- **(b)** Words split across visual lines still come back with a
  space in the middle: `lo-back.dj:18` `…as **fla t** text.`,
  `:28` `…qui **offic ia** deserunt…`.

Same as 0.5.0; both are properties of reading an untagged foreign
PDF, not mis-reads.

### Djot sublist starting at "e)" or "5." — fixed, with one new edge

Single sublists survive exactly on the `.docx` and `.odt` paths
(`sub5.dj`, `sube.dj` — `5. five / 6. six` and `e) first / f) second`
both round-trip unchanged). But a **new edge case**: two sublists
under different items of one outer list, styled differently, get
unified to the *first* sublist's style:

```
# input (submix1.dj)            # after .dj → .docx → .dj
- b                              - b
  e) first                         e) first
  f) second                        f) second
- d                              - d
  5. five                          e) five      <- was 5.
  6. six                           f) six       <- was 6.
```

Reversed order (`submix3.dj`: `5.` first, then `e)`) gives the
mirror image — `e) first` becomes `5. first`. Same on the `.odt`
path. No text is lost, but the marker style is rewritten. Mechanism,
from `word/numbering.xml`: the two sublists share one numbering
definition (one `abstractNum`, `lowerLetter`, `start 5`), so the
level's format is defined once, from whichever sublist comes first.
Minor, but it is a fidelity loss in exactly the area just fixed.

## Verdicts at a glance

| 050 finding | 0.5.2 verdict |
|---|---|
| XLIFF 1: title lost on `.dj` path | Partly fixed (heading yes, front matter/core.xml no) |
| XLIFF 2: `srcLang="und"` | Root fixed; (a) partly, (b) fixed, (c) still present |
| XLIFF 3: `translate="no"` advisory | Still present |
| XLIFF 4: folder bundles unmergeable | Still present |
| XLIFF minor: top-level front-matter keys | Still present (new `unknown_meta`/`unknown_layer` warnings work for other shapes) |
| XLIFF headers/footers | Fixed (export + merge-back) |
| PDF: InQuire-made read-back | Still exact |
| PDF: CJK read-back | Still exact (Mono pick quirk remains) |
| PDF: glyph collapse (emoji/🎉) | **Fixed** |
| PDF: LO quote + split words | Still present (untagged-PDF limitation) |
| PDF: sublist e)/5. swallowed | Fixed |
| **New:** mixed-style sublists unify to first style | New minor finding |
