# Tables + Lists re-probe (InQuire 0.5.2, 2026-12-10)

Re-probe of the 0.4.1 findings in `041-tables.md` and `041-lists.md`,
against the real 0.5.2 tag (`inquire v0.5.2`).

Repro files: `../roundtrip-052/nudge-tables-lists/` — the original
foreign inputs copied unchanged (`tables.docx`, `nest-probe.docx`,
`lists.docx`, `lists.odt`), plus hand-written `probe-lists.dj`,
`probe-sub.dj`, `probe-sub2.dj`, `probe-sub3.dj` and the outputs
(`tables.dj`, `tables-rt.dj`, `tables-rt-odt.dj`, `tables.pdf`,
`tables.png`, `lists.dj`, `lists-odt.dj`, `lists-rt.dj`,
`lists-rt-odt.dj`, …).

Headline: **every 0.4.1 finding in both areas is fixed** — nested
tables, phantom column, picture row height, shading, letter/roman
lists, continuation, lvlOverride, custom bullets. Two remaining
gaps turned up, both in list numbering: sublists at the same depth
share one numbering definition (new), and blank-line-separated lists
of the same kind still merge (old quirk, not in the claimed fixes).

## Tables

### T1. FIXED — nested tables survive (was: whole outer table silently dropped)

- Command: `inquire convert tables.docx tables.dj`,
  `inquire convert nest-probe.docx nest-probe.dj`.
- Input: the 0.4.1 foreign file — 2×2 table with a 2×2 table nested
  in one cell plus a caption — and the three nest probes (A: a lone
  1×1 inner table alone in a cell; B: text + nested table in one
  cell; C: plain 2×2 control).
- Expected: the outer table reads as a grid with the inner table
  inside its cell.
- Got: all of it. `tables.dj` §2 has `Outer top left`, the inner
  table as a real Markdown table (`| Inner A | Inner B |` /
  `| Inner C | Inner D |`), `Caption under the inner table.`,
  `Outer bottom left/right` — no `raw` block anywhere in the file
  (`grep raw` empty). Nest probes A and B likewise read as grid
  divs holding Markdown tables; C is a plain table. `inquire check
  tables.docx` is ok (plus the info lines below).
- Round trips: `.dj → .docx → .dj` and `.dj → .odt → .dj` both keep
  the nested table with all four inner cells and the caption, no
  raw. In 0.4.1 both paths lost it, including a LibreOffice-made
  `.odt` — the model-level loss is gone.

### T2. FIXED — no phantom fourth column on horizontal merges

- Command: same convert; `inquire render tables.dj -o tables.pdf`,
  `pdftotext -bbox` measurement.
- Input: 3-column table, row 1 = `gridSpan=2` cell + covered empty
  cell + "Right".
- Expected: the covered cell is not a cell; "Right" aligns with
  rows 2–3 (LibreOffice on the original: xMin=378pt in all rows).
- Got: the `.dj` grid row 1 is exactly `::: {table=cell colspan=2}`
  ("Merged across two columns") + `::: {table=cell}` ("Right") — no
  empty covered cell. In the PDF, "Right" sits at xMin=**378.5pt**
  in row 1 and in rows 2–3 alike (0.4.1: 414pt vs 306pt, columns
  shrunk 144pt → 108pt). The `vMerge` rowspan behaviour is
  unchanged and still correct.

### T3. FIXED — a picture in a cell grows the row

- Command: `inquire render tables.dj -o tables.png --png 1`,
  pixel scan of the PNG.
- Input: 1.5 cm star picture in a cell of a 1×2 table (§4).
- Expected: the row grows to fit the picture (0.4.1: row stayed one
  text-line tall, star stuck out above the table covering the
  "4. Picture in a cell" heading).
- Got: the heading ends at PNG y≈644 and the star's gold pixels run
  y≈670–724 — clear gap, star inside its row beside the "Star" cell
  text (PDF y 404–419). No overlap, no overflow.

### T4. FIXED — cell shading survives; header-row repeat survives

- Input: 4×3 table, first row `w:tblHeader`, `D9E2F3`-shaded header
  cells.
- Got: the `.dj` grid carries `header-rows=1` and every header cell
  `background="#D9E2F3"`. Both round trips keep shading and
  `header-rows=1` (`.docx` and `.odt`).

### T5. FIXED (side observation) — grid tables now draw cell borders in PDF

- 0.4.1 noted grid tables (div form) rendered without cell borders
  while Markdown tables got them. In 0.5.2's `tables.pdf`, the grid
  tables have horizontal rules spanning the full 706px table width
  at every row boundary and vertical rules at x=147/499–500/852
  through the table region. Borders render.

### Tables: observations, not findings

- `inquire check tables.dj` now surfaces
  `info unknown_style #1-merged-cells/1: div "TableGrid" has no
  paragraph style of that name (fine for a plain container)` (same
  for §2, §3). Info-level only; the grid div still carries no table
  style name, but borders render anyway.
- The ODT round trip adds `border="0.5pt #000000"` to cells
  (`tables-rt-odt.dj`) — InQuire's own default borders materialised
  on the ODT path. Cosmetic; body content identical.
- The 1×1 inner table reads as `| Lone inner cell |` + `|---|` —
  a header row invented for a headerless table. That is the
  documented decided/left behaviour ("headerless Word tables still
  get an invented header"), so not re-reported as a bug.

## Lists

### L1. FIXED — letter/roman formats kept everywhere (was: normalized to decimal)

- Command: `inquire convert lists.docx lists.dj`,
  `inquire convert lists.odt lists-odt.dj`.
- Input: 4-level mixed list (decimal / lowerLetter / bullet /
  upperRoman).
- Got, both paths: `1. First top item` / `a) First sub-item` /
  `b) Second sub-item` / `- Deep bullet item` /
  `I. Deep roman item`. The `)` marker and the letter/roman
  formats all survive, and survive `.dj → .docx → .dj` and
  `.dj → .odt → .dj` round trips byte-for-byte. In 0.4.1 the model
  had no format field and the djot reader only recognised digit
  markers; hand-written `a. one` / `i. one` in a `.dj` now parse
  as list items too (see L6 for the remaining quirk there).
- Direct formatting in an item (bold + red run) still survives.

### L2. FIXED — list continuation across an intervening paragraph (was: lost on both paths)

- Input: items with `numId=1`, a plain paragraph, then items with
  `numId=1` again (LO renders 4./5.); ODT path has
  `text:continue-numbering="true"`.
- Got, both paths: `4. Fourth top item, should continue at 4` /
  `5. Fifth top item, should be 5`. Round trips keep 4./5. through
  both `.docx` and `.odt`.

### L3. FIXED — `lvlOverride` format changes honoured (was: ignored on DOCX)

- Input: `numId=5`, `lvlOverride` with a full `w:lvl` flipping
  level 0 to a bullet.
- Got: `{bullet=–}` + `- Should be a bullet if the override is
  honoured…` on the DOCX path (ODT already got this right in
  0.4.1). Round trips keep it on both paths.

### L4. FIXED — custom bullet characters kept (was: dropped to plain `-`)

- Input: Wingdings `` (U+F0D8) and `` (U+F0B7) bullets.
- Got, both paths: `{bullet=}` + `- Wingdings arrow bullet`,
  nested `{bullet=}` + `- Wingdings small bullet`. Round trips
  keep both through `.docx` and `.odt`.

### L5. STILL BROKEN (new) — sublists at the same depth share one numbering definition

- Command: `inquire convert probe-sub2.dj probe-sub2.docx`,
  `inquire convert probe-sub2.docx probe-sub2-rt.dj` (same result
  via `.odt`).
- Input (`probe-sub2.dj`): one bullet list with two sublists at the
  same depth, different format/start:
  `- Letter first` / `e) letter one` / `f) letter two`, then
  `- Numeric second` / `5. numeric one` / `6. numeric two`.
- Expected: each sublist keeps its own format and start.
- Got: the second sublist is re-typed to the first sublist's
  format/start — `e) numeric one` / `f) numeric two`. Reversed
  input (`probe-sub.dj`: numeric 5./6. first, then `e)`/`f)`)
  gives the mirror image: the letter sublist comes back as
  `5. letter first` / `6. letter second`. Whichever sublist comes
  first wins; later ones at the same depth are re-typed.
- Pinned down: the writer, not the reader. `probe-sub2.docx`'s
  `word/numbering.xml` has a **single** `num` (numId=1) for the
  whole document, level 1 = `lowerLetter`, start 5, and every
  sublist item points at `numId=1, ilvl=1`. Distinct sublist
  numberings are collapsed into one numbering definition per
  level, so Word — and InQuire's own reader — can only render
  them all the same way.
- Scope: a *single* sublist starting at `e)` or `5.` survives
  fine on both paths (`probe-sub.dj` "Only numeric sublist"
  5./6. round-trips intact) — so Joop's bonus fix ("a Djot
  sublist starting at 'e)' or '5.' was swallowed") holds for the
  one-sublist case. It breaks only when a second sublist at the
  same depth wants a different format or start. Same result on
  the ODT path, so both writers share the behaviour.

### L6. STILL BROKEN (old quirk, not in the claimed fixes) — same-kind lists separated only by a blank line merge and renumber

- Command: `inquire convert probe-lists.dj probe-lists.docx`,
  `inquire convert probe-lists.docx probe-lists-rt.dj`.
- Input: `1. First list one` / `2. First list two` / blank line /
  `4. Second list, should stay 4` / `5. Second list five`.
- Expected: two lists; the second keeps its start at 4.
- Got: one list, `1. / 2. / 3. Second list, should stay 4` /
  `4. Second list five` — merged across the blank line, start
  lost. Same as 0.4.1. (With a paragraph between them the lists
  stay separate — that case is L2 and works.)
- Related, same probe: `a. alpha one` / `b. alpha two` / blank /
  `i. roman one` / `ii. roman two` now *parse* as lists (0.4.1:
  plain paragraphs), but the roman items merge into the letter
  list and are re-typed: `a. / b. / c. roman one`, with `ii. roman
  two` surviving as its own list starting at `ii.`. So the
  djot reader's list-continuation logic treats letter and roman
  markers as the same list, but letter-then-decimal
  (`probe-sub3.dj`: `a. / b.` blank `1. / 2.`) stays two separate
  lists. In short: same-kind markers across a blank line merge;
  different-kind markers start a new list; the merge drops the
  second list's format and start.

### Lists: not re-probed

- Picture bullets (0.4.1 finding 5): construction was invalid
  then (LO itself falls back to `•`), no claimed fix, left alone.
- Nesting, restart (`startOverride=5` → `5. / 6.`), direct
  formatting: still survive, both paths.
- `inquire check lists.dj` = `ok`, no warnings.

## Verdicts

| 0.4.1 finding | 0.5.2 |
|---|---|
| Tables 1: nested table kills outer table | FIXED, incl. both round trips |
| Tables 2: phantom 4th column on h-merge | FIXED (PDF: Right at 378.5pt all rows) |
| Tables 3: picture overflows row | FIXED (star below heading, row grown) |
| Tables: shading lost | FIXED (`background="#D9E2F3"`, `header-rows=1`) |
| Tables: grid tables borderless in PDF | FIXED |
| Lists 1: letter/roman → decimal | FIXED, both paths + round trips |
| Lists 2: continuation across paragraph | FIXED, both paths + round trips |
| Lists 3: lvlOverride ignored (DOCX) | FIXED |
| Lists 4: custom bullets dropped | FIXED (`{bullet=➢}` etc.) |
| Lists: sublists share one numbering (L5) | STILL BROKEN — writer collapses distinct sublist numberings to one `num` per level; first sublist's format/start wins |
| Lists: blank-line-separated same-kind lists merge (L6) | STILL BROKEN — pre-existing quirk, not in claimed fixes |
