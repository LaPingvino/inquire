# XLIFF round trip and glossary check (InQuire main, pre-0.5.0, 2026-12-10)

Binary: `v0.4.2-0.20261210201339-15440e839ceb` (main, pre-0.5.0 tag).
Repro files: `../roundtrip-050/nudge-xliff/` (`doc.dj`, `doc.docx`,
`doc.xlf`, `doc-pt.xlf`, `doc-pt.docx`, `terms.toml`, `translate.py`).

**Source doc** (built as `.dj`, converted to `.docx`): heading "A Walk by
the River", two paras (one with bold/italic runs), a sourced quotation
(`{source="João Pereira, Mills of the Valley, p. 12" lang=en}`), an
unsourced quote, a 2-item list, a final para left untranslated on purpose.
Glossary term: `river` → `rio` in `terms.toml` (`[pt]`).

Commands: `inquire convert doc.docx doc.xlf --target-lang pt`, translate
the targets, `inquire merge doc-pt.xlf --like doc.docx -o doc-pt.docx`,
`inquire check doc-pt.docx --glossary terms.toml --source doc.docx`.

## What works

- **Export:** `convert doc.docx doc.xlf --target-lang pt` produces all
  translatable units (heading, paras with `<pc>` bold/italic markup
  preserved, both quotes, list items). The sourced quote is
  `translate="no"` with the note *"Quotation from a published source: use
  its authorised translation, do not translate it yourself."*; the
  unsourced quote is offered for translation. The reader even reconstructs
  the quote+Attribution pairing from a plain `.docx` (the quote survived a
  `.dj → .docx → .dj` round trip as `>` + `{.Attribution}` para).
- **Merge (`.docx` path):** `merge doc-pt.xlf --like doc.docx -o
  doc-pt.docx` — report exactly as designed: *"7 places translated into
  pt / not translated, kept in the source language (2): p4.1 p9 /
  quotations still to get their authorised translation (1): p4.1"*.
  Output verified: translations in the right places, bold/italic kept,
  quote untouched in English, attribution translated (`pág. 12`), list
  items translated, p9 kept in English, `w:lang="pt"` on translated runs,
  and only `word/document.xml` differs from the template — every other
  part byte-identical.
- **Glossary:** with `terms.toml` (`[pt] "river" = "rio"`), `check
  doc-pt.xlf --glossary terms.toml` warns `warning glossary #p2: "river"
  (2×) is "rio" here, found 0×` (p2 deliberately used `ribeiro`), and
  stays silent on p3 and the heading (both use `rio`). The all-correct
  variant merges and checks `ok`, exit 0. The warning fires only where it
  should.

## Finding 1 (headline): translating the title does nothing on the `.dj` path

The `.dj`-sourced XLIFF has no heading unit — the title is a `meta.title`
unit. `merge` applies its target to `b.Meta.Title` and counts it ("7
places translated"), but the written `.dj` still has the English title
everywhere: front matter, heading, and (after converting on)
`docProps/core.xml`. Root cause, verified in source: `Bundle.Text()`
writes a single file's **original `b.Front` verbatim** — `xliff.Apply`
updates `Meta.Title`/`Meta.Lang` in memory, but the writer never
re-encodes them. (Folder bundles use `joinedFront()`, which does re-encode
changed tables — but see Finding 4.) The `.docx` path is unaffected
because there the title is a heading unit. So a translator's title
translation is counted, reported as done, and silently lost — the worst
kind: the report claims success.

## Finding 2: `srcLang="und"` on the `.docx` path, with three knock-ons

`convert doc.docx doc.xlf` says `srcLang="und"` even though the source
declares `lang="en"` — because the `.docx` writer never writes the
document language (the known 0.4.1 lang-drop bug), so the reader has
nothing to recover. The `.dj → .xlf` path gives `srcLang="en"` correctly.
Knock-ons, all verified:

- (a) The documented command `check doc-pt.docx --glossary terms.toml
  --source doc.docx` **fails outright** (exit 2: *"the translation's
  language is not known: give --lang"*). It only works with `--lang pt`
  added. A translator tool receiving `srcLang="und"` has the same problem.
- (b) The untranslated paragraph p9 gets **no language marking** in the
  merged `.docx` (no `w:lang` at all), although `apply.go` promises "a
  place left untranslated is marked as in the source language" — `setLang`
  skips `"und"`. On the `.dj` path (srcLang `en`) it is correctly marked
  `{lang=en}`.
- (c) `check doc-dj-pt.dj --glossary …` (the merged `.dj`, whose front
  matter still says `lang="en"` per Finding 1) only warns *"the glossary
  has no terms for 'en'"* — the Portuguese text is never checked at all,
  so the `ribeiro` error goes completely unflagged. The same check on the
  XLIFF warns correctly on `#b2`.

## Finding 3: `translate="no"` is advisory only — merge applies a translated quotation without a word

Adversarial probe: added a `<target>` to the `translate="no"` quotation
unit p4.1. Merge happily reports *"8 places translated into pt"*, the
quotation vanishes from "still to get", and the output contains the
translator's own Portuguese quote. `put()` in `xliff/apply.go` applies any
unit with a target regardless of `quoted`; the flag only affects the report
when there is *no* target. A CAT tool that auto-fills targets (or a
translator ignoring the note) silently overwrites an authorised quotation,
and nothing in the report hints at it. Whether this is a bug or a design
choice is for Claude/Joop — but the report's silence is the sharp edge.

## Finding 4: a translation cannot be merged into a folder bundle at all

`merge doc-dj-pt.xlf --like folder -o folder-pt` / `-o folder-pt.inq`
both fail: *"a translation merged into folder is written as a  too"*.
`formats.ByExtension("")` returns no format, so the same-format check can
never pass for a folder sample. Folder bundles can be XLIFF *sources*
(export works, `srcLang="en"`), but never merge *targets* — so the
single-file `.dj` path, with Finding 1's stale front matter, is the only
bundle merge path.

## Minor: top-level keys in `+++` TOML front matter are silently ignored

The first fixture wrote `title`/`author`/`lang` as top-level keys in `+++`
TOML. The model never sees them — `frontMatter` only decodes `[meta]` —
so `srcLang` came out `"und"` and title/author vanished on the `.docx`
round trip, while the file itself still *looks* correct (the `.dj` writer
passes the front matter through verbatim). Same silent-ignore family as
the earlier probes; the documented form is `[meta]`, but nothing warns
when you write it the other way.

## Ranking by severity

1. Title translation silently lost on the `.dj` merge path, report claims success.
2. `srcLang="und"` from `.docx` → glossary check errors without `--lang`, untranslated places unmarked, merged `.dj` unchecked.
3. `translate="no"` not enforced on merge — a translated quotation slips through silently.
4. Folder bundles can't be merge targets at all.
5. Top-level front-matter keys silently ignored (fixture trap, same family).
