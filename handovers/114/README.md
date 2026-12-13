# 114 — InQuire 0.24.0+0.24.1 probe (2026-12-13)

0.24.0 = handover 112 round (boxes/callouts, table backgrounds,
glyph fallback, variable + Type 1 fonts); 0.24.1 = InqWire 0.11.0
(centre metrics, flowline tracks). Installed v0.24.1, verified.

## 112 items: fixed (112 repros + probe.dj, rendered + eyeballed)
1. Paragraph background one solid box at leading 1.5. ✓
2. border / border-left accent bar + padding on paragraph style. ✓
3. Div callout: one box round all blocks incl. label. ✓
4. Flow box moves with text (badge/radius/border/padding Dummies
   box renders as asked). ✓
5. Table style background fills cells incl. header row. ✓
   Note: with a table style the header row loses its default bold
   (probe2 variant) — is that intended?
6. glyph_missing names 💡 U+1F4A1, says colour-emoji-only; ⚠ now
   prints as outline glyph. ✓ (but see below)
7. Source Serif 4 variable: bold prints bold, embedded
   SourceSerif4Roman-Bold. ✓
8. Bitstream Charter Type 1: prints, embedded CharterBT-Roman/Bold. ✓

## Small findings
- badge="💡": empty green badge circle, glyph_missing warned.
  badge="!" works. Emoji badge is the natural Dummies ask, so an
  empty badge (vs box_property error, or outline-emoji fallback)
  is a trap; check does warn glyph_missing, but nothing ties it
  to the badge.
- glyph_missing text says the character prints as .notdef; in
  callout2.dj 💡 prints as nothing (blank, no tofu box). Wording
  or behaviour, one of them is off.

## Deliverables
- Planner 76pp / Iqán interior 164pp: pdftotext-identical to the
  current PDFs, nothing rebuilt.
- Guide EN source renders 136pp; check has no glyph_missing /
  box_property, diagram warnings are the known content ones
  (fit ×3, node_overlap, ring_self_touch, water_over_label,
  line_low_contrast ×2, expand_grown). Guide still carries 12 SVG
  callouts; retiring them for real callout boxes is now possible
  and is Joop's/guide-round call, not done silently here.
- Centre metrics / flowline tracks (0.24.1, ex-110): no new
  centre-* problems surfaced on the guide check; crowded-centre
  visual verdict still belongs to the queued 110 fixture round.

Repro: probe.dj (badge emoji, variable/Type 1 fonts, table style).
