# 112 — No flow callout box; font fallback gaps (2026-12-13, InQuire 0.23)

Guide redesign to Dummies-style info blocks (solid tint, border, icon badge
overlapping the corner) hit missing elements. Workaround in guide: each
callout generated as SVG (wrapped text, rect+border, badge circle) — works,
but text is no longer document text (no search/reflow/DOCX semantics).

## Bugs / missing elements
1. Paragraph `background` paints per line fragment: with leading 1.5 the
   tint shows white lines between text lines ("marker pieces"). Matched
   leading (1.29) makes it solid. Expected: background = paragraph box.
2. Paragraph style has no border/padding (`border-left`, `padding` unknown,
   check explains well). A flow box needs both.
3. Div container background ignored: `:::: {.Tip}` paints only inner
   paragraphs, label/second paragraph unpainted (callout.dj).
4. Frames are page-anchored fixed boxes, not flow callouts that move with
   text and split/keep across pages.
5. Table style background/border/padding ignored in PDF (grey header row,
   bold) — single-cell table callout not viable either.
6. Emoji (📌💡⚠) render as tofu in PT Serif body: no font fallback chain
   for missing glyphs. Geometric ●▲◆ work. Expected: fallback to a
   symbol/emoji font, or check warning for missing glyph.
7. Source Serif 4 variable font: bold not selected (regular weight used
   for **bold**), though fc-match finds Bold. PT Serif static works.
8. Bitstream Charter (Type1 .pfb) silently falls back to sans.

## Feature request
Flow callout/div box style: background + border (incl. one-sided accent
bar) + padding + radius, keep-together/split behaviour, optional badge/icon
overlapping the corner (Dummies style). That one element replaces the SVG
workaround and the Tip/Warn/Note paragraph styles.

Repros: callout.dj (div/table/leading), callout2.dj (border/padding unknown).
