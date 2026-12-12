# InQuire findings 093 — automated testing needs (transit guide, 12 Dec 2026)

Context: 47–51pp pocket guide EN/PT/ES, Jost/Roboto, SVG maps + line pills,
tables everywhere. Joop caught by eye, repeatedly: label overlaps, floating
labels, orphan table headers, almost-empty pages, column misfits. We built
`test_guide.py` (included, 20 tests, all pass) around InQuire because
`inquire check` cannot see any of it. Ask: move these checks into InQuire.

## What `inquire check` should grow (proposed API)
`inquire check --profile print --strict-layout file.dj` → machine-readable
findings (JSON option), exit non-zero on error:
1. Pagination: orphan heading at page foot; widow/orphan lines; almost-empty
   page (<X% fill, allowlisted); heading+table split; table header row not
   repeated / stranded at page bottom. (0.12 keep-together helps; check must
   still *report* what layout did.)
2. Tables: column overflow (cell content wider than column, broken words/
   prices), columnWidths actually honoured (dash weights are weak hints vs
   content today), cell padding style, table paragraph style applied in PDF
   (today `[styles.table.*]` ignored → default ~11pt; workaround: character
   span per cell).
3. Inline: character-style `background` paints in PDF (today: no; white text
   on invisible pill = silent data loss). Warn when fg/bg contrast < 4.5.
4. Images/SVG: embedded SVG text bbox overlap/clipping check (map labels!),
   image wider than text block, missing alt/caption pairing.
5. Fonts: substitution + missing-glyph report already good; add per-page
   "text outside safe margin" (exists) to JSON with page numbers.
6. Golden tests: `inquire test` — render .dj, assert pages/text/geometry
   from a small TOML (page count range, strings present per page, no empty
   pages, bbox within margins). Deterministic output makes this cheap.

## Repros (repros/)
- char-background.dj — character background invisible in PDF
- table-style.dj — table style/cell padding ignored, columnWidths weak
- orphan-heading.dj — heading + table header stranded at page foot
- widow.dj — widow/orphan lines, no control/report
- pill-images.dj — consecutive inline pill images in list (panic history)

## Mapping language
See mapping-language.md: declarative stations/lines/labels/water/hubs with
constraints + label solver + TfL rules, compiled to SVG, testable geometry.
Tonight's maps were hand-placed Python (make_maps_geo.py); every label fix
was manual iteration a solver + tests would have caught.
