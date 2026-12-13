# 115 — InQuire 0.24.2 + 0.25.0 probe (2026-12-13)

Installed v0.25.0 (from v0.24.1), verified `inquire v0.25.0`.
0.24.2 = TOC pill-heading fix; 0.25.0 = area maps (InqWire
0.12.0) + handover 114 fixes. Note: `go install` first failed
linking — /tmp is a 512M tmpfs; `GOTMPDIR` on disk fixed it.

## 114 items: fixed (probe.dj + probe2.dj, rendered + eyeballed)
1. badge="💡" now warns `box_property` naming badge + character,
   and the circle shows a visible tofu box (was: empty circle,
   only an untied glyph_missing). ✓
2. 💡 in running text prints a visible box; character kept in
   the PDF text layer; glyph_missing wording now says so. ✓
3. Tinted table style (background only) keeps header row bold. ✓
4. Native `::: toc` over pill headings (18pt white on green,
   padded, radius): entries list plain in TOC style with
   leaders + page numbers, no overlap (0.24.2). ✓

## Area maps (worked example, testdata/diagrams at v0.25.0)
- `inquire test`: 47 passed, 0 failed, incl. [[diagram.area]] /
  [[diagram.connection]] assertions. Zone map renders: real AML
  municipal borders, value scale, legend, labelled connections.
- Finding: legend swatches for the overlap zones (Z2–Z3, Z3–Z4)
  print white and the overlap areas show no pattern — check
  warns `svg_unsupported … pattern (as a fill)`. Pattern fills
  sit on the unmerged muse-svg-pattern-fills branch (a19788a
  deliberately left them there), but the shipped example thus
  ships a legend whose two swatches read as "no zone". Either
  merge pattern fills or make the example not need them.
- Small: "Arrábida" area label is struck through by the dashed
  sector line; check only flags edge_touches_label for Lisboa.

## Deliverables
- Guide EN check on 0.25.0: no glyph_missing / box_property /
  toc_unsettled; remaining warnings are the known content ones
  (cell_overflow ×6, svg_labels ×4, picture_shrunk ×3,
  caption_alone ×2, ring_self_touch, node_overlap, unknown_meta
  subject/keywords). Diagram fit is now info, not warning.
- Nothing rebuilt: guide contents is still the two-pass manual
  refill and its table headers carry explicit TableHead bold, so
  0.24.2/0.25.0 change no current deliverable. Adopting native
  TOC, area maps (113's zone maps) and callout boxes is a
  guide-round decision for Joop, not done silently here.
- Planner / Iqán: no badge, native TOC or tinted table style in
  their sources; unaffected.

Repro: probe.dj (114 badge/table), probe2.dj (pill TOC, tofu,
tinted header).
