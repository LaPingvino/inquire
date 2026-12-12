# Merge `--by place` (InQuire main, pre-0.5.0, 2026-12-10)

Binary: `v0.4.2-0.20261210201339-15440e839ceb` (main, pre-0.5.0 tag).
Repro files: `../roundtrip-050/nudge-byplace/` (`build_byplace.py`,
`template.docx`, `filled.dj`, `ref-inquire.pdf`, `filled-lo.docx`,
`filled-lo.pdf`, `out-inquire.docx`, `out-lo.docx`, `probe*.docx`).

**Test set:** `template.docx` (filler-only workbook, python-docx
defaults, Letter/Calibri), `filled.dj` → `ref-inquire.pdf` (InQuire
render, A4, 2 pp, Exercise 3 on p1), `filled-lo.docx` → `filled-lo.pdf`
(LibreOffice, Letter, Liberation Serif, 3 pp, Exercise 3 on p2 — a
genuinely different page break, plus extra Exercise 2 content). Commands:
`inquire merge ref-inquire.pdf --like template.docx --by place -o
out-inquire.docx` and the same for `filled-lo.pdf` → `out-lo.docx`.
Verified by converting both outputs to `.dj` and comparing
character-for-character against the known source texts.

## Finding 1 (headline): a bracketed "[Write …]" placeholder is invisible to `slots`, and `--by place` then silently discards the reference text that lands on it

- `slots` found only 4 slots in the template; the `[Write your answer
  here]` paragraph is in none of them.
- **Exact condition, verified in source** (`slots/filler.go`): the
  bracketed prompt regex
  `^\[(type|enter|insert|add|your|typ|klik|tapez|escriba|digite|geben)[^\]]*\]$`
  omits `write` (also `click`, `choose`, `select`) from its verb list,
  while the un-bracketed regex `^(type|enter|insert|add|write) … here\b`
  includes it. Pinned down with three probe docs
  (`probe-placeholders.docx`, `probe2.docx`, `probe3.docx`, 30+
  variants): `[Write your answer here]`, `[Write your name]`, `[Click
  here to enter text]`, `[Choose a file]`, `[Select an item]` all
  undetected; `[Type …]`, `[Enter …]`, `[Add …]`, `[Your …]` detected;
  unbracketed `Write your answer here` detected.
- **Consequence in the merge:** the undetected paragraph becomes an "own
  text" item in the placer's DP alignment (`slots/place.go`, `flow` /
  `align`), and the reference lines landing on it are reported as "the
  sample's own text" and dropped. InQuire-PDF merge: answer B ("My
  favourite season…", 16 words) lost all but its last word — the slot got
  `rain.` + 2×C (97 words, exactly 1 + 2×48). LO-PDF merge: B vanished
  entirely (LO fits B on one line, so the whole line went to the own
  item). The placeholder text itself **survives** in the output. Merge
  exits 0, `inquire check` says `ok` on both outputs; the loss is visible
  only if you read the merge report's "the sample's own text" lines.
- Real-world bite: `[Write …]` is a natural human placeholder; a filler
  template using it silently loses that answer.

## Finding 2: a source paragraph spanning a page break in the reference PDF comes back as two paragraphs

- Three instances, each exactly at the PDF's page break (verified against
  `pdftotext` per page): InQuire merge, D1+D2 split at "Even so, someone
  always tries…"; LO merge, a C2 paragraph split at "fresh bread from the
  bakery…"; LO merge, D3+D1 split at "Mondays, when the staff…".
- **Mechanism** (`slots/place.go`, `paragraphs()`): it cuts at `page := d
  < 0` — a line whose Y is above the previous line's (new page) forces a
  paragraph break. Joined text is complete and correct in all three
  cases; only the segmentation changes. So the filled document's
  paragraphing follows the reference PDF's pagination, not the source's —
  the same source paragraph splits at different points depending on where
  the reference breaks.

## Non-finding: the different page break did NOT confuse placement

- LO PDF (3 pp, Exercise 3 on p2) vs template (slot p11 on p1) vs InQuire
  PDF (2 pp, Exercise 3 on p1): every slot's text landed in the right
  slot, verified char-for-character — joined text identical for Exercises
  1, 3 and 4 in **both** merges. The placer matches in reading order with
  a DP cost model (look, x-position, expected line count), not by page
  number (`align()` in `slots/place.go`). The hard case works; the
  failures are the placeholder detection and the paragraph splitting.
