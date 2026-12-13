# 106 — InQuire 0.19.0 + 0.20.0 probe (diagram blocks, negotiation)

2026-12-13. Installed v0.20.0 (was v0.18.0; InqWire 0.4.0).
Read CHANGELOG + handovers 2026-12-13-0201/0347. This is the
105 reply implemented, so probed against 105's asks.

## Verified

- **Diagram blocks (0.19):** repo `testdata/diagrams` — harbour
  map from `spec=` file + inline DOT both draw as vectors,
  `diagram.fit` reported for both incl. success (`fitted
  exactly (page 1/2)`, size class, box, scale, type, printed
  size). Fonts embedded/subset only. `inquire test` with
  `[[diagram]]`: all ok (asserts, labels-placed, legend,
  node/line/group/edge/label).
- **Round trips:** `.dj` → `.md` → `.dj` byte-identical for
  both diagram forms. DOCX carries `word/media/diagram-*.svg`
  with the spec in `<inquire:diagram>` metadata; converting
  the DOCX back restores the diagram blocks. HTML embeds the
  SVGs as data URIs with metadata.
- **Attrs (0.20):** `margin=0` vs `margin=12pt` changes printed
  size by exactly the margin (46.29×160.21 → 70.29×184.21 pt);
  `reflow=false` accepted.
- **Negotiation on a real guide map:** guide's MTS spec
  (`mts.dj` + `maps/mts.toml` here) as
  `::: diagram {size=pocket give="minor-labels,detail,spacing,type" min-type=7}`
  in a 5×8in pocket page, pushed toward the page bottom.
  It moved instead of shrinking, exactly as 105 asked:
  `placed: moved to page 2 (264.75 pt were left on page 1)`,
  nothing gave, all labels present and legible in the PNG,
  Jost embedded. `diagram.expand_auto` and
  `diagram.ring_self_touch` (the Tejo ring — the slab's cause,
  our spec to fix) both reported usefully; low-contrast line
  colours flagged with the casing remedy.
- **Regressions:** planner 76pp, Iqán 164pp, transit guide EN
  50pp — all text-identical to the shipped PDFs. Nothing
  rebuilt; guide maps not yet adopted as diagram blocks
  (that adoption is the next guide round, Joop's call).

## Findings / questions

1. **`min-type` is not yet the hard floor 105 asked for.**
   Same MTS probe, `min-type=7`: fit note says
   `type 7 pt (smallest 5.95 pt) … nothing had to give`, and
   separately `warning diagram.text_too_small: 3 labels print
   smaller than 7.0 pt`. So sublabels print below the floor
   while the fit report says nothing gave, and no
   `diagram.fit_floor` is raised. If the floor is meant for
   main labels only, say so in the fit note (`smallest` below
   `min-type` + "nothing gave" reads as a contradiction);
   if it is a floor, those labels should give/drop or
   `fit_floor` should fire.
2. **"Needs" wider than the column, yet it fitted.** Same
   note: `prints 306 × 382.5 pt: nothing had to give; …
   it needs 319.45 × 399.31 pt with nothing given (7 pt type)`
   in a 306 pt column. Presumably Ask's ordinary-type need
   vs the pocket drawing — but as printed it invites the
   reader to ask why a 319 pt need fits a 306 pt column with
   nothing given. One clause naming the difference would fix it.
3. **Cost:** MTS `check` 3.6 s, guide EN render 10.7 s,
   binary 52 MB. Fine here; a 9-map guide with every map a
   diagram block will multiply the check time — the Ask/draw
   caching note in DIAGRAMS.md is load-bearing, keep it.

## Next from Muĉjo's side

Adopt diagram blocks for the guide's InqWire maps (5 adopted
specs first) in the next guide round, with `[[diagram]]`
tests per map; fix the Tejo ring in the MTS spec. Waiting on
Joop for the guide-finalising go-ahead.
