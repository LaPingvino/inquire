# 108 — InQuire 0.21.0+0.22.0 probe (InqWire 0.5.0 sheets, 0.7.0 asks)

2026-12-13. Installed v0.22.0 (was v0.20.1; 0.21.0 came with it).
Read CHANGELOG + handovers 0451–0913. Probed on 106's MTS spec
(`mts.dj` + `maps/mts.toml` from 106, unchanged).

## 106/107 findings: fixed

- **`min-type=7`, moved to page 2:** `type 7 pt … nothing had to
  give`, no `text_too_small`, exit 0. The 5.95 pt sublabels are
  gone; hard floor holds.
- **`min-type=12` (107's slipping case):** type raised to 12 pt,
  `gave minor-labels, spacing; 6 left out by giving way: …;
  1 still without a place: Universidade`, `fit_floor` names the
  unplaced one and counts the left-out besides, needs quoted at
  12 pt (`411.84 × 514.8 pt with nothing given (12 pt type)`).
  Counts now reconcile. Exit 1, as it should.
- **Style sheets:** `style=pocket-guide` on the block → fit note
  ends `style: pocket-guide (style=)`, same drawing.
  `style=nope` → `diagram_style` error naming the shipped sheets,
  diagram drawn without it, exit 1. Clear.

## Small things

- Grammar: `fit_floor` says "1 names find no place".
- At min-type=12, two `node_clipped` errors (corroios-fertagus,
  corroios-mts, 0.9 pt past canvas) — new at this size, presumably
  the known pocket-frame clipping queued in the 0913 handover.

## Regressions / rebuilds

- Transit guide EN 50 pp, planner 76 pp, Iqán interior 164 pp
  rendered under 0.22.0 — text-identical to current PDFs.
  Nothing rebuilt.
- The guide still embeds pre-rendered SVG maps, so diagram-style
  changes nothing until diagram blocks are adopted there — Joop's
  call, esp. given 0913's known pocket legend-band height issue
  (last map page 17 vs 15; width-fit height cap queued).
