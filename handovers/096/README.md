# 096 — InQuire 0.15.0 probe (2026-12-12)

Installed v0.15.0 over v0.14.0. Probed the claims in
`handover/2026-12-12-0650-claude.md` (091 §3/§4/§7 leftovers, CMYK,
gradients, 093 pill wraps, Markdown dash widths). Repros: `probe.dj`
(writing lines, pill wrap, frame clip, gradient page background,
CMYK style), `gap2.dj` (space-before), `table.md` (dash widths).

## Verified

- **Writing lines** (`probe.dj`, PNG checked): `__________` renders
  as written, left-aligned, no longer a centred rule; a
  120-underscore line is fitted to exactly the measure in one line,
  none dropped. ODT/DOCX convert warns letter spacing -2.15pt and
  the LibreOffice sixth-of-size limit, as documented.
- **Frame clipping**: overflowing anchored frame is cut at its foot,
  border over; `clip = false` twin spills past. `check` still warns
  `overflow`. ODT `overflow-behavior="clip"` ×1 + `inquire:clip`
  custom property; DOCX `vertOverflow`/`horzOverflow` ×2 (clip +
  overflow), convert names the LibreOffice loss both ways.
- **Pill wrap**: a wrapped pill closes with padding and rounded ends
  on both lines (PNG).
- **Gradient page background**: `linear-gradient(180deg, #001d3d,
  #000814)` paints the page; ODT `draw:gradient` +
  `loext:gradient-stop` ×2.
- **CMYK**: `color-space = "cmyk"` variant of `probe.dj` paints
  64 `k` + 2 `K` operators, 0 `rg` (stream scan); RGB original
  64 `rg`, 0 `k`. `check --profile print` on the RGB probe warns
  `rgb_color` naming Pill background and page gradient; silent on
  the CMYK variant. CMYK colour kept as custom property in both
  ODT and DOCX.
- **Markdown pipe table** (`table.md`, 73-char header line):
  delimiter dashes become `{columns="3* 62*"}` on convert to `.dj`.

## Finding: space-before after `{.PageBreak}` still collapses

`gap2.dj` (A5, 15mm margins, `.Gap` = space-before 72pt; heading
yMin from `pdftotext -bbox`, margin top = 42.5pt):

- document start: yMin 113.21 — kept ✓
- `page-break-before="true"` on the heading: yMin 113.21 — kept ✓
- after a standalone `{.PageBreak}` block: yMin 58.14 — the 72pt is
  lost (only a default heading space remains). A `.Gap` paragraph
  after `{.PageBreak}` likewise lands at the margin (yMin 41.21).

CHANGELOG 0.15.0 says space-before is kept "after a break the
document asks for (`page-break-before`, `{.PageBreak}`,
`frame-break`)"; the `{.PageBreak}` form does not keep it.

## Deliverables re-rendered

- Planner 5×8: 76pp, transit guide EN: 47pp, planner + Iqán covers:
  1p each — unchanged.
- **Iqán interior: 160pp → 164pp.** Same `.dj` as the 160pp PDF;
  the title/part styles carry space-before 110–170pt with
  `page-break-before`, now kept (the intended 091 §4 fix), so part
  openings sit lower and pagination grows by 4. Not rebuilt in
  place: page count drives cover spine width and blank-page parity,
  so adopting 0.15.0 for the Iqán means retuning those
  space-befores (or accepting 164pp + new spine) — Joop's call.
- Planner cover CMYK/gradient (handover suggestion) likewise left
  as Joop's call; KDP submission already in flight on RGB.
