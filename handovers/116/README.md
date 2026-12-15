# 116 — PT–Tetum legal dictionary: limitations from real use (2026-12-15)

Source report (Portuguese, verbatim): `limitacoes-originais.md`.
Real document: PT–Tetum legal dictionary, ~224k words, A4 two
columns, mirrored margins, Noto Serif 9.5pt, hanging-indent entries,
running section header, page/total footer, PT hyphenation.
InQuire 0.25.0: 271pp tagged PDF in ~11s (283pp/~14s with citations
+ generated bibliography), DOCX ~1s, `check` ~9s. It held up; what
follows is what a reference book still misses. Probe: `probe.dj`
(two columns, justify, 28pt letter heading, ◇/⁓, small-caps,
headword header fields), checked/rendered on v0.25.0 here.

## Requests, with verification status

1. **PDF justification.** `align = justify` sets left in PDF
   (DESIGN.md says so). Narrow dictionary columns want a justified
   block; ideally word-spacing control.
2. **Tetum hyphenation.** Patterns shipped: de/en/eo/es/fr/it/nl/pt
   (hyphen/patterns) — no Tetum; PT patterns break Tetum wrongly
   («ar-madór», «la-kohi»). Ask: user-supplied patterns and/or Tetum
   patterns; per-document hyphenation exceptions generally.
3. **Dictionary guide-words.** `{{section}}` works; no first/last
   entry on page. Verified: `header="{{first-headword}} – {{last-headword}}"`
   prints literally, no warning. Ask: `{{first-headword}}` /
   `{{last-headword}}` (or equivalent), configurable truncation
   (e.g. first three letters); also warn on unknown header fields.
4. **Overflow false positives.** Report: `check` claims one-letter
   28pt headings («H», «F», «O») and «Referências» exceed the column
   by tens of points / break letter by letter; visually fine.
   Not reproduced in probe.dj (28pt «H» + «Referências», two
   columns: no warning) — may need their exact styles or the
   generated-bibliography heading. Ask: fix measurement, or
   suppress warnings per style. Note `[check] ignore` / `--ignore`
   already exist per code (CHECKS.md) — per-style is the gap.
5. **One layout for the whole document.** Two columns also trap
   title page/front matter in one column; no per-section column
   change found. docs/SECTIONS.md designs parts/masters (columns
   per master) but marks only start/numbering/running heads done.
   Ask: layout per section/part, or column-spanning blocks.
6. **True small caps.** Verified: `small-caps = true` →
   `unknown_property … ignored`. Simulated with smaller caps +
   letter-spacing. Ask: `small-caps` style property, OpenType
   feature when present (pdfread already detects small caps in).
7. **Glyph fallback warning.** ◇ U+25C7 and ⁓ U+2053 render, but ⁓
   looks like keyboard ~ and once printed as «~» in the user guide;
   unclear font vs silent substitution. Probe: both in PDF text
   layer, no glyph_missing. Ask: `check` warning when a glyph
   falls back to a reserve font or is substituted.
8. **Citations.** Works at scale (3,116 «cfr.» → `[@sigla, loc]`,
   322 refs, bibliography in PDF+DOCX), but: default author–year
   style wrong for legal siglum citations (custom CSL needed);
   CSL sentence-cases PT titles («Código de processo civil»), no
   obvious preserve-case; bibliography lands at end or `{#refs}`
   div, while a dictionary's list of cited instruments belongs in
   front matter — div works, but titling/styling it like other
   sections hits item 4's warning. Ask: bundled legal/siglum CSL,
   configurable case preservation, bibliography title/style control.
9. **Dialect warning volume.** `dialect_spelling` aggregated over
   6,352 blocks (generated source uses Markdown `*x*` bold) is
   correct but unactionable at that volume. `[check] ignore`
   already suppresses by code; ask remains: declare dialect in
   frontmatter so generated sources don't warn at all.
10. **Docs/recipes.** README says first version; in practice a
    283pp book composed without failing. Most missed: reference-
    book recipes (dictionaries/manuals) — guide-words, per-section
    layout, legal citations, entry index.

## What worked especially well (their words, condensed)

Speed (whole book recomposed in seconds → iterate typographic
conventions with the author live); character styles with colour/
spacing/background/radius (labels); `check` per-page report and
PNG page rendering for visual proof; one source → tagged PDF +
editable DOCX with styles/columns/header/pagination; Pandoc/CSL
citations with generated bibliography in both formats.

## Update 2026-12-15: item 4 reproduced and fixed (branch)

With the exact styles (`InQuire_estilos_dicionario.toml`) and the
generated-bibliography header note, reproduced at scale: a synthetic
dictionary (7,280 entries, 322 references, same layout/styles)
warned `text_outside #h` page 117, 31.4pt past its 237pt column —
and minimally: a one-letter heading at a right column's foot, kept
with what follows onto the next page, warns tens of points past.

Cause: `block` took the heading's left from the column it started
in, then `keepAhead` (keep-with-next) moved it to the next column
or page, and its right was read from the new frame — a width of
less than nothing, so every letter measured past the column and a
word like «Referências» broke letter by letter in the check's
layout, though it printed correctly. Scale mattered only because
a letter heading must land at a right column's foot.

Fix on `muse-handover116` (`c506b7859478`): left/origin refreshed
after `keepAhead` for paragraphs, headings, tables and boxed
groups. Regression test `TestKeptHeadingNextPageFits`
(check/layoutcheck); synthetic dictionary and minimal repro now
check clean of `text_outside`/`word_broken`. Author prefers to
wait for the branch to merge into main before testing — queued
their side for the merged version.
