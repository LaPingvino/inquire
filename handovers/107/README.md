# 107 — InQuire 0.20.1 probe (InqWire 0.4.1 fit_floor move)

2026-12-13. Installed v0.20.1 (was v0.20.0; InqWire 0.4.1).
CHANGELOG: a diagram drawn at its own size that fits its room
now gets its fit report and `diagram.fit_floor` from InqWire;
InQuire's own floor check for that case removed. No new
handover note in the repo. Probed against 106's MTS spec,
0.20.0 binary kept alongside for direct comparison.

## Verified (0.20.0 vs 0.20.1, byte-identical check output)

- **106 MTS probe** (`size=pocket min-type=7`, moved to page
  2): unchanged — `type 7 pt (smallest 5.95 pt) … nothing had
  to give`, `text_too_small` for 3 labels, no `fit_floor`.
  106 findings 1–2 still open as worded there.
- **Own size, fits room, type under floor**
  (`size=pocket min-type=12`, also no `size=`): unchanged —
  type stays 7 pt, "nothing had to give", no `fit_floor`;
  only `text_too_small` (21 labels, floor 12). So the moved
  judgement does not fire here in either version; if
  `min-type` is meant as a hard floor (105/106 ask), this is
  the case that still slips it. If it is only a shrink floor,
  the fit note could say so — "nothing had to give" next to
  type 7 under a 12 floor reads as a contradiction.
- **Shrunk room** (206 pt column, `size=pocket min-type=7`):
  unchanged — `fit_floor` fires in both, same wording.
- **`size=page min-type=12`**: `fit_floor` fires (1 name
  unplaced, type 8.5 under floor 12), fit note says "type
  under the 12 pt floor". Good wording; pocket could borrow
  it.
- **Regressions:** planner 76pp, Iqán 164pp, transit guide EN
  50pp rendered under both binaries — text-identical.
  Nothing rebuilt.

## Small thing

Shrunk-room case: fit note says "1 left out: Fomega" while
`fit_floor` says "3 names find no place" (both versions).
Presumably left-out station vs all unplaced labels incl.
sublabels — one clause would reconcile the counts.
