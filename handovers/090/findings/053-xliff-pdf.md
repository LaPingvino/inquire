# XLIFF + glossary and PDF reading re-probe (InQuire v0.5.3, 2026-12-10)

Binary: `inquire v0.5.3` (`go install github.com/LaPingvino/inquire@v0.5.3`).
Repro files: `../roundtrip-053/nudge-xliff/` (`doc.dj`, `doc.docx`,
`doc.xlf`, `doc-pt.xlf`, `doc-pt-adv.xlf`, `doc-dj.xlf`,
`doc-dj-pt.xlf`, `doc-top.dj`, `doc-weird.dj`, `fb/`, `fb2/`,
`hf.docx`, `hf.dj`, `terms.toml`, `translate.py`, `translate-dj.py`)
and `../roundtrip-053/nudge-pdfread/` (`doc.dj`, `doc-lo.docx`,
`lo-out/doc-lo.pdf`, `lo-back.dj`, `stress-scripts.dj`, `stress.pdf`,
`stress-back.dj`, `submix1/3.dj`, `cjk.dj`, `cjk.pdf`, `cjk-back.dj`).
Inputs copied unchanged from the 0.5.2 repros; all outputs
regenerated with 0.5.3.

Re-checks the still-open findings of `052-xliff-pdf.md` against the
0.5.3 tag. Verdicts below are per finding: **fixed** or **still
present**. Headline: everything still open is now fixed — no
still-open finding from 052 survives, and no new finding turned up.

## XLIFF + glossary

### Finding 3 (052): `translate="no"` advisory only — fixed

Same adversarial probe as 0.5.0/0.5.2: a `<target>` added to the
`translate="no"` quotation unit p4.1 in `doc-pt-adv.xlf`
(`A roda do moinho gira devagar, mas nunca para.`).

```
$ inquire merge doc-pt-adv.xlf --like doc.docx -o doc-pt-adv53.docx
wrote doc-pt-adv53.docx: 7 places translated into pt
  not translated, kept in the source language (2): p4.1 p9
  quotations still to get their authorised translation (1): p4.1
  targets ignored: a quotation from a published source takes its authorised translation, not a new one (1): p4.1
```

Expected (0.5.2 behaviour): 8 places, p4.1 dropped from "still to
get", the translator's Portuguese quote silently applied. Actual:
7 places, p4.1 stays in "still to get", the ignored target is
reported by name, and `word/document.xml` in the output contains
the English quote (`The mill wheel turns slowly, but it never
stops.`) and not the Portuguese one. The advisory is now enforced
on merge.

### Finding 4 (052): folder bundles can't be merge targets — fixed

```
$ inquire merge doc-dj-pt.xlf --like fb -o fb-pt
wrote fb-pt: 8 places translated into pt
  not translated, kept in the source language (2): b4.1 b7
  quotations still to get their authorised translation (1): b4.1
```

Expected (0.5.2 behaviour): failure with the blank-format-name
error (*"a translation merged into fb is written as a too"*).
Actual: exit 0, `fb-pt/` is a folder bundle whose `content.dj`
is the translated document — heading, paragraphs and front matter
(`title = "Um passeio junto ao rio"`, `lang = "pt"`).

### Finding 1 (052): title translation on the `.dj` path — fixed

Regenerated the `.dj`-sourced XLIFF, translated it with
`translate-dj.py`, merged back:

```
$ inquire convert doc.dj doc-dj53.xlf --target-lang pt
$ python3 translate-dj.py          # targets: 8
$ inquire merge doc-dj-pt.xlf --like doc.dj -o doc-dj-pt53.dj
wrote doc-dj-pt53.dj: 8 places translated into pt
```

The merged `.dj` front matter is now translated, not written
verbatim:

```
+++
[meta]
title = "Um passeio junto ao rio"
author = "Test Author"
lang = "pt"
+++
# Um passeio junto ao rio {lang=pt}
```

And converting the merged `.dj` on to `.docx` writes the
Portuguese title and `pt` into `docProps/core.xml`
(`<dc:title>Um passeio junto ao rio</dc:title>`,
`<dc:language>pt</dc:language>`). In 0.5.2 the heading was
translated but the front matter stayed English; now the metadata
follows the translation.

### Finding 2 (052): `srcLang="und"` knock-ons — all fixed now

- **(a) Fixed.** The documented command works without the extra
  flag. After regenerating the merged docx (`merge doc-pt.xlf
  --like doc.docx -o doc-pt.docx`, 7 places translated):

  ```
  $ inquire check doc-pt.docx --glossary terms.toml --source doc.docx
  warning glossary #p2: "river" (2×) is "rio" here, found 0×
  ```

  In 0.5.2 this warned `glossary_language … no terms for "en"`
  and the `ribeiro` error went unflagged unless `--lang pt` was
  added. The documented command now checks the translation.
- **(b)** Fixed in 0.5.2, not re-tested (unchanged code path).
- **(c) Fixed.** The merged-`.dj` glossary check is no longer
  blinded by the stale `lang`:

  ```
  $ inquire check doc-dj-pt53.dj --glossary terms.toml --source doc.dj
  warning glossary #b2: "river" (2×) is "rio" here, found 0×
  ```

  In 0.5.2 this warned `the glossary has no terms for 'en'` and
  never flagged `ribeiro`. It follows from the Finding 1 fix: the
  merged `.dj` now carries `lang = "pt"`.

### Minor (052): top-level front-matter keys silently ignored — fixed

```
$ inquire convert doc-top.dj doc-top53.xlf --target-lang pt
srcLang="en"            # was "und" in 0.5.2
$ inquire convert doc-top.dj doc-top53.docx
```

`docProps/core.xml` now carries the top-level keys:
`<dc:title>Top Level Title</dc:title>`,
`<dc:creator>Nobody</dc:creator>`,
`<dc:language>en</dc:language>`, and the title is in the body.
`inquire check doc-top.dj` still says `ok` with no warning — which
is now correct, since the keys are honoured rather than ignored.

### No-regression smoke checks (0.5.2 fixes in these areas)

- `convert doc.docx doc53.xlf` still says `srcLang="en"`.
- `convert hf.docx hf53.xlf` still exports `Header-p1` and
  `Footer-p1` units.

## PDF reading + CJK

### LibreOffice-made PDF — both flaws fixed

Regenerated the foreign PDF the same way as 0.5.2
(`soffice --headless --convert-to pdf doc-lo.docx`) and read it
back:

```
$ inquire convert lo-out/doc-lo.pdf lo-back.dj
$ inquire outline lo-out/doc-lo.pdf
    #first-section/3         quote              A quotation, set apart from the body text, to see …
```

- **(a) Fixed.** The blockquote is recovered as a `quote`
  (outline) and as `> A quotation, set apart from the body text,
  to see whether the PDF reader recovers it as a quote or as flat
  text.` in `lo-back.dj:18`. In 0.5.2 it came back a plain
  paragraph.
- **(b) Fixed.** No split words: `:18` reads `flat text` (was
  `fla t`) and `:28` reads `…qui officia deserunt…` (was
  `offic ia`). The visual-line join now re-joins words split
  across lines in the foreign PDF.

### Sublists unified to the first style — fixed

Both orders, both Office paths, round-trip exactly now:

```
# input (submix1.dj)            # after .dj → .docx → .dj
- b                              - b
  e) first                         e) first
  f) second                        f) second
- d                              - d
  5. five                          5. five
  6. six                           6. six
```

`submix3.dj` (reversed order) is likewise exact, and the `.odt`
path (`submix1.dj → .odt → .dj`) keeps both styles too. In 0.5.2
the second sublist was re-typed to the first sublist's style on
both paths (shared numbering definition). This also closes L5
from `052-tables-lists.md`, same root cause, from this side.

### No-regression smoke checks

- **Glyph collapse, still fixed.** `stress-scripts.dj` → PDF →
  read back: the emoji line is exact (`Simple 😀 🎉 ✅, with skin
  tones 👍🏽 👋🏿, joined sequences 👩‍💻 👨‍👩‍👧‍👦 🏳️‍🌈, flags 🇧🇷
  🇳🇱 🇯🇵 and keycaps 1️⃣ #️⃣.`).
- **InQuire-made PDF read-back, still exact.** `doc.dj` → PDF →
  outline shows `heading1/heading2/heading3`, `list` (3 items),
  `quote`, `table 4×2`; structure fully recovered.
- **CJK read-back, still exact.** `cjk.dj` → PDF → read back,
  text identical modulo front-matter shape.

## Verdicts at a glance

| 052 finding | 0.5.3 verdict |
|---|---|
| XLIFF 3: `translate="no"` advisory | **Fixed** (ignored target reported, quote untouched) |
| XLIFF 4: folder bundles unmergeable | **Fixed** (writes a translated folder bundle) |
| XLIFF 1: title lost on `.dj` path | **Fixed** (front matter + core.xml follow) |
| XLIFF 2a: documented glossary check needs `--lang pt` | **Fixed** |
| XLIFF 2c: merged-`.dj` glossary blinded | **Fixed** (follows from Finding 1) |
| XLIFF minor: top-level front-matter keys | **Fixed** (read; core.xml carries them) |
| XLIFF: `srcLang="en"`, headers/footers | Still good (smoke) |
| PDF: LO blockquote lost | **Fixed** (recovered as quote) |
| PDF: LO split words (`fla t`, `offic ia`) | **Fixed** (re-joined) |
| PDF: mixed-style sublists unify to first | **Fixed** (both paths, both orders; closes L5 too) |
| PDF: glyph collapse, CJK, InQuire-made read-back | Still good (smoke) |

No new findings. Nothing still open from the 052 XLIFF/PDF round.
