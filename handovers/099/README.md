# 099 — Refaru ĉiujn mapojn: every transit-guide map in InqWire v0.1.0

Joop: "refaru ĉiujn mapojn" (redo all the maps), with the caution not to
overfit to the MTS fixture. All nine guide maps were written as InqWire
specs from real coordinates, checked, rendered, and compared visually
side-by-side with the hand-drawn maps. Adopted only if equal/better
**and** correct. Specs + renders in `maps/` beside this note.

## Per-map verdicts

### Adopted (5)
- **Lisbon Metro** — check clean. Fixes vs hand: Roma tick present
  (hand Verde omitted it), Olivais before Cabo Ruivo, Aeroporto
  correctly north-west of Oriente (hand drew it NE). All 50 stations,
  hubs labelled, CP/ferry sublabels instead of badges. Caveats:
  Alameda label extends west over Saldanha (east blocked; offset hint
  doesn't move it), Santa Apolónia exaggerated NE, thinner than hand.
  Note: Metro station is "Entre Campos", CP station "Entrecampos" —
  both spellings are right, in different systems.
- **Porto Metro** — check clean, and the hand map was *wrong*:
  Aeroporto is E-only (B joins E at Verdes; hand implied B/E),
  C terminates at Campanhã (Campanhã–Dragão is A/B/E/F only),
  F runs via Campanhã **and** Dragão to Fânzeres (hand skipped
  Dragão), Fânzeres/Rio Tinto coords corrected north out of the
  Douro. Trunk Senhora da Hora–Campanhã A/B/C/E/F asserted via
  `only:` per station. CP direction stubs dropped (CP sublabels at
  Campanhã/São Bento; CP has its own map). Trunk interchange blobs
  are large.
- **CP national** — check clean, schematic beat geographic
  (geographic: node_overlap Porto/Ermesinde + Tunes/Albufeira,
  Entroncamento label crossed by Oeste). Guarda via Covilhã, Oeste
  via Caldas/Figueira to Coimbra, Entroncamento/Pinhal Novo,
  Beja/Albufeira distinct, Vigo/Pocinho/Vilar Formoso termini — all
  asserted. Cleaner junctions (Pampilhosa, Casa Branca) than hand.
- **Interurban buses** — check clean, geographic, real city coords +
  coast outline (hand had rough page positions, no coast). Santarém
  asserted `on:` the Lisboa–Coimbra corridor. Legend moved SW→SE:
  at SW it covered the Lagos station dot and **no check caught it**
  (legend assertion was present — see feedback).
- **MTS** — already adopted in 098, rechecked clean in this round.

### Kept hand-drawn (4), specs ready
- **Lisbon suburban + ferries** — spec is correct (Fertagus
  not-via Rossio/Cais do Sodré, Cacilhas only ferry+MTS-sublabel,
  Sintra through Oriente, Mira-Sintra-Meleças on both lines, ferry
  loop both coasts Belém/Algés–Trafaria/Porto Brandão, water
  Rio Tejo/Mar da Palha/Baía do Seixal + Barreiro peninsula land
  feature all render in place). Geographic beat schematic
  (schematic: 19 issues). But 4 warnings, all in the Lisbon core:
  `edge_through_label` Cais do Sodré + Terreiro do Paço,
  `label_far` Entrecampos (30.1pt), `label_gap` Belém/Belém pier
  (1.1pt); plus 5 `water_over_label` infos. Hand map's bold
  lines/badges/centre spacing read better at guide size. Topology
  and water are not the blocker — label placement is.
- **CP Porto** — spec correct (Lousado split, Marco via Ermesinde,
  dashed Leixões "limited" style + legend, Douro water asserted).
  One warning `edge_through_label Ermesinde` that looks like a false
  positive: label sits clean NE, likely the offset parallel trunk
  line grazing the label box; 8 prefer/offset combos and grids
  16–34 tried (grids trade it for `junction_off_trunk`). Kept hand
  for legibility: thinner lines/type, 4 parallel green trunk lines
  São Bento–Ermesinde, Douro band kinks, empty SE, and the
  Andante-boundary footnote cannot be carried (no free-text element).
- **AML / AMP coverage diagrams** — check clean but these are
  diagrams, not geography, and the language has no diagram
  construct: `[area]` rectangle rings as boxes with municipalities
  as `[station]`s inside, coordinates in diagram units pretending
  to be lon/lat. Station dots imply stops, boxes mostly empty with
  lists hugging edges, title block drawn despite `legend=false`,
  and the footnote ("18 municipalities · navegante €40…",
  "17 municipalities · UNIR + STCP + Metro") cannot be carried —
  legend title is dropped when there are no lines. Worse, the fact
  that matters — "Barreiro ∈ Área 4", "Trofa ∈ North" — cannot be
  asserted: there is no containment assertion, only `area:` +
  `exists:`. Hand diagrams are clearer and say more. Kept.

## General feedback (not MTS-shaped)
1. **Diagram/box construct** wanted: heading + body text in a box,
   a footnote/free-text element, and a **containment assertion**
   (`in:Barreiro:Área 4`). Coverage diagrams are a real guide genre.
2. **Legend covering a station uncaught**: interurban legend at SW
   covered the Lagos dot; `legend` assertion passed. Legend-vs-node
   overlap should be checked like label-vs-node.
3. **Edge bundling detours**: triangle corridors (Lisboa–Évora–Faro)
   initially drew Lisboa–Évora via Faro (3.5× detour) and
   Lisboa–Faro via Évora/Beja. Checker flags `line_detour` (good);
   fixed generally with unlabelled intermediate towns on the real
   corridors (Montemor-o-Novo, Abrantes, Ourique). A "straight-ish
   corridor" hint would be nicer than dummy towns.
4. **Style-level `legend = "text"` not rendered** for lines with
   `legend = false` (CP/interurban: one legend entry carried by one
   line's name, rest `legend=false`, because 12 entries swamp the
   map). A per-mode legend entry is the wanted shape.
5. **`edge_through_label` false positive** at Ermesinde (CP Porto):
   parallel offset trunk line grazing the label box. And label
   `offset` hints not moving Alameda (Lisbon Metro) — when is an
   offset honoured vs ignored?
6. **No subtitle/footnote**: adopted maps lost their subtitles;
   guide captions carry them now. A `subtitle` in `[map]` would
   help standalone renders.
7. **InQuire SVG text**: Jost text in InqWire SVGs is substituted
   with a standard font by InQuire (`svg_unsupported` warning) —
   known from 098, now affects 5 guide maps. Either InQuire embeds
   named fonts in SVG, or InqWire could offer a font InQuire has.
8. What generalised well: `only:` per station for trunk composition
   (Porto), `not-via` for splits (Lousado, Dragão, Rossio),
   water features (Mar da Palha, Baía do Seixal, Barreiro peninsula
   as land feature), centre `expand`, dashed limited-service style,
   legend-per-colour via `legend=false` + `legend:<line>`.

## Guide state
EN 50pp, PT/ES 53pp, KDP interior EN 49pp. Tests 35 OK, including:
all 9 specs `inqwire check` exit 0, adopted guide maps byte-identical
to renders, kept maps byte-identical to hand originals.
Regeneration: `render_inqwire_maps.py` in the guide repo dir.
