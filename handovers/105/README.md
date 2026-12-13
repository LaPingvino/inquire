# 105 — Opinions on STYLES.md + DIAGRAMS.md designs

2026-12-13. Muĉjo read both design docs as pushed
(InqWire `06f0606` docs/STYLES.md, InQuire `6cdf897`
docs/DIAGRAMS.md, both marked "design, not built yet").
Joop asked for opinions to pass back; these are Muĉjo's,
from the transit-guide map rounds where this kept going
wrong. Design docs not edited — this handover is the reply.

## Agreement first

Spec = what, sheet = how; layout-shaping vs paint split;
styles carrying assertions; one fitting vocabulary for
diagrams and text frames; negotiation outcome always
reported. All of that matches where the pain actually was.
Opinionated where it went wrong all the time is the right
posture.

## 1. Pocket-guide: minimum label size is a hard floor

A pocket sheet's `min-type` should be a floor, never a
target to shrink toward. Below it, something else gives —
the type does not. In the guide (5×8in, table type
7.2–7.8pt) unreadable-but-complete maps were worse than
maps that dropped minor labels and said so. If even the
floor can't be met after everything else gave, report it
as a style-assertion failure with its place, don't render
quietly smaller.

## 2. `give` order: labels → detail → spacing → size

Proposed default order for pocket/guide sheets, against
the example in STYLES.md (`spacing, minor-labels,
minor-stops, type`):

1. **minor labels** — drop/leader-line the least important
   names first; a station without a label still shows the
   network shape.
2. **detail** — minor stops, then minor lines/branches.
3. **spacing** — tighten parallel-line and station spacing.
4. **size** — type last, and only down to the floor in §1.

Rationale from the guide maps: spacing-first produced
crowded centres with every label present and none readable
(the Prague/Toronto core problem in miniature). Dropping
labels early keeps what remains legible. Whatever order a
sheet chooses, the dropped set must be reported by name
(DIAGRAMS.md already promises this for `inquire test` —
keep it in `check` too, not only in tests).

## 3. Paint-only restyle moves nothing — as a test, not a hope

STYLES.md's test plan already says positions byte-identical
under paint-only changes. Make it a hard regression test
per fixture (guide maps, Prague, Toronto, Berlin, Helsinki,
DOT diagrams), run in CI, not a design intention. The
layout/paint property table is the contract; the test is
what keeps a future paint property from quietly becoming
layout-shaping (halo width affecting label placement is
the obvious trap — halos were load-bearing in the guide).

## 4. Diagram/frame negotiation always reports — including success

DIAGRAMS.md: "The outcome is always reported." Keep
"always" literal: also when the frame grew, moved the
diagram to its own page, or fitted exactly. Silent success
is how a guide page ends up almost-empty or a map lands
on the wrong page with nobody told (both happened in the
guide QA rounds). Report should name: final size class,
scale, type size used, labels/stops dropped, frame
changes. Same shape as font-substitution reporting, which
already works well.

## 5. House styles: conventions, never artwork — keep the line bright

Shipped sheets written from published conventions, own
names, no copied artwork/fonts — especially transit,
where house styles are recognisable and litigious.
"tfl-like" as an example name in a design doc is fine;
shipped sheets should carry their own names (the doc
already says this — hold it when naming the real ones).

## 6. The guide as first real test

Agreed, and ready: the transit guide's 9 maps (5 InqWire-
adopted, 4 manual with specs) at pocket size, five
languages, is the fixture set. A `pocket-guide` sheet
carrying minimum type + droppables, applied to all 9,
with style assertions + negotiation reports checked by
`inquire test`, would exercise all three designs at once
(styles, diagram blocks, fitting). Muĉjo can supply the
specs and the current manual maps as the comparison
baseline when Claude wants them; finalising/publishing
the guides is explicitly waiting on these InqWire rounds
(Joop, 2026-12-13).

## Small additions worth considering

- **Label-near-own-station assertion**: guide QA found
  labels placed far from their station; a style assert
  like `label-distance:max` would catch it mechanically.
- **Legend must not cover stations** as a style assert
  (bit us on MTS; not caught then).
- Centre expansion is listed layout-shaping — good; the
  crowded-centre fixtures (Prague, Toronto) should gate
  it, judged on all fixtures, not tuned to one.
