# 109 — InQuire 0.23.0 probe (InqWire 0.9.0 pocket round, 0.8.0 reduce)

2026-12-13. Installed v0.23.0 (was v0.22.0; InqWire 0.9.0).
Read CHANGELOGs + handovers 0936–1214. Probed on 106's MTS
spec (repros here; `mts12.dj`, `mts-h*.dj` + `maps/mts.toml`),
with 0.22.0 side by side for the diffs.

## 108 small things: fixed

- Grammar: `1 name finds no place` (height=250pt case).
- `node_clipped` on Corroios at min-type=12: gone.

## Verified new

- **Height cap, moderate:** `height=300pt` → prints exactly
  240 × 300 pt, nothing gave, `narrowed to its height= of
  300 pt`, ends `it gives nothing in 240 × 300 pt (7 pt
  type)`. `height=250pt` → 200 × 250 pt exact, gave
  minor-labels, 1 unplaced. `height=220pt` → 176 × 220 exact.
  Legend band kept throughout — the 0913/1051 ask works.
- **`reduce=`:** DOT spec naming `style="dependencies"` in
  the graph → `style: dependencies (its spec's)`.
  `reduce=always` → `edges_omitted` info (4 of 9, examples
  with via, how to draw them); `reduce=never` overrides the
  sheet (all 9 drawn, wider); `reduce=needed` omits nothing
  when type already fits. Missing sheet file named in the
  spec → one `missing_asset`, diagram drawn without it,
  exit 1. All clear.
- **`fit=content` + size=pocket:** map at its canvas
  560 × 700, host scales 0.55 to the column, type 3.82 pt —
  as the 1214 watch-out says; `fit_floor` + `text_too_small`
  both fire naming the floor. (Fit note still juxtaposes
  "nothing had to give; type under the 7 pt floor".)

## Findings

1. **Height-cap cliff below ~220 pt on this spec.**
   `height=210pt` (and 200) collapses: prints
   100.96 × 126.2 pt — far under the cap it was narrowing
   to meet — legend covers every station, 60 errors
   (legend_overlap ×21, assert_failed legend ×20, clipped,
   unplaced). At 220 pt it is exact with 6 errors; 0.22's
   frame fit at height=200 was 306 × 200 with 1 error.
   Looks like a feedback loop once the legend band wraps:
   narrower → taller band → narrower still, past the cap
   instead of to it. Repro: `mts-h210.dj` vs `mts-h220.dj`.
   A floor on the narrowing (never below the width whose
   plain aspect meets the cap, or stop when total height
   stops falling) would keep the moderate-cap win.
2. **min-type=12 negotiation got worse, not just
   different.** 0.22: gave minor-labels+spacing, 6 left
   out, 1 unplaced, 3 errors. 0.23: `minor-labels, spacing
   tried and undone (no better)`, 0 left out, 2 unplaced
   (Universidade, Corroios), 6 errors (label_clipped
   21.5 pt, label_overlap, legend_overlap, terminus
   assert Cacilhas floats 68.1 pt). Keeping every name
   but unplaced/overlapping reads worse than dropping
   six cleanly — "no better" seems to count dropped
   names as dearer than errors. Absurd size, granted;
   still the give-order judgement 105 asked to be
   trustworthy. Repro: `mts12.dj` under both binaries.

## Regressions / rebuilds

- Transit guide EN 50 pp, planner 76 pp, Iqán interior
  164 pp rendered under 0.23.0 — text-identical to
  current PDFs. Nothing rebuilt.
- Guide still embeds pre-rendered SVGs; adopting diagram
  blocks (now with height cap + pocket-guide numbers
  from 1214) remains Joop's call.
