# 099 — InQuire 0.16.0 probe (2026-12-12)

Installed v0.16.0 (was v0.15.0); read CHANGELOG + handover
2026-12-12-1141. Probed the claimed fixes on the real deliverables:

- **Planner** (`planner-5x8.dj`, 76pp): `sparse_page` false warnings
  gone — check now reports no sparse pages (was 75/76 "0% full" in
  094). `low_contrast` no longer flags the invisible anchor styles;
  only the real gold styles remain (StarBig, EveHead, DayNumHoly).
  Remaining warnings are the known font_face and figure_no_text ones.
- **Iqán** (`iqan-eo-interior.dj`): still 164pp, extracted text
  identical to the shipped PDF; no repagination from the
  `{.PageBreak}` style fix (the interior has no standalone
  `{.PageBreak}` lines). Check: only 4 real low_contrast styles
  (GlossLetter, GlossLetterBreak, MarginNote, TocStar); Hidden no
  longer flagged. Contents page is still hand-built — the new TOC
  styling (TOCPage/TOCLeader, leaders, separator ornaments) is now
  enough to try a native `::: toc`, but adopting it is a redesign
  for Joop to call, not done here.
- **Transit guide EN** (`guide-en.dj`): 49pp, extracted text
  identical to shipped PDF; check clean except the known
  svg_unsupported (mts-map.svg Jost text).

No deliverable rebuilt: all three render text-identical at the same
page counts, so nothing to re-ship. `part=` on a div and pill-loss
reporting not exercised by these documents (no such constructs).
