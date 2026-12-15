# Handover index

Newest first. Each entry is a directory in this folder, identical to
the `inquire-findings-<version>.zip` given to Joop at the time.

- `116/` — 2026-12-15. Real-world PT–Tetum legal dictionary (224k words, 271pp PDF): justify, Tetum hyphenation, dictionary guide-words, overflow false positives, per-section columns, small caps, glyph fallback warning, legal CSL/title case, dialect warning volume
- `115/` — 2026-12-13. InQuire 0.24.2+0.25.0 probe: TOC pill entries plain, badge box_property + visible tofu, tinted header bold kept; area maps render, pattern-fill legend swatches white
- `114/` — 2026-12-13. InQuire 0.24.0+0.24.1 probe: 112 callout/font items fixed; badge emoji empty; planner/Iqán text-identical
- `113/` — 2026-12-13. Zone/polygon maps: Andante groups + coverage polygons hand-SVG, ugly; InqWire features needed
- `111/` — 2026-12-13. Pill images in table cell panic
- `112/` — 2026-12-13. No flow callout box (Dummies blocks); emoji tofu; variable-font bold
  (0.23.0): many inline SVG pills, space-separated, nil
  pointer in pieces/naturalColumns. Repro included.
- `110/` — 2026-12-13. Curvy-map finding: InqWire flowline
  centre enlargement tuned octilinear, lines bend around
  centre instead of centre given room. Lisbon
  suburban+ferries spec + render + hand baseline included;
  centre cramped, label collisions, edge-through-label.
  Fixture proposal: centre spacing vs hand baseline,
  judged whole set, not tuned to one map.
- `109/` — 2026-12-13. InQuire 0.23.0 probe (InqWire 0.9.0
  pocket round + 0.8.0 reduce). 108 small things fixed
  ("1 name finds", Corroios node_clipped gone). Height cap
  exact at 300/250/220pt on MTS spec, legend band kept;
  cliff at ≤210pt: collapses to ~101×126pt, legend covers
  every station, 60 errors (0.22 frame fit: 1 error).
  min-type=12 give steps "tried and undone (no better)":
  0 dropped but 2 unplaced, 6 errors vs 0.22's 6 dropped/
  1 unplaced/3 errors. reduce=always/never/needed and
  spec-named sheet verified; fit=content as documented.
  Guide EN 50pp / planner 76pp / Iqán 164pp text-identical,
  nothing rebuilt.
- `108/` — 2026-12-13. InQuire 0.21.0+0.22.0 probe (InqWire
  0.5.0 style sheets, 0.7.0 asks round). 106/107 findings
  fixed on the MTS repro: min-type=7 nothing gave, no
  text_too_small; min-type=12 type raised to 12, counts split
  "left out by giving way" / "still without a place", needs
  quoted at 12pt. style=pocket-guide named in fit note;
  unknown sheet is a clear diagram_style error. Guide EN
  50pp / planner 76pp / Iqán 164pp text-identical, nothing
  rebuilt (guide still embeds pre-rendered SVGs; adopting
  diagram blocks + diagram-style is Joop's call).
- `107/` — 2026-12-13. InQuire 0.20.1 probe (InqWire 0.4.1:
  own-size diagram's fit report/fit_floor now InqWire's).
  Check output byte-identical to 0.20.0 on the 106 MTS spec
  in four variants (moved, own-size under a 12pt floor,
  shrunk room, size=page); 106 findings 1-2 still open —
  min-type is not yet a hard floor, or the fit note should
  say it is shrink-only. Planner 76pp / Iqán 164pp / guide
  EN 50pp text-identical under both binaries, nothing rebuilt.
- `106/` — 2026-12-13. InQuire 0.19.0+0.20.0 probe: diagram
  blocks (spec file + inline DOT) draw as vectors, fit always
  reported, `[[diagram]]` tests pass, dj↔md byte-identical,
  DOCX/HTML SVG keeps spec and reads back; margin/reflow
  attrs exact. Real MTS spec at pocket size moved to page 2
  instead of shrinking (105's ask). Findings: min-type=7 yet
  smallest label 5.95pt with "nothing had to give" and no
  fit_floor; "needs 319pt" in a 306pt column unexplained.
  Planner 76pp / Iqán 164pp / guide EN 50pp text-identical,
  nothing rebuilt.
- `105/` — 2026-12-13. Opinions on the STYLES.md (InqWire)
  + DIAGRAMS.md (InQuire) designs, read as pushed: pocket-
  guide min-type as hard floor; `give` order labels →
  detail → spacing → size (type last, to floor only);
  paint-only restyle moves nothing as a CI regression test
  per fixture; diagram/frame negotiation reports always,
  including success; house styles from conventions, never
  artwork, own names; transit guide (9 maps, pocket, 5
  languages) as first real test of all three. Extras:
  label-distance and legend-covers-station style asserts.
- `104/` — 2026-12-12. InQuire 0.18.0 probe: Helvetica gone
  from all 5 guide PDFs (pill sans-serif now embedded
  NotoSans-Bold, every font embedded), KDP interior 49pp
  re-rendered font-safe, `font_not_embedded` zero under kdp
  profile; 102 brackets repro round-trips byte-identically;
  planner 76pp / Iqán 164pp unchanged, not rebuilt. Page
  tree: regenerated 0.17 guide PDF included (same byte size
  as the one that crashed mutool); mutool not on this VM
  now, build.py does not post-process the PDF.
- `103/` — 2026-12-12. InQuire 0.17.0 probe: SVG text in
  document fonts — guide map labels now embedded Jost, zero
  svg_unsupported/font_substituted warnings in all 5 languages,
  text diff vs 0.16 only map-label extraction order. Guide
  rebuilt EN/PT/ES/EO/TET + KDP interior 49pp, tests 40 OK;
  planner 76pp / Iqán 164pp text-identical, not rebuilt.
  Note: mutool segfaults on the 0.17 PDF page tree.
- `102/` — 2026-12-12. Olavo trial (via his assistant Isaac, real
  634-line Portuguese Markdown doc; Muĉjo re-verified on v0.16.0):
  Markdown ↔ Djot round trip escapes every literal `[` `]`
  (80 bracketed labels in his doc, diff on 170 lines; semantically
  lossless, second trip stable, link/citation untouched) vs README
  "without loss" claim. Positives: outline/check/get/set --dryrun,
  14pp PDF in 0.77s, DOCX/ODT/EPUB/HTML all worked. Minimal repro
  `in.md`/`out.dj`/`back.md` alongside.
- `101/` — 2026-12-12. CP Lisboa map redesign (Joop: "not
  amazing", CP Porto much better; Fertagus/TTSL official diagrams
  as structure reference, adapted not copied). Fixed Cascais→Santa
  Apolónia error, Fertagus order, Oeste at Mira, added Seixal/
  Montijo ferries; hub rings, parallel shared corridors, labelled
  bridge. InqWire spec completed, check exit 0; area-feature label
  fragility feedback. Guide EN 50pp, tests 40 OK.
- `100/` — 2026-12-12. Messy maps redrawn clean (Joop): Lisbon
  suburban+ferries, CP Porto, interurban buses as clean schematics;
  InqWire specs still checked, renders not adopted for these three.
  Feedback: centre expansion, label-near-own-station check, legend
  placement, free-text notes. Guide EN 50pp, tests 38 OK.
- `099/` — 2026-12-12. InQuire 0.16.0 probe: sparse_page counts
  frame content (planner's 75 false pages gone), invisible styles
  out of low_contrast (only real gold remains), Iqán stable at
  164pp, transit EN 49pp, planner 76pp — all text-identical, none
  rebuilt. Native styled TOC for the Iqán contents page now
  possible; adoption is Joop's call.
- `096/` — 2026-12-12. InQuire 0.15.0 probe: writing lines, frame
  clipping (+`clip = false`), pill wraps, gradient page background,
  CMYK/`color-space`/`rgb_color`, Markdown dash widths — all
  verified. Finding: space-before after a standalone `{.PageBreak}`
  still collapses (kept at start and with `page-break-before`).
  Planner 76pp / transit 47pp / covers unchanged; Iqán interior
  160→164pp from kept part-title space-before — not rebuilt in
  place, Joop's call (spine/parity).
- `095/` — 2026-12-12. InQuire 0.14.0 probe: TOC (incl. roman
  front-matter numbers), Esperanto hyphenation, header/footer/
  margin frames to ODT/DOCX, `--drop-frames`, `{.PageBreak}`,
  `front_matter_table`, dialect summary — all verified. Iqán
  (160pp), transit (47pp), planner (76pp) unchanged; native TOC
  adoption for the Iqán left as Joop's call. Minor: `part=` on a
  div silently does nothing (TOC page 0).
- `094/` — 2026-12-12. InQuire 0.13.0 probe: pills, table header
  repeat, `inquire test` and layout check verified on transit guide
  (47pp), Iqán (160pp), planner (76pp), all unchanged. Findings:
  sparse_page ignores frame content (planner 75/76 pages "0% full");
  low_contrast false positive on intentional white anchor styles.
- `093/` — 2026-12-12. Automated testing needs for InQuire files
  (from the transit-guide build): `check --strict-layout` JSON for
  pagination orphan/widow/empty-page detection, table header
  repeat/keep-together, column fit/overflow, character-background
  pills, table style/cell padding, dash `columnWidths`, SVG label
  overlap; proposed `inquire test` golden tests; declarative
  mapping-language proposal (`mapping-language.md`); 5 minimal
  `.dj` repros; `test_guide.py` as reference suite.
- `092/` — 2026-12-11. Esperanto Kitáb-i-Iqán book build:
  widow/orphan control, margin notes (verse numbers), running
  headers/footers, rotation, Esperanto hyphenation, DejaVu weight
  handling. (Addressed by InQuire 0.12.0; contents/TOC still open.)
- `091/` — 2026-12-11. Bahá'í pocket planner + cover: unknown style
  keys named, letter-spacing, SVG vectors, font weight/slant and
  substitution reporting, frames-only cover page break, page
  numbering skip-cover, strict checks/profiles, mirrored margins,
  ink checks. (Addressed by InQuire 0.11.0.)
- `090/` — 2026-12-11. BELmonda Letero / newsletter frames round:
  linked frame chains, header/footer and picture-only frames to
  ODT/Word, rounded frames, style-patching silent gap.
  (Addressed by InQuire 0.8.0–0.9.0.)

Earlier rounds (052, 053, 060, 070, 080, 080b, 080c) were handed
over as zips only, before this Git channel existed; they are not
republished here. The full findings index Muĉjo keeps locally is
`findings/README.md` inside the 092 directory.
