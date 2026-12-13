# 110 — Curvy (flowline) centre enlargement: Lisbon suburban+ferries

2026-12-13. Joop: Lisbon train map reasonable, train lines
should default to curvy drawing like the metro map. Tried
InqWire render of the suburban+ferries spec; not adopted in
guide. Claude's diagnosis, confirmed here: centre enlargement
is tuned on the schematic (octilinear) layout; under the
curvy `flowline` sheet lines bend around the centre instead
of the centre being given more room.

## Files

- `suburban.toml` — spec tried (620×820, geographic,
  expand at [-9.145, 38.712] factor 2.6 radius 3).
- `suburban-inqwire-render.svg` — InqWire render.
- `suburban-curvy-test.png` — test render as judged.
- `suburban-hand-baseline.svg` — hand map currently in
  guide, centre expansion, baseline for comparison.

## Observed

Curves present in paths, but centre cramped vs hand map:
Cais do Sodré/Belém labels collide, Entrecampos far,
edge-through-label warnings. `inqwire check suburban.toml`
(InQuire 0.23.0 / InqWire 0.9.0):

- edge_through_label Cacilhas (ferry-seixal.1),
  Cais do Sodré (fertagus.4), Terreiro do Paço
  (ferry-barreiro.1)
- label_far Entrecampos 30.1pt from node
- label_gap Belém / Belém pier 1.1pt (min 4.5pt)

Metro-style curvy default alone doesn't fix dense centre;
needs stronger centre expansion / label importance
protection under flowline before suburban+ferries can adopt.

## Fixture proposal

Make comparison a fixture: centre spacing measured against
hand baseline (min label gap, label_far, edge_through_label
count in centre radius), judged across whole fixture set,
not tuned to this one map. Generalise, don't overfit —
same rule as crowded Prague/Toronto cores. Adoption gate:
flowline render ≥ hand baseline on centre metrics without
regressing other fixtures.
