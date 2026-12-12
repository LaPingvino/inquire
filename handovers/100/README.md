# 100 — messy maps redrawn clean (2026-12-12)

Joop: "the two local CP maps and the bus map are still messy".
Lisbon suburban+ferries, CP Porto and interurban buses are now
clean hand schematics (`make_clean_maps.py`, SVGs alongside);
InqWire specs for all three still check clean and carry the
topology assertions, but their renders are not adopted.

What was messy / fixed:
- Lisbon: centre labels struck by lines (Rossio, Terreiro,
  Cais do Sodré/Pragal/Cacilhas cluster), ferry loop cramped,
  Barreiro/Pinhal Novo colliding. Centre expanded, labels
  placed clear, ferry loop spread over both banks.
- CP Porto: "Marco de Canaveses" label sat under Santo Tirso,
  far from its terminus; Valongo hidden at the Ermesinde
  junction; legend collided with Aveiro. All anchored now;
  Andante note carried as map text.
- Interurban: Santarém label floated off its dot, stray
  "Portugal" label, oversized duplicate legend box. Santarém
  on the Lisboa–Coimbra corridor dot, small legend,
  Lisboa Oriente/Sete Rios + Porto Campanhã sublabels.

InqWire feedback (general, not overfit): at pocket size the
solver needs centre expansion / label displacement budget for
dense cores (Lisbon), a check that a bold label sits near its
own station (Marco/Santarém cases), legend placement that
cannot cover stations/labels, and free-text notes (Andante
boundary) on the map. Assertions remain exactly right.

Guide: EN 50pp, PT 52pp, ES 51pp, KDP interior 49pp.
Tests: 38 OK (3 new label-anchor tests).
Note: 099 on this branch is the InQuire 0.16.0 probe; the
all-maps InqWire round also used 099 locally — this is 100.
