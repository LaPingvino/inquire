# Changelog

What changed between releases, newest first. (Started with 0.9.x; the
releases before it are described by their tags' messages.)

## [Unreleased]

### Added

- **GUI slice 1: the structured desk** (docs/gui-design.md §9) in
  the Pages PWA — application chrome, not a web page: document
  tabs, flexible importance-ordered ribbon (groups demote into a
  ⋯ menu), outline | blocks | source/check/preview panes, status
  bar, keyboard-first, phone and dark mode. Open/save `.dj`
  (picker, drag-drop, local only), edit blocks in place,
  retype/restyle/insert/move/delete, undo/redo, live check with
  click-to-block findings, HTML preview. Node operations in
  `edit` (`GUIBlocks/GUISet/GUIInsert/GUIDelete/GUIMove/
  GUIRetype/GUIStyle`) splice only the touched block's bytes, so
  unedited blocks stay byte-identical; one stateless `inquireOp`
  wasm call is the whole surface. Widgets are Polymer-style
  vanilla custom elements (properties down, events up, template
  per widget; no framework, no build step). Canvas preview,
  direct manipulation, merge slots and collaboration remain
  design; no PDF in the shell (font-free core, no faces here).


### Fixed

- **Windows CI red on a legitimate import.** `TestCoreEmbedsNoFont`
  exempted `internal/cli/` by forward-slash prefix; Windows walk
  paths use backslashes, so the exemption missed and the CLI's
  hostfonts import failed the test there (ubuntu/macos green). The
  check now normalises separators, pinned by a separator test.

- **Grow frames overprinting the footer, black header bars eating
  their text.** A `grow = true` head frame over side-by-side columns
  took the sum of their heights as its room and grew past their feet
  over the footer when a paragraph split across its foot; it now
  takes only the room the frames below hold together, their feet
  staying. A table style's dark `header-background` set its header
  text in the cells' colour (black on black); the header text now
  takes black or white, whichever reads on the tiles, or
  `header-color` as written (HTML/EPUB carry it as CSS, `check`
  contrast-checks it).

- **Split paragraphs overprinting column tops.** A paragraph begun
  in a wide frame (an opener's head frame) and splitting onto a
  narrower continuation page broke its later lines for the wide
  frame; drawn in the columns, they overprinted both. The width
  plan now walks the next pages' frames too (on the master
  governing them), so each line breaks for the frame it lands in.

### Added

- **Continuation masters.** `{master-rest=Wide}` beside
  `{master=Opener}` (or `master-rest` in a part) names the master a
  section's pages after its first use, until the next binding or an
  unbound top heading, instead of falling back to the sequence —
  wide tables and graphs past a two-column opener no longer clip in
  columns. An unknown one is `unknown_master`, as `master` is.

- **Block-anchored page frames.** `anchor-to = "feat"` on a
  `[[layout.frames]]` page frame stands it on the page the block
  with that id starts on, settled over layings out as a page
  reference is, so editorial furniture follows its section however
  pagination shifts instead of needing a manual page number. An id
  no block has is the new `unknown_anchor` warning; the frame then
  stands on its `page`.

- **GitHub Pages site** (`site/`, `.github/workflows/pages.yml`):
  landing page, documentation and a slice-1 PWA shell, all built
  from repo sources at build time by `site/build.sh` — manual and
  docs rendered by InQuire itself, generic example pages rendered
  close-up, WASM core from a small `site/wasm` main over
  bundle/edit/check/html. The shell opens a `.dj`, shows styled
  blocks, runs check and previews HTML in-browser; installable,
  offline after first load, no account. Publishing stays the
  maintainer's switch (Pages source: GitHub Actions); nothing
  deploys itself. See `site/README.md`.

- **Documentation front door.** The README now opens with a
  quickstart, when to reach for InQuire (instead of python-docx/
  LibreOffice or Pandoc, and when not), a feature map, and a
  for-agents loop; `docs/README.md` indexes the documentation;
  `docs/WEB.md` states plainly what exists for web/embedding (CLI
  preview/watch, clean js/wasm core, font-free host split, Go
  packages) and that the GUI is design-only; the manual gains a
  footnotes section with a worked example and the render streaming
  flags. No code changed.

- **Fill styles in `inquire test`.** A page's least fill is no
  longer one number for a whole document: `[[fill]]` rules govern
  pages by master (`master = "Cover"`), by section (`in =
  "#warnings"`), by a block standing on them (`match = ".plate"`),
  or by place (`page = 3`, `"last"`, `"section-first"`,
  `"section-last"` — a top-level section's edge page when no other
  section shares it), each asking its own `min-fill` or `exempt`.
  Where the fill is measured is its own dimension: `scope =
  "page"` (the text area, the default), `"frames"` (the flow
  frames together), or `"frame:top"` (that frame alone), with
  `min-fill-scope` setting it for the document's fills. The rules
  cascade over the document's `min-fill` — master, then
  section/match, then page; later wins within a tier — and a
  failure names the page, its fill, where it was measured, the
  threshold and the rule that set it. A rule reaching no page
  fails rather than passing silently. The page report now carries
  each flow frame's fill (`frames` in `--report`), and a section's
  pages are the pages its text occupies, not only its heading's.

- **GUI design note, first iteration** (`docs/gui-design.md`): a
  LyX-style WYSIWYM desk for InQuire — structured editing in place,
  canvas preview from the real layout with click-to-source, live
  check badges, direct manipulation that writes source attributes
  only, data-bound merge slots, accessibility as a consequence of
  editing a tree, Accolade-style collaboration at node level.
  One frontend, two hosts: landing page + PWA on GitHub Pages
  (WASM core) and a Wails native wrap. Fractalic slice plan with
  acceptance per slice; design only, nothing built yet.

- **Magazine furniture: drop caps, coloured cells, captions that
  stay, pull-quotes, barcodes.** `drop-cap = 3` on a paragraph style
  (or `{drop-cap=3}`) sets the initial three lines tall, the text
  wrapping round it then full width — narrow initials take their own
  width, too-short paragraphs and narrow columns set plain; HTML and
  EPUB carry it as CSS `initial-letter`. A table style's
  `header-background` tiles the header row over its `background`,
  and a cell's own `{background=#f2a541}` wins over both, across its
  span and padding; HTML/EPUB as CSS, Word/OpenDocument as cell
  shading (a shaded table now reads back as cell backgrounds, not a
  grid, unless it has more header rows than one). `keep-with-next`
  on a picture paragraph binds its caption paragraph to it, as a
  title caption already travelled. Adjacent boxed paragraphs whose
  style asks `space-before` are separate boxes with that space
  unfilled between them, instead of one merged box. A kicker kept
  with its headline is not separated by the headline's
  `page-break-before` — the break goes before the kicker, both
  styles breaking is one break, and neither makes a blank first
  page. An exactly-page-size picture fits exactly (no caption room
  reserved without a caption; a shrink under half a percent is not
  `picture_shrunk`). The manual's pull-quote recipe (an anchored
  `wrap = "around"` frame straddling the gutter, `hrel = "page"`)
  is pinned by a geometry test. `{{barcode:5901234123457}}` prints
  its bars (EAN-13/UPC-A/EAN-8 by digit count or named kind, check
  digit made when omitted, Code 128 subset B otherwise), its value
  as caption and alt text; an unencodable one is check's new
  `barcode_invalid` and prints as written. In a `rotate = 90` page
  frame it is the spine's furniture. Word, OpenDocument and Scribus
  do not carry drop caps or barcodes, and say so in their loss
  lists.

- **Covers, picture mats, and image fit.** Text over a picture is
  anchored frames: a full-page picture frame (`wrap = "through"`, a
  low `z`) under text frames for a masthead and cover lines (a higher
  `z`, a panel's `background`, `padding` and `radius`), the cover text
  staying real, searchable, tagged text — the manual has the worked
  cover. A picture block's `background`, `border`, `padding` and
  `radius` — from its paragraph style, a class on the picture
  (`![alt](x.jpg){width=252pt .Framed}`), or attributes on either —
  draw a mat tight round the picture and its caption, the radius
  clipping its corners (a rounded frame's contents are now cut at its
  rounded corners too). `fit = "cover"` crops a picture to its slot
  (its `width=` by `height=`, a frame's box), `fit = "contain"`
  letterboxes it on its mat or frame background, and
  `focal = "30% 70%"` centres the crop; `fit` and `focal` are style
  properties and frame keys. A fit with no slot height, an unknown
  fit, or an unreadable focal point is check's new `picture_fit`.
  HTML and EPUB carry mat and fit as CSS (`object-fit`,
  `object-position`); Word and OpenDocument keep the mat as the
  paragraph's box and do not carry the fit.

- **Section-bound masters and frame overflow.** A block bound to a
  master (`# Feature {master=Opener}`, or a part's
  `[parts.feature] master = "Opener"`) starts a new page on that
  master however the text before it reflows — an opener no longer
  drifts when earlier pages change length — and the pages after it
  fall back to `[[sequence]]` until the next binding. A master named
  where `layout.toml` has none is check's new `unknown_master`.
  Content before a `{frame-break=true}` that does not fit its frame
  (spilling into the next, the break landing a frame late), and
  content set past a frame's foot, are check's new `frame_overflow`,
  naming frame, master, page and excess; a paragraph crossing into a
  narrower frame is rebroken for it instead of overprinting the next
  column, and a flow frame with `grow = true` takes the room it
  needs from the frames below it. The page report names each page's
  master.

- **CMYK print: press profiles, proof checks, a houses registry.**
  `[layout.page] color-space = "fogra39"`/`"fogra47"` (with
  `color-intent`) separates RGB colours and opaque pictures to
  CMYK for coated/uncoated paper: K100 text preserved, total ink
  limited (300%/260%), an output intent embedded. The conversion is
  a parametric model, labelled as such — not a measured ICC profile,
  and the intent is not a PDF/X claim. Check profiles `fogra39`,
  `fogra47`, `ingram`, `lulu`, `pt-academic`, `pt-editora` (the
  houses deriving from a sourced registry, package `houses`: trims
  with custom-trim distribution trade-offs, bleed, gutters, spine
  factors, ink limits) proof `total_ink_exceeded`, `out_of_gamut`,
  `rich_black_text` and `custom_trim`. `inquire test` gains
  `house`, `color-space`, `max-ink`, `black-text`, `output-intent`,
  `images-cmyk` and `max-gamut` assertions.

- **Frame assignment to master flow frames.** `{frame=right}` on a
  div or heading whose name is a master flow frame (and no anchored
  frame's) starts the block in that frame, advancing through the
  frames before it and on to the next page's when it is behind the
  text; it was silently ignored, both columns' content landing in
  the first frame. A name neither kind of frame has is the new
  `unknown_frame` warning in `check`.

### Fixed

- **Boxed paragraph text crossing its right border in a narrow
  frame.** The line width plan added a box's right inset back into
  every line, so a sidebar in a 252pt column was set a padding's
  width too wide; its lines now stay inside border and padding.

### Changed

- **PDF content streams shrink by a third at book scale.** Per-word
  TJ adjustments that only wrote the typesetter's rounding (the
  word's space glyph is already in the string) are dropped, real
  adjustments are integers of a thousandth of the size, glyph codes
  are two raw bytes in a literal string instead of four hex digits,
  a paragraph's lines are one text object moved by `T*` (`Tj` where
  a line needs no positioning), positions drop trailing zeros, and
  streams compress at
  zlib's best level. Measured on a synthetic 881-page volume:
  2,576,276 → 1,947,589 bytes, extracted text identical, word
  positions within 0.005pt. Streaming and resident output stay
  byte-identical to each other.
- **Fonts are the host's; core embeds none.** Courier Badi, Noto Sans
  and the Devanagari/Hebrew script subsets moved out of core
  (`font`, `typeset/notosans`, `typeset/fonts` are gone) into
  `hostfonts` (Courier Badi in `hostfonts/courierbadi`, same API the
  `font` package had). A host registers its faces once
  (`typeset.RegisterHostFonts`, or `render.Options.Fonts` per
  document): the command line registers `hostfonts` at startup, so
  CLI output is unchanged; a browser host fetches a face per script
  and registers those, carrying no font weight it did not choose.
  `PDFFonts` gained `Mono*` (the code face), `Scripts` (per-script
  faces) and `FaceForScript` (asked by ISO 15924 script and
  language, weight and slant — Serif for Latn, Naskh for Arab in one
  book; `render.FaceForScript` is the same hook as a variable).
  With no face given and none registered, PDF writing refuses
  (`typeset.ErrNoFace`) instead of falling back to an embedded
  face. A test pins the split: no font files in core, no core
  package imports `hostfonts` (only `internal/cli` and tests).
- **InQuire compiles to js/wasm.** The one blocker was Graphviz
  (render → diagram → inqwire/gv → go-graphviz → go-findfont, no js
  build): on js the DOT engine is nil, so a DOT diagram is the
  placeholder box saying why (`inqwire.ErrNoDOT`, reported like any
  diagram problem) while map diagrams draw as natively, and the
  Graphviz/wazero weight stays out of the browser build.

### Added

- **RTF lists with no list structure read as lists.** Pandoc's RTF
  writer emits a hanging indent and the marker as literal text before
  a tab (`\li360 \fi-360 \bullet\tab one`); the reader now recognises
  that shape — bullet glyph or number, nesting by indent — instead of
  leaving bullet paragraphs. (The pandoc cross-check tests also now
  expect pandoc's own markdown spelling, bullet markers padded to
  four columns; with pandoc present the gate is green end to end.)
- **Braille (BRF) out**: `inquire convert book.dj book.brf` typesets a
  braille book (Braille ASCII, title page, TOC with braille page
  numbers, chapter breaks, endnotes, running page numbers; 40 cells
  × 25 lines by default). Grade-1 tables for en (UEB), nl, cs, eo, de
  (0 Basisschrift, 1 Vollschrift digraphs), fr, es, pt and Japanese
  tenji (kana), proper capital/number signs, `lang=` spans in their
  own table; `--braille-lang/--braille-grade/--cells/--lines`.
  Contracted grades are refused, not approximated (docs/BRAILLE.md
  scopes the grade-2/3 path). Table assignments follow liblouis
  (LGPL-2.1-or-later data, separated in `braille/tables.go` +
  `NOTICE`); InQuire stays MIT.
- **Structured OCR evidence** (tompouce v0.14.0): a `StructuredOCR`
  engine's Page is consumed by the reading path, not flattened to
  hOCR — `pdfread.StructuredLines` keeps word confidence and
  alternatives, rise, ink and the primary style evidence (Weight,
  Shear) on spans, bold/italic on runs thresholded in InQuire from
  that evidence, and a line's region, role, structure block, column,
  table cell, cell width and x/cap height. The structure stage's
  roles are evidence at stated thresholds, not verdicts:
  header/footer blocks are artifacts and promote to furniture
  frames grouped by role and place (repetition still proves
  furniture for hOCR engines); size-called heading blocks
  strengthen heading detection; a dialogue measure is its own
  marked prose block; table cells become table blocks; a caption
  attaches to the picture beside it. A word mostly covered by
  spot-classified ink is `Suspect` (kept, counted in the bundle's
  notes), as is a shapeless low-confidence word. Column pages read
  in the suggested column-major order. Header/footer blocks decode
  without the dictionary (`BuiltinOCR.SkipFurniture` skips them
  outright where furniture text is worth nothing); engine warnings
  surface via `Options.Warn`, `Document.Warnings`,
  `Layout.Warnings` and bundle notes, `info` narration filtered by
  kind. hOCR stays the border for engines without structured
  evidence. docs/OCR.md records what still has to be true before
  the Tesseract CLI dependency can go.
- **Table cell spans**: a cell's colspan/rowspan is model intention
  (`Block.Spans`; `.dj` writes a covered cell `>` or `^`, `.inqs`
  `:cols`/`:rows`). HTML/EPUB, DOCX (gridSpan/vMerge), ODT
  (number-*-spanned, covered-table-cell) and man tbl (`s`/`^`) carry
  them in and out; the PDF layout spreads a column span over its
  columns and a row span over its rows (its content shared over them,
  its rows kept on one page when they fit one, a taller span split at
  the break, drawn in segments); formats without spans keep the
  origin's text, empty the covered cells and report the loss.
  `check` warns `span_overrun`, `span_overlap`, `span_covered_text`.
- **Page references**: `{{pageref:id}}` in the text prints the page
  of the block with that id, settled over layings out like a contents
  page's numbers; the render records each printed reference and each
  block's page. A reference to no block is a `broken_link` in `check`.
- **Carried passthrough pieces**: fields, descriptive bookmarks and
  non-picture drawings inside a DOCX paragraph, and unknown elements,
  text-only field elements, bookmarks and non-picture frames in an
  ODT, are carried in the model as raw fragments (named in a leading
  comment) and spliced back on export, so an edit to their paragraph
  no longer drops them; `check`'s `passthrough_lost` names only
  pieces an edit actually dropped (name-only pieces — Word's own
  bookmarks, one-word bookmarks, VML pictures, anchored picture
  wrappers — still warn on any edit).
- **`inquire test` grows up**: blocks are named in a CSS-shaped
  selector language (kinds, styles, `#id`, `.class`, `"heading text"`,
  compounds, the descendant combinator, comma groups) with a uniform
  `in` scope (one heading's section). New assertions: `words`
  (scoped or whole), `[[count]]`, `[[place]]` (page, starts-page,
  recto/verso), `[[together]]` with `within`, the page-fill family
  (`min-fill`, `last-page-fill`), `min-type`, `page-size`, `min-dpi`,
  `toc`, `page-numbers`, `headings`, `leftovers`, `duplicates`,
  `widows`/`orphans`, `table-headers`, `[[anchor]]` (order, word
  distance, section length, page position, occurrence count, TOC
  membership, accompanied-by, referenced, style, golden text) and
  `[[class]]` house rules. Four more: `crossrefs` (a page reference
  prints its block's page), `footnotes` (a note at a page's foot is
  set on its call's page; endnote documents exempt), `hyphens` (the
  most hyphenated lines in a row in any paragraph) and `fonts` (no
  font substituted, every font used embedded).

- **Man pages, both ways** (a `man` format: `.1`, `.man`, `.roff`):
  a document converts to a groff `-man` page — sections, `.IP`/`.TP`
  lists, `.nf` code, tbl tables, footnotes gathered at the end, the
  losses said — and an existing `-man` page converts in (`.TH`,
  sections, font macros and escapes, `.TP`/`.IP` lists, `.RS` groups,
  `.SY` synopses as hanging lists, `.UR` links (their `.UE` trailing
  punctuation as text after the link), tbl), so a system page can be
  reworked and set as a book (`inquire convert ls.1 ls.pdf`). Long
  table cells fold as tbl text blocks, so a wide table no longer runs
  past the page's line. A page written for `-mdoc` converts in too
  (`.Dt`, `.Sh`/`.Ss`, `.Nm`/`.Nd`, the content and quote macros,
  `.Bl` lists, `.Bd -literal`, `.Bf`; `.Rs`/`.Re` references are left
  out, `-column` lists read as `-tag`), and an eqn block in the small
  text subset (names, operators, `sub`/`sup`, `over`, `sqrt`, Greek
  names) reads as a formula — a bigger block stays code, whole. A
  full user manual, itself an InQuire document whose last part is
  the inquire(1) page, is in docs/manual/manual.dj; its `test`
  section now works an example end to end.

- **Legal sigla citations** (`csl = "legal-sigla"`): `[@CPC, art. 123]` sets
  `(CPC, art. 123)`, the bibliography lists sigla alphabetically with titles
  as written. Title capitals are preserved in a non-English document or with
  `title-case = "preserve"`; meta's `bibliography-title` and
  `bibliography-entry-style` name the generated bibliography's heading and
  its entries' style, in a `::: {#refs}` div anywhere (front matter too).
  `check` helps consolidate a hand-collected bibliography:
  `duplicate_reference`, `incomplete_reference` (not for legislation, a
  court decision, or a work with an authority or short title: cited by its
  siglum), `unused_reference`, and a near key for an `unknown_citation`
  (handover 116). BibTeX's `@legislation`, `@legal` and `@jurisdiction`
  read as CSL's legal types, `authority` as CSL's.
- CSL `text-case="sentence"` capitalizes the first letter and never
  lowercases a mixed-case title (citeproc-js's way; a title in capitals
  throughout is still lowercased after its first letter).
- **Justification** in the PDF: `align = "justify"` stretches every line but
  the last, and any ending in a hard break, to the measure by its spaces (a
  space grows to at most four times its width), in table cells too
  (handover 116).
- **`small-caps`** style property (and direct attribute): synthesized in the
  PDF, the text layer reading the letters as written (ActualText);
  `w:smallCaps` / `fo:font-variant` / CSS `font-variant` elsewhere
  (handover 116).
- `check` warns of an unknown `{{field}}` in a running head or foot or a
  frame's fixed text, not only in the text (handover 116).

- **Streaming PDF for long documents**: `render` and `convert` to PDF
  estimate the resident size from the words and pictures counted and,
  past a budget (half the memory available, 256 MB to 2 GB;
  `--memory 512MB` to say otherwise), write each page as it is
  finished in bounded memory instead of keeping every page and mark.
  `--stream` and `--resident` override; one line on stderr (and
  `memory` in `--json`) says the mode, the estimate, the budget and
  the peak RSS. The PDF is the same bytes either way, byte for byte
  (a test pins it on a book with a title page, contents, running
  head and foot, footnotes, a table, a picture and a boxed div over
  pages): one serializer writes both, in streamable order, and what
  is over a page is drawn as the page is finished in both. A
  2,805-page volume of 9,133 prayers streams at 240 MB peak RSS. A
  streaming result's drawing has the pages' sizes only, so `check`,
  `test` and `--png` stay resident. Settling (contents' numbers,
  `{{pages}}`) measures in passes streamed to nowhere and writes
  once, one laying out more than before and none of them holding the
  document.

### Changed

- **Smaller tagged PDFs**: a paragraph's words are one marked-content
  sequence (one MCID) a page instead of one a word, and a line's words
  one text object instead of one a word, the gaps between them TJ
  adjustments. The reading order, the structure and where every glyph
  lands are as they were; a 336-page book of short prayers is a
  quarter of its former size.

- **PDF object order**: a PDF's objects are written in the order a
  streaming writer makes them (content streams first, then page
  dictionaries, the pages tree, fonts, pictures, structure, outline,
  catalog), resident and streaming alike, and written as they are
  made rather than assembled whole in memory first. The document a
  reader sees is unchanged; the bytes differ from earlier versions,
  and an error part way leaves a partial PDF on the output (the
  command line writes beside the output and renames over it, so the
  file there is only ever the whole of it).

### Fixed

- The two long-red DOCX LibreOffice print tests are diagnosed, not
  carried: LibreOffice's DOCX filter (24.2.7.2) drops `wp:align`
  inside/outside on import (margin-note frames pin to the text area's
  left edge; its own export flattens outside to right) and collapses
  `w:type` oddPage/evenPage sections onto a parity-matching current
  page instead of breaking to the next odd/even page (recto starts
  vanish). The encodings are Word's and unchanged; the tests now pin
  the encoding directly, check the print through ODT, and skip the
  DOCX print subtest naming the limitation and the LibreOffice version.
- A heading (or kept paragraph, table or boxed group) at a column's foot,
  kept with what follows onto the next column or page, was measured with
  its left from the column before and its right from the column after: a
  width of less than nothing, so `check` said its letters ran tens of
  points past their column and broke a word like «Referências» letter by
  letter, though it printed correctly (handover 116).
- SVG pattern fills print: the tile is repeated clipped to the shape
  (either units, `patternTransform`, a `viewBox`, `href` chains)
  instead of the shape printing white with `pattern (as a fill)`
  named unsupported — InqWire's striped range areas among them. The
  copies of a fill that stays inside its tile are one path a colour under
  the shape's clip (no seams, a fraction of the size), tiles outside the
  shape's box are not drawn, and a shape away from the origin keeps its
  tile. A pattern stroke or text fill prints in the tile's first colour
  and is named, as does what the tile cannot draw.

## [0.25.0] - 2026-12-13

### Added

- **Area maps** (InqWire 0.12.0: regions from GeoJSON, groups, values and a scale, labelled
  connections, shaping points, sectors). A map's GeoJSON is read from the bundle (InqWire's
  `Options.Lookup`, the same to `Ask`): beside the spec's file, else from the bundle's top. Data
  files travel like specs and sheets: read beside a single `.dj`/`.md` and written with it,
  handed out by `convert`, kept in the drawing's SVG (`<inquire:data>`) and restored from it
  (ODT, DOCX, HTML…); a missing one is `missing_asset` ("diagram data file …"), not
  `diagram_unreadable` (docs/DIAGRAMS.md).
- `inquire test`: `[[diagram.area]]` (name, kind, group, members, value or range, name placed,
  leader) and `[[diagram.connection]]` (ends, label, placed); `legend` lists a value scale's
  heading and swatches, a failed one marking the heading (docs/CHECKS.md).
- Worked example: a zone map of the Lisbon metropolitan area from InqWire's OpenStreetMap
  fixture (ODbL; README, "Licence") in testdata/diagrams.

### Changed

- InqWire 0.12.0.
- `diagram.Cache` takes a drawing or an answer of Ask (and an Ask prior) only while the files it
  read are unchanged (a content hash of each, found or not, with the spec's text and
  attributes): an edited GeoJSON is drawn again.

### Fixed

- A map spec that reads a data file still has its own `[map] style` file listed, read and
  written with the document (it was read without a lookup).
- A table style keeps the header row's default bold unless it sets a weight (`header-bold =
  false`, or `weight`/`bold = false` for its cells): a style that only tints the table no longer
  makes its header plain. DOCX, ODT, HTML and Word 97 write the same; a DOCX table style that
  does not bold its first row reads as `header-bold = false` (handover 114).
- A character no font has prints as a visible box (tofu) in the text's colour, in the PDF and
  `render --png` alike, its character kept in the PDF's text; `glyph_missing` says so (it said
  `.notdef`, which many fonts draw as nothing, and the PNG misplaced the text after it).
- A badge holding a character no font has is said as `box_property`, naming the badge and the
  character (write one a font has, or a `badge-image`); its circle shows the box.

## [0.24.2] - 2026-12-13

### Fixed

- A table of contents entry drops its heading's character styling: a pill heading (large, white
  on colour, padded) lists in its TOC1–TOC6 style instead of overlapping at heading size; emphasis
  and other semantic marks stay. Word-processor entries too. (Muĉjo)

## [0.24.1] - 2026-12-13

### Changed

- InqWire 0.11.0: centre metrics (`diagram.` problems and `centre-*` assertions for `[[diagram]]`
  tests), and the `flowline` sheet keeps each line on its track with rounded corners (fewer
  crossings in crowded centres).

## [0.24.0] - 2026-12-13

### Added

- **Boxes and callouts** (handover 112; docs/DESIGN.md §4.4). Paragraph styles take `border`
  (all sides) and `border-top`/`-right`/`-bottom`/`-left` (an accent bar), `padding` and its
  sides, `radius`, and a badge over a corner (`badge` text or glyph, `badge-image`,
  `badge-size`, `badge-fill`, `badge-color`, `badge-corner`); block attributes take them too. A
  div of such a style is a callout: one box round all its blocks, which moves with the text, is
  kept together when it fits on a page and otherwise breaks with its fill and sides going on
  (cut edges without border or rounding, the padding drawn on both sides of the cut). It
  replaces a picture standing in for an info block, with the text kept as text. Paragraphs in a
  row with the same box are drawn as one, as Word and LibreOffice join them.
- Callouts out: HTML and EPUB as a div whose class's CSS draws the box (the badge a `::before`,
  read back); ODT and DOCX as their paragraphs carrying the box with native borders
  (`fo:border-*`, `w:pBdr`), padding and shading, the radius and badge kept as the custom
  property `inquire:box:paragraph:Style`; `convert` says what each leaves out.
- `check`: `box_property` for a box's property InQuire cannot read or draw as written (a border
  of neither width nor colour, an unknown badge corner, a missing badge picture, a radius with a
  one-sided border, drawn square).
- A table style's `background` fills its cells in the PDF (a simple table's header row too, and a
  grid's cells without a fill of their own); a grid's cells take its padding.
- Variable fonts print at the weight asked: a family that is a variable font (CFF2 or gvar:
  Source Serif 4, Cantarell, Inter) prints each weight and slant as a static instance made from its
  axes, its named instances its faces (handover 112 §7). Type 1 fonts (`.pfb`, `.pfa`: Bitstream
  Charter) print, converted to TrueType (§8). Both were "not on this computer" before.
- `glyph_missing` (check and render): a character no font has, the text's nor the computer's, is
  named with its code point; one only a colour emoji font has is said apart, naming the font (the
  PDF draws outlines only) (§6).

### Fixed

- A paragraph's `background` is one box behind its lines and the leading between them, not a band
  a line with white gaps between (leading 1.5).
- A div of a style with a background draws one box round its blocks, not one a paragraph.
- `padding` and `border` on a paragraph style no longer warn that they do nothing: they draw its
  box. `padding-left` and its kind are properties now, no longer read as `indent-left`.
- A COLR colour font's empty glyph is no longer taken as a character's fallback (it printed as a
  blank); variation selectors and ZWJ print as nothing, not as Noto Sans's or Unifont's marks.
- A weight of 600 or more prints bold in the document's own face when no family is named or the
  one named is missing (a missing Jost at 700 printed at 400).
- A family on the computer whose face cannot be read says why (`font_substituted`) instead of "not
  on this computer".

## [0.23.2] - 2026-12-13

### Changed

- InqWire 0.10.0 (its CHANGELOG 0.9.1 and 0.10.0): a height cap never collapses a map. When narrowing it
  would lose its legend's band, or the narrowed drawing has errors a frame avoids, the map is
  drawn as a frame of its width and the cap's height; the fit note's frame says so (`framed at
  the N pt its column holds, its width kept`, or `at its height= of N pt`), InqWire's report
  why and how tall it is at its width. A framed drawing counts as one the cap bound: what it needs is asked as for a
  narrowed one. Give keeps the attempt with the fewest errors (MTS at a 210 pt cap: 306 × 210
  pt with no errors, was 101 × 126 with 60). The host-scale note reads `the host scaled it by
  0.5: …`.

## [0.23.1] - 2026-12-13

### Fixed

- Pictures in a line with only spaces between them (pills in a table cell) no longer panic the
  PDF writer; they wrap in the cell (handover 111).

## [0.23.0] - 2026-12-13

### Changed

- InqWire 0.9.0 (its CHANGELOG 0.8.0 and 0.9.0; docs/DESIGN.md "The dense round", "The pocket
  round").
- A width-fitted diagram too tall for its column (or its `height=`) is kept to that height by
  InqWire's height cap, no longer redrawn as a frame: a map is drawn narrower, its height free,
  so it keeps its type and its legend band; a DOT diagram is scaled into the width and that
  height. The fit note's frame says `narrowed to the N pt its column holds` (or `its height=
  of N pt`, `scaled into …`), InqWire's report `at most N pt tall (narrowed from W pt)`.
- `fit=content` with a size class is InqWire's own now (a map at its `[map]` size, else its
  canvas, typeset in the class; a DOT diagram as laid out, its type at the class's size): the
  frame workaround, which drew a pocket map at the class's 400 pt, is gone.
- A directed DOT diagram whose type prints under its class's size every way it is laid out
  may leave out the edges a longer path implies (InqWire's default `reduce = "needed"`), said
  as `diagram.edges_omitted` (info). docs/CHECKS.md lists InqWire 0.8's new codes.
- A map moved on (or fitted to what was left) that gives nothing there ends its note with `it
  gives nothing in W × H pt (T pt type)`: InqWire answers from the drawing (`NotBelow`), at no
  cost. A frame that may grow asks what it needs of its width alone (the frame's height is
  what is negotiated).
- A style sheet a DOT spec names itself (`style` on the graph, inline or in a `spec=` file:
  its language is the block's, else the file's extension, else its first word) is followed by
  the bundle (`inqwire.SheetFor` with `dot.NamedSheet`, no Graphviz): read and written with the document, and a missing one is
  `missing_asset`, said once. A `style=` that cannot be used draws the diagram in no sheet
  through `Options.NoStyle` (an empty sheet before); `Sheet.Listed` is gone (always true).
- `diagram.Ask` and `Cache.Ask` take a `Room` (its height is the cap) and `notBelow`.

### Added

- `reduce=` on a diagram block (`never`, `needed`, `always`): InqWire's `graph.reduce`, over the
  sheet's; kept in the SVG with the spec.

### Fixed

- The cost of the height cap. A map narrowed to its column costs InqWire a search of a few
  drawings for every height it is drawn for. In the flow a map that gives in a fresh column is
  no longer drawn for the less that is left (narrower, it gives at least as much); Ask's prior
  is the drawing made for its own room (else one whose cap did not bind), never one InqWire
  must refuse; an Ask made ahead draws on InqWire's workers, not one (the laying out waits
  for it longest). On the guide's nine maps in `pocket-guide`, `check`, median of three:
  A4 12.9 s (0.22.0) → 7.3 s, a pocket page 19.0 s → 13.5 s (the cap drafted without this:
  7.8 s and 25.9 s). Same problems either way; on the pocket page `legend_overlap` 7 → 0,
  `legend_over_line` 11 → 0, `legend-clear` 3 → 0, errors 40 → 36, the last map on page 17.

## [0.22.0] - 2026-12-13

### Changed

- InqWire 0.7.0 (its CHANGELOG; docs/DESIGN.md "The asks round"). InqWire chooses a diagram's
  sheet (`inqwire.SheetFor`): `style=` is its host sheet, `diagram-style` its default (used only
  when the spec names none), the block's `fit=` (else the sheet's, else `width`) its
  `Options.Fit`; InQuire no longer reads a spec (DOT through Graphviz) for the sheet it names,
  nor hands InqWire a sheet with its fit cut out.
- A spec's own sheet that cannot be used is InqWire's `diagram.style_unresolved` (error), said
  once at the block in InQuire's words; a broken `style=` stays `diagram_style`. Either way the
  diagram is drawn in no sheet, as before.
- Where a sheet does not read is said by line and column: `styles/guide.toml, line 4, column
  1, at rule.station.marker: …` (a TOML syntax error said `at :` before).
- A sheet file's `extends` is relative to its folder, then from the bundle's top (InqWire's
  rule): the files a document names follow it, with no phantom `styles/styles/…` missing.
- A map too tall for its column at its width is redrawn to the column's height as a frame
  (InqWire drops a width fit's height); `height=` on a width-fitted diagram is the most it may
  take, said in its fit note (it was the box: a map shorter than it was drawn that tall). A
  map redrawn so loses InqWire's legend band (a band is a width fit's).
- `fit=content` keeps its size class (InqWire 0.7's content fit drops it; InQuire hands it the
  class alone as the box).
- `[[diagram]] style` in `inquire test` counts the outcomes InqWire marks as the sheet's
  (`Origin`), not the outcomes whose text matches.
- Fit notes read as InqWire 0.7 has them: "N left out by giving way: …", "N still without a
  place: …"; maps whose min-type is above their class's type are laid out at it; some needs
  moved (InqWire's search is deterministic, not the smallest lucky width); a width-fitted map
  whose legend covers a station wherever it goes gets a band of its own below it (a taller
  picture).

- `Ask` is handed the drawing already made for the column's width as its prior, and inside
  Ahead draws on one worker (Ahead's goroutines are the pool). `diagram.Ask` takes
  `inqwire.AskOptions`. `Cache.Stop` cancels what Ahead is drawing (InqWire stops with its
  context); a drawing cancelled so is made again when asked for.
- The nine-map guide with `pocket-guide`, `check`, median of three on 8 shared cores: A4 19.2 s
  → 12.9 s, pocket page 27.0 s → 18.9 s (InqWire 0.7 under the old code: 13.3 s / 18.3 s).
  "It needs …" is back on a DOT diagram moved on that gave nothing (its Ask is two layouts); on
  such a map it stays out: asking costs 6 s on the A4 guide.

### Removed

- InQuire's Graphviz lock (`dotMu`): InqWire locks Graphviz itself, so DOT diagrams are drawn
  ahead too. InQuire's spec reading for the sheet (Graphviz for DOT, TOML for maps) and its
  `base` sheet fallback.

## [0.21.0] - 2026-12-13

### Added

- Diagram style sheets (InqWire 0.5, docs/DIAGRAMS.md "Style sheets"): `style=` on a diagram
  block names a sheet InqWire ships (`pocket-guide`, `schematic`, `technical`…) or a `.toml` file
  in the bundle; `diagram-style` in the metadata is the document's house sheet, for every block
  that names none and whose spec names none (a pocket guide sets it once). A sheet's
  `[style.fit] fit` is the block's default; the block's `fit=` wins. The sheet files and what
  they extend travel like spec files (a bundle, beside a single `.dj`/`.md`, `convert`'s
  assets) and in the SVG metadata of exported drawings, with the house sheet, so ODT and the
  other SVG-keeping formats read them back. The fit note names the sheet (`style: pocket-guide
  (the document's)`).
- `diagram_style` (error): a sheet name InqWire does not ship (the shipped named) or a sheet that
  does not read (its place named); the diagram is drawn without it. A missing sheet file is
  `missing_asset`. The house sheet's is said once, at `meta diagram-style`.
- `inquire test`: a `[[diagram]]` table's `style` names the sheet the diagram must be drawn in,
  every assertion of the sheet holding.
- Frame copy-fitting with the diagrams' fitting words, written down as design
  (docs/DIAGRAMS.md); not built.

### Changed

- InqWire 0.5.0: style sheets, min-type a hard floor on fitted maps, `Ask` refined by bisection.
- `inqwire.Ask` (a ladder of drawings) only when its answer is used: in the flow a diagram is
  drawn for what is left before it is asked; a diagram moved on that gives nothing is not asked,
  and its fit note no longer ends with "it needs …".
- Maps are drawn ahead, side by side, while the document is laid out (each drawing, and Ask for
  one that gives way, as the laying out would make them, on all cores but one; the same PDF and
  `check`), and other formats draw their pictures side by side. A drawing being made is waited
  for, never made twice. DOT is drawn one at a time (Graphviz is not safe for concurrent use;
  InqWire does not lock). A nine-map guide on InqWire 0.5: `check` 49 s → 10 s on A4, 56 s →
  about 25 s on a pocket page (8 cores; 44 s on 2).
- docs/CHECKS.md's table of `diagram.` codes is InqWire's code list row for row (a test; the
  fit note's meaning is InQuire's): `diagram.reflow` and `diagram.text_too_small` read as
  InqWire 0.5 has them.
- `diagram.ErrNoSpec` is `diagram.ErrNoFile` (a spec or a sheet); `diagram.Fonts` is
  `diagram.Doc` (files, faces, family, house sheet); `diagram.Extract` returns `Kept`.

## [0.20.1] - 2026-12-13

### Changed

- InqWire 0.4.1: a diagram drawn at its own size that fits its room now gets its fit report and
  `diagram.fit_floor` from InqWire, so InQuire's own floor check for that case is gone (one
  judgement, one wording).

## [0.20.0] - 2026-12-13

### Added

- The negotiation's other half (docs/DIAGRAMS.md, "The negotiation"):
  the document gives a diagram room before it gives way. InQuire asks
  InqWire what the diagram needs of its column (`inqwire.Ask`), then,
  in order: as given; fitted to what is left of the page when that
  holds its nothing-given need; a frame of a fixed height grown within
  its page; moved with its caption to the next column or page; only
  then its give order. `fit=frame` keeps its box. Every outcome is in
  the `diagram.fit` note after `placed:` (`fitted exactly (page N)`,
  `moved to page N (M pt were left on page K)`, `frame grown from A × B
  to C × D pt within its page`…), with what it needs with nothing
  given. A diagram that did not fit what was left of a page used to
  move on unsaid, drawn for the column's whole height.
- Diagram attributes `margin` (InqWire's `fit.margin`, `0` for none)
  and `reflow=false` (`fit.reflow = 0`: a DOT diagram as written).
- `diagram.reflow` (info) in docs/CHECKS.md: a DOT diagram laid out
  again for its frame.

### Changed

- InqWire 0.4.0. The SVG's root is InqWire's printed size, margin
  included (InQuire no longer scales it again); the document's family
  is InqWire's house font (`Options.Family`) instead of patched styles;
  a diagram kept at its own size is `fit.grow = 1` ("held at its grow
  limit") instead of a second drawing; the shrink to the room is
  `Result.ShrinkTo`, so InqWire's report, floor and `text_too_small`
  speak of the drawing as printed (InQuire's own floor warning stays
  only for a drawing at its own size that was not shrunk, which InqWire
  does not judge).
- The `diagram.fit` note says InqWire's report once (its print size,
  reflow and host scale are InqWire's now), then `frame:` and `placed:`.
- `typeset.Image.Make` is offered a `Room` (the room where it stands,
  the next column's height, a frame's growth) and gives a `Made` (the
  picture, or a request to move or grow first).

## [0.19.0] - 2026-12-13

### Added

- Diagram blocks, drawn by InQuire with InqWire (docs/DIAGRAMS.md):
  ```` ``` inqwire ```` (InqWire's map language) and ```` ``` dot ````
  (Graphviz DOT) fenced blocks with their attributes on the fence line,
  and `::: diagram {spec=maps/mts.toml}` for a spec in a file of the
  bundle. One block in the model (`model.Diagram`), each form kept
  through `.dj`, the Markdown twin and `.inqs`. Attributes: `caption`,
  `width` (a share of the column or a length), `height`, `fit`
  (`width`, `frame`, `content`), `size` (`pocket`, `page`, `poster`),
  `give`, `min-type`. ```` ``` dot {.listing} ```` stays a code block.
- The PDF and `render --png` draw a diagram as vectors, laid out for its
  column (or frame, or slide body) and measured in the faces that print
  it (`metafile.TextMeasurer`, the SVG reader's lookup and widths): the
  document's text face unless the spec names a font, embedded and
  subset; halos as 0.17's map labels.
- `check` says what InqWire finds in each diagram at its address, under
  InqWire's codes behind `diagram.` (`diagram.label_overlap`,
  `diagram.assert_failed`…, docs/CHECKS.md), and how each was fitted
  (`diagram.fit`), success included: size class, box, scale, type size,
  what gave way, the names left out, the printed size and the frame's
  changes; `diagram.fit_floor` is a warning. `diagram_unreadable` (error)
  is a spec that does not read; a missing spec file is `missing_asset`.
- `inquire test` takes `[[diagram]]` tables: the spec's own assertions
  and extra ones (run on the drawing as laid out), labels placed, names
  dropped, problem codes there or not, size class, type size, legend
  entries, and nodes, labels, edges, groups and lines asked by id or
  text (docs/CHECKS.md). testdata/diagrams is a worked example.
- Other formats get each diagram as an SVG picture of it (a PNG where
  the format needs one), the spec kept in the SVG's metadata: ODT, DOCX,
  HTML, EPUB, FB2, ODP, PPTX, SILE, Scribus, XLIFF and Beamer read it
  back as the diagram block; RTF, Word 97, LaTeX and plain text say that
  the spec is lost.

### Changed

- A ```` ``` dot ```` code block is a diagram now (`{.listing}` keeps it
  code).
- InQuire requires InqWire (its Graphviz engine, `gv`, too: pure Go,
  Graphviz compiled to WebAssembly run by wazero). The binary grows by
  about 7.8 MB (47.7 → 55.5 MB on linux/amd64), 6.4 MB of it Graphviz.
  InqWire v0.3.0 is required.

## [0.18.0] - 2026-12-12

### Fixed

- No unembedded fonts in a PDF (handover 103: Helvetica in a KDP
  interior, which KDP turns down). An SVG's generic `sans-serif`,
  `serif` or `monospace`, a family neither the document nor the computer
  has, and a metafile's (EMF, WMF, SVM) face by its name no longer print
  in the PDF's standard Type 1 fonts: they print in an embedded face of
  their kind — the document's own (its body face when that is of the
  kind, Courier Badi for monospace), else the computer's (Liberation,
  DejaVu, Noto…), else the Go fonts built in. `font_substituted` names
  that face. The body text never printed in a standard font; now nothing
  does.
- A PDF document written a second time (or after `RemovePages`) no longer
  names objects left over from the first: a link annotation not written
  again kept its old object number, which the structure tree then named
  (another object by then), and its structure parent was numbered anew
  each time. Found by a new structural test that walks the page tree
  (every kid a page or page-tree node, `/Parent` and `/Count` right, the
  cross-reference table and every reference sound, every page a link,
  outline entry or structure element names in the tree), after handover
  103's `mutool clean` failure ("non-page object in page tree") on a
  0.17.0 guide. That failure did not reproduce here (mutool 1.28.7): a
  guide-like document — SVG maps with labels and halos over several
  pages, table of contents, master frames with running head and foot, a
  page frame, notes, links — and the test corpus pass the walk and
  `mutool clean` with page ranges.

- Brackets in text through the Markdown/Djot twin round trip (handover
  102): both writers escaped every `[` and `]`, so Olavo's labels
  `**[Decidido — 2026-12-10]:**` came back `**\[Decidido …\]:**`. A
  pair of brackets is now escaped only where a reader would take it for
  markup: before `(`, `[` or `{` (link, reference link, span), as a note
  or citation (`[^…`, `@`), after `^` (pandoc's inline note), as `[[…]]`,
  at a line's start before `:` or as a task box, or as a label the
  document defines; a bracket without its partner in the same text, or a
  pair split by emphasis or a link, stays escaped. Ordinary text now goes
  `.md` → `.dj` → `.md` byte for byte.

### Added

- `font_not_embedded` (error, `print` and `kdp` profiles): a font the PDF
  uses without embedding it.

## [0.17.0] - 2026-12-12

### Added

- An SVG's text prints in the fonts it names (handover 098/099 §7: an
  InqWire map's labels in `font-family="Jost, sans-serif"` printed in
  Helvetica and warned `svg_unsupported`). The font-family list is
  looked up the way the document's own text is: the computer's fonts,
  a family's metric-compatible stand-in, the document's own face, the
  face nearest the weight and slant. The face is embedded and subset,
  and shares the body's subset when the body uses the same face. A
  generic family (`sans-serif`, `serif`, `monospace`) prints in the
  standard font of its kind. SVG text now honours tspans (in the file's
  order, each with its own fill, stroke, font, size, weight, slant and
  letter spacing, x/y/dx/dy), `text-anchor` per text chunk (measured in
  the face that prints), `letter-spacing`, `paint-order` (a halo stroke
  is drawn as the glyphs' outline under every fill, so the text is read
  back once), numeric and relative `font-weight`, the `font` shorthand,
  and white space collapsed as a browser does. Only real fallbacks are
  reported: `font_substituted` (no family in the list was found; names
  the standard font used), `font_stand_in` and `font_face`, the same
  codes as the body text uses.
- `render --png` and the desktop paint the same faces (the PNG stand-in
  draws their outlines). An SVG that a writer turns into a PNG (the
  PowerPoint fallback beside the SVG, RTF, Word 97 `.doc`) is now drawn
  through the same reader, with its text in the computer's fonts.
  oksvg, used before, drops text entirely; it still draws an SVG
  without text (it draws a gradient's middle stops). A font that such a
  PNG lacks is listed in convert's report. Formats that keep the SVG (DOCX, ODT,
  EPUB, HTML, SILE) keep it as it is; its fonts stay referenced by name.
- `render/testdata/inqwire-harbour.svg`, a small map made by InqWire
  0.1.0 (halos, start/middle/end anchors, bold, italic, sublabels), as a
  fixture, with the map spec that makes it.

## [0.16.0] - 2026-12-12

### Added

- A table of contents can be styled to stand in for a hand-made contents
  page (finding 096's "TOC styling"; docs/DESIGN.md §3.10):
  - character styles `TOCPage` and `TOCLeader` for the page numbers and
    the leaders, with a level's own over them (`TOCPage1`…);
  - `TOCSubtitle1`…`TOCSubtitle6` for a level's subtitles;
  - `leaders="none dots"`: a leader for each level;
  - `separator="✦ ✦ ✦"` (or `rule`): an ornament in `TOCSeparator`
    between the parts, with `separator-at` putting it under the title or
    after the end too.

  ODT names the styles and each level's leader in its entry templates,
  and puts the title's ornament in the index title. DOCX puts the
  title's ornament before the TOC field, and its entries' leader and
  page runs in their styles. Both were checked in LibreOffice, and both
  read back. Word and LibreOffice drop the ornaments between the entries
  when they update (as with subtitles), and a DOCX's runs lose their
  styles (LibreOffice does not show them; Word drops them on an update).

### Fixed

- A table of contents' entries print as their paragraph's text, no
  longer blue and underlined like a web link (they still link to their
  headings), as Word's and LibreOffice's do. In ODT their links are in
  `Index Link`, so LibreOffice shows them plain too.
- `sparse_page` counts a page's own anchored frames with its text
  (finding 094 §1: a planner set in frames had 75 of 76 pages said 0%
  full): a painted frame (background, border, picture) or one holding
  frames for its whole box, an unpainted one for its text's height, where
  each stands in the text area. Frames on every page and a master's are
  furniture, not counted (they would hide a page really left short).
  `render --json`'s pages say it as `covered_pt` of `area_pt`.
- `low_contrast` leaves text meant not to be seen (finding 094 §2: white
  1pt anchors for page breaks, a permanent false warning): `[check]
  invisible-styles = ["Anchor", "Hidden"]` names such styles (the
  warning on a style says the line to add), and a style 2pt or smaller
  is left by itself, as no one reads it whatever its colour. Real low
  contrast (gold headings on white) is still said.
- A `{.PageBreak}` line before a block with a style of its own
  (`# Title {.Gap}`, `{.Gap}` paragraph) no longer takes that style's
  place (finding 096): the two attribute sets merge, and the break class
  came first, so it was read as the block's style and the block fell
  back to Heading 1 or Body, its space-before lost. `PageBreak` is now
  passed over for the style, so the 0.15.0 promise holds: the style's
  space-before stands at the new page's top. ODT and DOCX write the
  block's style with the break, read back as both classes; LibreOffice
  keeps the space at the page's top in the ODT, but drops it in the DOCX
  (after `page-break-before` too, as in 0.15.0; Word not checked).
- `part=` on a div (`::: {part=front}`) starts the part at the div's
  first block (finding 095: the numbering worked, but its headings'
  table of contents entries said page 0, the div's telling of its part
  overwriting the heading's). ODT and DOCX keep it on that first block,
  read back there (it was dropped, said, as its block's text no longer
  matched).
- `convert` to ODT and DOCX says a pill's loss (finding 096's "square
  native pills"): a character style's padding and radius are drawn
  square and tight, as a run's shading, kept in `inquire:box:Style` and
  read back as before, but no longer silently. A rounded inline shape
  (ODF `draw:rect` with `draw:corner-radius`, checked rounded in
  LibreOffice; Word's inline `roundRect` text box, not tried) was not
  taken. That is a judgement: it takes the text out of its line (it
  cannot wrap, the style's background no longer reaches it, and the text
  becomes a text box's) (docs/DESIGN.md §4.1).

## [0.15.0] - 2026-12-12

### Added

- Frames cut their text at their edges in the PDF and its PNG (finding
  091 §3: a frame's text painted on past its foot): what does not fit is
  not printed, `check`'s `overflow` still says it, and the frame's border
  is drawn over. `clip = false` on an anchored frame prints it.
  ODT writes `style:overflow-behavior="clip"`, DOCX
  `vertOverflow`/`horzOverflow="clip"`, which LibreOffice was checked to
  cut at; `clip = false` is DOCX's `"overflow"` and an ODT custom
  property (ODF has no such frame), both read back, the loss said
  (LibreOffice cuts the text either way). A master's fixed frames are not
  cut.
- CMYK colours (finding 091's requests): `cmyk(c, m, y, k)` (and CSS's
  `device-cmyk()`) wherever a colour goes, painted in device CMYK in the
  PDF, its RGB stand-in on screen formats. `[layout.page] color-space =
  "cmyk"` paints the whole PDF in device CMYK (greys and black on the
  black ink alone). `check --profile print` says a PDF that still paints
  RGB, naming the document's RGB colours and RGB pictures (`rgb_color`;
  not under `kdp`, which takes RGB). ODT and DOCX write the RGB stand-in
  and keep a style's, frame's, master's or the page's CMYK colour in a
  custom property, read back; one on a block or span is said lost.
  Scribus writes and reads CMYK colours as such; the other formats get
  the RGB stand-in and, for a gradient, its first colour, said.
- Linear gradient backgrounds (`linear-gradient(…)`, CSS's form) on
  frames, masters and the new `[layout.page] background` (every page's
  without a master): an axial shading in the PDF (DeviceCMYK when its
  stops are), drawn in the PNG; ODT's `draw:gradient` with every stop
  (LibreOffice's `loext:gradient-stop`), DOCX's `a:gradFill` on a frame
  and Word's VML page gradient (two colours: said), each checked in
  LibreOffice and kept as written in a custom property, read back.
- A `.md` pipe table's delimiter dashes give its columns' widths as
  pandoc reads them (finding 093: dash weights were ignored, the columns
  as wide as their text): when a line of the table is longer than 72
  characters and the dashes are not all `---`, each column's dashes are
  its weight; an explicit `columns` attribute wins; the Markdown writer
  writes whole weights back as dashes.

### Changed

- A paragraph of underscores only (three or more) is a writing line, text
  as written, no longer a thematic break drawn as a short grey centred
  rule whatever its length (finding 091 §7): it keeps its length and its
  paragraph's alignment, and one longer than its line is set in one line
  exactly the measure wide, its underscores closer together, none
  dropped. That is Djot's own rule (its breaks are `*` and `-` only);
  `.md` keeps CommonMark's `___` break. The `.dj` writer leaves a writing
  line's underscores unescaped. ODT and DOCX get the letter spacing the
  PDF's laying out finds for an overlong one (dropped again on reading
  back); LibreOffice draws no spacing tighter than a sixth of the size, so
  a line over about one and a half measures breaks there, and `convert`
  says so (docs/DESIGN.md §3.1).
- A pill (a character style's background with padding and radius) broken
  over lines closes on each line with its padding and rounded ends, as
  CSS's `box-decoration-break: clone` (finding 093: the text ran flush
  into the box's edge at a wrap); the line breaker keeps room for the end
  padding, in justified and right-to-left text too (where the paddings
  were dropped before). ODT and DOCX draw a character background line
  by line as well, without padding or radius (kept as before).
- `space-before` at the top of a page is kept at the document's start and
  after a break the document asks for (`page-break-before`, `{.PageBreak}`,
  `frame-break`), whatever sets it, and anywhere when it is set on the
  block itself; only a block the flow's own page break pushes over loses
  it, as before (finding 091 §4: 144pt vanished at a cover's start and
  after a page break). That is Word's rule; the first heading of a
  document now stands its space-before below the margin, as in Word and
  LibreOffice (docs/DESIGN.md §5). `merge --by place` takes the flow's
  top from the page's margin, not from where its first block stands.

## [0.14.0] - 2026-12-12

### Added

- A table of contents: `::: toc` (with `levels="1-2"`, `leaders=dots|none|…`,
  `title="…"`), filled from the headings where the document is laid out:
  an entry a heading (`TOC1`–`TOC6`), its text linked to it, a right tab
  with the leader and the page it starts on in its part's number form
  (roman front matter, a restart after); `toc=false` on a heading leaves
  it out, `toc-subtitle="…"` puts a line under its entry. The PDF is laid
  out again with the numbers found until they settle (`toc_unsettled`
  when six layings out are not enough). ODT writes
  `text:table-of-content` (levels, title, entry templates with the
  leader, its body the entries with InQuire's pages), DOCX a TOC field
  (`\o "from-to" \h`) in Word's table-of-contents content control with
  the entries as its result, the headings bookmarked; both read back as a
  toc block (before, a table of contents was left out with a loss), what
  they cannot say kept as custom properties. Checked in LibreOffice: its
  PDF prints the entries and numbers, and it keeps both as a live index
  on converting either into the other. LaTeX writes `\tableofcontents`;
  the other formats write the entries out, with the PDF's pages where they
  have pages, and say so (docs/DESIGN.md §3.10).
- Hyphenation: `hyphenation = true` on a style (or `{hyphenation=true}` on
  a block) breaks a word that does not fit at a line's end at the last
  place its language's patterns allow, in justified and ragged text. The
  language is the block's `lang=`, the style's `lang`, else the
  document's. Liang's algorithm over the hyph-utf8 patterns (TeX's) for
  eo, en-us, en-gb, de (1996), nl, fr, es, pt and it, embedded with their
  licences in `hyphen/patterns/NOTICE`; a word with letters the patterns
  lack stays whole; a hyphen drawn reads as a soft hyphen in the PDF.
  `no_hyphenation` warns when the language has no patterns. ODT
  `fo:hyphenate` and `fo:language`/`fo:country`, DOCX
  `w:autoHyphenation` with `w:suppressAutoHyphens` and `w:lang`, both
  ways; LibreOffice keeps them on saving either again.

- `front_matter_table` warns of a layout or styles table written at the
  top of the front matter (`[master.X]`, `[paragraph.Body]`): top-level
  tables are data, so it did nothing, silently; the message gives the
  right spelling (`[layout.master.X]`).

- Frames on every page go to ODT and DOCX headers and footers, not the
  body: a running page frame with no `region` lying in the top or
  bottom margin is the header's or footer's, one in a side margin (or
  `region = "margin"`) is placed on the page from the header; more than
  one frame of a region no longer loses all but the first (the others
  are placed on the page inside the header or footer). Read back, each
  is a running page frame in its region again. The DOCX header and
  footer distances follow the frames (they were Word's default 35.4pt,
  moving a header frame's text). `convert --drop-frames
  header,footer,margin|all` leaves them out of an ODT or DOCX (`margin`
  the margin notes too), said. Checked in LibreOffice: every frame on
  every page, where InQuire's PDF has it.

### Changed

- `dialect_spelling` says each kind of mark once, at its first block, with
  how many blocks have it and the first five, instead of once a block: a
  long book spelled the Markdown way throughout gave hundreds of lines.

### Fixed

- `{.PageBreak}` is a real page break in ODT and DOCX (it was written as
  a paragraph style of that name, which breaks nothing): the paragraph's
  `fo:break-before` / `w:pageBreakBefore`, a div's on its first
  paragraph, an empty div's on what follows, before a table an empty
  breaking paragraph; read back as `{.PageBreak}`. Checked in
  LibreOffice. The PDF breaks for the empty-div form too.
- A `{.PageBreak}` on a frame's div breaks before the paragraph that
  anchors it in ODT and DOCX (not inside the frame); `.doc` output no
  longer counts a margin frame as a header or footer.

## [0.13.0] - 2026-12-12

### Added

- A character style's (or a span's) `background` paints in the PDF: a box
  behind its text, as tall as its letters, one a line it runs over (white
  text on a pill was printed on nothing: lost). `padding` (one to four
  lengths; its left and right taken into the line) and `radius` make it a
  pill. DOCX writes it as `w:shd` in the style's `w:rPr`, ODT as
  `fo:background-color` in its `style:text-properties` (a span's own in
  its run or automatic style, which neither wrote before); padding and
  radius, which neither format says, ride along as the custom property
  `inquire:box:Style` and read back. Checked in LibreOffice.
- Simple tables in the PDF print in the body's paragraph style with
  their table style over it (`[styles.table.X]` font, size, colour,
  weight; before, a fixed 11pt whatever the styles said), its `padding`
  (new on table styles; DOCX `w:tblCellMar`, ODT each cell's padding),
  `border` (`none` for none) and `header-bold`. `columns="3cm 30% 1*
  auto"` on a simple table sets its columns' widths (a length, a share of
  the text's width, a weight of what is left), kept as given (asked wider
  than the text: narrower in proportion, said); DOCX writes them with a
  fixed layout, ODT as column styles, both read back. Columns as wide as
  their text keep their widest word whole while they can.
- A table's header row (simple and grid tables) is kept with the row
  under it and drawn again at the top of every page the table goes on to
  (an artifact in the tagged PDF).
- `keep-together` and `keep-with-next` work on tables (their own, or
  their table style's): kept together, a table goes whole to the next
  page when it fits on one, else it is split with its header repeated
  and `keep_too_tall` said; a heading before a table goes with its header
  and first row. DOCX: every row `w:cantSplit` and the paragraphs of the
  rows `w:keepNext` (a style's keeps as `inquire:keep:Style`); ODT:
  `style:may-break-between-rows="false"` and `fo:keep-with-next` on the
  table's style; both read back (Word's `w:cantSplit` alone is not taken
  for a keep).
- Layout report: `check` says what laying out did, each finding with its
  page and (`--json`) its box: `cell_overflow` (a cell's word broken to
  fit its column, a row taller than a page), `text_outside` (a line past
  its column), `picture_shrunk` always; under the new `layout` profile
  (which `print` and `kdp` take in) `heading_at_foot`, `table_apart`
  (a heading or caption on another page than its table),
  `header_at_foot`, `widow_line`, `orphan_line` (keeps that could not be
  held) and `sparse_page` (`[check] min-fill`, `sparse-pages`).
  `render.Result.Lines` is the trace they are read from.
- `word_broken` (warning): a word of the text too long for its line (a
  URL, a long compound) broken across lines to fit, once a paragraph,
  with its page; not said for scripts that break between any two
  characters (Chinese, Japanese, Thai…). `low_contrast` says a pair of
  colours used on many spans once, with how often.
- `inquire test DOC [--spec spec.toml]`: golden assertions on the
  laid-out document from a small TOML file (`DOC.test.toml` by default):
  page count range, strings present or absent on given pages, no empty
  pages, the text inside the margins, no check problems of a severity
  (with codes denied or allowed). Deterministic, exit 1 on a failure,
  `--json` (docs/CHECKS.md).
- Pictures in `check`: `svg_labels` (an SVG's text overlapping other
  text in it, or cut off by its viewBox: a map's labels, measured in the
  font they print in, once a picture with its pages), `picture_shrunk` (a
  picture asked wider than its column or taller than a page),
  `figure_no_text` (a block picture with neither alt text nor caption)
  and `caption_alone` (a caption with no picture or table beside it).
  `metafile.Picture.Labels` and `LabelFaults` give an SVG's text boxes.
- ODT reads table styles (their keeps, and the padding and border it
  writes as `inquire:box:table:Style`); before, an ODT's table styles
  were not read at all.
- `low_contrast` (warning): text whose colour is under WCAG's 4.5:1
  against its background: a style's colour on its own background, a span's
  own colours, a colour on the white page with no background behind it.

## [0.12.0] - 2026-12-12

### Added

- Running heads and feet in layout.toml: `[page] header`, `footer`,
  `header-recto`, `header-verso`, `footer-recto`, `footer-verso`, text with
  `{{page}}`, `{{pages}}`, `{{section}}`, `{{subsection}}`, `{{title}}`;
  `[page] openings` (what prints on a page opening with a level-1 heading
  or part: `footer` by default); none on blank pages. `{page}` in single
  braces is said (`field_braces`).
- `page-break-before = "recto"` / `"verso"` (also `right`/`left`): the
  block starts on the next right-/left-hand page, a blank page put in when
  needed; `true` and `false` read and write as before. Parts
  (`{part=name}`, `[parts.name] start`, `numbering = { restart, format }`)
  and `[page] number-format` (decimal, lower/upper-roman, lower/upper-alpha):
  `{{page}}` and the PDF's page labels follow them. `[page] pad-pages = 4`
  pads the page count with blank pages. A frame anchored to a page left
  blank is said (`frame_on_blank_page`); a value a key does not take
  (`number-format = "roman"`) is `layout_value`, `{part=x}` without
  `[parts.x]` `unknown_part`.
- Turned frames: `rotate = 90` (or `"90deg"`, any angle) on a frame turns
  it about its centre in the box it covers: its text reads bottom to top at
  90 (a spine), top to bottom at 270. In the PDF, its picture and ink
  checks; ODT `style:writing-mode` bt-lr/tb-rl (a quarter) or
  `draw:transform`; DOCX `bodyPr vert` vert270/vert or `a:xfrm rot`; read
  back from both.
- The running heads and feet, parts and sides go to ODT and DOCX as their
  own: ODT master pages with `style:header`/`style:header-left`,
  `style:num-format`, an opening or side master page (`style:page-usage`
  right/left) named on a section's first paragraph with
  `style:page-number`; DOCX a `w:sectPr` per section (`w:type` oddPage,
  evenPage, nextPage; `w:pgNumType` fmt and start; `w:titlePg`), default,
  even and first header and footer parts, `w:evenAndOddHeaders`.
  `{{section}}`/`{{subsection}}` are `text:chapter` and `STYLEREF "heading
  1"`, read back both ways. The layout's keys, parts and sides are kept in
  a custom property and read back as written (`pad-pages` is said: kept,
  not done by the office document).
- Keeping text together (findings 092, the Iqán book): `widows` and
  `orphans` (the fewest lines of a paragraph alone at a page's top and
  foot; 2 by default on Normal, 1 switches it off), `keep-together` (a
  paragraph, or a div: its blocks, on one page) as style properties and
  direct formatting. `keep-with-next` now keeps a block with the next
  block's first lines as measured (a heading over an entry kept together
  goes with the whole entry; a row of headings together), the whole
  block when it does not break itself, else its last lines; headings
  keep with next by default and `keep-with-next = false` frees one. A
  block kept together that is taller than a page is split and warned
  `keep_too_tall`. ODT `fo:widows`/`fo:orphans`/`fo:keep-together`, DOCX
  `w:widowControl`/`w:keepLines` written and read back (a div kept
  together as its paragraphs' keeps; Word's widow control is 2 lines or
  none, so other numbers of a style travel as `inquire:widows:Style`).
- Margin notes: `{margin-note="12"}` on a paragraph or heading prints
  in the margin beside its first line, baselines aligned, on the side
  `[page] margin-notes` says (`outside` by default, following mirrored
  margins; `inside`, `left`, `right`; `margin-side` per block), in the
  `MarginNote` style, a note overlapping the one before pushed down.
  ODT and DOCX get a text frame anchored to the paragraph in the
  outside margin (checked in LibreOffice), read back as the note.

## [0.11.0] - 2026-12-11

### Added

- `letter-spacing` (tracking) as a style property and direct formatting
  on paragraphs and spans: drawn in the PDF (`Tc`) and measured into line
  breaking, written as ODF `fo:letter-spacing` and DOCX `w:spacing` in
  `w:rPr`, and read back from both; CSS `letter-spacing` in HTML.
- SVG pictures are drawn as vectors in the PDF (`metafile.DecodeSVG`):
  paths, shapes, fills and strokes with opacities and dashes, groups,
  transforms, the viewBox, `<use>`, clip paths, linear and radial
  gradients, text, embedded PNG/JPEG. What is not drawn (CSS `<style>`,
  masks, filters, markers…) is named in an `svg_unsupported` warning.
- `weight` (100–900 or a name) as a style property and direct
  formatting: the family's face nearest it in the PDF, `bold` over it
  the heavier one; ODF `fo:font-weight` with its number; DOCX (bold
  only) the face's name, "Lato Light". A font name with style words
  ("Lato Light", "Lato Regular") is the family at that weight.
- `[page] first-number` (the number the first page counts as: 0 for a
  cover) and `number-first-page = false` (no number on the first page)
  in layout.toml: `{{page}}`, InQuire's page numbers and the PDF's page
  labels follow them; ODT `style:page-number`, DOCX `w:pgNumType
  w:start` and `.doc`'s restart written and read back.
- `inquire check --strict` (a warning fails), `--error CODE,...`,
  `--ignore CODE,...` and `--profile print|kdp`; the same settings in
  layout.toml's `[check]` (front matter `[check]`), the flags over
  them. Profiles: `print` measures the pages as laid out (pictures
  under 300 dpi as placed, ink outside the safe margin measured on the
  drawn page, art stopping short in the bleed or with no bleed, frames
  past the trim, any font substitution a warning); `kdp` adds KDP's
  margins as the safe margin and its least gutter for the page count.
- `[page] mirror-margins` and `gutter` in layout.toml: inside and
  outside margins that swap on a verso, room for the binding; the text
  area, page numbers and margin-placed frames follow, `hpos = "inside"`
  / `"outside"` aligns a frame to a side of the binding. ODT
  (`style:page-usage="mirrored"`, `loext:margin-gutter`) and DOCX
  (`w:mirrorMargins`, `w:gutter`) written and read back.
- docs/CHECKS.md: every problem code `check` gives, in one list
  (`check.Codes`).

### Fixed

- A style property InQuire does not have (a typo, CSS's `colour`,
  `break-before`, `padding`) was ignored silently: `check` and `render`
  now warn `unknown_property` for each, with the property meant;
  `border`/`header-bold` on a paragraph or character style warn
  `table_only_property`; an unknown layout.toml key warns
  `unknown_layout_key`. `render` prints its warnings on stderr (and in
  `--json` as `problems`).
- An SVG (or a metafile) in a picture frame printed as an empty box, an
  SVG in the text as "not a picture" (its bytes were handed to the
  raster decoder); a picture that cannot be drawn now warns
  `picture_unreadable` instead of printing a silent placeholder.
- A family's regular face was its first one found (`"Lato"` printed
  Lato Black) and "Lato Regular/Light/Medium" fell back to Noto Sans
  silently: faces are chosen by OS/2 weight and slant, style words in
  the name are read, and a face other than the one asked warns
  (`font_substituted`, `font_stand_in`, `font_face`).
- A first page holding only page-anchored frames (a cover) took the
  next page's text: the page break before the text's first block was
  dropped as at an empty document's start, so the text and every frame
  anchored to a later page came a page early. It is kept now, and ODT
  and DOCX get an empty paragraph before the text so LibreOffice and
  Word keep it too.
- A page frame's `{{page}}` and `{{pages}}` (a footer region of the
  document's own, an office import's running foot) printed as written
  in the PDF; they are filled in on each page now, and InQuire's own
  number is not added beside a footer region of the document's own.
- DOCX `w:titlePg` was written before `w:pgSz`, against the schema's
  order.
- A frame aligned `inside` or `outside` in an ODT or DOCX was read as
  left or right; the sides are kept.
- ODF `fo:font-weight="700"` was read as not bold; a number other than
  400/700 is read as the weight.
