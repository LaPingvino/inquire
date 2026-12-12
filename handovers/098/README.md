# 098 — InqWire v0.1.0 MTS retry: ADOPTED (2026-12-12)

Installed `inqwire@v0.1.0`, corrected the spec from the official MTS GTFS
(mts.pt/imt/MTS-20240129.zip), rendered, compared side by side with the
guide's hand-tuned MTS map, and adopted the InqWire map in the guide
(EN 49pp / PT 52pp / ES 52pp, KDP interior 48pp, 31 guide tests pass).

## Topology verdict: Claude was right, our spec (and guide map) was wrong
Central triangle Bento Gonçalves–Cova da Piedade–Ramalha, each line two arms:
- L1 Cacilhas–Corroios via Bento Gonçalves → Cova da Piedade (no Ramalha, no Pragal)
- L2 Pragal–Ramalha–Cova da Piedade–Corroios (no Bento Gonçalves)
- L3 Cacilhas–Universidade via Bento Gonçalves → Ramalha → Pragal (no Cova)
Pragal is lines 2+3 only. Stop order west arm: Pragal–Boa Esperança–Fomega–
Monte de Caparica–Universidade (ours was reversed). Spec now uses GTFS
coordinates and route colours (1 #00A3E8, 2 #FBCD01, 3 #BBCF16).
Guide captions EN/PT/ES corrected ("triangle", L1 not via Pragal);
topology regression test added to test_guide.py. The old declarative
maps/mts.toml is superseded; inqwire_maps.py no longer regenerates mts-map.svg.

## What v0.1.0 fixed (vs 097)
Y/triangle reads correctly, no label collisions, Fertagus badge context
(`context = "badge"`) clean at Pragal/Corroios, check passes with no warnings,
real font metrics + label_gap work. Adoption criterion met: correct topology
and colours beat the prettier but wrong hand map.

## Remaining nits
- Water still a large flat slab NW; empty south-west; Universidade arm very
  flat/long. Acceptable, not yet beautiful.
- Yellow L2 (#FBCD01, official) is low-contrast on white — official colour,
  maybe a dark casing option for light lines?
- InQuire embedding warns `svg_unsupported ... text in Jost` (drawn in a
  standard font): map font should match a font InQuire can embed, or InQuire
  should embed Jost from the system. Guide body already uses Jost headers.
- Pragal/Corroios hub capsules show two overlapping rings; readable, slightly odd.

Next candidate: Lisbon Metro map in InqWire.
