# 097 — InqWire trial on the MTS map (2026-12-12)

Installed from main (`go install github.com/LaPingvino/inqwire/cmd/inqwire@latest`,
pseudo-version v0.0.0-20261212034113-804f195cbe6f; needed Go 1.27.5 toolchain
switch). Joop approved running it. Spec: `mts-inqwire.toml` (MTS Y-shape, all
stops, hubs Pragal/Corroios, ferry, Tagus water ring). Render: `mts-inqwire.svg`.

## Verdict: not adopted yet — current hand-tuned mts-map.svg stays in the guide

`inqwire check` passes (after spec fixes below) and the assertion language is
exactly what we wanted. But visually the render is well below the hand-tuned
map at pocket size:

1. **Water is blocky**: the Tagus renders as a huge diagonal slab covering the
   NW half; the Almada shore diagonal cuts through where land should be.
   (Coordinates for tuning in `lisbon-coordinates.py.txt`: real estuary ring
   incl. Mar da Palha, Barreiro peninsula, Baía do Seixal, ferry piers.)
2. **Junction geometry wrong**: Cova da Piedade lands *south* of Pragal and
   lines 1/3 loop back north into the capsule; the Y doesn't read as a Y.
   Schematic layout moved Pragal east of the trunk instead of on it.
3. **Labels run together**: "Cacilhasferry · MTS only", "PragalFertagus · MTS
   · CMet", "Monte deCaparica", "Boa EsperançaFomega", "CorroiosFertagus" —
   name+sublabel and neighbouring labels have no gap; solver reports no
   overlap, so its text metrics underestimate rendered width (Jost fallback?).
4. **Fertagus stub invents a route**: Pragal–Corroios drawn as a long western
   loop; a 2-station context line should hug the MTS corridor or be a badge.
5. No title/subtitle styling, legend box overlaps water (fine) but line
   colours in legend vs map widths differ; station dots uniform (termini/hubs
   not emphasised).

## Check/assertion feedback (the good part)

- First check run caught real spec errors with precise messages. Fixes:
  `only:tram,ferry` (mode name, not network name — error message could
  suggest the mode), water label `at` must lie inside canvas/water.
- `legend = false` on a line is NOT honoured by the `legend` assertion
  ("line fertagus is drawn but has no legend text") — either honour it or
  document that context lines need legend text. We removed it; Fertagus now
  appears in the legend, which we didn't want.
- Missing checks that would have caught the visual problems: label gap
  (min distance between label boxes), junction-on-trunk, water covering
  stations/labels, context-line detour ratio.

## Data for tuning

`lisbon-coordinates.py.txt`: SINTRA/CASCAIS/AZAMBUJA/SHARED/FERTAGUS/SADO
polylines, full Tagus water ring with label points, Algés/Belém/Porto
Brandão/Trafaria piers, hub label offsets — from make_maps_geo.py, the
geometry behind the guide's suburban map. MTS stop coordinates in the spec
(intermediate stops approximated; Cacilhas/Pragal/Corroios exact).

## Asks

CI + v0.1.0 tag so the hourly check can see InqWire; label metrics/gap;
water smoothing; junction handling. Then we retry the MTS map, and the
Lisbon Metro map after that. `map` block in InQuire once it survives these.
