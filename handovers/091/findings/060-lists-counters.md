# Lists, counters, `.inqs` and paths probe (InQuire 0.6.0, 2026-12-11)

Probe of the 0.6.0 list batch against `inquire v0.6.0`: the marker
rule (the old L6), named lists, named counters, `.inqs` exactness,
loss reporting when saving as text, and one-based paths.

Repro files: `../roundtrip-060/` — `marker.dj`, `named.dj`,
`named-anywhere.dj`, `once.dj`, `wrong.dj`, `counters.dj`,
`paths.dj`, `probe2.docx` (copied from the 0.5.3 lists/frames
probe), `tab-loss.inqs`, and the converted outputs beside them.

Headline: **the claims hold.** L6 is fixed by the marker rule;
named lists continue across other content and survive DOCX, ODT,
DOC, RTF and HTML (DOC keeps the continuation but renames the list
`list-1`); counters print in PDF, survive DOCX and ODT, and
LibreOffice numbers both files correctly; `.inqs` → `.inqs` and
`.inq` → `.inqs` are byte-identical on a non-trivial document; a
lossy save as `.dj`, `.md` or a folder warns with the structural
path; paths count from 1.

## 1. Marker rule — L6 FIXED

- Command: `inquire outline marker.dj`,
  `inquire outline marker.dj --inqs`,
  `inquire convert marker.dj marker-rt.dj`.
- Input: `1. a` / `2. b`, blank line, `4. c` / `5. d`; then
  `1. e` / `2. f`, blank line, `3. g` / `4. h`.
- Expected: the first pair is two lists, the second starting at 4
  (a number that does not follow on starts a new list); the
  follow-on case is the question — one list or two?
- Got: exactly that. Outline shows two 2-item lists for a–d, and
  the tree has `(list :ordered true :start 4 …)` for c/d. The
  follow-on case (`3.` after `1. 2.` across a blank line) reads as
  **one loose 4-item list** (`:loose true`), not two. The `.dj`
  round trip is unchanged, blank lines and written numbers kept.
- Verdict: L6 fixed. A blank line alone does not split a list;
  the written marker decides — non-following number, new list;
  following number, same list (loose).

## 2. Named lists — continue anywhere; survive all five formats

- Command: `inquire convert named.dj named.<ext>` and back to
  `.dj`, for `docx`, `odt`, `doc`, `rtf`, `html`;
  `inquire check` on each.
- Input (`named.dj`): `{list=steps}` before `1. first` /
  `2. second`, an intervening paragraph, then `{list=steps}`
  before `3. third`. A second input (`named-anywhere.dj`) puts a
  table and a heading between the two halves.
- Expected: one named sequence continuing at 3 wherever the
  second half stands; name and numbering survive each format.
- Got: DOCX, ODT, RTF and HTML round-trip byte-for-byte at the
  `.dj` level — `{list=steps}` and `3. third` intact, `check`
  `ok`. The table-plus-heading variant also round-trips through
  DOCX unchanged. **DOC keeps the continuation but not the name:**
  both halves come back `{list=list-1}`, still `1. 2.` … `3.`.
  So the identity survives `.doc`; the chosen name does not.
- Verdict: claim holds, with the DOC name nuance above.

### New `check` warnings — both fire

- `once.dj` (`{list=only}` used for one list only):
  `warning list_name_once #once/1: the list name "only" is used
  once: no list goes on from it (a later list's name misspelt?)`
- `wrong.dj` (continued list written from `9.` after `1. 2.`):
  `warning list_continues #wrong/3: the list "steps" goes on from
  the one before it at 3., but is written from 9.`
- Both also appear in `check --json` with the same codes and
  addresses. A correctly continued list (`named.dj`) checks `ok`.

## 3. Named counters — print in PDF; survive DOCX and ODT; LibreOffice agrees

- Command: `inquire render counters.dj -o counters.pdf`,
  `pdftotext counters.pdf -`; convert to `.docx` / `.odt` and
  back; render each back to PDF; LibreOffice headless
  `--convert-to pdf` on both files.
- Input (`counters.dj`): front matter defines
  `[styles.numbering.chapters]` (`format = ["%1.", "%1.%2",
  "%1.%2.%3"]`, `headings = true`), `[styles.numbering.figure]`
  (`"Figure %1:"`) and `[styles.numbering.table]`
  (`"Table %1:"`). Headings Introduction / Scope / Methods /
  Details, `{numbering=figure}` captions "A cat." and "A dog.",
  a `{numbering=table}` caption "Costs.", and two level-1
  headings with `{numbering=appendix}`.
- Expected: `1. Introduction`, `1.1 Scope`, `Figure 1: A cat.`,
  `Table 1: Costs.`, `2. Methods`, `2.1 Details`,
  `Figure 2: A dog.`, `Appendix A …`, `Appendix B …` in the PDF,
  and the same numbering after DOCX and ODT round trips.
- Got: the PDF text is exactly that sequence. Both round trips
  keep every counter and label, and rendering the round-tripped
  DOCX/ODT gives the same labels. LibreOffice's own PDF export of
  both files also shows `1.`, `1.1`, `Figure 1:`, `Table 1:`,
  `2.`, `2.1`, `Figure 2:`, `Appendix A`, `Appendix B`.
- Nuances, not losses: the DOCX round trip materialises all four
  counter definitions in front matter (formats expanded to nine
  levels) and writes `headings = false`, putting
  `{numbering=chapters}` on each chapter heading instead — same
  numbering, spelled out. The ODT round trip keeps
  `headings = true` for chapters and leaves appendix to its
  default definition. `check` is `ok` throughout.
- Stated limits confirmed in passing: HTML keeps
  `data-numbering="figure"` etc. but prints no label; LaTeX
  prints plain `\section{Introduction}` with no counter label.

## 4. `.inqs` exactness and loss reporting

- Command: `inquire convert probe2.docx probe2.inqs`,
  `inquire convert probe2.inqs probe2-again.inqs`,
  `cmp` + `sha256sum`; `probe2.inqs` → `probe2.inq` →
  `probe2-from-inq.inqs`; `probe2.inqs` → `.dj`.
- Input: `probe2.docx` from the 0.5.3 probe — DrawingML text-box
  frames, styles, embedded assets (87,534 bytes as `.inqs`).
- Expected: `.inqs` → `.inqs` byte-identical; `.inq` keeps the
  same tree; `.inqs` → `.dj` reports anything Djot cannot hold.
- Got: byte-identical both ways — same SHA-256
  (`46e61dcf…b35`) for `probe2.inqs`, `probe2-again.inqs` and
  `probe2-from-inq.inqs`. `.inqs` → `.dj` produced no warning:
  this document's tree is one Djot can hold, so nothing was lost
  and nothing was claimed.
- Loss case: `tab-loss.inqs`, a hand-written tree whose paragraph
  starts with a tab (`(para "\tHello.")` — the known shape Djot
  strips). Converting it to `.dj`, to `.md`, and to a folder each
  warn on stderr: `inquire: warning: the text cannot hold the
  document as it is: doc/para[2]/#[1]: "\tHello." ≠ "Hello."`
  The written text does contain the tab; reading it back strips
  it, which is exactly what the warning says.
- Verdict: exactness holds; lossy text saves say what, with the
  path.

## 5. Paths count from 1

- Command: `inquire get paths.dj <address> [--inqs]` for
  `steps/1`, `steps/1/1`, `steps/1/2`, `steps/1/2/2/1`,
  `steps/2`, `/2/1`, `/3/2/2`, and `steps/0`.
- Input (`paths.dj`): a named list `#steps` — item "Mix" with a
  sublist `flour` / `water`, then item "Bake" — and a 3×2 table.
- Expected: every index from 1; `steps/1/2` is the first item's
  second child; index 0 is an error.
- Got: `steps/1` is the Mix item, `steps/1/1` its paragraph,
  `steps/1/2` the sublist, `steps/1/2/2/1` the "water"
  paragraph, `steps/2` the Bake item, `/2/1` the same Mix item
  from the top, `/3/2/2` the table cell `2` (row 2, cell 2,
  header row counted). `steps/0` fails cleanly:
  `not_found: steps/0: #steps has 2 blocks in it (counted from 1)`.
- Verdict: one-based throughout, table rows and cells included.

## Verdicts

| 0.6.0 claim | Result |
|---|---|
| Marker rule; old Djot-rule files read as two lists | Holds — L6 fixed; a following number across a blank line stays one loose list |
| `{list=steps}` continues anywhere | Holds — past a paragraph, and past a table plus heading |
| Named lists round-trip Word, ODT, `.doc`, RTF, HTML | Holds — DOCX/ODT/RTF/HTML keep name and numbering; DOC keeps continuation, renames to `list-1` |
| `check` warns: single-use list name; continued from wrong number | Both fire, text and `--json` |
| Counters: headings 1/1.1, Figure/Table, Appendix A/B, one mechanism | Holds in PDF; survives DOCX and ODT; LibreOffice numbers both correctly |
| Counter labels not yet in HTML/EPUB/LaTeX | Confirmed for HTML (attribute kept, no label) and LaTeX (no label) |
| `.inqs` / `.inq` keep the tree exactly | Byte-identical `.inqs`→`.inqs` and `.inq`→`.inqs` on `probe2.docx` |
| Saving as `.dj`/`.md`/folder says what is lost | Warns with structural path on the tab case; silent when nothing is lost |
| Paths: every index counts from 1 | Holds, including table row/cell; `steps/0` is a clean `not_found` |
