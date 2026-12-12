# Lists L5/L6 + frame dimensions re-probe (InQuire 0.5.3, 2026-12-10)

Re-probe of the still-open findings from the 0.5.2 round — lists L5
and L6 (`052-tables-lists.md`) and the frame-dimensions loss
(`052-unmodelled-fields.md`) — against the real 0.5.3 tag
(`inquire v0.5.3`).

Repro files: `../roundtrip-053/lists-frames/` — the 052 probes copied
unchanged (`probe-sub.dj`, `probe-sub2.dj`, `probe-sub3.dj`,
`probe-lists.dj`, `probe2.docx`, `unmodelled.docx`,
`mini-header.docx`, `tables.docx`, `fields.docx`), plus cut-down
`l6-mini.dj` / `l6-para.dj` and the outputs (`sub2-rt.dj`,
`lists053-rt.dj`, `probe2-053.dj`, `probe2-053.pdf`, …).

Headline: **L5 is fixed on both paths, and frame dimensions are
fixed for DrawingML** — sizes read into `layout.frames`, exact
write-back, normal PDF layout, `check` quiet. **L6 is unchanged**:
a blank line between two same-kind numbered lists in a `.dj` file
still does not start a new list (behaviour reported precisely
below, no verdict on the open question). VML frame size is still
dropped on read, but it no longer does harm — `grow=true` renders
it fine and write-back invents a width instead of zero.

## L5. FIXED — sublists at the same depth keep their own numbering

- Command: `inquire convert probe-sub2.dj sub2.docx`,
  `inquire convert sub2.docx sub2-rt.dj` (same for `probe-sub.dj`
  and the `.odt` path).
- Input (`probe-sub2.dj`): one bullet list with two sublists at the
  same depth, different format/start — `e)`/`f)` under "Letter
  first", then `5.`/`6.` under "Numeric second". Reversed input
  (`probe-sub.dj`): numeric first, letter second.
- Expected: each sublist keeps its own format and start.
- Got: both orders round-trip **byte-exact** on the DOCX path and
  on the ODT path. The `e)`/`f)` sublist stays letters, the
  `5.`/`6.` sublist stays decimal starting at 5, whichever comes
  first.
- Mechanism: the writer now emits one numbering definition per
  distinct sublist format/start. `sub2.docx`'s
  `word/numbering.xml` has two `num`s (numId=1 → lowerLetter,
  numId=2 → decimal); in the full lists probe the level-1 starts
  are carried (`lowerLetter` start 5, `decimal` start 5). In 0.5.2
  there was a single `num` (numId=1, level 1 = lowerLetter,
  start 5) for the whole document.

## L6. STILL BROKEN (unchanged) — same-kind lists separated only by a blank line merge and renumber

- Command: `inquire convert probe-lists.dj lists053.docx`,
  `inquire convert lists053.docx lists053-rt.dj`; cut-down
  `l6-mini.dj` (`1./2.` blank `4./5.`) the same way.
- Input: `1. First list one` / `2. First list two` / blank line /
  `4. Second list, should stay 4` / `5. Second list five`.
- Expected: two lists; the second keeps its start at 4.
- Got: one list, `1. / 2. / 3. Second list, should stay 4` /
  `4. Second list five` — merged across the blank line, start
  lost. Identical to 0.5.2. The cut-down probe gives the same:
  `1./2.` blank `4./5.` → `1./2./3./4.`.
- Same as 0.5.2: `a.`/`b.` blank `i.`/`ii.` still merges, the
  roman items re-typed as letters (`a. / b. / c. roman one`, with
  `ii. roman two` surviving as its own list starting at `ii.`).
  Letter-then-decimal (`probe-sub3.dj`: `a.`/`b.` blank `1.`/`2.`)
  still stays two separate lists.
- Paragraph between them still keeps them separate (cut-down
  `l6-para.dj`: `1./2.` blank `Some paragraph.` blank `4./5.` →
  `4.`/`5.` kept). That case is L2 and still works.

### Behaviour for the open question (reported, not decided)

Joop's open question is whether a blank line between two numbered
lists in a `.dj` file should start a new list. What 0.5.3 does:

- **Same-kind markers across a blank line: no new list.** The
  reader treats them as one list; the second list's format is
  kept (both are decimal) but its start is dropped and numbering
  continues from the first list. This is a reader-level merge —
  the written `.docx` has a single decimal numbering for the
  merged list.
- **A paragraph between them: new list.** Start is kept (L2).
- **Different-kind markers across a blank line: new list**
  (letter then decimal stays separate). The exception is
  letter-then-roman, which merges into the first list's format
  and re-types the second list's items.

## F1. FIXED (DrawingML) — frame dimensions are read

- Command / input: `probe2.docx` (DrawingML text boxes,
  `wp:extent cx="2286000" cy="762000"` — 2.5in × 0.83in),
  `inquire get probe2.docx '#frame1'`, `inquire convert probe2.docx
  probe2-053.dj`, `inquire check`, `inquire render … -o ….pdf`,
  `.dj → .docx` / `.dj → .odt` write-back.
- Expected: the frame keeps its size, so its text lays out on
  one or two lines and `check` stays quiet.
- Got:
  - The size is read, into the front matter rather than the div:
    `[[layout.frames]] name = "frame1" anchor = "paragraph"
    x = "0.635cm" y = "0.318cm" w = "6.35cm" h = "2.117cm"
    wrap = "through" padding = "0.254cm"` — 6.35cm = 2.5in,
    2.117cm = 0.83in, exact. The div itself is still bare
    (`::: {frame=frame1}`); the size lives in `layout.frames`.
    (frame2, the inline box, likewise `w = "6.35cm"
    h = "2.117cm"`.)
  - `inquire check probe2.docx` and `check probe2-053.dj` both
    say `ok` — the 0.5.2 overflow warning is gone.
  - PDF render lays the frame text out on two normal lines
    ("Text inside a floating / DrawingML text box.") instead of
    one character per line — both via `.dj` and on the direct
    `.docx → PDF` path.
  - Write-back restores the exact size: `.dj → .docx` writes
    `wp:extent cx="2286000" cy="762120"` (0.5.2: `cx="0"`).
    `.dj → .odt` writes `svg:width="180pt"
    svg:height="60.01pt"` (0.5.2: the 432pt default). Round-trip
    `check` is `ok` on both paths.

## F2. PARTLY FIXED (VML) — size still dropped on read, no longer harmful

- Input: `unmodelled.docx`, VML text box, source shape
  `style="…width:180pt;height:60pt…"`.
- Got: the read still drops the size — `[[layout.frames]]
  name = "frame1" anchor = "char" w = "0cm" grow = true`.
  But it no longer does harm: the PDF renders the box text on
  one line ("Text inside a floating text box.") thanks to
  `grow=true`, and `.dj → .docx` converts the box to DrawingML
  with an invented 6in width (`wp:extent cx="5486400"`) instead
  of the 0.5.2 zero-width box. The invented width is not the
  original 180pt, so the VML size is still lost — it just
  degrades to a default now instead of to zero.

## Minor, unchanged

- `inquire outline probe2.docx` still lists each DrawingML box
  twice — the frame div plus an empty raw duplicate
  (`#p3 raw =raw w:p`, `#p5 raw =raw w:p`). Same as 0.5.2; the
  `.dj` itself is clean (text once).

## Smoke checks — 0.5.2 fixes in these areas did not regress

- Nested tables: `inquire convert tables.docx tables-053.dj` —
  inner table present (`Inner A`), zero `raw` blocks.
- Citations: `inquire convert fields.docx fields-053.dj` —
  `[data.references.Kiefte2026]` and `As Kiefte showed
  [@Kiefte2026].` present.
- Headers/footers: `inquire convert mini-header.docx
  mini-header-053.dj` — `::: {frame=Header}` present.
- `inquire check` on the converted files: `ok` (plus the known
  `TableGrid` info lines on the tables file).

## Verdicts

| 0.5.2 finding | 0.5.3 |
|---|---|
| L5: sublists share one numbering (re-typed) | FIXED, both paths — one numbering definition per distinct sublist format/start; both orders round-trip byte-exact |
| L6: blank-line-separated same-kind lists merge | STILL BROKEN, unchanged — blank line does not start a new list for same-kind markers; paragraph between does; letter→decimal splits, letter→roman merges |
| Frames: dimensions lost on read (DrawingML) | FIXED — size read into `layout.frames` (exact), `check` quiet, PDF normal, write-back exact on both paths |
| Frames: dimensions lost on read (VML) | PARTLY FIXED — size still dropped (`w="0cm"`), but `grow=true` renders fine and write-back invents 6in instead of zero |
| `outline` empty raw duplicates for text boxes | Unchanged (minor) |
| 0.5.2 fixes: nested tables, citations, headers/footers | No regression (smoke checks pass) |
