# Tables: nested tables, merged cells, pictures in cells (InQuire 0.4.1, 2026-12-10)

Repro files: `../roundtrip-041/nudge-tables/` (`build_tables.py`,
`tables.docx`, `tables.dj`, `build_nest_probe.py`, `nest-probe.docx`,
`nest-probe.dj`). One foreign `.docx` built with python-docx + raw OOXML,
validated by LibreOffice conversion to PDF (all four tables render): (1)
a 3×3 table with a `gridSpan=2` cell and a `vMerge` rowspan-2 cell, (2) a
2×2 table with a 2×2 table nested in one cell plus a caption paragraph,
(3) a 4×3 table whose first row has `w:tblHeader` and `D9E2F3`-shaded header
cells, (4) a 1×2 table with a 1.5 cm star picture in a cell.

Commands: `inquire outline tables.docx`, `inquire check tables.docx`
(= ok), `inquire convert tables.docx tables.dj`, then round trips
`tables.dj → tables-rt.docx → .dj` and `→ .odt → .dj`, plus `inquire render
tables.dj` → PDF/PNG and `pdftotext -bbox` measurements against
LibreOffice's render of the original.

## Finding 1 (headline): a nested table kills its whole outer table, silently

- **Input:** any table containing a nested table — even a lone 1×1 inner
  table alone in a cell (probe A), or text + nested table in one cell
  (probe B). Control probe C (plain 2×2, no nesting) survives.
- **Expected:** the outer table reads as a grid with the inner table
  inside its cell (or at worst the inner table degrades, the rest
  survives).
- **Got:** `inquire outline` shows `#p6 raw =raw w:tbl Outer top
  leftInner AInner BInner CInner DCaption under the …`; `inquire convert`
  drops the *entire* outer table from the `.dj` — including `Outer top
  left`, `Outer bottom left/right`, which have nothing to do with the
  nesting. Section "2. Nested table" renders empty. `inquire check` says
  `ok`, no warning.
- **Pinned down:** `inquire get tables.docx '#p6'` returns the raw block
  holding the concatenated cell texts, so the reader produces raw and
  every writer drops it. Direct `tables.docx → tables-direct.odt → .dj`
  also loses it (0 hits for "Inner"), and a LibreOffice-made `.odt` of
  the same file loses it too — so it's model-level, not
  OOXML-reader-specific. Nested tables are common in real Word files
  (forms, invoices, pasted layouts), so this is a real-world loss, same
  silent-drop family as the content-control case.

## Finding 2: the covered cell of a horizontal merge becomes a phantom fourth column

- **Input:** 3-column table, row 1 = cell with `gridSpan=2` ("Merged
  across two columns") + covered empty cell + "Right".
- **Expected:** the covered cell is not a cell; "Right" sits in column 3,
  aligned with rows 2–3.
- **Got:** the `.dj` grid emits both the `colspan=2` cell *and* the covered
  cell as a separate empty cell (`::: {table=cell colspan=2}` …
  `::: {table=cell}` (empty) … `::: {table=cell}` Right). On PDF render
  the row lays out as 4 columns. Measured with `pdftotext -bbox`:
  InQuire's PDF puts "Right" row 1 at xMin=**414pt** vs rows 2–3 at
  xMin=**306pt**; LibreOffice on the original puts "Right" at xMin=378pt
  in *all* rows. All columns shrink 144pt → 108pt (grid width divided by
  4 instead of 3).
- **Asymmetry worth noting:** `vMerge`-continue cells *are* dropped
  correctly — row 3 has only 2 cells and aligns. Only the horizontal
  covered cell leaks through.
- **Round trip is byte-stable** (`.dj → .docx → .dj` body diff empty; the
  `.docx` rewrite preserves span=2 + empty cell), so the bug is in the
  grid model/render, not the round trip — the malformed shape is faithfully
  preserved.

## Finding 3: a picture in a table cell doesn't grow the row — it overflows

- **Input:** 1.5 cm star picture in a cell of a 1×2 table.
- **Expected:** the row grows to fit the picture (LibreOffice does this on
  the original).
- **Got:** the picture itself survives (`assets/image1.png` written beside
  the `.dj`, `![](assets/image1.png){width=1.5cm}` kept, round-trips
  fine), but InQuire's PDF render keeps the row one text-line tall and
  draws the star centred on it, sticking out above the table and covering
  the "4. Picture in a cell" heading. Row height is computed from text
  only.

## What survived (non-findings)

- **Header-row repeat survived:** the round-tripped `.docx` still has
  `tblHeader` on the header row (Markdown header semantics carry it).
  **Cell shading did not:** `D9E2F3` is gone — no `background` key in the
  `.dj` plain table, no `shd` in the round-tripped `.docx`. The grey header
  in InQuire's PDF is the table style's default, not the original blue.
- Merged cells otherwise survive (colspan/rowspan values, bold text);
  picture-in-cell survives as content.
- Body round trips are byte-stable for `.docx`; for `.odt` the only body
  change is the grid header `columns="5.08cm 5.08cm 5.08cm"` →
  `name=Grid1`.
- Side observation, not chased: grid tables (div form) render **without
  cell borders** in InQuire's PDF while Markdown tables get borders — the
  `.dj` grid div carries no table style name (docx path drops it; odt path
  invents `name=Grid1`), so the `Table Grid` style in front matter is
  never applied to it.

Suggested next probe: the same nested-table test with the inner table
*replaced by* other cell content types (a list, a second picture, a text
box) to map exactly which cell contents force a table to raw.
