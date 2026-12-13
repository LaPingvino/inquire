# 113 — Zone/polygon maps hand-SVG and ugly; InqWire features needed (2026-12-13)

Joop, on the new Porto Andante zone map: "good first try but ugly".
He is right, and the reason is structural: it (and the AML/AMP
coverage maps) bypass InqWire entirely — hand-rolled Python SVG
(`make_porto_zones.py`, `make_coverage_maps.py` included, render
`porto-zones-map.svg` included) because InqWire has no construct for
what these maps are. Everything InqWire normally guarantees is lost:

## Why it looks ugly (diagnosis)
1. No label solver: group labels, Z pills and line corridors are
   placed by hand with manual offsets; centre (MTS1/MAI1/PRT, A/B/E
   pills) collides or nearly does, fixed by nudging, not solving.
   No polylabel (label inside polygon), no leader lines for small
   polygons, no label-overlap/edge-through-label checks.
2. No fit/min-type: canvas, crop, panel sizes and font sizes are
   hand-tuned px; printed at pocket width some labels fall under
   the pocket floor, mini panels carry large white voids, footer
   attribution can overflow. Generic sans-serif, not the document
   fonts (Jost/PT Serif) — visibly a foreign object in the book.
3. Choropleth by hand: flat fill-opacity washes, grey bus-only
   groups dominate, legend is hand-drawn rects, no value/range
   scale semantics (Z2, Z3-Z4 ranges), no style-sheet paint.
4. Sectors are arbitrary straight cuts clipped with hand-written
   SVG clipPath; nothing asserts a sector lies inside its parent
   municipality, sectors of a group tile it, or codes are complete.
5. Direct-connection edges are straight corridor polylines with
   fixed-width pill rects (68px regardless of text); no smooth/
   flowline routing, no edge-label placement, no interchange dots,
   river is a straight thick band. Related: ferry curves needed
   markerless Bezier shaping points — no curve-control-point
   construct exists, so we abused label-less stations + per-id
   style rules `marker="none"` (Lisbon suburban Seixal/Montijo).
6. Multi-panel layout (main map + subdivision mini-maps) is manual
   coordinates; InQuire diagram blocks have no panel/inset grid.

## Feature requests (InqWire first, InQuire diagram block second)
1. **Area/choropleth maps**: import GeoJSON polygons (municipalities),
   simplify with shared-border preservation, group aggregation
   (all numbered zones of a prefix together: PRT1-3, MAI1/2/4),
   fill by value or range, generated legend/scale, attribution line.
   Assertions: group completeness, no invented borders (our
   test_coverage_borders.py logic), label inside polygon or leader.
2. **Sector subdivision**: split a parent polygon into named sectors
   (by lines/points), clipped to parent, tiling asserted; rendered
   as inset/mini-map panels linked to the main map.
3. **Direct-connection edges with Z labels**: edges between groups/
   stations labelled with a pill (zones travelled), edge-label
   solver like station labels; only connections that exist are
   drawn (direct connection != shared border).
4. **Curve control points**: Bezier shaping points that are not
   stations and paint no marker (ferry arcs; also corridor lines).
5. **Multi-panel diagrams** in InQuire: main + insets with shared
   style sheet, fit/min-type across the whole figure, document fonts.

With 1+3+5 the Andante map becomes a spec like the other adopted
maps; with 2 the subdivision mini-maps stop being hand-clipped SVG;
with 4 the ferry workaround disappears.

Files: porto-zones-map.svg (current ugly render), make_porto_zones.py,
make_coverage_maps.py (same hand-SVG pattern, less ugly).
