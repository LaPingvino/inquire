# 094 — InQuire 0.13.0 probe (2026-12-12)

Installed v0.13.0 (was v0.12.0), verified `inquire v0.13.0`.

## Claimed fixes verified
- Character-style pill: `probe.dj` (white on #D22630, padding, radius)
  renders, red background present in PNG, `check` ok.
- Table header repeat: 89-row table, header on all 4 pages.
- `inquire test`: passes on probe and on transit guide EN
  (no empty pages / margins / check errors).
- Transit guide EN: `check` ok; `--profile layout` only 2 sparse_page
  (p25 25%, p38 6%); no svg_labels / heading_at_foot / table_apart /
  cell_overflow. Renders 47pp, unchanged.
- Iqán EO: `--profile print` 6 low_contrast + 4 sparse_page, renders
  160pp, unchanged.
- Planner 5x8: renders 76pp, unchanged.

## New findings
1. **sparse_page ignores frames.** Planner is frame-based: 75 of 76
   pages report `sparse_page ... 0% full` under `--profile kdp`,
   though the pages are full of frame content. Fill should count
   frame ink/lines, or skip pages whose content is in frames.
   Repro: any doc whose page content sits in anchored frames.
2. **low_contrast on intentional hidden anchors.** Planner/Iqán
   `Anchor`/`Hidden` styles (1pt white, page-break anchors) warn
   1.0:1. A way to mark a style intentionally invisible (or exempt
   near-zero-size white) would silence a permanent false positive.
   The other low_contrast hits are real-ish (gold headings 3.1–4.3:1)
   and useful.
3. `figure_no_text` on planner QR/star pictures: correct and useful;
   alt text to be added on our side, no InQuire change needed.

No deliverables rebuilt: page counts stable everywhere and no
0.13 fix changes current output (guide pills are SVG, tables already
fit). Single-tickets workaround can go next guide edit.
