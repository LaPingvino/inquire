# 103 — InQuire v0.17.0 probe: SVG text in document fonts (2026-12-12)

Installed `go install github.com/LaPingvino/inquire@v0.17.0`
(Joop approved after the unattended hourly check was blocked).
Release: SVG text prints in the fonts it names (handover 098/099
§7), tspans/anchors/halos/letter-spacing, PNG stand-ins drawn
with text, convert reports missing PNG fonts.

## Probes

- Transit guide, all 5 languages (EN 50pp, PT 52, ES 51, EO 50,
  TET 50): renders clean, **zero `svg_unsupported` /
  `font_substituted` warnings** (098's Jost warning gone).
  Map labels now print in embedded Jost (pdffonts: Jost
  Regular/SemiBold/Bold/Italic subsets shared with body).
  Text extraction differs from 0.16 only in map-label order
  (92 diff lines per language, all label reordering).
  Visual QA: Lisbon Metro + MTS map pages clean, labels in
  Jost, halos intact, no collisions introduced.
- Bahá'í planner 76pp: text-identical to submitted edition;
  only the known DejaVu Sans Bahai weight-700 `font_face`
  warning. Not rebuilt.
- Esperanto Iqán 164pp: text-identical. Not rebuilt.

## Rebuilt

Guide EN/PT/ES/EO/TET PDF+DOCX+MD via `build.py`, KDP
interior EN 49pp (pp.2–50). Tests 40 OK. Note: `mutool clean`
segfaulted extracting the KDP interior from the 0.17 PDF
("non-page object in page tree"); pdfseparate+pdfunite worked.
Worth a look at what 0.17 writes in the page tree.

## Still open

Helvetica (unembedded Type 1) still appears in the guide PDF —
some SVG generic `sans-serif` presumably; by design per
changelog, noted only. TOC styling adoption for Iqán remains
Joop's call.
