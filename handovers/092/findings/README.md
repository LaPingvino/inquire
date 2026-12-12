# InQuire findings — index

One short document per test round, so each can be passed on on its own
without dragging the whole history along. Repro files sit beside them
(`../roundtrip-041/`, `../feast-masail-2026/`).

- `030-poster-retry.md` — poster rebuilt on 0.3.0: background picture,
  rule with star, bordered boxes, serif font, no page numbers, one page.
  One gap left: rounded corners.
- `041-roundtrip-foreign.md` — 0.4.1 round trips (feast + poster) and a
  foreign Word file: `lang` dropped, poster master and bundle meta lost
  on export, frame `z` flips sign, field-in-content-control loses its
  result (real Word citations read empty). Title page, notes, plain-text
  out and Latin-1 HTML all work.
- `041-slides-two-columns.md` — 0.4.1 slides probe: two same-type
  placeholders (two-column / Comparison layouts) collapse into one on
  import; everything else in the deck survives.
- `041-unmodelled-content.md` — 0.4.1 unmodelled-content probe: comments
  and DrawingML text boxes survive; headers/footers, VML text boxes and
  embedded OLE objects are silently lost on any `.dj`-mediated path,
  while the office-to-office patcher keeps them byte-identically.
- `041-fields-bibliography.md` — 0.4.1 fields probe: REF/PAGEREF/DATE
  and the BIBLIOGRAPHY result survive; the real finding is that a nested
  paragraph inside an inline content control is skipped wholesale
  (one-case gap in the run walker) — which is exactly the shape Word
  uses for every citation. TOC lost by design, sources part never read.
- `041-tables.md` — 0.4.1 tables probe: a nested table silently kills
  its whole outer table; the covered cell of a horizontal merge becomes
  a phantom fourth column (vertical merges are fine); a picture in a
  cell overflows the row. Cell shading is lost; header-row repeat
  survives.
- `041-lists.md` — 0.4.1 lists probe: letter/roman numbering is
  normalized to decimal (model gap); list continuation across an
  intervening paragraph is lost on both paths even with explicit
  `continue-numbering` (reader gap — the model can hold it);
  `lvlOverride` format changes are ignored on the DOCX path. ODT is
  not generally noisier than DOCX; the earlier `Code`/`SlideBody`
  noise was InQuire's own writer echo.
- `041-images.md` — 0.4.1 images probe: link-only pictures are lost
  silently (the shape Word writes for linked pictures with both
  `r:link` and `r:embed` reads fine); header/footer parts are never
  loaded by the OOXML reader; BMP survives the model but renders as a
  placeholder; EMF/WMF render as vector; TIFF renders only by
  accident of a transitive import.
- `050-xliff-glossary.md` — pre-0.5.0 XLIFF probe: export, merge and
  glossary warnings all work as designed on the `.docx` path; but a
  translated title is silently lost on the `.dj` merge path while the
  report claims success; `.docx` sources give `srcLang="und"` (the
  known lang-drop bug) with three knock-ons; `translate="no"` is
  advisory only; folder bundles can't be merge targets at all.
- `050-slots.md` — pre-0.5.0 slots probe: finds the right spots with
  believable capacities and no false positives, but runs of filler
  merge across kinds under one label, and the bracket detector misses
  the noun-first placeholders Word's own templates use ([Document
  Title], [Company Name], [Date]). Header/footer slots report no boxes.
- `050-merge-text.md` — pre-0.5.0 merge probe: the byte-identical
  promise holds and mail merge works both ways; but a content control
  adjacent to filler is silently deleted by a merge (the 0.4.1 reader
  gap turning into a deletion), a bare `[Name]` is invisible, and
  over-capacity is never flagged.
- `050-merge-by-place.md` — pre-0.5.0 `--by place` probe: the hard case
  works — a foreign PDF with a different page break still fills every
  slot with exactly the right text; but a bracketed `[Write …]`
  placeholder is invisible to slots and its answer is silently
  discarded, and a paragraph spanning a page break comes back as two.
- `050-pdf-reading-cjk.md` — pre-0.5.0 PDF reading probe: InQuire-made
  PDFs read back with structure fully recovered; LO-made PDFs lose the
  blockquote and split words across lines with a space; the Ubuntu CJK
  bug does NOT reproduce on this VM — but the same bug class does, for
  emoji, with the mechanism pinned (missing glyphs collapse to CID 0,
  first character wins the ToUnicode map).
- `052-unmodelled-fields.md` — 0.5.2 re-probe of the 0.4.1 unmodelled
  content and fields/bibliography findings: all fixed — headers/footers
  with real PAGE fields, VML text boxes as frames, OLE fallback
  pictures, nested `w:p` in content controls, full `b:Sources` import,
  nothing silent any more. One new finding: frame dimensions are lost
  on read (no `wp:extent` in the model), so `check` flags overflow,
  PDFs render frame text one character per line, and write-back makes
  a zero-width box. Observation: `.dj → .docx` freezes live Word
  citations as static text.
- `052-tables-lists.md` — 0.5.2 re-probe of the 0.4.1 tables and lists
  findings: tables all fixed (nested tables, phantom column, picture
  rows, shading, borders). Lists nearly all fixed; two gaps remain:
  L5, sublists at the same depth share one numbering definition so a
  second differing sublist is re-typed; L6, same-kind ordered lists
  separated only by a blank line still merge and renumber.
- `052-slides-images.md` — 0.5.2 re-probe of the 0.4.1 slides and
  images findings: all fixed — TwoContent/Comparison keep both
  columns, link-only pictures survive, header/footer pictures read as
  frames, BMP/TIFF/EMF/WMF all render. Nuance: a link-only picture
  becomes embedded on write, so the link-ness doesn't survive.
- `052-slots-merge.md` — 0.5.2 re-probe of the 0.5.0 slots and merge
  findings: the merge-deletes-a-control headline is fixed (the control
  is its own slot now), frame over-capacity is flagged, and headers/
  footers work in `--by place`; but all three slots findings still
  stand (runs merge across kinds, noun-first brackets missed, no page
  boxes for header/footer slots), bare `[Name]` is still invisible,
  an unknown slot id still lands silently, and a merge into a VML
  frame slot reports placement while writing a byte-identical file.
- `052-xliff-pdf.md` — 0.5.2 re-probe of the 0.5.0 XLIFF and PDF
  reading findings: the glyph-collapse bug is fixed (emoji reads back
  exactly) and the sublist fix holds; the XLIFF headline flow works
  and the lang-drop is gone, but `translate="no"` is still advisory,
  folder bundles still can't be merge targets, and a translated title
  on the `.dj` path still leaves the front matter in English. New
  minor finding: differently-styled sublists under one outer list are
  unified to the first style (same shared-numbering root as L5).
- `053-lists-frames.md` — 0.5.3 re-check of the still-open 052 lists
  and frame findings: L5 fixed on both paths (one numbering
  definition per sublist); DrawingML frame dimensions now read in
  exactly. Still open: L6 — a blank line between two same-kind
  numbered lists still merges them (a paragraph between does split);
  VML frame size still dropped on read, though write-back now invents
  a 6in width instead of a zero-width box.
- `053-slots-merge.md` — 0.5.3 re-check of the still-open 052 slots
  and merge findings: largely the slots/merge release — all three
  slots findings fixed (runs split by kind, 21 of 22 bracket
  variants found, header/footer slots report page boxes), unknown
  slot ids now warn, VML-frame merges actually write, `[Write …]` is
  a slot so `--by place` lands the answer whole, two of three
  page-break splits gone. Still open: a bare `[Name]` mid-sentence
  is invisible (standalone `[Name]` is a slot now); elastic
  flow/cell slots still never flag over-capacity; one LO page-break
  split remains.
- `053-xliff-pdf.md` — 0.5.3 re-check of the still-open 052 XLIFF
  and PDF findings: clean sweep — `translate="no"` now enforced,
  folder bundles are merge targets, translated titles reach front
  matter, top-level keys read, glossary checks see again; LO PDFs
  recover the blockquote and re-join split words; mixed-style
  sublists round-trip exactly (also closes L5).
- `060-lists-counters.md` — 0.6.0 probe of the new list/counter
  features: the marker rule fixes L6 (`1. 2.` blank `4. 5.` reads as
  two lists; a following number across a blank line stays one loose
  list); named lists `{list=steps}` continue past paragraphs, tables
  and headings, and round-trip DOCX/ODT/RTF/HTML exactly (DOC keeps
  the continuation but renames `steps` to `list-1`); both new `check`
  warnings fire; named counters print in PDF and round-trip DOCX/ODT
  with LibreOffice showing them correctly (HTML/LaTeX don't print
  labels, as stated); `.inqs` round trips byte-identical and lossy
  saves warn; paths count from 1 throughout.
- `060-open-items.md` — 0.6.0 re-check of the still-open 053 items:
  none changed by 0.6.0, but bare `[Name]` mid-sentence already
  worked in 0.5.3 as a bracket field filling via `--data` — the 053
  doc's "no slot or field" was wrong. Still standing: elastic
  flow/cell slots only report `"longer": true` with no capacity/over
  flag; the last LO `--by place` page-break split survives
  byte-identically; VML frame size still dropped on read, now
  visible in the `.inqs` model too, pinning the loss to the VML
  reader.
- `070-sile-scribus.md` — 0.7.0 probe of Scribus (.sla/.sla.gz) and
  SILE (.sil) support: claims hold. Newsletter → .sla gives master
  page, 9 named frames, story as a 3-frame linked chain; read-back
  keeps ids/structure, 2 pages; .sla → InQuire → .sla byte-identical;
  hand-injected CMYK, second layer, line and bézier curve survive
  even through .inqs, with warnings. Newsletter → .sil has master
  templates with column frame chains; footnote/field/list/table/meta
  round-trip; unknown commands kept raw with warning; book class →
  plain as stated. Not verified here (no sile/scribus binaries):
  typesetting in sile, opening in Scribus. One gap: the
  Esperanto/CJK guard triggers on a lang=eo span beside CJK text but
  not on document-level lang="eo" with a CJK font.
- `080-frames.md` — 0.8.0 probe of the frame batch: claims hold for
  the chain newsletter (matches in InQuire, LO-from-ODT with explicit
  text:chain-next-name, LO-from-DOCX; gradient bar and rounded
  colophon from ODT, colophon plain text from DOCX as reported).
  Header/footer region frames present every page; picture-only frame
  shows in LO; bottom wrap="none" frame keeps its space; per-side
  padding and radius agree in InQuire and LO. Line-height advice
  confirmed by measurement: `line-height = "104%"` matches LO pitch,
  `leading = 1.04` runs ~15% longer in LO. One regression-shaped
  finding: the old 0.6.0 workaround bundle loses its masthead in
  LO-from-ODT — bisected to one paragraph-anchored photo frame
  (wrap="none") in a page-columns body; LO puts the photo at page top
  covering the masthead (minimal repro reserve9.dj).
- `080-pdf-reading-belmonda.md` — 0.8.0 PDF reading on a real
  12-page two-column newsletter (BELmonda Letero 127): text complete,
  columns untangled, images/links/star survive, but flat model (235
  plain paragraphs, no headings/columns), masthead and running heads
  dropped silently, two section headings displaced to page end,
  "Eventoj:" given an unrelated hyperlink, ~45 line-break hyphens
  left split, ĵ displaced in 8 sentences from one PDF font, one
  mojibake. Raw output 30 single-column pages; post-processing made
  it a good editable 12-page DOCX.
- `090-belmonda-rerun.md` — 0.9.0 BELmonda re-run: Claude's table
  verifies exactly (hyphen splits 46→1, ĵ apart 9→0, letterspaced
  3→0, headings 0→27 four levels, header frames with PAGE field).
  Both corrections right: "Eventoj:" really is linked in the PDF
  (stale source link); "Renkonti��o" was our pipeline, no U+FFFD in
  0.8.0 or 0.9.0 output. Columns still missing and still silent:
  27 pages single-column in LO vs 12, no convert warning. Heading
  quality mixed (imprint fragments as H3).
- `090-masthead-regression.md` — masthead still covered in
  LO-from-ODT on 0.9.0 here (LO 24.2.7.2 vs Claude's 26.8.3.1, no
  repro there), but the 0.8.0 attribution was wrong: trigger is a
  page-anchored rounded frame (draw:custom-shape) after the reserve
  and masthead frames in document order; the white reserve itself
  paints over them. reserve9.dj intact now; new minimal trigger
  included. First-block photo fix confirmed; DOCX readback nesting
  wrong (Photo frame swallows Reserve/Title).
- `090-frame-fixes.md` — 0.9.0 frame fixes: header bands match to
  the point, DOCX region fill/border/rounded kept (but region text
  white in LO-from-DOCX), leading=1.04 exact and matching LO pitch,
  auto 276 → line-height 115%, chain footnote → plain body +
  warning, chain limits reported. One failure: paragraph before a
  table inside a rounded ODT frame makes the table silently
  invisible in LibreOffice (structure as claimed).
- `090-style-patching.md` — line-height-only style patch is surgical
  (keep-lines, theme fonts, linked styles preserved; child styles
  get own exact line under leading). Known gap is fully silent: any
  non-line style edit rewrites the whole style and drops unmodelled
  properties with no warning. Extra traps: leading beside
  line-height is dead; absolute line-height="14pt" gets no child
  compensation and clips an 18pt child.

- `091-planner-cover.md` — 0.9.0 real-build findings from the
  Bahá'í pocket planner (76pp 5×8) + KDP full-wrap cover: SVG
  renders as silent empty box; unknown style properties silently
  ignored (warn, please — incl. letter-spacing); frame overflow
  paints unclipped past the foot; space-before ignored at page
  top; frames-only first page merges with next, shifting anchors;
  page numbers have no cover exemption; underscore-only paragraphs
  become fixed 104pt centred rules ignoring length/align; font
  weights unrequestable ("Lato"→Black, "Lato Regular"→silent
  Noto fallback); no CMYK, no page background gradient (full-bleed
  image frame works). Positives: custom paper exact, 1,622 frames
  ~2s, 🟙 U+1F7D9 fallback renders (474 glyphs), cover frames exact.
  Repros in `repro-091/` incl. real `cover.dj`.

- `092-iqan-book.md` — 0.9.0 book-production findings from the
  Esperanto Kitáb-i-Iqán (160pp 6×9, Gentium Plus, 290 numbered
  paragraphs, 206 footnotes): no paragraph-anchored margin notes
  (verse numbers placed two-pass via pdftotext -bbox, 290/290);
  no widow/orphan keep-together (glossary splits — handed to
  Claude); header/footer keys ignored, folios/roman restart
  manual frames; no TOC generation; no Esperanto hyphenation;
  no frame rotation (spine text = PIL asset, rotate silently
  ignored); recto/blank parity manual; DOCX/ODT header frames
  export as content, margin numbers don't export. Positives:
  footnotes at page foot, fast 160pp render, exact covers,
  editor exports usable. Repros in `repro-092/`.

The original exploration (0.2.x, with repro steps) is still in
`../FINDINGS.md`. New probe results land here as their own files.
