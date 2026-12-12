# Fields and bibliography (InQuire 0.4.1, 2026-12-10)

Repro files: `../roundtrip-041/nudge-fields/` (`build_fields.py`,
`fields.docx`, `fields.dj`, `build_probe3.py`, `probe3.docx`, `probe3.dj`).
Test files built with python-docx + raw OOXML, the way Word writes it;
validated by LibreOffice headless conversion to PDF.

Commands: `inquire outline fields.docx`, `inquire check fields.docx`,
`inquire convert fields.docx fields.dj`. `check` says `ok` throughout —
all three losses below are silent.

## What survives

- REF `\h`: `See [Target chapter](#TargetChapter) on page 1, …` — kept as
  a link. The heading correctly takes the bookmark as its id
  (`# Target chapter {#TargetChapter}`).
- PAGEREF without `\h`: plain `1`. PAGEREF `\h`: link `[1](#TargetChapter)`.
- DATE `\@ "dd MMMM yyyy"`: result kept as text, `Dated 10 December 2026.`
- BIBLIOGRAPHY field (fldChar form, in a Bibliographies-gallery sdt):
  rendered result kept as text — `Kiefte, J. (2026). Test-driven reading.
  Barreiro: Self-published.`

## What is lost

- **CITATION in an sdt**: `CITATION Kiefte2026 \l 1033` inside its sdt
  (result "(Kiefte, 2026)", sdt carrying `w:dataBinding` to the
  bibliography store) → `As Kiefte showed .` — the citation is gone.
- **TOC sdt**: a block-level `w:sdt` with gallery "Table of Contents",
  holding the `TOC \o "1-3" \h \z \u` field and rendered entry lines →
  nothing in the `.dj`; `outline` shows `{=raw #p7 kind=w:sdt …}`.
- **Bibliography sources part**: `customXml/item1.xml` with `b:Sources`
  holding two sources — cited `Kiefte2026` (Book) and uncited `Dixon2020`
  (JournalArticle) — → no trace anywhere in the `.dj`; the uncited source
  is invisible too.

## The headline: it's not the field, it's the nested paragraph

Follow-up probe `probe3.docx` (three inline sdts in one document,
`inquire convert probe3.docx probe3.dj`):

1. sdtContent holding **runs directly**: `A ` + sdt("plain runs") + ` B.`
   → `A plain runs B.` — kept.
2. sdtContent holding a **`w:p` with plain text, no field at all**:
   `C ` + sdt(`<w:p>`"nested para text") + ` D.` → `C  D.` — "nested para
   text" dropped.
3. sdtContent holding a **`w:p` with a PAGE field** (result "7"):
   `E ` + sdt(`<w:p>`PAGE field) + ` F.` → `E  F.` — the "7" **and** the
   `{{page}}` marker both dropped.

So the exact condition is: **an inline content control whose sdtContent
holds a `w:p` loses the whole paragraph's content.** The mechanism is in
`ooxml/readruns.go`: `walk()` has cases for `r`, `hyperlink`, `ins`/`del`,
`smartTag`/`customXml`, `sdt`, `fldSimple`, bookmarks — but **no case for
a nested `w:p`**, so it falls to `default: ps.skip(...)`. Word's normal
shape for a citation sdt is exactly `sdtContent > w:p`, which is why real
Word citations read empty. The field is innocent; the nested paragraph is
what gets skipped. (A block-level sdt escapes this because `unwrapped()`
in `body.go` replaces it with its content paragraphs at body level —
that's why the BIBLIOGRAPHY sdt survived while the inline CITATION sdt
didn't.)

This refines the earlier 0.4.1 finding (a): it is not "fields in sdts lose
their results", it is "a nested paragraph inside an inline sdt is skipped
wholesale" — a one-case gap in the run walker, and it happens to be exactly
the shape Word uses for every citation.

## The other two findings, precisely

- **TOC: lost by design, silently.** `body.go:unwrapped()` deliberately
  keeps a TOC sdt out ("Word made it from the headings, its page numbers
  Word's pages'"), it falls through to `rawItem()`, and the .dj writer
  drops raw blocks. Defensible for page numbers, but the user gets no TOC
  and no warning — and `check` says `ok`. (Note: `outline`/`get` read
  with `Passthrough: true`, so they show both sdts as raw; `convert`
  unwraps the non-TOC one. That's why outline's `#p8 raw w:sdt
  BIBLIOGRAPHY` and the .dj's surviving bib line coexist.)
- **Sources part: unread, so Word's whole reference apparatus degrades.**
  No code reads `customXml/item1.xml`. Combined with the sdt drop, a Word
  document's references come through as: in-text citations vanish, the
  source list is invisible (cited and uncited alike), and only the
  BIBLIOGRAPHY field's pre-rendered result text survives as a plain
  paragraph. InQuire can never turn that into `[@Kiefte2026]` citations or
  a generated bibliography.
