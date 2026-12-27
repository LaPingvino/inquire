# Diagrams in documents, and fitting

Status: diagram blocks, their drawing, style sheets, the negotiation of their room, `check` and
`inquire test` are built; what is still design is marked **(design)**. Diagrams are InqWire's
(github.com/LaPingvino/inqwire), the diagram and map library beside InQuire. InQuire imports InqWire; InqWire never imports InQuire.

## Diagram blocks

A document holds a diagram written inline, or taken from a file in the bundle:

````djot
::: diagram {#mts spec=maps/mts.toml caption="The network" size=pocket}
:::

``` inqwire {#flow caption="How a request is handled"}
[map]
title = "Request flow"
...
```

``` dot {#deps width=60%}
digraph { parse -> check -> render }
```
````

- **Two forms, one block.** A fenced block in `inqwire` (InqWire's map language, TOML) or `dot`
  (Graphviz DOT), its attributes on the fence line; or an empty `::: diagram` div whose `spec=`
  names a file (`.dot` or `.gv` is DOT, `.toml` InqWire's, else the first word tells). Both are
  one block in the model (`model.Diagram`): the language and the text, or the file, and the
  attributes. Each keeps its form through `.dj`, the Markdown twin (```` ```{.dot #deps} ````,
  `::: {.diagram spec=…}`) and `.inqs` (`(diagram :lang "dot" :text "…" (@ :id "deps"))`).
  What a `::: diagram` div holds is printed under the drawing.
- **A listing stays code.** ```` ``` dot {.listing} ```` (or `{.listing}` on the line above) is a
  code block: DOT shown as text, not drawn. A ```` ``` dot ```` block that was a code listing
  before diagram blocks is a diagram now.
- **Attributes.** `caption` (printed under it, the picture's title elsewhere); `width` (a share
  of the column, `60%`, or a length, `8cm`; default the column's width); `height` (a length: the
  box's height); `fit`: `width` (default: the width, its own height, the column's height or
  `height` at most), `frame` (the box `width` × `height` exactly, `height` the column's when not given),
  `content` (the size its spec says, shrunk only to the column); `size` (`pocket`, `page`,
  `poster`: the size class, else the width's); `give` (the steps that may give way, in order:
  `minor-labels, detail, spacing, type`, or `none`); `min-type` (the type floor, in points);
  `margin` (the white round the drawing, inside its frame, a length; `0` for none; InqWire's
  `fit.margin`, default 4 pt); `reflow=false` (a DOT diagram laid out as written, never turned
  to the other rank direction or its leaves staggered for its frame: `fit.reflow = 0`);
  `reduce` (`never`, `needed`, `always`: whether a directed DOT diagram leaves out the edges a
  longer path implies, InqWire's `graph.reduce`; below); `style` (the style sheet it is drawn in: a sheet InqWire ships, `style=pocket-guide`, or a
  `.toml` file in the bundle, `style=styles/guide.toml`; below).
  The spec file goes beside a single `.dj` (read and written with it) and in a bundle folder;
  so do the style sheet files and the data files a spec reads (below).
- **Data files.** A map's regions may come from a GeoJSON file (InqWire's `[areas.ID] geojson =
  "zones.geojson"`, docs/MAPS.md "Regions, groups and values" in InqWire): InQuire hands InqWire a
  lookup over the bundle (`Options.Lookup`, the same to `Ask`) that finds a data file beside the
  spec's file (`maps/zones.toml` naming `zones.geojson` reads `maps/zones.geojson`, as the
  `inqwire` command does), else from the bundle's top; an inline spec's from the top; `/name`
  from the top only. (Style sheets a spec names are still found from the top: one lookup serves
  both, and a name ending in `.toml` is a sheet.) Data files travel like specs: read beside a
  single `.dj` or `.md` and written with it, in a bundle folder, handed out as assets by
  `convert`, and kept in the drawing's SVG (below). One the bundle lacks is `missing_asset`
  (`diagram data file maps/zones.geojson is not in the bundle`, by the name first looked for),
  not `diagram_unreadable`. When a data file is missing, the files a spec names after it are
  still named (it is read as empty while they are listed).
- Mermaid and draw.io follow when InqWire reads them **(design)**.

## Drawn by InQuire

InqWire lays the diagram out and returns a scene; InQuire draws it, as the PDF draws an SVG:

- **Measured as it prints.** InqWire's `Measurer` is InQuire's own text measurement
  (`metafile.TextMeasurer`): a font-family list finds its face exactly as the PDF's SVG reader
  finds it (the computer's faces, a family's stand-in, the document's own face), and widths are
  measured in that face with the computer's faces for what it lacks, as the reader measures a
  text chunk to anchor it. A label is never wider in print than it was measured.
- **The document's faces.** A diagram that names no font prints in the document's text face:
  the Body style's family when it names one, else the text face's kind (`sans-serif`, `serif`),
  which is the document's own face. Faces are embedded and subset, never the PDF's standard
  fonts. A family the computer lacks is said with the body text's codes (`font_substituted`,
  prefixed `diagram #id:`).
- **Vectors, PDF and PNG.** The scene goes out through InqWire's SVG writer at its printed size
  and is drawn by `metafile` as vectors: halos (`paint-order`) as glyph outlines under the
  fill, as 0.17 drew a map's labels. `render --png` and the desktop paint the same picture.
- **Room.** The room is the column's (or frame's, or slide body frame's) width, and its height
  under the caption; how much of it the diagram gets is negotiated (below). The document's
  family goes to InqWire as its house font (`Options.Family`), so nodes are sized and names
  measured in it. A drawing scaled into its target (DOT) grows no larger than its own size
  unless asked (`width=`, `fit=frame`): InqWire's `fit.grow = 1`, said as "held at its grow
  limit". Under a width fit the column's height (or `height=`) is the most it prints
  (InqWire's height cap, `Target.Height` under `fit = "width"`): a map too tall at the
  column's width is drawn narrower, its height still free, so it keeps its proportions, its
  type and its legend band (`narrowed to the N pt its column holds`); when narrower would lose
  the band (its legend over the map), or draws with errors the frame avoids, it is drawn as a frame of the column's width and that
  height instead, never shrunk under its type (`framed at the N pt its column holds, its width
  kept`); a DOT diagram is scaled
  into the width and that height (`scaled into …`). The SVG is InqWire's at its printed size (`Size.PrintWidth`/`PrintHeight`, the
  margin included); what is still past the room (a `fit=content` drawing) is shrunk to it with
  `Result.ShrinkTo`, so the report, the floor and `text_too_small` speak of it as printed. Each
  diagram is drawn once a room in a render, and asked what it needs once a room (a
  crowded map takes seconds, and asking draws it at several widths), however many times the
  document is laid out.
- **Implied edges.** A directed DOT diagram whose type, laid out every way InqWire tries,
  still prints under its size class's size leaves out the edges a longer path implies (the
  transitive reduction: what reaches what is unchanged; an edge with a name, a port or a look
  of its own stays), when that prints it at least 10% larger: InqWire's default, `reduce =
  "needed"`. Nothing is left out silently: `check` says `diagram.edges_omitted` (info) with
  how many, why, a few by name and the switch that draws them, and the fit note's reflow says
  "implied edges left out". `reduce=never` on the block draws every edge, `reduce=always`
  reduces a dependency graph whatever its size (as the `dependencies` sheet does); a sheet's
  `reduce` is the default, and `reduce=true|false` on the graph itself wins over both.
  Diagrams that fit as written are unchanged.

## Style sheets

A diagram's look comes from an InqWire style sheet (InqWire's docs/STYLES.md): the spec says
what the diagram is, the sheet how it looks and what must hold of it (its assertions), the way
CSS separates content from presentation. InQuire resolves the sheets it names (the block's
`style=` as InqWire's `Options.Style`, the house sheet as `Options.DefaultStyle`) and InqWire
chooses (InqWire's STYLES.md, "Which sheet"; `inqwire.SheetFor`), finding a spec's own sheet
through `Options.Lookup` over the bundle's files: InQuire reads no spec for its sheet.

- **Which sheet.** The first of: the block's `style=`; the sheet its spec names itself (`[map]
  style`, a DOT graph's `style`); the document's house sheet, `diagram-style` in its metadata
  (the front matter's `[meta]`, or `data.toml`'s in a bundle):

  ```toml
  [meta]
  title = "Lisbon in your pocket"
  diagram-style = "pocket-guide"      # or a file: "styles/guide.toml"
  ```

  A pocket guide sets its sheet once there; a block that wants another says `style=`. The
  spec's own sheet ranks above the house sheet because it is the more particular: a map
  written for a look keeps it in every book it goes into. (InqWire takes one sheet; a house
  sheet that should only add fitting to a spec's look is written to extend that look.)
  `diagram-style` sits in the metadata beside `csl`, the citation style, which it mirrors: a
  name of the engine's or a file in the bundle, travelling the same ways (front matter in TOML
  or YAML, the Markdown twin's front matter, office files' custom properties).
- **The sheet's fit is the block's default.** A sheet's `[style.fit] fit` (`width`, `frame`,
  `content`) is used when the block names no `fit=`; a block's own `fit=` always wins. The
  block's fit (else `width`) is InqWire's `Options.Fit`, which wins over the sheet's, and the
  sheet is handed to InqWire as it is. The
  sheet's other fitting words (`shrink`, `grow`, `min-type`, `max-type`, `aspect`, `reflow`,
  `give`) are InqWire's to apply; the block's attributes win over them (`min-type=`, `give=`,
  `margin=`, `reflow=`).
- **Faces.** A sheet that names the drawing's face (`font-family` in its `"*"` or `drawing`
  rule: `technical`'s DejaVu Sans) prints in it; any other prints in the document's face, as a
  diagram with no sheet does. The face is still measured as the PDF prints it.
- **Files.** A sheet file and every file its `extends` names (as InqWire follows it: an
  `extends` relative to its sheet's folder, else from the bundle's top; `/name` from the top
  only) travel with the document like spec
  files: in a bundle folder, beside a single `.dj` or `.md` (read and written with it), as
  assets handed out by `convert`. A spec's own `[map] style` file travels too; a DOT graph's
  own sheet file is not looked for when the document is read (it takes Graphviz to read).
- **Errors.** A sheet the bundle lacks is `missing_asset` (the block's address, or `meta
  diagram-style` for the house sheet); a name InqWire does not ship is `diagram_style`, naming
  the shipped sheets; a sheet that does not read is `diagram_style` with its place
  (`styles/guide.toml, line 4, column 1, at rule.station.marker: wants one of …`). A spec's own
  sheet that cannot be used is InqWire's `diagram.style_unresolved`, said once in the same
  words. The diagram is then drawn without any sheet (not in the next one down the order: a
  broken `style=` hands InqWire an empty sheet, and InqWire draws a spec whose own sheet it
  cannot use in none, never the house sheet), and its fit note says so. The house sheet's
  error is said once, at `meta diagram-style`, not for every diagram. A DOT spec's own sheet
  file that is missing is said at the block (`missing_asset`).
- **Said.** The fit note ends with the sheet and where it came from: `style: pocket-guide
  (the document's)`, `style: technical (style=)`, `style: schematic (its spec's)`. The sheet's
  assertions are checked on every drawing; one that fails is `diagram.assert_failed` with its
  places, and `inquire test` can name the sheet a diagram must be drawn in (`style`): the
  outcomes InqWire marks as the sheet's (`Origin`) must all hold, one for each of its
  assertions.
- **Kept in other formats.** The drawing's SVG keeps the sheet files it was drawn with and the
  document's house sheet (below), so a document read back from an ODT has `style=`, the sheet
  files and `diagram-style` again.

## Fitting, and its report

The frame's size is the target (InqWire's `Target`: width, height, size class). A map is laid
out at that size; a DOT diagram is laid out by Graphviz and scaled into it. What does not fit
gives way in the `give` order (default: minor labels, then detail, then spacing, then type,
never below `min-type`), as InqWire's docs/STYLES.md describes.

The outcome is **always** reported, success included, as `check`'s note `diagram.fit` at the
block's address: InqWire's fit report (the size class, the box, the scale, the type size, the
size it prints at, a reflow, a growth limit that held, a shrink to the room, what gave way,
every name by name, "left out by giving way" or "still without a place"), the frame's
changes, and how the document placed it:

```
info diagram.fit #flow: page, 451.28 × 177.54 pt, scale 0.86, type 12 pt, prints 129.77 × 177.54 pt, at most 680.84 pt tall, held at its max-type: nothing had to give; frame: 451.28 pt wide, as given; placed: fitted exactly (page 1)
info diagram.fit #chain: pocket, 240 × 300.73 pt, scale 0.71, type 10 pt, prints 46.57 × 300.73 pt, at most 322.95 pt tall, held at its max-type: nothing had to give; frame: 240 pt wide, as given; placed: moved to page 2 (79.35 pt were left on page 1); it needs 35 × 212.91 pt with nothing given (7 pt type)
info diagram.fit #grow: pocket, 150 × 138.61 pt, scale 0.5, type 7 pt, prints 35 × 138.61 pt, at most 138.61 pt tall: nothing had to give; frame: scaled into the 138.61 pt its column holds; placed: frame grown from 150 × 46 to 150 × 138.61 pt within its page (page 1); it needs 35 × 138.61 pt with nothing given (7 pt type)
```

`diagram.fit_floor` is a warning: names that find no place even with everything given, or a
diagram whose type prints under the floor (scaled into its target, or shrunk to its room after
all).

## The negotiation: room before giving way

Before a diagram gives way, the document gives it room. InQuire asks InqWire what the diagram
needs of its column (`inqwire.Ask`, the column's width as the target, the block's settings):
the smallest frame it fits in with nothing given (its class's ordinary type, every name), and
after each give step. Then, in this order:

1. **As given.** Where it stands holds it: in the text's flow, what is left of the column holds
   the drawing as a fresh column would draw it; in a frame, it gives nothing there. Said
   `fitted exactly (page N)` when nothing gave, `in the room given (page N)` when it gave by
   its own order in a room the document could not make larger (the top of a column, a frame
   at its page's edge).
2. **Fitted to what is left.** In the flow, a drawing taller than what is left of the page whose
   nothing-given need still fits there is drawn for what is left (smaller, nothing given),
   so the page is not left half empty: `fitted to the N pt left on its page`. It is drawn for
   what is left first, and InqWire asked only when that drawing gives nothing and fits (the
   answer is then the drawing's own). One that gives in a fresh column is not drawn for what
   is left at all: narrower under the lower cap, it gives at least as much.
3. **A frame grows within its page.** A frame of a fixed height (anchored to the page or to a
   paragraph) holding a diagram that would give way grows, right and down from where it is
   placed (as wide or tall as the area when aligned by `hpos`/`vpos`), toward what the diagram
   needs: the first give step its page lets it reach with fewer steps given, or with nothing
   given, and no further. The bound is the page's text area (a paragraph's frame: its column,
   from where it is to the column's foot), its own box included. Said `frame grown from A × B
   to C × D pt within its page`, and `as far as its page allows` when that is less than the
   diagram needs. The text then goes round the grown frame.
4. **Moved on.** In the flow, a diagram whose need does not fit what is left moves, with its
   caption, to the top of the next column or page, where the column's whole height is free,
   and is drawn there as on a page of its own: `moved to page N (M pt were left on page K)`, or
   `moved to the next column of page N`.
5. **Gives way.** Only in the room settled does the diagram give, by its `give` order, as
   InqWire's report says.

Each placement that asked InqWire adds `it needs W × H pt with nothing given (T pt type)`:
a frame grown, a diagram that gives way where nothing more can be given (moved there or
not). One moved on, or fitted to what was left, that gives nothing there adds `it gives
nothing in W × H pt (T pt type)`: InqWire is asked not to search below the room it has
(`AskOptions.NotBelow`) and answers from the drawing already made, at no cost.

- **Pages counted as check counts them**: from 1, a title page not counted.
- **Fixed boxes.** `fit=frame` is the author's box: it is never grown, and is moved on like a
  picture when it does not fit what is left (said as above). `fit=content` asks for its own
  size: a frame grows toward it, the flow moves it when it does not fit.
- **Bounded.** One move at most (none from a column's top, where nothing more can be given),
  one growth of a frame (settled once, from its own size); each `Ask` is cached per block and
  room within a render, each drawing per room, and made only when its answer is
  used (below, "Cost"). The PDF is laid out several times: each
  laying out settles afresh and keeps its own placement, never on a drawing shared between
  them, so the last laying out's placement is the one said.
- **Pages, not frames of pages.** "The next page" is the next column or page of the same shape:
  the room offered there is this column's full height. A page of its own in another shape (a
  page across all columns, a turned page) is not offered: the typesetter has no such page.
  A frame does not move to another page, and grows over nothing but the text, which goes
  round it; two frames are not kept apart.
- **Slides.** A slide's body is the text's flow: a diagram that does not fit what is left of it
  moves on as any block does (the slide's next frame, or the next slide), now said; a slide's
  frames are not grown.
- **Other formats.** Formats that get each diagram as a picture (ODT, DOCX, HTML, EPUB…) have
  no pages to negotiate: the diagram is drawn for the column's width and the page's (or slide
  body's) height and fitted there, as before.

## In other formats

Every format but InQuire's own, Markdown and the PDF gets each diagram as a picture of it, drawn
as the PDF draws it (the document's faces, its column), its SVG an asset
(`assets/diagram-ID.svg`) shown at its printed width, its caption the picture's title. The SVG
keeps the spec (an `<inquire:diagram>` element in its `<metadata>`: the language, the
attributes, the text or the file's name and text; the document's house sheet; each style sheet
file the drawing was drawn with, and the house sheet's, in an `<inquire:sheet name="…">` element
beside it; each data file its spec read, a map's GeoJSON, in an `<inquire:data name="…">`
element), so the formats that keep an SVG as it is and read it back read the picture back as
the diagram block, the spec, sheet and data files back in the bundle and `diagram-style` back in the
metadata when the format lost it (a drawing from before sheets keeps neither, and reads back as
before): ODT,
DOCX, HTML, EPUB, FB2, ODP, PPTX, SILE, Scribus, XLIFF and Beamer. RTF and Word 97 (a PNG
drawing), LaTeX (not read), plain text and braille BRF (the caption) keep the picture and lose the spec:
their `Lossy` list and `convert`'s report say so. A diagram that cannot be drawn leaves its
caption in its place, and `convert` says so.

## One `check`

InqWire's problems and assertion outcomes appear in `inquire check` with the block's address,
beside every other problem, under InqWire's own codes behind `diagram.` (`diagram.label_overlap`,
`diagram.assert_failed`, `diagram.fit`), with InqWire's severities; `diagram_unreadable` (error)
is a spec that does not read, `missing_asset` a spec file the bundle lacks. docs/CHECKS.md lists
them all.

## Testing diagrams with `inquire test`

`inquire test` reaches into each diagram block, on the diagram as it was finally laid out in its
frame (docs/CHECKS.md, "Diagrams in `inquire test`"), in the general terms of InqWire's result:
nodes, edges, groups and labels, with a map's lines and stops as one case:

- every assertion's outcome in the spec, with its source text, and extra assertions in
  InqWire's language run on the drawing as laid out, without editing its spec;
- labels placed (all, or at least a number), names dropped at most, problems by code that must
  or must not be there;
- the size class, the printed type size, the legend's entries;
- the style sheet it was drawn in (`style`), every one of the sheet's assertions holding;
- nodes (their name, label placed, lines, groups), labels (placed, dropped, side, leader,
  owner), edges (their ends, label, line), groups (title, members), lines (stops in drawn order,
  listed);
- a map's areas (`[[diagram.area]]`: name, kind, the group a region is drawn in, a group's
  members, the value or range, the name placed or on a leader) and connections
  (`[[diagram.connection]]`: ends by area, group or station, label, label placed). The legend's
  rows include a value scale's heading and swatches (`legend = ["Zones", "Z1", "Z2", "Z1–Z2"]`);
  a failed `legend` marks the heading.

```toml
[[diagram]]
block = "#mts"
asserts = ["not-via:fertagus:Rossio", "in:Barreiro:Área 4"]
labels-placed = "all"
max-dropped = 0
```

testdata/diagrams/diagrams.dj with diagrams.test.toml beside it is a worked example: a map from
a file, a DOT diagram, and a zone map (`maps/aml-zones.toml`, InqWire's fixture: the Lisbon
metropolitan area's municipalities read from `maps/aml-municipalities.geojson` beside it, which is
OpenStreetMap data under the ODbL, grouped into illustrative zones with values, ranges, a scale,
labelled connections and sectors).

**Printing value ranges.** InqWire draws a range of values (`value = [2, 3]`) in stripes, an SVG
`<pattern>`; the PDF and `render --png` print it as far as metafile draws pattern fills (docs/
DESIGN.md: tiled, clipped to the shape; else named in `svg_unsupported`).

## Cost: drawing ahead

A crowded map takes a second to draw, and asking what it needs (`inqwire.Ask`) draws it at
several widths: InqWire searches a grid of widths around the column's, four at a time
(InqWire's docs/DESIGN.md, "The asks round"), and a map narrowed under its height cap is a
search of up to five drawings in itself ("The pocket round"). Each drawing and each answer is made once a
render (above), and:

- **Asked only when the answer is used, or free.** In the flow, a diagram is drawn for what
  is left before InqWire is asked (the answer only confirms a drawing that already fits), and
  one that gives in a fresh column is not drawn for what is left at all (a map narrowed to a
  lower cap costs a search of up to five drawings, and gives at least as much). A diagram
  moved on, or fitted to what was left, that gives nothing is asked with
  `AskOptions.NotBelow`: InqWire answers from the drawing, drawing nothing.
- **The drawing is Ask's prior.** Ask is handed the drawing already made for its room
  (`AskOptions.Prior`; capped and narrowed alike, so the cap's search is not made twice), else
  one made for a room as wide whose cap did not bind (that is the drawing a free height
  makes, which InqWire takes under any cap it fits), and draws that width no more.
- **Drawn ahead, side by side.** When the laying out meets its first diagram in the text's
  flow, the diagram blocks of the document are drawn for that column (its width and a fresh
  column's height) and, those that give way there, asked what they need of its width (as the
  laying out will ask), in the document's order, on all cores but one (`diagram.Cache.Ahead`),
  each Ask on InqWire's own workers (four), while the laying out goes on; it waits for one
  only when it reaches it, and an Ask is what it waits for longest (one worker an Ask, the
  pool being InQuire's, measured 14.6 s on the pocket guide below, four 11.8 s). Each is exactly what the laying out would have
  made when it got there (the same block, room and width, nothing shared between them), so
  the PDF and `check` are the same as drawn in turn (a test holds that, byte for byte). A
  drawing being made is waited for, never made twice. What was started ahead and not asked
  for by the end of the render is not begun, and what is being made is cancelled (InqWire
  stops with its context); one cancelled is made again if it is asked for after all.
- **Stamped by what it read.** The cache keeps a drawing (and an answer of Ask) by its block
  and room, with a stamp of what it was made from: the spec's text and attributes, the house
  sheet and family, and a content hash of every bundle file it looked for, found or not (its
  spec file, its sheets and what they extend, its data files, and the names tried before
  them). It is taken only while the stamp holds, and so is a drawing offered to Ask as its
  prior: an edited GeoJSON, or one added that was missing, is drawn again.
- **Graphviz is InqWire's to lock.** InqWire holds its own lock around every call into
  Graphviz (WebAssembly), so DOT diagrams are drawn ahead too; they take milliseconds.
- **Other formats** draw every diagram side by side the same way before writing the pictures
  in order.

On the guide's nine maps (InqWire's `mts`, `lisbon-metro`, `porto`, `cp`, `interurban`,
`lisbon-suburban`, `aml`, `amp`, `cp-porto`) with `diagram-style = "pocket-guide"`, `check`,
median of three on 8 cores (shared), InQuire 0.22.0 on InqWire 0.7.0 / InqWire 0.9.0's height
cap as first drafted / now: on A4, 12.9 s / 7.8 s / 7.3 s; on a pocket page (105 × 148 mm),
19.0 s / 25.9 s / 13.5 s. The draft lost its gain to the cap's searches: each map in the flow
that did not fit what was left was drawn for it too, a search of up to five drawings each, on
the laying out's own path; now only one that gives nothing in a fresh column is (on the guide:
interurban on the pocket page). A4 gained by `NotBelow` (maps moved on are answered from their
drawings) and the pocket page by Asks made ahead on InqWire's four workers.

What the cap changed on the guide: on the pocket page the maps too tall for a column are
narrowed with their legend band kept (cp to 155.92 pt, interurban 157.57, porto 151.87,
lisbon-suburban 164.5, cp-porto 175.48), so `legend_overlap` 7 → 0, `legend_over_line` 11 → 0,
the `legend-clear` assertion 3 → 0 and `node_clipped` 2 → 0; errors 40 → 36. The trade is
the narrower maps' names: `label_unplaced` 15 → 18, `label_clipped` 1 → 3, `terminus`
assertions 3 → 6 (porto's names float off their ends), `node_overlap` 11 → 21 (warnings). The
last map still lands on page 17 (15 before the legend band). On A4 errors 1 → 0, warnings 21 →
23 (label gaps on lisbon-suburban).

## Fitting, shared by text frames and diagrams **(design)**

One fitting vocabulary is to serve both: copy-fitting for text frames (as InDesign and Scribus
users expect), and fitting for diagrams. The words are InqWire's (docs/STYLES.md, "Fitting"):
`fit`, `shrink`/`grow`, `min-type`/`max-type`, `aspect`, `reflow`, and `give`. Diagrams take
them today, from a block's attributes (`fit`, `give`, `min-type`, `margin`, `reflow`, `reduce`) and from
a style sheet's `[style.fit]` (above).

Where text frames stand: InQuire has **no copy-fitting** of text. A frame takes its text as
set: `grow = true` lets it grow down (its `h` the least), `fit-width = true` widens it to its
widest line, `clip` cuts what runs past, and `check` says `overflow` where text does not fit a
place that cannot grow (a slide's body, a fixed frame). Nothing shrinks or grows type to fit.

How frame fitting would use the same words **(design, not built)**:

- **`fit`** on a frame (layout.toml `[[frame]]`, a master's frame): `frame` sets the text so it
  fills the box (shrinks it till it fits, grows it to fill a poster panel); `width` keeps the
  width and lets the height grow as `grow` does now; `content` is today's: the text as set,
  `overflow` said. No `fit`, as now.
- **`shrink` / `grow`** (`"80%"`, `"120%"`): how far the type may move from its styles' sizes,
  every paragraph style in the frame scaled together (leading with it), as InDesign's auto-fit
  and Scribus's do; `min-type` / `max-type` in points the hard limits, `min-type` a floor as
  in diagrams: text never quietly prints under it, and what still does not fit is `overflow`,
  said with the scale reached.
- **`give`**, in text terms: the steps a frame's text may take before type shrinks, in order:
  `spacing` (paragraph spacing, then leading, to their styles' least), `tracking` (letter
  spacing, a little), then `type`. `minor-labels` and `detail` have no text meaning and are
  refused on a frame; a step that changes nothing is skipped, and the fit is reported by name
  as a diagram's is (`frame_fit`, info: the scale, what gave).
- **`aspect`, `reflow`**: no meaning for text (a frame's text reflows anyway); refused on a frame.
- **Styles carry fits**: a frame style or a paragraph style can carry `[fit]` defaults, as a
  diagram sheet's `[style.fit]` does, the frame's own attributes winning; a "pocket guide"
  document then brings its type floor to its frames and its maps from one place (its
  `diagram-style` sheet's `min-type` read for frames too is the open question: one floor for the
  whole book, or the frames' own).
- **Negotiation**, as diagrams have it: a frame that would shrink its text may grow within its
  page first (the frame negotiation above is the same code path), then shrink.
